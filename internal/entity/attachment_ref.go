package entity

import "strings"

// AttachmentRefPrefix is the in-content URL that points at a File attached to
// the same Echo. Authors write it as Markdown, for example
// ![alt](ech0://file/<file id>); the server rewrites it to a public content URL
// when it renders Markdown. The id may be a bare UUID or a prefixed file id.
const AttachmentRefPrefix = "ech0://file/"

// AttachmentRef is one well-formed reference in text. Start and End delimit
// the reference exactly as authored, excluding a malformed prefix or an
// unparsable id.
type AttachmentRef struct {
	Start int
	End   int
	ID    FileID
}

// WalkAttachmentRefs visits the well-formed file references of text in
// source order. Malformed references are skipped. visit returns false to stop
// the walk early.
func WalkAttachmentRefs(text string, visit func(AttachmentRef) bool) {
	walkAttachmentRefs(text, func(start, end int, id FileID) bool {
		return visit(AttachmentRef{Start: start, End: end, ID: id})
	})
}

// AttachmentRefs lists the File ids referenced by text, in first-appearance
// order and without duplicates. Malformed references are ignored: rendering
// leaves them as authored, and validation only guards real ids.
func AttachmentRefs(text string) []FileID {
	var out []FileID
	seen := make(map[FileID]struct{})
	WalkAttachmentRefs(text, func(ref AttachmentRef) bool {
		if _, ok := seen[ref.ID]; ok {
			return true
		}
		seen[ref.ID] = struct{}{}
		out = append(out, ref.ID)
		return true
	})
	return out
}

// RewriteAttachmentRefs replaces every well-formed reference with the string
// resolve returns. An unresolved reference is left untouched, and so is a
// malformed one. resolve must not return markup that is unsafe in the target
// context; callers escape as they need.
func RewriteAttachmentRefs(text string, resolve func(FileID) (string, bool)) string {
	var b strings.Builder
	b.Grow(len(text))
	cursor := 0
	WalkAttachmentRefs(text, func(ref AttachmentRef) bool {
		b.WriteString(text[cursor:ref.Start])
		if next, ok := resolve(ref.ID); ok {
			b.WriteString(next)
		} else {
			b.WriteString(text[ref.Start:ref.End])
		}
		cursor = ref.End
		return true
	})
	b.WriteString(text[cursor:])
	return b.String()
}

// walkAttachmentRefs is the single scanner behind reading and rewriting, so
// the two operations cannot disagree about what a reference is.
func walkAttachmentRefs(text string, visit func(start, end int, id FileID) bool) {
	cursor := 0
	for cursor < len(text) {
		offset := strings.Index(text[cursor:], AttachmentRefPrefix)
		if offset < 0 {
			return
		}
		start := cursor + offset
		tokenStart := start + len(AttachmentRefPrefix)
		end := tokenStart
		for end < len(text) && isAttachmentRefByte(text[end]) {
			end++
		}
		id, ok := ParseFileID(text[tokenStart:end])
		if !ok {
			cursor = tokenStart
			continue
		}
		if !visit(start, end, id) {
			return
		}
		cursor = end
	}
}

func isAttachmentRefByte(c byte) bool {
	return c >= '0' && c <= '9' ||
		c >= 'a' && c <= 'z' ||
		c >= 'A' && c <= 'Z' ||
		c == '-' || c == '_'
}
