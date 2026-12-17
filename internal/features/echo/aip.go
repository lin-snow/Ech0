package echo

import (
	"strings"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
)

// echoID validates a prefixed wire id and returns the bare uuid the service
// uses.
func parseEchoID(s string) (string, error) {
	id, ok := entity.ParseEchoID(strings.TrimSpace(s))
	if !ok {
		return "", apierror.InvalidField("id", "must be an echo id such as \"echo_<uuid>\"")
	}
	return id.String(), nil
}

// tagID validates a prefixed tag id and returns the bare uuid.
func parseTagID(s string) (string, error) {
	id, ok := entity.ParseTagID(strings.TrimSpace(s))
	if !ok {
		return "", apierror.InvalidField("id", "must be a tag id such as \"tag_<uuid>\"")
	}
	return id.String(), nil
}

// fileID validates a prefixed file id and returns the bare uuid.
func parseFileID(s string) (string, error) {
	id, ok := entity.ParseFileID(strings.TrimSpace(s))
	if !ok {
		return "", apierror.InvalidField("file_id", "must be a file id such as \"file_<uuid>\"")
	}
	return id.String(), nil
}

// tagIDString returns the bare uuid of a reference that must not fail a read.
func tagIDString(s string) string {
	id, _ := parseTagID(s)
	return id
}

// fileIDString returns the bare uuid of a reference that must not fail a read.
func fileIDString(s string) string {
	id, _ := parseFileID(s)
	return id
}

// expectedVersion converts the wire's optional optimistic-concurrency version
// into the domain's unsigned form. A negative wire value is not rejected here:
// it wraps to a value no stored version can equal, so the write still fails
// the concurrency check with a conflict instead of silently skipping it.
func expectedVersion(v *int64) *uint64 {
	if v == nil {
		return nil
	}
	u := uint64(*v)
	return &u
}

// fieldPath canonicalizes a mask path to the protobuf field spelling, so a
// client may send either timeZone or time_zone.
func fieldPath(path string) string {
	var b strings.Builder
	b.Grow(len(path) + 4)
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c >= 'A' && c <= 'Z' {
			if b.Len() > 0 {
				b.WriteByte('_')
			}
			b.WriteByte(c + ('a' - 'A'))
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}
