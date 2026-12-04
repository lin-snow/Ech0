// Package setting is the pure settings domain: typed specs, validation,
// immutable snapshots, and the JSON/envelope codec. It owns no SQL, HTTP, or
// runtime integration.
package setting

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// Spec describes one setting group. It contains no SQL, struct tags for a
// database, or transport details.
type Spec[T any] struct {
	Key          string
	Default      func() T
	Normalize    func(*T)
	Validate     func(T) error
	Encrypted    bool
	Hot          bool // true: run the registered applier after commit
	SecretFields []string
	Redact       func(T) any
}

// Group erases T for heterogeneous registries and snapshots. Concrete
// business code can still use Value[T] on a Snapshot.
type Group interface {
	Key() string
	Default() any
	Decode([]byte) (any, error)
	Encode(any) ([]byte, error)
	Normalize(any) (any, error)
	Validate(any) error
	Redact(any) any
	Fields() []string
	SecretFields() []string
	Encrypted() bool
	Hot() bool
}

// Group turns a typed Spec into the type-erased registry view.
func (s Spec[T]) Group() Group { return group[T]{spec: s} }

type group[T any] struct{ spec Spec[T] }

func (g group[T]) Key() string { return g.spec.Key }

func (g group[T]) Default() any {
	if g.spec.Default == nil {
		var zero T
		return zero
	}
	return g.spec.Default()
}

func (g group[T]) Decode(body []byte) (any, error) {
	var value T
	if err := json.Unmarshal(body, &value); err != nil {
		return nil, fmt.Errorf("setting %s: decode: %w", g.spec.Key, err)
	}
	return value, nil
}

func (g group[T]) Encode(value any) ([]byte, error) {
	typed, ok := value.(T)
	if !ok {
		return nil, fmt.Errorf("setting %s: expected %T, got %T", g.spec.Key, *new(T), value)
	}
	body, err := json.Marshal(typed)
	if err != nil {
		return nil, fmt.Errorf("setting %s: encode: %w", g.spec.Key, err)
	}
	return body, nil
}

func (g group[T]) Normalize(value any) (any, error) {
	typed, ok := value.(T)
	if !ok {
		return nil, fmt.Errorf("setting %s: expected %T, got %T", g.spec.Key, *new(T), value)
	}
	if g.spec.Normalize != nil {
		g.spec.Normalize(&typed)
	}
	return typed, nil
}

func (g group[T]) Validate(value any) error {
	typed, ok := value.(T)
	if !ok {
		return fmt.Errorf("setting %s: expected %T, got %T", g.spec.Key, *new(T), value)
	}
	if g.spec.Validate == nil {
		return nil
	}
	return g.spec.Validate(typed)
}

func (g group[T]) Redact(value any) any {
	typed, ok := value.(T)
	if !ok {
		return value
	}
	if g.spec.Redact != nil {
		return g.spec.Redact(typed)
	}
	return typed
}

func (g group[T]) Fields() []string {
	typ := reflect.TypeFor[T]()
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return nil
	}
	fields := make([]string, 0, typ.NumField())
	for field := range typ.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		fields = append(fields, name)
	}
	return fields
}

func (g group[T]) SecretFields() []string { return g.spec.SecretFields }

func (g group[T]) Encrypted() bool { return g.spec.Encrypted }

func (g group[T]) Hot() bool { return g.spec.Hot }

// ValidationError is a field-level rejection safe to return to a client.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e == nil {
		return "invalid setting"
	}
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}

func invalid(field, message string) error {
	return &ValidationError{Field: field, Message: message}
}

// Status is derived from revision, applied revision, and the current apply
// error. It is never stored.
type Status string

const (
	StatusApplied  Status = "applied"
	StatusPending  Status = "pending"
	StatusApplying Status = "applying"
	StatusFailed   Status = "failed"
)

// DeriveStatus computes the public state of one group.
func DeriveStatus(revision, appliedRevision uint64, applyError string, applying bool) Status {
	switch {
	case applyError != "":
		return StatusFailed
	case appliedRevision >= revision:
		return StatusApplied
	case applying:
		return StatusApplying
	default:
		return StatusPending
	}
}

var (
	// ErrGroupNotFound means the route or caller named an unregistered group.
	ErrGroupNotFound = errors.New("setting: group not found")
	// ErrRevisionConflict means another writer won the CAS.
	ErrRevisionConflict = errors.New("setting: revision conflict")
	// ErrNoApplier means a hot group has no runtime applier registered.
	ErrNoApplier = errors.New("setting: no applier registered")
)
