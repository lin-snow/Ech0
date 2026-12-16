package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"
	"testing"
)

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestChecksumReaderHashesOnePass(t *testing.T) {
	body, h := newChecksumReader(io.MultiReader(strings.NewReader("hello")))
	if _, ok := body.(io.Seeker); ok {
		t.Fatal("non-seekable body must not grow a Seeker")
	}
	if _, err := io.Copy(io.Discard, body); err != nil {
		t.Fatal(err)
	}
	if got := formatChecksum(h); got != sha256Hex("hello") {
		t.Fatalf("checksum = %q", got)
	}
}

func TestChecksumSeekerResetsOnRewind(t *testing.T) {
	body, h := newChecksumReader(strings.NewReader("hello"))
	seeker, ok := body.(io.Seeker)
	if !ok {
		t.Fatal("seekable body lost its Seeker")
	}
	// Two passes over the same reader, the way an S3 client hashes and then
	// rewinds to send: the digest covers one copy, not two.
	if _, err := io.Copy(io.Discard, body); err != nil {
		t.Fatal(err)
	}
	if _, err := seeker.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, body); err != nil {
		t.Fatal(err)
	}
	if got := formatChecksum(h); got != sha256Hex("hello") {
		t.Fatalf("checksum = %q, want the last pass only", got)
	}
}
