// Package repository persists raw rows. It performs revision CAS but never
// decodes JSON, encrypts values, or decides apply policy.
package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/settings"
)

// Settings is the raw settings store.
type Settings struct{ kernel }

// Create inserts the first revision. A concurrent insert is a duplicate.
func (r *Settings) Create(ctx context.Context, key, value, updatedBy string, now time.Time) (settings.SettingRow, error) {
	affected, err := r.q.InsertSettingIfAbsent(ctx, sqlcgen.InsertSettingIfAbsentParams{
		Key:       key,
		Value:     value,
		UpdatedAt: now.UnixMilli(),
		UpdatedBy: updatedBy,
	})
	if err != nil {
		return settings.SettingRow{}, fmt.Errorf("settings: create %s: %w", key, wrap(err))
	}
	if affected == 0 {
		return settings.SettingRow{}, entity.ErrDuplicate
	}
	return r.Get(ctx, key)
}

func (r *Settings) Get(ctx context.Context, key string) (settings.SettingRow, error) {
	row, err := r.q.GetSetting(ctx, key)
	if err != nil {
		return settings.SettingRow{}, fmt.Errorf("settings: get %s: %w", key, wrap(err))
	}
	return fromSettingModel(row), nil
}

func (r *Settings) List(ctx context.Context) ([]settings.SettingRow, error) {
	rows, err := r.q.ListSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("settings: list: %w", wrap(err))
	}
	out := make([]settings.SettingRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, fromSettingModel(row))
	}
	return out, nil
}

// UpdateCAS writes the next revision only if the caller saw expectedRevision.
func (r *Settings) UpdateCAS(ctx context.Context, key string, expectedRevision int64, value, updatedBy string, now time.Time) (settings.SettingRow, error) {
	affected, err := r.q.UpdateSettingCAS(ctx, sqlcgen.UpdateSettingCASParams{
		Value:     value,
		UpdatedAt: now.UnixMilli(),
		UpdatedBy: updatedBy,
		Key:       key,
		Revision:  expectedRevision,
	})
	if err != nil {
		return settings.SettingRow{}, fmt.Errorf("settings: update %s: %w", key, wrap(err))
	}
	if affected == 0 {
		return settings.SettingRow{}, entity.ErrConflict
	}
	return r.Get(ctx, key)
}

// SetApplied advances applied_revision only for the revision being applied.
// The guard is both revision equality and monotonicity, so a stale worker
// cannot mark a newer revision applied.
func (r *Settings) SetApplied(ctx context.Context, key string, revision int64, appliedAt time.Time) (bool, error) {
	stamp := appliedAt.UnixMilli()
	affected, err := r.q.SetSettingApplied(ctx, sqlcgen.SetSettingAppliedParams{
		Revision:  revision,
		AppliedAt: &stamp,
		Key:       key,
	})
	if err != nil {
		return false, fmt.Errorf("settings: set applied %s: %w", key, wrap(err))
	}
	return affected > 0, nil
}

// SetApplyError records a failure only for the revision that failed.
func (r *Settings) SetApplyError(ctx context.Context, key string, revision int64, message string) (bool, error) {
	affected, err := r.q.SetSettingApplyError(ctx, sqlcgen.SetSettingApplyErrorParams{
		ApplyError: message,
		Key:        key,
		Revision:   revision,
	})
	if err != nil {
		return false, fmt.Errorf("settings: set apply error %s: %w", key, wrap(err))
	}
	return affected > 0, nil
}

func fromSettingModel(row sqlcgen.Setting) settings.SettingRow {
	return settings.SettingRow{
		Key:             row.Key,
		Value:           row.Value,
		Revision:        row.Revision,
		AppliedRevision: row.AppliedRevision,
		ApplyError:      row.ApplyError,
		AppliedAt:       timeOf(row.AppliedAt),
		UpdatedAt:       time.UnixMilli(row.UpdatedAt).UTC(),
		UpdatedBy:       row.UpdatedBy,
	}
}
