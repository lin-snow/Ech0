package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lin-snow/ech0/internal/setting"
)

func TestServerCardDescribesConnectionOnly(t *testing.T) {
	card := buildCard("https://blog.test", setting.System{
		SiteTitle:  "Field Notes",
		ServerName: "Notes\nfrom the edge",
	}, "v1.2.3")

	if card.Name != "io.github.lin-snow/ech0" || card.Title != "Field Notes" {
		t.Fatalf("identity = %+v", card)
	}
	if card.Repository == nil || card.Repository.URL != "https://github.com/lin-snow/ech0" || card.Repository.Source != "github" {
		t.Fatalf("repository = %+v", card.Repository)
	}
	if card.Description != "Notes from the edge" {
		t.Fatalf("description = %q", card.Description)
	}
	if len(card.Remotes) != 1 {
		t.Fatalf("remotes = %+v", card.Remotes)
	}
	remote := card.Remotes[0]
	if remote.URL != "https://blog.test/mcp" || remote.Type != "streamable-http" {
		t.Fatalf("remote = %+v", remote)
	}
	if len(remote.Headers) != 1 || remote.Headers[0].Name != "Authorization" || !remote.Headers[0].IsSecret {
		t.Fatalf("headers = %+v", remote.Headers)
	}
	if len(card.Icons) != 1 || len(card.Icons[0].Sizes) != 1 || card.Icons[0].Sizes[0] != "any" {
		t.Fatalf("icons = %+v", card.Icons)
	}
	body, err := json.Marshal(card)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(body), `"tools"`) {
		t.Fatalf("card leaked tools: %s", body)
	}
}

func TestServerCardClipsLongFields(t *testing.T) {
	card := buildCard("https://blog.test", setting.System{
		SiteTitle:  strings.Repeat("长", 120),
		ServerName: strings.Repeat("述", 120),
	}, strings.Repeat("v", 300))
	if got := len([]rune(card.Title)); got != 100 {
		t.Fatalf("title runes = %d", got)
	}
	if got := len([]rune(card.Description)); got != 100 {
		t.Fatalf("description runes = %d", got)
	}
	if got := len(card.Version); got != 255 {
		t.Fatalf("version bytes = %d", got)
	}
	if fallback := buildCard("https://blog.test", setting.System{}, ""); fallback.Version != "dev" {
		t.Fatalf("empty version = %q", fallback.Version)
	}
}

func TestCardETagMatches(t *testing.T) {
	etag := `"abc"`
	for _, header := range []string{`"abc"`, `W/"abc"`, `"x", "abc"`, `*`} {
		if !etagMatches(header, etag) {
			t.Fatalf("%q did not match %s", header, etag)
		}
	}
	if etagMatches(`"other"`, etag) {
		t.Fatal("unrelated ETag matched")
	}
}
