package render

import (
	"strings"
	"testing"
)

func TestLiteralKeepsMarkdownAndLinks(t *testing.T) {
	got := Literal("<script>x</script>\n[about](https://example.com/about) https://example.com/a?b=1&c=2")
	if strings.Contains(got, "<script>") {
		t.Fatalf("raw HTML leaked: %s", got)
	}
	if !strings.Contains(got, "&lt;script&gt;") || !strings.Contains(got, "<br>") {
		t.Fatalf("escaping or line break missing: %s", got)
	}
	if !strings.Contains(got, "[about](https://example.com/about)") {
		t.Fatalf("markdown syntax was rewritten: %s", got)
	}
	if !strings.Contains(got, `href="https://example.com/a?b=1&amp;c=2"`) {
		t.Fatalf("url not linkified and escaped: %s", got)
	}
}

func TestReadingTimeIsAtLeastOneMinute(t *testing.T) {
	if got := ReadingTime("hi"); got != 1 {
		t.Fatalf("reading time = %d", got)
	}
	if got := ReadingTime(strings.Repeat("中", 900)); got != 3 {
		t.Fatalf("cjk reading time = %d", got)
	}
}
