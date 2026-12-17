package settings

import (
	"context"
	"time"
)

// SettingRow is one raw settings row. Timestamps are unix milliseconds; a nil
// AppliedAt means the revision has never been applied.
type SettingRow struct {
	Key             string
	Value           string
	Revision        int64
	AppliedRevision int64
	ApplyError      string
	AppliedAt       *time.Time
	UpdatedAt       time.Time
	UpdatedBy       string
}

// SettingsStore is the persistence surface the settings use cases need.
type SettingsStore interface {
	Create(ctx context.Context, key, value, updatedBy string, now time.Time) (SettingRow, error)
	Get(ctx context.Context, key string) (SettingRow, error)
	List(ctx context.Context) ([]SettingRow, error)
	UpdateCAS(ctx context.Context, key string, expectedRevision int64, value, updatedBy string, now time.Time) (SettingRow, error)
	SetApplied(ctx context.Context, key string, revision int64, appliedAt time.Time) (bool, error)
	SetApplyError(ctx context.Context, key string, revision int64, message string) (bool, error)
}
