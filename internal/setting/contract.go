package setting

import (
	"encoding/json"
	"time"
)

// GroupView is one group's committed state as the settings owner exposes it to
// its consumers. Secret values are already redacted by the owner.
type GroupView struct {
	Key             string          `json:"key"`
	Value           any             `json:"value"`
	Revision        uint64          `json:"revision"`
	AppliedRevision uint64          `json:"applied_revision"`
	ApplyError      string          `json:"apply_error"`
	Status          Status          `json:"status"`
	HasSecret       bool            `json:"has_secret"`
	SecretSet       map[string]bool `json:"secret_set,omitempty"`
	AppliedAt       *time.Time      `json:"applied_at,omitempty"`
	UpdatedAt       time.Time       `json:"updated_at"`
	UpdatedBy       string          `json:"updated_by"`
}

// Patch is a sparse update: omitted non-secret fields keep their value,
// omitted secret fields keep their stored value, and ClearSecrets names the
// secret fields to erase explicitly.
type Patch struct {
	Patch        map[string]json.RawMessage
	ClearSecrets []string
	UpdatedBy    string
}
