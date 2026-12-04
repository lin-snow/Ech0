// Package uuidx is the single call site for UUID generation in Ech0.
//
// It wraps the standard library's uuid package so the rest of the codebase
// never picks an algorithm directly: every generated key is a time-ordered
// UUIDv7 (RFC 9562).
package uuidx

import "uuid"

// NewV7 returns a time-ordered UUID.
func NewV7() uuid.UUID {
	return uuid.NewV7()
}
