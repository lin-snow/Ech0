// Package cursor encodes and decodes the opaque page token. The token is the
// only wire artifact pagination owns: protobuf lives here so the keyset
// contract in package pagination stays free of transport types.
package cursor

import (
	"encoding/base64"
	"fmt"
	"uuid"

	"google.golang.org/protobuf/proto"

	"github.com/lin-snow/ech0/internal/pagination"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// Encode serializes a token as raw URL-safe base64 of its internal protobuf.
func Encode(t pagination.Token) (string, error) {
	if t.Version == 0 {
		t.Version = pagination.Version
	}
	if t.Version != pagination.Version {
		return "", fmt.Errorf("%w: unknown version %d", pagination.ErrInvalid, t.Version)
	}
	if t.Kind == "" || t.Order == "" || t.Key.ID == "" {
		return "", fmt.Errorf("%w: incomplete token", pagination.ErrInvalid)
	}
	if _, err := uuid.Parse(t.Key.ID); err != nil {
		return "", fmt.Errorf("%w: bad id", pagination.ErrInvalid)
	}
	body, err := proto.MarshalOptions{Deterministic: true}.Marshal(&apipb.PageToken{
		Version:    int32(t.Version),
		Kind:       t.Kind,
		Order:      t.Order,
		SortKey:    t.Key.Sort,
		Id:         t.Key.ID,
		FilterHash: int64(t.FilterHash),
	})
	if err != nil {
		return "", fmt.Errorf("pagination: encode token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(body), nil
}

// Decode validates a token against the endpoint, order, and filter hash. An
// empty raw token is the first page and returns a zero-position token.
func Decode(raw, kind, order string, hash uint64) (pagination.Token, error) {
	if raw == "" {
		return pagination.Token{Version: pagination.Version, Kind: kind, Order: order, FilterHash: hash}, nil
	}
	if len(raw) > pagination.MaxTokenLen {
		return pagination.Token{}, fmt.Errorf("%w: token too long", pagination.ErrInvalid)
	}
	body, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return pagination.Token{}, fmt.Errorf("%w: base64", pagination.ErrInvalid)
	}
	var wire apipb.PageToken
	if err := proto.Unmarshal(body, &wire); err != nil {
		return pagination.Token{}, fmt.Errorf("%w: protobuf", pagination.ErrInvalid)
	}
	if wire.GetVersion() != int32(pagination.Version) {
		return pagination.Token{}, fmt.Errorf("%w: unknown version", pagination.ErrInvalid)
	}
	if wire.GetKind() != kind || wire.GetOrder() != order {
		return pagination.Token{}, fmt.Errorf("%w: kind or order mismatch", pagination.ErrInvalid)
	}
	if _, err := uuid.Parse(wire.GetId()); err != nil {
		return pagination.Token{}, fmt.Errorf("%w: bad id", pagination.ErrInvalid)
	}
	if wire.GetFilterHash() != int64(hash) {
		return pagination.Token{}, fmt.Errorf("%w: filter mismatch", pagination.ErrInvalid)
	}
	return pagination.Token{
		Version:    uint32(wire.GetVersion()),
		Kind:       wire.GetKind(),
		Order:      wire.GetOrder(),
		Key:        pagination.Key{Sort: wire.GetSortKey(), ID: wire.GetId()},
		FilterHash: uint64(wire.GetFilterHash()),
	}, nil
}
