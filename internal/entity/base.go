package entity

import "time"

// Base is the identity and creation time every stored row carries. ID is a
// typed UUIDv7; the id.Prefix encoding is applied only at the transport edge.
type Base[ID comparable] struct {
	ID        ID
	CreatedAt time.Time // wire type is google.protobuf.Timestamp
}

// Mutable adds the update time and optimistic-concurrency version carried by
// rows whose fields can change. Append-only rows embed Base instead.
type Mutable[ID comparable] struct {
	Base[ID]
	UpdatedAt time.Time
	Version   uint64
}

// NewMutable starts a mutable row at version 1.
func NewMutable[ID comparable](id ID, now time.Time) Mutable[ID] {
	return Mutable[ID]{
		Base:      Base[ID]{ID: id, CreatedAt: now},
		UpdatedAt: now,
		Version:   1,
	}
}
