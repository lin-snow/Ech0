// Package render turns stored Echo content into the two public shapes: HTML
// for feeds and crawlers, and plain text for summaries. It is the only place
// that knows how an in-instance file reference is resolved for a reader.
package render

import (
	"bytes"
	stdhtml "html"
	"math"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/lin-snow/ech0/internal/entity"
)

// Markdown renders Echo content for readers. Raw HTML stays disabled, matching
// the editor (markdown-it html:false); there is no syntax highlighting or
// typographer pass on the server. ech0://file/<id> references resolve to
// <base>/files/<id>/content.
var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

// Markdown renders source to absolute-link HTML against base.
func Markdown(source, base string) string {
	var out bytes.Buffer
	if err := markdown.Convert([]byte(source), &out); err != nil {
		return ""
	}
	return absolutizeHTML(out.String(), base)
}

// Literal renders a short Echo: HTML-escaped text, preserved line breaks, and
// http(s) links. Markdown syntax stays visible by design; only Articles render
// GFM.
func Literal(source string) string {
	var out strings.Builder
	rest := source
	for {
		loc := linkPattern.FindStringIndex(rest)
		if loc == nil {
			out.WriteString(stdhtml.EscapeString(rest))
			break
		}
		prefix := rest[:loc[0]]
		out.WriteString(stdhtml.EscapeString(prefix))
		raw := rest[loc[0]:loc[1]]
		// A Markdown link target stays syntax the reader can see; only a bare
		// URL becomes an anchor. Trailing punctuation is not part of the URL.
		if !strings.HasSuffix(prefix, "](") {
			tail := ""
			for len(raw) > 0 && strings.ContainsRune(").,;:!?", rune(raw[len(raw)-1])) {
				tail = string(raw[len(raw)-1]) + tail
				raw = raw[:len(raw)-1]
			}
			if raw != "" {
				out.WriteString(`<a href="`)
				out.WriteString(stdhtml.EscapeString(raw))
				out.WriteString(`" rel="nofollow noopener" target="_blank">`)
				out.WriteString(stdhtml.EscapeString(raw))
				out.WriteString(`</a>`)
			}
			out.WriteString(stdhtml.EscapeString(tail))
		} else {
			out.WriteString(stdhtml.EscapeString(raw))
		}
		rest = rest[loc[1]:]
	}
	return strings.ReplaceAll(out.String(), "\n", "<br>")
}

var linkPattern = regexp.MustCompile(`https?://[^\s<>"']+`)

// PlainText walks the Markdown AST instead of stripping tags with a regex.
func PlainText(source string) string {
	doc := markdown.Parser().Parse(text.NewReader([]byte(source)))
	var out bytes.Buffer
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			switch node.Kind() {
			case ast.KindParagraph, ast.KindHeading, ast.KindListItem,
				ast.KindBlockquote, ast.KindFencedCodeBlock, ast.KindCodeBlock:
				out.WriteByte(' ')
			}
			return ast.WalkContinue, nil
		}
		if t, ok := node.(*ast.Text); ok {
			out.Write(t.Segment.Value([]byte(source)))
			if t.SoftLineBreak() || t.HardLineBreak() {
				out.WriteByte(' ')
			}
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(out.String()), " ")
}

// Excerpt is the first limit runes of the plain text.
func Excerpt(source string, limit int) string {
	return Clip(PlainText(source), limit)
}

// Clip truncates value to limit runes.
func Clip(value string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit])
}

// ReadingTime estimates minutes at 300 CJK characters or 200 Latin words per
// minute, whichever rate applies to each run; it is at least one minute.
func ReadingTime(source string) int {
	text := PlainText(source)
	cjk := 0
	words := 0
	inWord := false
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r), unicode.Is(unicode.Hiragana, r),
			unicode.Is(unicode.Katakana, r), unicode.Is(unicode.Hangul, r):
			cjk++
			inWord = false
		case unicode.IsLetter(r), unicode.IsDigit(r):
			if !inWord {
				words++
			}
			inWord = true
		default:
			inWord = false
		}
	}
	minutes := int(math.Ceil(float64(cjk)/300 + float64(words)/200))
	if minutes < 1 {
		return 1
	}
	return minutes
}

// absolutizeHTML resolves relative links and images against the public origin
// so a feed reader, which has no page context, can fetch them.
func absolutizeHTML(body, base string) string {
	context := &xhtml.Node{Type: xhtml.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := xhtml.ParseFragment(strings.NewReader(body), context)
	if err != nil {
		return body
	}
	var out bytes.Buffer
	for _, node := range nodes {
		rewriteURLs(node, base)
		if err := xhtml.Render(&out, node); err != nil {
			return body
		}
	}
	return out.String()
}

func rewriteURLs(node *xhtml.Node, base string) {
	if node.Type == xhtml.ElementNode {
		attrs := node.Attr[:0]
		for _, attr := range node.Attr {
			switch attr.Key {
			case "href", "src", "poster":
				resolved := absoluteURL(base, attr.Val)
				if resolved == "" {
					continue
				}
				attr.Val = resolved
			}
			attrs = append(attrs, attr)
		}
		node.Attr = attrs
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		rewriteURLs(child, base)
	}
}

func absoluteURL(base, raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "ech0://file/") {
		ref, ok := fileReference(raw)
		if !ok {
			return ""
		}
		return strings.TrimRight(base, "/") + "/files/" + ref + "/content"
	}
	if raw == "" {
		return ""
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	switch ref.Scheme {
	case "", "http", "https", "mailto":
	default:
		return ""
	}
	root, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return root.ResolveReference(ref).String()
}

// fileReference parses ech0://file/<id> and ignores any trailing path used for
// display purposes.
func fileReference(raw string) (string, bool) {
	rest := strings.TrimPrefix(raw, "ech0://file/")
	id, _, _ := strings.Cut(rest, "/")
	if id == "" || strings.ContainsAny(id, "?#") {
		return "", false
	}
	return id, true
}

// FileLink is the public URL of one stored File.
func FileLink(file entity.File, base string) string {
	if file.Kind == entity.FileKindLinked && file.URL != "" {
		return absoluteURL(base, file.URL)
	}
	return strings.TrimRight(base, "/") + "/files/" + file.ID.Format() + "/content"
}

// AttachmentHTML renders one attachment as a media element or a link. The alt
// text prefers the File alt and never falls back to the stored filename.
func AttachmentHTML(file entity.File, base string) string {
	src := FileLink(file, base)
	if src == "" {
		return ""
	}
	href := stdhtml.EscapeString(src)
	alt := stdhtml.EscapeString(strings.TrimSpace(file.Alt))
	switch {
	case strings.HasPrefix(file.MIMEType, "image/"):
		return `<p><img src="` + href + `" alt="` + alt + `"></p>`
	case strings.HasPrefix(file.MIMEType, "video/"):
		return `<p><video controls src="` + href + `"></video></p>`
	case strings.HasPrefix(file.MIMEType, "audio/"):
		return `<p><audio controls src="` + href + `"></audio></p>`
	default:
		return `<p><a href="` + href + `">` + alt + `</a></p>`
	}
}
