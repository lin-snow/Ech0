package entity

import (
	"strings"
	"testing"
	"uuid"
)

func TestWalkAttachmentRefs(t *testing.T) {
	first := FileID(uuid.NewV7())
	second := FileID(uuid.NewV7())
	text := "a ![x](ech0://file/" + first.Format() + ") b ech0://file/" + second.Format() + "/cover c"

	var refs []AttachmentRef
	WalkAttachmentRefs(text, func(ref AttachmentRef) bool {
		refs = append(refs, ref)
		return true
	})
	if len(refs) != 2 {
		t.Fatalf("refs = %d, want 2", len(refs))
	}
	if refs[0].ID != first || refs[1].ID != second {
		t.Fatalf("ids = %v %v", refs[0].ID, refs[1].ID)
	}
	if got := text[refs[0].Start:refs[0].End]; got != "ech0://file/"+first.Format() {
		t.Fatalf("first span = %q", got)
	}
	if got := text[refs[1].Start:refs[1].End]; got != "ech0://file/"+second.Format() {
		t.Fatalf("second span = %q", got)
	}
	if got := text[refs[1].End:]; !strings.HasPrefix(got, "/cover") {
		t.Fatalf("span consumed the display suffix: %q", got)
	}
}

func TestWalkAttachmentRefsStopsAndSkipsMalformed(t *testing.T) {
	id := FileID(uuid.NewV7())
	text := "ech0://file/not-a-uuid ech0://file/" + id.Format() + " ech0://file/" + id.Format()

	count := 0
	WalkAttachmentRefs(text, func(AttachmentRef) bool {
		count++
		return false
	})
	if count != 1 {
		t.Fatalf("visited %d refs, want early stop after 1", count)
	}
}

func TestAttachmentRefsDeduplicatesInOrder(t *testing.T) {
	first := FileID(uuid.NewV7())
	second := FileID(uuid.NewV7())
	text := strings.Join([]string{
		"ech0://file/" + second.Format(),
		"ech0://file/" + first.Format(),
		"ech0://file/" + second.Format(),
	}, " ")
	got := AttachmentRefs(text)
	if len(got) != 2 || got[0] != second || got[1] != first {
		t.Fatalf("refs = %v, want [%s %s]", got, second, first)
	}
}

func TestRewriteAttachmentRefsLeavesUnresolvedAndMalformed(t *testing.T) {
	first := FileID(uuid.NewV7())
	second := FileID(uuid.NewV7())
	text := "x ech0://file/not-an-id ech0://file/" + first.Format() +
		" y ech0://file/" + second.Format() + " z"
	got := RewriteAttachmentRefs(text, func(id FileID) (string, bool) {
		if id == first {
			return "/files/one", true
		}
		return "", false
	})
	want := "x ech0://file/not-an-id /files/one y ech0://file/" + second.Format() + " z"
	if got != want {
		t.Fatalf("rewrite = %q, want %q", got, want)
	}
}
