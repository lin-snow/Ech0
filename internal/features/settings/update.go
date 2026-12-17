package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/setting"
)

// Update merges a patch into the current row, commits with CAS, publishes the
// new desired snapshot, and schedules reconcile.
func (s *SettingService) Update(ctx context.Context, key string, params setting.Patch) (setting.GroupView, error) {
	group, ok := s.registry.Group(key)
	if !ok {
		return setting.GroupView{}, setting.ErrGroupNotFound
	}

	current, row, found, err := s.current(ctx, group)
	if err != nil {
		return setting.GroupView{}, err
	}
	merged, err := merge(group, current, params.Patch, params.ClearSecrets)
	if err != nil {
		return setting.GroupView{}, err
	}
	normalized, err := normalize(group, merged)
	if err != nil {
		return setting.GroupView{}, err
	}
	encoded, err := s.codec.Encode(group, normalized)
	if err != nil {
		return setting.GroupView{}, err
	}

	updatedBy := strings.TrimSpace(params.UpdatedBy)
	if updatedBy == "" {
		updatedBy = "system"
	}
	now := s.now()
	var committed SettingRow
	if !found {
		committed, err = s.repo.Create(ctx, key, encoded, updatedBy, now)
		if errors.Is(err, entity.ErrDuplicate) {
			return setting.GroupView{}, setting.ErrRevisionConflict
		}
	} else {
		committed, err = s.repo.UpdateCAS(ctx, key, row.Revision, encoded, updatedBy, now)
		if errors.Is(err, entity.ErrDuplicate) {
			return setting.GroupView{}, setting.ErrRevisionConflict
		}
	}
	if err != nil {
		return setting.GroupView{}, err
	}

	s.registry.Publish(setting.Entry{Key: key, Revision: uint64(committed.Revision), Value: normalized})
	s.resetState(key, committed)

	if group.Hot() {
		s.Enqueue(key)
	} else {
		appliedAt := s.now()
		applied, markErr := s.repo.SetApplied(ctx, key, committed.Revision, appliedAt)
		if markErr != nil {
			return setting.GroupView{}, markErr
		}
		if applied {
			committed.AppliedRevision = committed.Revision
			committed.AppliedAt = &appliedAt
			s.setApplied(key, uint64(committed.Revision))
		}
	}

	return s.view(group, committed, normalized), nil
}

func (s *SettingService) current(ctx context.Context, group setting.Group) (any, SettingRow, bool, error) {
	row, err := s.repo.Get(ctx, group.Key())
	if errors.Is(err, entity.ErrNotFound) {
		value, normErr := normalize(group, group.Default())
		return value, SettingRow{}, false, normErr
	}
	if err != nil {
		return nil, SettingRow{}, false, err
	}
	value, err := s.codec.Decode(group, row.Value)
	if err != nil {
		return nil, SettingRow{}, false, err
	}
	return value, row, true, nil
}

func (s *SettingService) resetState(key string, row SettingRow) {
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
