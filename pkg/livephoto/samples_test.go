package livephoto

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// sampleEntry is one row of samples/manifest.json.
type sampleEntry struct {
	Path   string `json:"path"`
	Case   string `json:"case"`
	Pair   string `json:"pair"`
	Role   Role   `json:"role"`
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
	Offset int64  `json:"offset"`
	Length int64  `json:"length"`
}

// TestSamples runs the real captures a synthetic fixture cannot stand in for:
// the iPhone MakerNote, a QuickTime moov without ftyp, the Pixel directory
// with Primary:Length=0 and the Samsung SEF/mpvd layouts. Expectations are
// pinned by hash so a replaced sample reports itself instead of the window.
func TestSamples(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("samples", "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest struct {
		Samples []sampleEntry `json:"samples"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}

	read := func(e sampleEntry) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("samples", filepath.FromSlash(e.Path)))
		if err != nil {
			t.Skipf("%s is absent: restore it as described in samples/README.md", e.Path)
		}
		sum := sha256.Sum256(b)
		if got := hex.EncodeToString(sum[:]); got != e.SHA256 {
			t.Fatalf("%s sha256 = %s, manifest says %s", e.Path, got, e.SHA256)
		}
		return b
	}

	pairs := map[string][]sampleEntry{}
	for _, e := range manifest.Samples {
		switch e.Case {
		case "single":
			res, err := Analyze(FamilySingle, Bytes(read(e)))
			if err != nil {
				t.Errorf("%s: %v", e.Path, err)
				continue
			}
			m := res.Files[0].Motion
			if m.VideoOffset != e.Offset || m.VideoLength != e.Length {
				t.Errorf("%s: window = [%d,%d), want [%d,%d)",
					e.Path, m.VideoOffset, m.VideoOffset+m.VideoLength, e.Offset, e.Offset+e.Length)
			}
		case "pair":
			pairs[e.Pair] = append(pairs[e.Pair], e)
		default:
			t.Fatalf("%s: unknown case %q", e.Path, e.Case)
		}
	}

	for name, parts := range pairs {
		if len(parts) != 2 {
			t.Fatalf("pair %s has %d files, want 2", name, len(parts))
		}
		res, err := Analyze(FamilyPair, Bytes(read(parts[0])), Bytes(read(parts[1])))
		if err != nil {
			t.Errorf("pair %s: %v", name, err)
			continue
		}
		roles := [2]Role{res.Files[0].Role, res.Files[1].Role}
		want := [2]Role{RoleStill, RoleVideo}
		if roles != want {
			t.Errorf("pair %s roles = %s, got %s", name, want, roles)
		}
		if res.Files[0].PairID != parts[0].ID || res.Files[1].PairID != parts[0].ID {
			t.Errorf("pair %s ids = %q, %q; want %q", name, res.Files[0].PairID, res.Files[1].PairID, parts[0].ID)
		}
	}
}
