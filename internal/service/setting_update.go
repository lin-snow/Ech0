package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/setting"
)

// SettingGroup is the admin projection of one group. Secret values are always
// redacted; has_secret is not needed because the redacted value is empty.
type SettingGroup struct {
	Key             string          `json:"key"`
	Value           any             `json:"value"`
	Revision        uint64          `json:"revision"`
	AppliedRevision uint64          `json:"applied_revision"`
	ApplyError      string          `json:"apply_error"`
	Status          setting.Status  `json:"status"`
	HasSecret       bool            `json:"has_secret"`
	SecretSet       map[string]bool `json:"secret_set,omitempty"`
	AppliedAt       *int64          `json:"applied_at,omitempty"`
	UpdatedAt       int64           `json:"updated_at"`
	UpdatedBy       string          `json:"updated_by"`
}

// SettingUpdateParams is a sparse patch. Omitted non-secret fields keep their value;
// omitted secret fields keep their stored value; ClearSecrets explicitly
// clears named secret fields.
type SettingUpdateParams struct {
	Patch        map[string]json.RawMessage
	ClearSecrets []string
	UpdatedBy    string
}

// Update merges a patch into the current row, commits with CAS, publishes the
// new desired snapshot, and schedules reconcile.
func (s *SettingService) Update(ctx context.Context, key string, params SettingUpdateParams) (SettingGroup, error) {
	group, ok := s.registry.Group(key)
	if !ok {
		return SettingGroup{}, setting.ErrGroupNotFound
	}

	current, row, found, err := s.current(ctx, group)
	if err != nil {
		return SettingGroup{}, err
	}
	merged, err := merge(group, current, params.Patch, params.ClearSecrets)
	if err != nil {
		return SettingGroup{}, err
	}
	normalized, err := normalize(group, merged)
	if err != nil {
		return SettingGroup{}, err
	}
	encoded, err := s.codec.Encode(group, normalized)
	if err != nil {
		return SettingGroup{}, err
	}

	updatedBy := strings.TrimSpace(params.UpdatedBy)
	if updatedBy == "" {
		updatedBy = "system"
	}
	now := s.now().Unix()
	var committed repository.SettingRow
	if !found {
		committed, err = s.repo.Insert(ctx, key, encoded, updatedBy, now)
		if errors.Is(err, repository.ErrConflict) {
			return SettingGroup{}, setting.ErrRevisionConflict
		}
	} else {
		committed, err = s.repo.UpdateCAS(ctx, key, row.Revision, encoded, updatedBy, now)
		if errors.Is(err, repository.ErrConflict) {
			return SettingGroup{}, setting.ErrRevisionConflict
		}
	}
	if err != nil {
		return SettingGroup{}, err
	}

	s.registry.Publish(setting.Entry{Key: key, Revision: uint64(committed.Revision), Value: normalized})
	s.resetState(key, committed)

	if group.Hot() {
		s.Enqueue(key)
	} else {
		appliedAt := s.now().Unix()
		applied, markErr := s.repo.MarkApplied(ctx, key, committed.Revision, appliedAt)
		if markErr != nil {
			return SettingGroup{}, markErr
		}
		if applied {
			committed.AppliedRevision = committed.Revision
			committed.AppliedAt = &appliedAt
			s.setApplied(key, uint64(committed.Revision))
		}
	}

	return s.view(group, committed, normalized), nil
}

func (s *SettingService) current(ctx context.Context, group setting.Group) (any, repository.SettingRow, bool, error) {
	row, err := s.repo.Get(ctx, group.Key())
	if errors.Is(err, repository.ErrNotFound) {
		value, normErr := normalize(group, group.Default())
		return value, repository.SettingRow{}, false, normErr
	}
	if err != nil {
		return nil, repository.SettingRow{}, false, err
	}
	value, err := s.codec.Decode(group, row.Value)
	if err != nil {
		return nil, repository.SettingRow{}, false, err
	}
	return value, row, true, nil
}

func (s *SettingService) resetState(key string, row repository.SettingRow) {
	state := s.state(key)
	state.mu.Lock()
	defer state.mu.Unlock()
	state.appliedRevision = uint64(row.AppliedRevision)
	state.applyError = row.ApplyError
	state.applying = false
}

func merge(group setting.Group, current any, patch map[string]json.RawMessage, clearFields []string) (any, error) {
	if patch == nil {
		patch = map[string]json.RawMessage{}
	}
	allowed := make(map[string]struct{}, len(group.Fields()))
	for _, field := range group.Fields() {
		allowed[field] = struct{}{}
	}
	secrets := make(map[string]struct{}, len(group.SecretFields()))
	for _, field := range group.SecretFields() {
		secrets[field] = struct{}{}
	}
	cleared := make(map[string]struct{}, len(clearFields))
	for _, field := range clearFields {
		if _, ok := secrets[field]; !ok {
			return nil, &setting.ValidationError{Field: field, Message: "is not a secret field"}
		}
		cleared[field] = struct{}{}
	}

	body, err := json.Marshal(current)
	if err != nil {
		return nil, fmt.Errorf("setting: merge %s: %w", group.Key(), err)
	}
	values := make(map[string]json.RawMessage)
	if err := json.Unmarshal(body, &values); err != nil {
		return nil, fmt.Errorf("setting: merge %s: %w", group.Key(), err)
	}

	for field, raw := range patch {
		if _, ok := allowed[field]; !ok {
			return nil, &setting.ValidationError{Field: field, Message: "unknown field"}
		}
		if _, secret := secrets[field]; secret {
			if string(raw) == "null" {
				return nil, &setting.ValidationError{Field: field, Message: "secret must be omitted, not null"}
			}
			var value string
			if err := json.Unmarshal(raw, &value); err != nil {
				return nil, &setting.ValidationError{Field: field, Message: "secret must be a string"}
			}
			if _, ok := cleared[field]; ok {
				if value != "" {
					return nil, &setting.ValidationError{Field: field, Message: "cannot set and clear a secret in one request"}
				}
				values[field] = json.RawMessage(`""`)
				continue
			}
			if value == "" {
				continue
			}
		} else if string(raw) == "null" {
			return nil, &setting.ValidationError{Field: field, Message: "must not be null"}
		}
		values[field] = raw
	}
	for field := range cleared {
		if _, set := patch[field]; set {
			continue
		}
		values[field] = json.RawMessage(`""`)
	}

	merged, err := json.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("setting: merge %s: %w", group.Key(), err)
	}
	value, err := group.Decode(merged)
	if err != nil {
		return nil, err
	}
	return value, nil
}
