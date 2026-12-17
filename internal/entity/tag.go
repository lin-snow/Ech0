package entity

import (
	"strings"
	"unicode"
)

// Tag is a shared label: one row per normalized name, Echoes reference it by
// id. Usage counts are computed on read, never stored.
type Tag struct {
	Mutable[TagID]

	Name string // display name, unique case-insensitively
	Slug string // canonical lookup key, unique
}

// TagSlug derives a stable URL-safe key from a display name. It is lossy, so
// collisions are resolved by the caller, not by this function.
func TagSlug(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '_':
			b.WriteRune(r)
			dash = false
		case r == '-' || unicode.IsSpace(r):
			if b.Len() > 0 && !dash {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "tag"
	}
	return slug
}
