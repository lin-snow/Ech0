package setting

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/lin-snow/ech0/internal/secret"
)

func newTestCodec(t *testing.T) *Codec {
	t.Helper()
	cipher, err := secret.LoadOrCreate(secret.Config{
		Key: base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)),
	})
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	return NewCodec(cipher)
}

func TestDefaultRegistryHasAllGroups(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	for _, key := range []string{KeySystem, KeyStorage, KeyS3, KeyOAuth2, KeyPasskey, KeyCaptcha, KeyComment, KeyEgress, KeyBackup} {
		if _, ok := registry.Group(key); !ok {
			t.Fatalf("missing group %s", key)
		}
	}
}

func TestStorageDefaultMount(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	group, ok := registry.Group(KeyStorage)
	if !ok {
		t.Fatal("missing storage group")
	}
	if got := group.Default().(Storage).Default; got != "local" {
		t.Fatalf("default mount = %q", got)
	}
	cases := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "empty falls back to local", in: "", want: "local"},
		{name: "whitespace falls back to local", in: "  ", want: "local"},
		{name: "s3 accepted", in: " s3 ", want: "s3"},
		{name: "local accepted", in: "local", want: "local"},
		{name: "unknown mount rejected", in: "blob", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			normalized, err := group.Normalize(Storage{Default: tc.in})
			if err != nil {
				t.Fatalf("Normalize: %v", err)
			}
			err = group.Validate(normalized)
			if tc.wantErr {
				if err == nil {
					t.Fatal("Validate accepted an unknown mount")
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate: %v", err)
			}
			if got := normalized.(Storage).Default; got != tc.want {
				t.Fatalf("default = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBackupTargetStaysBelowDataRoot(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	group, ok := registry.Group(KeyBackup)
	if !ok {
		t.Fatal("missing backup group")
	}
	if got := group.Default().(Backup).Target; got != "backups" {
		t.Fatalf("default target = %q", got)
	}

	cases := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "empty falls back to default", in: "", want: "backups"},
		{name: "nested relative accepted", in: " archive/backups ", want: "archive/backups"},
		{name: "old absolute default rejected", in: "/backups", wantErr: true},
		{name: "absolute rejected", in: "/var/backups", wantErr: true},
		{name: "parent traversal rejected", in: "../backups", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			normalized, err := group.Normalize(Backup{Target: tc.in})
			if err != nil {
				t.Fatalf("Normalize: %v", err)
			}
			err = group.Validate(normalized)
			if tc.wantErr {
				if err == nil {
					t.Fatal("Validate accepted a target outside the data root")
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate: %v", err)
			}
			if got := normalized.(Backup).Target; got != tc.want {
				t.Fatalf("target = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSnapshotPublishIsMonotonic(t *testing.T) {
	store := NewStore()
	if !store.Publish(Entry{Key: "a", Revision: 2, Value: "two"}) {
		t.Fatal("first publish rejected")
	}
	if store.Publish(Entry{Key: "a", Revision: 1, Value: "one"}) {
		t.Fatal("stale publish accepted")
	}
	if store.Publish(Entry{Key: "a", Revision: 2, Value: "two-again"}) {
		t.Fatal("same-revision publish accepted")
	}
	if value, _ := store.Snapshot().Value("a"); value != "two" {
		t.Fatalf("value = %v", value)
	}
}

func TestCodecEncryptsSecretGroups(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	group, _ := registry.Group(KeyS3)
	codec := newTestCodec(t)

	encoded, err := codec.Encode(group, S3{SecretKey: "s3cr3t"})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if !strings.HasPrefix(encoded, "enc:v1:") {
		t.Fatalf("secret group was not encrypted: %q", encoded)
	}
	if strings.Contains(encoded, "s3cr3t") {
		t.Fatal("plaintext secret appears in the encoded value")
	}
	value, err := codec.Decode(group, encoded)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if value.(S3).SecretKey != "s3cr3t" {
		t.Fatalf("secret roundtrip = %q", value.(S3).SecretKey)
	}
	if _, err := codec.Decode(group, `{"secretKey":"plain"}`); err == nil {
		t.Fatal("plaintext was accepted for an encrypted group")
	}
}

func TestCodecRejectsEnvelopeForPlainGroup(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	group, _ := registry.Group(KeySystem)
	codec := newTestCodec(t)
	if _, err := codec.Decode(group, "enc:v1:00000000:AAAA"); err == nil {
		t.Fatal("envelope was accepted for a plain group")
	}
}

func TestNormalizeServerURL(t *testing.T) {
	valid := map[string]string{
		"ech0.example.com":              "https://ech0.example.com",
		"  https://ECH0.example.com/  ": "https://ECH0.example.com",
		"http://localhost:6277":         "http://localhost:6277",
		"example.com/sub/":              "https://example.com/sub",
	}
	for raw, want := range valid {
		got, err := NormalizeServerURL(raw)
		if err != nil {
			t.Fatalf("NormalizeServerURL(%q) = %v", raw, err)
		}
		if got != want {
			t.Fatalf("NormalizeServerURL(%q) = %q, want %q", raw, got, want)
		}
	}

	invalid := []string{"", "   ", "ftp://example.com", "https://exa mple.com", "https://example.com/?q=1", "https://user:pass@example.com"}
	for _, raw := range invalid {
		if got, err := NormalizeServerURL(raw); err == nil {
			t.Fatalf("NormalizeServerURL(%q) = %q, want error", raw, got)
		}
	}
}
