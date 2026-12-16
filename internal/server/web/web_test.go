package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRenderInjectsInstanceHead(t *testing.T) {
	server := New(func(*http.Request) Meta {
		return Meta{
			Title:       "Field Notes",
			Description: "Notes from the edge",
			Origin:      "https://blog.test",
			Locale:      "en-US",
		}
	})
	body := string(server.render(httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://internal/", nil)))

	for _, want := range []string{
		"<title>Field Notes</title>",
		`content="https://blog.test/"`,
		`content="https://blog.test/og-cover.jpg"`,
		`content="en_US"`,
		`href="https://blog.test/rss"`,
		`rel="ard" href="https://blog.test/.well-known/ard.json"`,
		`rel="describedby" type="text/plain" href="https://blog.test/llms.txt"`,
		`"name":"Field Notes"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in head: %s", want, body)
		}
	}
	if strings.Contains(body, "<title>Ech0</title>") {
		t.Fatalf("static title survived: %s", body)
	}
}

func TestRenderMarksSetupNoIndex(t *testing.T) {
	server := New(func(*http.Request) Meta {
		return Meta{Title: "Ech0", NoIndex: true}
	})
	body := string(server.render(httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)))
	if !strings.Contains(body, `content="noindex,nofollow"`) {
		t.Fatalf("missing noindex: %s", body)
	}
}

// precompressedAsset returns a built asset that has a .gz sibling, or skips when
// the tree carries no precompressed output.
func precompressedAsset(t *testing.T) string {
	t.Helper()
	var asset string
	err := fs.WalkDir(embedded, "dist/assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".gz") {
			return err
		}
		asset = strings.TrimSuffix(strings.TrimPrefix(p, "dist/"), ".gz")
		return fs.SkipAll
	})
	if err != nil {
		t.Fatal(err)
	}
	if asset == "" {
		t.Skip("web build has no precompressed assets")
	}
	return asset
}

func serveStatic(t *testing.T, path, accept string) *httptest.ResponseRecorder {
	t.Helper()
	server := New(func(*http.Request) Meta { return Meta{Title: "Ech0"} })
	mux := http.NewServeMux()
	if err := server.Register(mux); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/"+path, nil)
	if accept != "" {
		req.Header.Set("Accept-Encoding", accept)
	}
	mux.ServeHTTP(rec, req)
	return rec
}

func TestStaticAssetsNegotiateGzip(t *testing.T) {
	asset := precompressedAsset(t)
	raw, err := fs.ReadFile(embedded, "dist/"+asset)
	if err != nil {
		t.Fatal(err)
	}

	compressed := serveStatic(t, asset, "gzip, deflate, br, zstd")
	if compressed.Code != http.StatusOK {
		t.Fatalf("status = %d", compressed.Code)
	}
	if got := compressed.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if got := strings.Join(compressed.Header().Values("Vary"), ","); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", got)
	}
	if ct := compressed.Header().Get("Content-Type"); strings.Contains(ct, "gzip") {
		t.Fatalf("Content-Type = %q, want the asset's own type", ct)
	}
	if compressed.Body.Len() >= len(raw) {
		t.Fatalf("gzip body = %d bytes, not smaller than raw %d", compressed.Body.Len(), len(raw))
	}
	reader, err := gzip.NewReader(compressed.Body)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, raw) {
		t.Fatal("gzip body does not decode to the asset")
	}

	identity := serveStatic(t, asset, "")
	if got := strings.Join(identity.Header().Values("Vary"), ","); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("Vary = %q on the identity response, want Accept-Encoding", got)
	}
	if got := identity.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q without gzip support", got)
	}
	if !bytes.Equal(identity.Body.Bytes(), raw) {
		t.Fatal("identity body differs from the asset")
	}

	if rejected := serveStatic(t, asset, "gzip;q=0"); rejected.Header().Get("Content-Encoding") != "" {
		t.Fatalf("Content-Encoding = %q for gzip;q=0", rejected.Header().Get("Content-Encoding"))
	}
}

func TestPrecompressedSiblingsAreNotAddressable(t *testing.T) {
	asset := precompressedAsset(t)
	if rec := serveStatic(t, asset+".gz", "gzip"); rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d for %s.gz, want 404", rec.Code, asset)
	}
}
