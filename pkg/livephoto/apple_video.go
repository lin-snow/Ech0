package livephoto

import (
	"encoding/binary"
	"strings"
)

// appleContentIDKey is the QuickTime metadata key that ties a movie to the
// photo it was captured with. A movie without it is an ordinary recording, even
// when it came from a phone that also shoots Live Photos.
const appleContentIDKey = "com.apple.quicktime.content.identifier"

// appleMovieID validates the movie and returns its identifier. The validation
// is the same a bare movie needs to be a Live Photo half: a real box chain, a
// moov, and a video track. A file that fails one of those is not the other half
// of a pair however its metadata reads.
func appleMovieID(s *src) (string, bool) {
	if !validMovie(s) {
		return "", false
	}
	if moov, ok := findBox(s, 0, s.size, "moov"); ok {
		start, end := moov.data()
		if meta, ok := findBox(s, start, end, "meta"); ok {
			if id, ok := metaQuickTimeID(s, meta); ok {
				return clampID(id), true
			}
		}
	}
	// QuickTime puts meta inside moov; ISO files put it at the top level.
	if meta, ok := findBox(s, 0, s.size, "meta"); ok {
		if id, ok := metaQuickTimeID(s, meta); ok {
			return clampID(id), true
		}
	}
	return "", false
}

// validMovie is the least a movie must be to serve as a pair half: a real box
// chain, a moov, and a video track.
func validMovie(s *src) bool {
	return validMovieIn(s, 0, s.size)
}

func validMovieIn(s *src, off, limit int64) bool {
	return verifyMP4(s, off, limit) && hasVideoTrackIn(s, off, limit)
}

func hasVideoTrackIn(s *src, off, limit int64) bool {
	moov, ok := findBox(s, off, limit, "moov")
	if !ok {
		return false
	}
	start, end := moov.data()
	found := false
	forEachBox(s, start, end, func(trak box) bool {
		if !trak.is("trak") {
			return true
		}
		ts, te := trak.data()
		mdia, ok := findBox(s, ts, te, "mdia")
		if !ok {
			return true
		}
		ms, me := mdia.data()
		hdlr, ok := findBox(s, ms, me, "hdlr")
		if !ok {
			return true
		}
		// hdlr: version/flags, pre_defined, handler_type.
		hs, he := hdlr.data()
		if he-hs < 12 {
			return true
		}
		p, ok := s.at(hs+8, 4)
		if ok && string(p) == "vide" {
			found = true
			return false
		}
		return true
	})
	return found
}

// metaQuickTimeID walks meta → keys → ilst. The identifier is not addressed by
// a 4CC; keys assigns it a 1-based index, and the ilst child named by that
// index carries the value.
func metaQuickTimeID(s *src, meta box) (string, bool) {
	start, end := meta.data()
	// ISO writes meta as a full box; QuickTime writes it with no
	// version/flags at all. Both appear in real movies, so both are tried,
	// children first because a full box's version field cannot parse as one.
	for _, body := range [2]int64{start, start + 4} {
		if body >= end {
			continue
		}
		if id, ok := metaIDAt(s, body, end); ok {
			return id, true
		}
	}
	return "", false
}

func metaIDAt(s *src, body, end int64) (string, bool) {
	keys, ok := findBox(s, body, end, "keys")
	if !ok {
		return "", false
	}
	index, ok := keysIndex(s, keys, appleContentIDKey)
	if !ok {
		return "", false
	}
	ilst, ok := findBox(s, body, end, "ilst")
	if !ok {
		return "", false
	}
	return ilstValue(s, ilst, index)
}

// keysIndex returns the index of a key. Each entry starts with a total size
// that includes its own eight header bytes, then the namespace, then the name.
func keysIndex(s *src, keys box, want string) (uint32, bool) {
	start, end := keys.data()
	p, ok := s.at(start, min(end-start, maxMetaBytes))
	if !ok || len(p) < 8 {
		return 0, false
	}
	n := binary.BigEndian.Uint32(p[4:])
	off := 8
	for i := uint32(1); i <= n && i <= maxBoxes; i++ {
		if off+8 > len(p) {
			return 0, false
		}
		size := int(binary.BigEndian.Uint32(p[off:]))
		if size < 8 || size > len(p)-off {
			return 0, false
		}
		entry := p[off+4 : off+size]
		if len(entry) < 4 {
			return 0, false
		}
		if string(entry[:4]) == "mdta" && strings.TrimRight(string(entry[4:]), "\x00") == want {
			return i, true
		}
		off += size
	}
	return 0, false
}

// ilstValue reads the value of the ilst child whose type is the key's index.
// The child holds a data box: type indicator and locale, then the value.
func ilstValue(s *src, ilst box, index uint32) (string, bool) {
	var want [4]byte
	binary.BigEndian.PutUint32(want[:], index)
	start, end := ilst.data()
	var (
		child box
		found bool
	)
	forEachBox(s, start, end, func(b box) bool {
		if b.typ == want {
			child, found = b, true
			return false
		}
		return true
	})
	if !found {
		return "", false
	}
	cs, ce := child.data()
	data, ok := findBox(s, cs, ce, "data")
	if !ok {
		return "", false
	}
	ds, de := data.data()
	const dataHeader = 8 // type indicator and locale
	if de-ds <= dataHeader {
		return "", false
	}
	p, ok := s.at(ds+dataHeader, min(de-ds-dataHeader, maxIDBytes))
	if !ok {
		return "", false
	}
	return string(p), true
}
