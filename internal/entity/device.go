package entity

import (
	"time"
)

// DeviceCode is one OAuth device authorization grant. DeviceHash is the
// SHA-256 of the device code; the plaintext never touches storage.
type DeviceCode struct {
	DeviceHash      []byte
	UserCode        string
	UserID          *UserID
	Scopes          []string
	Audience        string
	ClientID        string
	Status          string // pending | approved | consumed | expired
	IntervalSeconds int
	ExpiresAt       time.Time
	LastPolledAt    *time.Time
	CreatedAt       time.Time
	ApprovedAt      *time.Time
}
