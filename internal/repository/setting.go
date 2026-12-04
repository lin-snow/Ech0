// Package repository persists raw rows. It performs revision CAS but never
// decodes JSON, encrypts values, or decides apply policy.
package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
)

// SettingRow is one raw settings row. Timestamps are Unix seconds.
type SettingRow struct {
	Key             string
	Value           string
	Revision        int64
	AppliedRevision int64
	ApplyError      string
	AppliedAt       *int64
	UpdatedAt       int64
	UpdatedBy       string
}

// Settings is the raw settings store.
type Settings struct {
	q *sqlcgen.Queries
}

func NewSettings(db *sql.DB) *Settings { return &Settings{q: sqlcgen.New(db)} }

func (r *Settings) Get(ctx context.Context, key string) (SettingRow, error) {
	row, err := r.q.GetSetting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return SettingRow{}, ErrNotFound
	}
	if err != nil {
		return SettingRow{}, fmt.Errorf("settings: get %s: %w", key, err)
	}
	return fromSettingModel(row), nil
}

func (r *Settings) List(ctx context.Context) ([]SettingRow, error) {
	rows, err := r.q.ListSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("settings: list: %w", err)
	}
	out := make([]SettingRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, fromSettingModel(row))
	}
	return out, nil
}

// Insert creates the first revision. A concurrent insert returns
// ErrConflict, and the caller must re-read before deciding what to do.
func (r *Settings) Insert(ctx context.Context, key, value, updatedBy string, now int64) (SettingRow, error) {
	affected, err := r.q.InsertSetting(ctx, sqlcgen.InsertSettingParams{
		Key:       key,
		Value:     value,
		UpdatedAt: now,
		UpdatedBy: updatedBy,
	})
	if err != nil {
		return SettingRow{}, fmt.Errorf("settings: insert %s: %w", key, err)
	}
	if affected == 0 {
		return SettingRow{}, ErrConflict
	}
	return r.Get(ctx, key)
}

// UpdateCAS writes the next revision only if the caller saw expectedRevision.
func (r *Settings) UpdateCAS(ctx context.Context, key string, expectedRevision int64, value, updatedBy string, now int64) (SettingRow, error) {
	affected, err := r.q.UpdateSettingCAS(ctx, sqlcgen.UpdateSettingCASParams{
		Value:     value,
		UpdatedAt: now,
		UpdatedBy: updatedBy,
		Key:       key,
		Revision:  expectedRevision,
	})
	if err != nil {
		return SettingRow{}, fmt.Errorf("settings: update %s: %w", key, err)
	}
	if affected == 0 {
		return SettingRow{}, ErrConflict
	}
	return r.Get(ctx, key)
}

// MarkApplied advances applied_revision only for the revision being applied.
// The guard is both revision equality and monotonicity, so a stale worker
// cannot mark a newer revision applied.
func (r *Settings) MarkApplied(ctx context.Context, key string, revision int64, appliedAt int64) (bool, error) {
	affected, err := r.q.SetSettingApplied(ctx, sqlcgen.SetSettingAppliedParams{
		Revision:  revision,
		AppliedAt: &appliedAt,
		Key:       key,
	})
	if err != nil {
		return false, fmt.Errorf("settings: mark applied %s: %w", key, err)
	}
	return affected > 0, nil
}

// MarkApplyError records a failure only for the revision that failed.
func (r *Settings) MarkApplyError(ctx context.Context, key string, revision int64, message string) (bool, error) {
	affected, err := r.q.SetSettingApplyError(ctx, sqlcgen.SetSettingApplyErrorParams{
		ApplyError: message,
		Key:        key,
		Revision:   revision,
	})
	if err != nil {
		return false, fmt.Errorf("settings: mark error %s: %w", key, err)
	}
	return affected > 0, nil
}

func fromSettingModel(row sqlcgen.Setting) SettingRow {
	return SettingRow{
		Key:             row.Key,
		Value:           row.Value,
		Revision:        row.Revision,
		AppliedRevision: row.AppliedRevision,
		ApplyError:      row.ApplyError,
		AppliedAt:       row.AppliedAt,
		UpdatedAt:       row.UpdatedAt,
		UpdatedBy:       row.UpdatedBy,
	}
}
