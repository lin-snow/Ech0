package resources

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/features/echo"
	"github.com/lin-snow/ech0/internal/features/settings"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/secret"
	"github.com/lin-snow/ech0/internal/server/web"
	"github.com/lin-snow/ech0/internal/setting"
)

type setupState bool

func (s setupState) SetupStatus(context.Context) (bool, error) { return bool(s), nil }

type fixture struct {
	server   *Server
	mux      *http.ServeMux
	echoes   *echo.EchoService
	settings *settings.SettingService
	store    *repository.Store
	user     entity.User
}

func newFixture(t *testing.T, ready bool) fixture {
	t.Helper()
	database, err := db.Open(context.Background(), db.Config{Path: filepath.Join(t.TempDir(), "resources.db")})
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	store := repository.NewStore(database.DB())

	registry, err := setting.DefaultRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	cipher, err := secret.LoadOrCreate(secret.Config{Key: "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY"})
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	settings := settings.NewSettingService(registry, setting.NewCodec(cipher), store.Settings, settings.SettingOptions{})
	if err := settings.Load(context.Background()); err != nil {
		t.Fatalf("load settings: %v", err)
	}
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), time.Now().UTC()),
		Username: "writer",
		Role:     entity.UserRoleMember,
		Status:   entity.UserStatusActive,
	}
	if err := store.Users.Create(context.Background(), user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	echoes := echo.NewEchoService(store.Echoes, store.Tags, store.Reactions, store.Likes, store.Comments, store.Files, store.Users, nil)
	server := New(echoes, settings, setupState(ready))
	mux := http.NewServeMux()
	if err := server.Register(mux); err != nil {
		t.Fatalf("register: %v", err)
	}
	return fixture{server: server, mux: mux, echoes: echoes, settings: settings, store: store, user: user}
}

func (f fixture) configure(t *testing.T) {
	t.Helper()
	patch := map[string]json.RawMessage{
		"siteTitle":  json.RawMessage(`"Field Notes"`),
		"serverName": json.RawMessage(`"Notes from the edge"`),
		"serverUrl":  json.RawMessage(`"https://blog.test"`),
	}
	if _, err := f.settings.Update(context.Background(), setting.KeySystem, setting.Patch{
		Patch: patch, UpdatedBy: "test",
	}); err != nil {
		t.Fatalf("configure: %v", err)
	}
}

func (f fixture) echo(t *testing.T, content string, visibility entity.Visibility) entity.Echo {
	t.Helper()
	echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), f.user.ID, time.Now().UTC())
	published := echo.CreatedAt
	echo.PublishedAt = &published
	echo.Content = content
	echo.Visibility = visibility
	if err := f.store.Echoes.Create(context.Background(), echo); err != nil {
		t.Fatalf("create echo: %v", err)
	}
	return echo
}

func (f fixture) article(t *testing.T, title, content string) entity.Echo {
	t.Helper()
	echo := entity.NewEcho(entity.EchoID(uuid.NewV7()), f.user.ID, time.Now().UTC())
	published := echo.CreatedAt
	echo.PublishedAt = &published
	echo.Kind = entity.EchoKindArticle
	echo.Title = title
	echo.Content = content
	if err := f.store.Echoes.Create(context.Background(), echo); err != nil {
		t.Fatalf("create article: %v", err)
	}
	return echo
}

func (f fixture) attach(t *testing.T, echo entity.Echo, name, mime string) entity.Echo {
	t.Helper()
	file := entity.NewFile(entity.FileID(uuid.NewV7()), time.Now().UTC())
	file.Kind = entity.FileKindManaged
	file.UploaderID = f.user.ID
	file.Name = name
	file.MIMEType = mime
	file.Size = 12
	file.StorageID = "local"
	file.StorageKey = "local/" + name
	if err := f.store.Files.Create(context.Background(), file); err != nil {
		t.Fatalf("create file: %v", err)
	}
	if err := f.store.Echoes.PutAttachment(context.Background(), echo.ID, file.ID, 0, echo.Version, time.Now().UTC()); err != nil {
		t.Fatalf("attach: %v", err)
	}
	echo.Attachments = append(echo.Attachments, entity.Attachment{FileID: file.ID})
	return echo
}

func (f fixture) get(t *testing.T, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://internal"+target, nil)
	req.Host = "internal"
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func TestResourcesWinBeforeSPAFallback(t *testing.T) {
	f := newFixture(t, true)
	f.configure(t)
	if err := web.New(nil).Register(f.mux); err != nil {
		t.Fatalf("web: %v", err)
	}

	for _, path := range []string{"/rss", "/robots.txt", "/llms.txt", "/sitemap.xml", "/.well-known/ard.json"} {
		rec := f.get(t, path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, body = %s", path, rec.Code, rec.Body.String())
		}
		if strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("%s fell through to the SPA", path)
		}
	}
}

func TestFeedPublishesOnlyPublicEchoes(t *testing.T) {
	f := newFixture(t, true)
	f.configure(t)
	public := f.echo(t, "public body", entity.VisibilityPublic)
	protected := f.echo(t, "protected body", entity.VisibilityProtected)
	private := f.echo(t, "private body", entity.VisibilityPrivate)

	rec := f.get(t, "/rss", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/atom+xml; charset=utf-8" {
		t.Fatalf("content type = %q", got)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `xmlns="http://www.w3.org/2005/Atom"`) {
		t.Fatalf("missing Atom namespace: %s", body)
	}
	if !strings.Contains(body, "https://blog.test/echo/"+public.ID.Format()) {
		t.Fatalf("public echo missing: %s", body)
	}
	for _, hidden := range []entity.Echo{protected, private} {
		if strings.Contains(body, hidden.ID.Format()) || strings.Contains(body, hidden.Content) {
			t.Fatalf("non-public echo leaked: %s", body)
		}
	}
	etag := rec.Header().Get("Etag")
	if etag == "" {
		t.Fatal("missing ETag")
	}
	again := f.get(t, "/rss", map[string]string{"If-None-Match": etag})
	if again.Code != http.StatusNotModified || again.Body.Len() != 0 {
		t.Fatalf("conditional GET = %d, body %q", again.Code, again.Body.String())
	}
}

func TestFeedResolvesLinksAndAttachments(t *testing.T) {
	f := newFixture(t, true)
	f.configure(t)
	echo := f.article(t, "about pic", "[about](/about) ![pic](/files/pic/content)\n\n<script>alert(1)</script>")
	echo = f.attach(t, echo, "photo.png", "image/png")

	body := f.get(t, "/rss", nil).Body.String()
	for _, want := range []string{
		"https://blog.test/about",
		"https://blog.test/files/",
		"https://blog.test/files/" + echo.Attachments[0].FileID.Format() + "/content",
		`rel="enclosure"`,
		"image/png",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in feed: %s", want, body)
		}
	}
	if strings.Contains(body, "<script>") || !strings.Contains(body, "raw HTML omitted") {
		t.Fatalf("raw HTML was not omitted: %s", body)
	}
}

func TestSitemapListsOnlyPublicPages(t *testing.T) {
	f := newFixture(t, true)
	f.configure(t)
	public := f.echo(t, "public", entity.VisibilityPublic)
	private := f.echo(t, "private", entity.VisibilityPrivate)

	rec := f.get(t, "/sitemap.xml", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"`) {
		t.Fatalf("missing sitemap namespace: %s", body)
	}
	for _, want := range []string{"https://blog.test/", "https://blog.test/about", "https://blog.test/echo/" + public.ID.Format()} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, private.ID.Format()) {
		t.Fatalf("private echo leaked: %s", body)
	}
	if rec := f.get(t, "/sitemaps/1.xml", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("shard for a single-page sitemap = %d", rec.Code)
	}
}

func TestDiscoveryDocumentsUseTheConfiguredOrigin(t *testing.T) {
	f := newFixture(t, true)
	f.configure(t)

	llms := f.get(t, "/llms.txt", nil).Body.String()
	for _, want := range []string{
		"# Field Notes",
		"https://blog.test/rss",
		"https://blog.test/sitemap.xml",
		"https://blog.test/.well-known/ard.json",
		"https://blog.test/mcp/server-card",
		"https://blog.test/api/v1/settings:public",
		"https://blog.test/api/v1/connect/profile",
	} {
		if !strings.Contains(llms, want) {
			t.Fatalf("missing %q in llms.txt: %s", want, llms)
		}
	}
	if strings.Contains(llms, "http://internal") {
		t.Fatalf("request host leaked into llms.txt: %s", llms)
	}

	rec := f.get(t, "/.well-known/ard.json", nil)
	if rec.Header().Get("Content-Type") != "application/ai-catalog+json" {
		t.Fatalf("content type = %q", rec.Header().Get("Content-Type"))
	}
	var catalog agentCatalog
	if err := json.Unmarshal(rec.Body.Bytes(), &catalog); err != nil {
		t.Fatalf("catalog JSON: %v", err)
	}
	if catalog.SpecVersion != "0.9" || catalog.Host.DisplayName != "Field Notes" {
		t.Fatalf("catalog = %+v", catalog)
	}
	if catalog.Context != "https://agenticresourcediscovery.org/context/v1" {
		t.Fatalf("context = %q", catalog.Context)
	}
	if len(catalog.Entries) != 1 || catalog.Entries[0].URL != "https://blog.test/mcp/server-card" {
		t.Fatalf("entries = %+v", catalog.Entries)
	}
	if catalog.Entries[0].Identifier != "urn:air:blog.test:ech0:mcp" {
		t.Fatalf("identifier = %q", catalog.Entries[0].Identifier)
	}
	if len(catalog.Entries[0].RepresentativeQueries) != 3 {
		t.Fatalf("representative queries = %+v", catalog.Entries[0].RepresentativeQueries)
	}
	if got := f.get(t, "/.well-known/ai-catalog.json", nil).Body.String(); got != rec.Body.String() {
		t.Fatal("legacy catalog alias differs")
	}
}

func TestRobotsAndSetupGate(t *testing.T) {
	f := newFixture(t, true)
	f.configure(t)
	body := f.get(t, "/robots.txt", nil).Body.String()
	if !strings.Contains(body, "Sitemap: https://blog.test/sitemap.xml") {
		t.Fatalf("robots = %s", body)
	}
	if strings.Contains(body, "Agentmap") {
		t.Fatalf("robots contains a non-RFC 9309 directive: %s", body)
	}

	notReady := newFixture(t, false)
	if body := notReady.get(t, "/robots.txt", nil).Body.String(); body != "User-agent: *\nDisallow: /\n" {
		t.Fatalf("uninitialized robots = %q", body)
	}
	for _, path := range []string{"/rss", "/llms.txt", "/sitemap.xml", "/.well-known/ard.json"} {
		if rec := notReady.get(t, path, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("%s before setup = %d", path, rec.Code)
		}
	}
}
