// Package service contains the application services. SettingService is the only writer of settings. It merges patches, commits
// revisions, publishes the desired snapshot, and reconciles runtime state.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/setting"
)

// SettingApplier is one group's runtime transition. It must be idempotent: a retry
// with the same value is always allowed.
type SettingApplier func(ctx context.Context, value any) error

type SettingOptions struct {
	Now          func() time.Time
	ApplyTimeout time.Duration
}

// SettingService owns the desired snapshot and reconcile state. It never
// starts a goroutine; internal/setting/reconciler drains that queue.
type SettingService struct {
	registry *setting.Registry
	codec    *setting.Codec
	repo     *repository.Settings
	now      func() time.Time
	timeout  time.Duration

	appliersMu sync.RWMutex
	appliers   map[string]SettingApplier

	statesMu sync.Mutex
	states   map[string]*groupState

	pendingMu sync.Mutex
	pending   map[string]struct{}
	wake      chan struct{}
}

type groupState struct {
	mu              sync.Mutex
	appliedRevision uint64
	applyError      string
	applying        bool
}

func NewSettingService(registry *setting.Registry, codec *setting.Codec, repo *repository.Settings, opts SettingOptions) *SettingService {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	timeout := opts.ApplyTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	states := make(map[string]*groupState, len(registry.Groups()))
	for _, group := range registry.Groups() {
		states[group.Key()] = &groupState{}
	}
	return &SettingService{
		registry: registry,
		codec:    codec,
		repo:     repo,
		now:      now,
		timeout:  timeout,
		appliers: make(map[string]SettingApplier),
		states:   states,
		pending:  make(map[string]struct{}),
		wake:     make(chan struct{}, 1),
	}
}

// SetApplier registers the runtime apply hook for one group. Registration is
// expected during app construction and is read-only afterward.
func (s *SettingService) SetApplier(key string, fn SettingApplier) {
	s.appliersMu.Lock()
	defer s.appliersMu.Unlock()
	s.appliers[key] = fn
}

// Load reads all persisted rows and publishes the desired snapshot. Missing
// rows become revision-zero defaults and are never materialized.
func (s *SettingService) Load(ctx context.Context) error {
	rows, err := s.repo.List(ctx)
	if err != nil {
		return err
	}
	persisted := make(map[string]repository.SettingRow, len(rows))
	for _, row := range rows {
		persisted[row.Key] = row
	}
	for _, group := range s.registry.Groups() {
		row, ok := persisted[group.Key()]
		if !ok {
			value, err := normalize(group, group.Default())
			if err != nil {
				return fmt.Errorf("setting: default %s: %w", group.Key(), err)
			}
			s.registry.Publish(setting.Entry{Key: group.Key(), Revision: 0, Value: value})
			continue
		}
		value, err := s.codec.Decode(group, row.Value)
		if err != nil {
			return fmt.Errorf("setting: load %s: %w", group.Key(), err)
		}
		s.registry.Publish(setting.Entry{Key: group.Key(), Revision: uint64(row.Revision), Value: value})
		s.setState(group.Key(), row)
	}
	return nil
}

// Bootstrap reconciles rows left pending by a previous process. Hot groups
// rerun their applier; snapshot-only groups are marked applied.
func (s *SettingService) Bootstrap(ctx context.Context) error {
	rows, err := s.repo.List(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.AppliedRevision >= row.Revision {
			continue
		}
		if err := s.Reconcile(ctx, row.Key); err != nil {
			return fmt.Errorf("setting: bootstrap %s: %w", row.Key, err)
		}
	}
	return nil
}

// Get returns one group with its derived status.
func (s *SettingService) Get(ctx context.Context, key string) (SettingGroup, error) {
	group, ok := s.registry.Group(key)
	if !ok {
		return SettingGroup{}, setting.ErrGroupNotFound
	}
	row, err := s.repo.Get(ctx, key)
	if errors.Is(err, repository.ErrNotFound) {
		value, normErr := normalize(group, group.Default())
		if normErr != nil {
			return SettingGroup{}, normErr
		}
		return SettingGroup{Key: key, Value: value, Status: setting.StatusApplied}, nil
	}
	if err != nil {
		return SettingGroup{}, err
	}
	value, err := s.codec.Decode(group, row.Value)
	if err != nil {
		return SettingGroup{}, err
	}
	return s.view(group, row, value), nil
}

// Public returns the redacted system group that unauthenticated clients need
// to render the site.
func (s *SettingService) Public() (any, error) {
	group, ok := s.registry.Group(setting.KeySystem)
	if !ok {
		return nil, setting.ErrGroupNotFound
	}
	value, ok := s.registry.Snapshot().Value(group.Key())
	if !ok {
		value = group.Default()
	}
	return group.Redact(value), nil
}

// SecretFields reports the secret field names for one group.
func (s *SettingService) SecretFields(key string) ([]string, bool) {
	group, ok := s.registry.Group(key)
	if !ok {
		return nil, false
	}
	return group.SecretFields(), true
}

// Snapshot is the immutable desired state for business reads.
func (s *SettingService) Snapshot() *setting.Snapshot { return s.registry.Snapshot() }

// Enqueue schedules a reconcile without bumping the revision.
func (s *SettingService) Enqueue(key string) {
	if _, ok := s.registry.Group(key); !ok {
		return
	}
	s.pendingMu.Lock()
	s.pending[key] = struct{}{}
	s.pendingMu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Next waits for one pending group. It returns false only when ctx ends.
func (s *SettingService) Next(ctx context.Context) (string, bool) {
	for {
		select {
		case <-ctx.Done():
			return "", false
		default:
		}
		if key, ok := s.pop(); ok {
			return key, true
		}
		select {
		case <-ctx.Done():
			return "", false
		case <-s.wake:
		}
	}
}

func (s *SettingService) pop() (string, bool) {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	for key := range s.pending {
		delete(s.pending, key)
		return key, true
	}
	return "", false
}

func (s *SettingService) state(key string) *groupState {
	s.statesMu.Lock()
	defer s.statesMu.Unlock()
	state, ok := s.states[key]
	if !ok {
		state = &groupState{}
		s.states[key] = state
	}
	return state
}

func (s *SettingService) setState(key string, row repository.SettingRow) {
	state := s.state(key)
	state.mu.Lock()
	defer state.mu.Unlock()
	state.appliedRevision = uint64(row.AppliedRevision)
	state.applyError = row.ApplyError
}

func (s *SettingService) setApplied(key string, revision uint64) {
	state := s.state(key)
	state.mu.Lock()
	defer state.mu.Unlock()
	if revision > state.appliedRevision {
		state.appliedRevision = revision
	}
	state.applyError = ""
}

func (s *SettingService) view(group setting.Group, row repository.SettingRow, value any) SettingGroup {
	state := s.state(group.Key())
	state.mu.Lock()
	appliedRevision := state.appliedRevision
	applyError := state.applyError
	applying := state.applying
	state.mu.Unlock()
	if uint64(row.AppliedRevision) > appliedRevision {
		appliedRevision = uint64(row.AppliedRevision)
	}
	if row.ApplyError != "" {
		applyError = row.ApplyError
	}
	secretSet := secretState(group, value)
	hasSecret := false
	for _, set := range secretSet {
		if set {
			hasSecret = true
			break
		}
	}
	return SettingGroup{
		Key:             group.Key(),
		Value:           group.Redact(value),
		Revision:        uint64(row.Revision),
		AppliedRevision: appliedRevision,
		ApplyError:      applyError,
		Status:          setting.DeriveStatus(uint64(row.Revision), appliedRevision, applyError, applying),
		HasSecret:       hasSecret,
		SecretSet:       secretSet,
		AppliedAt:       row.AppliedAt,
		UpdatedAt:       row.UpdatedAt,
		UpdatedBy:       row.UpdatedBy,
	}
}

func normalize(group setting.Group, value any) (any, error) {
	normalized, err := group.Normalize(value)
	if err != nil {
		return nil, err
	}
	if err := group.Validate(normalized); err != nil {
		return nil, err
	}
	return normalized, nil
}

func secretState(group setting.Group, value any) map[string]bool {
	fields := group.SecretFields()
	if len(fields) == 0 {
		return nil
	}
	body, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	raw := make(map[string]json.RawMessage)
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil
	}
	out := make(map[string]bool, len(fields))
	for _, field := range fields {
		var text string
		if rawField, ok := raw[field]; ok {
			_ = json.Unmarshal(rawField, &text)
		}
		out[field] = text != ""
	}
	return out
}

// Reconcile applies the current desired revision for one group. It is
// idempotent and serialized per group; a stale worker cannot mark a newer
// revision applied.
func (s *SettingService) Reconcile(ctx context.Context, key string) error {
	group, ok := s.registry.Group(key)
	if !ok {
		return setting.ErrGroupNotFound
	}
	state := s.state(key)
	state.mu.Lock()
	defer state.mu.Unlock()

	row, err := s.repo.Get(ctx, key)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if row.AppliedRevision >= row.Revision {
		s.setStateLocked(state, row)
		return nil
	}
	if current := s.registry.Snapshot().Revision(key); current > uint64(row.Revision) {
		// Another writer already published a newer desired state; this row is
		// stale and must not be applied.
		return nil
	}

	value, err := s.codec.Decode(group, row.Value)
	if err != nil {
		return err
	}
	s.registry.Publish(setting.Entry{Key: key, Revision: uint64(row.Revision), Value: value})
	state.applying = true
	defer func() { state.applying = false }()

	if group.Hot() {
		applier := s.applier(key)
		if applier == nil {
			message := setting.ErrNoApplier.Error()
			if _, markErr := s.repo.MarkApplyError(ctx, key, row.Revision, message); markErr != nil {
				return markErr
			}
			state.applyError = message
			return fmt.Errorf("%w: %s", setting.ErrNoApplier, key)
		}
		applyCtx, cancel := context.WithTimeout(ctx, s.timeout)
		err := applier(applyCtx, value)
		cancel()
		if err != nil {
			message := cleanApplyError(err)
			if _, markErr := s.repo.MarkApplyError(ctx, key, row.Revision, message); markErr != nil {
				return markErr
			}
			state.applyError = message
			return fmt.Errorf("setting: apply %s: %s", key, message)
		}
	}

	applied, err := s.repo.MarkApplied(ctx, key, row.Revision, s.now().Unix())
	if err != nil {
		return err
	}
	if applied {
		state.appliedRevision = uint64(row.Revision)
		state.applyError = ""
	}
	return nil
}

func (s *SettingService) applier(key string) SettingApplier {
	s.appliersMu.RLock()
	defer s.appliersMu.RUnlock()
	return s.appliers[key]
}

func (s *SettingService) setStateLocked(state *groupState, row repository.SettingRow) {
	state.appliedRevision = uint64(row.AppliedRevision)
	state.applyError = row.ApplyError
}

func cleanApplyError(err error) string {
	message := strings.TrimSpace(err.Error())
	if message == "" {
		return "apply failed"
	}
	if len(message) > 512 {
		return message[:512]
	}
	return message
}
