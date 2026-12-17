// Package pagination owns the opaque page-token codec and the shared keyset
// contract. It knows nothing about entities, SQL, HTTP, or policy.
package pagination

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
	MaxTokenLen  = 512
	Version      = 1

	KindEcho         = "echo"
	KindFile         = "file"
	KindUser         = "user"
	KindComment      = "comment"
	KindNotification = "notification"
	KindLike         = "like"

	OrderAsc  = "asc"
	OrderDesc = "desc"
)

// ErrInvalid marks every rejected page token or sort request. Callers map it
// to INVALID_ARGUMENT; the wrapped text is for logs, not for clients.
var ErrInvalid = errors.New("pagination: invalid")

// Key is the last row of a page. CreatedAt is the raw unix-millisecond column,
// not a reconstructed time.Time.
type Key struct {
	Sort int64
	ID   string
}

// NormalizedSort is the only sort form passed to the hash, the token, and SQL.
type NormalizedSort struct {
	By    string
	Order string
}

func (s NormalizedSort) TokenOrder() string { return s.By + ":" + s.Order }

// Token is the decoded page token. Version 1 is the only version.
type Token struct {
	Version    uint32
	Kind       string
	Order      string
	Key        Key
	FilterHash uint64
}

// After returns the keyset cursor, or nil for the first page.
func (t Token) After() *Key {
	if t.Key.ID == "" {
		return nil
	}
	return &t.Key
}

// Limit normalizes page_size: 0 selects the default, a negative value is
// invalid, and a value above the maximum is coerced down.
func Limit(n int32) (int, error) {
	switch {
	case n < 0:
		return 0, fmt.Errorf("%w: page_size must not be negative", ErrInvalid)
	case n == 0:
		return DefaultLimit, nil
	case int(n) > MaxLimit:
		return MaxLimit, nil
	default:
		return int(n), nil
	}
}

// Sort normalizes sort_by/sort_order. Cursor mode has one key: created_at.
func Sort(by, order string) (NormalizedSort, error) {
	by = strings.ToLower(strings.TrimSpace(by))
	order = strings.ToLower(strings.TrimSpace(order))
	if by == "" {
		by = "created_at"
	}
	if by != "created_at" {
		return NormalizedSort{}, fmt.Errorf("%w: cursor mode supports created_at only", ErrInvalid)
	}
	switch order {
	case "":
		order = OrderDesc
	case OrderAsc, OrderDesc:
	default:
		return NormalizedSort{}, fmt.Errorf("%w: sort_order must be asc or desc", ErrInvalid)
	}
	return NormalizedSort{By: by, Order: order}, nil
}

// Hash is a length-prefixed FNV-1a 64 digest. It is a consistency check for
// well-behaved clients, not a security primitive: the server re-applies every
// filter and authorization rule.
func Hash(parts ...string) uint64 {
	h := fnv.New64a()
	var size [8]byte
	for _, part := range parts {
		binary.BigEndian.PutUint64(size[:], uint64(len(part)))
		_, _ = h.Write(size[:])
		_, _ = h.Write([]byte(part))
	}
	return h.Sum64()
}
