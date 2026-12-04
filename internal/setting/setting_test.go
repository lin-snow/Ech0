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
	for _, key := range []string{KeySystem, KeyStorage, KeyOAuth2, KeyPasskey, KeyComment, KeyAgent, KeyEmbedding, KeySnapshot} {
		if _, ok := registry.Group(key); !ok {
			t.Fatalf("missing group %s", key)
		}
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
	group, _ := registry.Group(KeyStorage)
	codec := newTestCodec(t)

	encoded, err := codec.Encode(group, Storage{SecretKey: "s3cr3t"})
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
	if value.(Storage).SecretKey != "s3cr3t" {
		t.Fatalf("secret roundtrip = %q", value.(Storage).SecretKey)
	}
	if _, err := codec.Decode(group, `{"secret_key":"plain"}`); err == nil {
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
