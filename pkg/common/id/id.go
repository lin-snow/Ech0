// Package id encodes entity identifiers as "<prefix><base32 body>".
//
// The body is the 16 raw bytes of a UUID in lowercase, unpadded base32, so the
// canonical form of an id is fixed-length and has exactly one spelling.
package id

import (
	"encoding/base32"
	"uuid"
)

var encoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

const bodyLen = 26

// Prefix is the type tag at the front of an id, e.g. "echo_".
type Prefix string

// New returns a fresh id of this type. The key is a UUIDv7, so ids sort by
// creation time once the prefix is stripped.
func (p Prefix) New() string {
	return p.Format(uuid.NewV7())
}

// Format renders key as an id with this prefix.
func (p Prefix) Format(key uuid.UUID) string {
	return string(p) + encoding.EncodeToString(key[:])
}

// Parse extracts the key from an id of this type. It rejects every id that is
// not in the canonical form Format produces: other prefixes, wrong length,
// non-alphabet characters, uppercase, and non-canonical base32 spellings.
func (p Prefix) Parse(s string) (uuid.UUID, bool) {
	if len(s) != len(p)+bodyLen || s[:len(p)] != string(p) {
		return uuid.Nil(), false
	}

	body := s[len(p):]

	raw, err := encoding.DecodeString(body)
	if err != nil || len(raw) != len(uuid.UUID{}) || encoding.EncodeToString(raw) != body {
		return uuid.Nil(), false
	}

	return uuid.UUID(raw), true
}
