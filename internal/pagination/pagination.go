// Package pagination owns the opaque page-token codec and the shared keyset
// contract. It knows nothing about entities, SQL, HTTP, or policy.
package pagination

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"uuid"

	"google.golang.org/protobuf/proto"

	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
	MaxTokenLen  = 512
	Version      = 1

	KindEcho    = "echo"
	KindFile    = "file"
	KindUser    = "user"
	KindComment = "comment"

	OrderAsc  = "asc"
	OrderDesc = "desc"
)

// ErrInvalid marks every rejected page token or sort request. Callers map it
// to INVALID_ARGUMENT; the wrapped text is for logs, not for clients.
var ErrInvalid = errors.New("pagination: invalid")

// Key is the last row of a page. CreatedAt is the raw unix-nanosecond column,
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

// Encode serializes a token as raw URL-safe base64 of its internal protobuf.
func Encode(t Token) (string, error) {
	if t.Version == 0 {
		t.Version = Version
	}
	if t.Version != Version {
		return "", fmt.Errorf("%w: unknown version %d", ErrInvalid, t.Version)
	}
	if t.Kind == "" || t.Order == "" || t.Key.ID == "" {
		return "", fmt.Errorf("%w: incomplete token", ErrInvalid)
	}
	if _, err := uuid.Parse(t.Key.ID); err != nil {
		return "", fmt.Errorf("%w: bad id", ErrInvalid)
	}
	body, err := proto.MarshalOptions{Deterministic: true}.Marshal(&apipb.PageToken{
		Version:    t.Version,
		Kind:       t.Kind,
		Order:      t.Order,
		SortKey:    t.Key.Sort,
		Id:         t.Key.ID,
		FilterHash: t.FilterHash,
	})
	if err != nil {
		return "", fmt.Errorf("pagination: encode token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(body), nil
}

// Decode validates a token against the endpoint, order, and filter hash. An
// empty raw token is the first page and returns a zero-position token.
func Decode(raw, kind, order string, hash uint64) (Token, error) {
	if raw == "" {
		return Token{Version: Version, Kind: kind, Order: order, FilterHash: hash}, nil
	}
	if len(raw) > MaxTokenLen {
		return Token{}, fmt.Errorf("%w: token too long", ErrInvalid)
	}
	body, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return Token{}, fmt.Errorf("%w: base64", ErrInvalid)
	}
	var wire apipb.PageToken
	if err := proto.Unmarshal(body, &wire); err != nil {
		return Token{}, fmt.Errorf("%w: protobuf", ErrInvalid)
	}
	if wire.GetVersion() != Version {
		return Token{}, fmt.Errorf("%w: unknown version", ErrInvalid)
	}
	if wire.GetKind() != kind || wire.GetOrder() != order {
		return Token{}, fmt.Errorf("%w: kind or order mismatch", ErrInvalid)
	}
	if _, err := uuid.Parse(wire.GetId()); err != nil {
		return Token{}, fmt.Errorf("%w: bad id", ErrInvalid)
	}
	if wire.GetFilterHash() != hash {
		return Token{}, fmt.Errorf("%w: filter mismatch", ErrInvalid)
	}
	return Token{
		Version:    wire.GetVersion(),
		Kind:       wire.GetKind(),
		Order:      wire.GetOrder(),
		Key:        Key{Sort: wire.GetSortKey(), ID: wire.GetId()},
		FilterHash: wire.GetFilterHash(),
	}, nil
}
