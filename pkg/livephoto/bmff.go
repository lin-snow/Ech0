package livephoto

import "encoding/binary"

const (
	maxBoxes      = 256
	minBoxBytes   = 8
	maxFTYPBytes  = 64 << 10
	maxMetaBytes  = 64 << 10  // one iinf, iloc, keys or ilst payload
	maxItemBytes  = 256 << 10 // the XMP packet or Exif item of a HEIC
	ftypBrandAt   = 8
	ftypBrandSize = 4
)

// box is one ISO base media file format box header. size counts the header.
type box struct {
	offset int64
	typ    [4]byte
	size   int64
	hdr    int64
}

// data returns the payload bounds.
func (b box) data() (start, end int64) {
	return b.offset + b.hdr, b.offset + b.size
}

func (b box) is(typ string) bool {
	return string(b.typ[:]) == typ
}

// readBox parses a header at off. A size of zero means "to the end of the
// parent", a 64-bit largesize is honoured, and every field is validated against
// the parent before it is used, so a hostile size cannot walk the reader
// backwards or past the file.
func readBox(s *src, off, limit int64) (box, bool) {
	if off < 0 || limit > s.size || off > limit-minBoxBytes {
		return box{}, false
	}
	var raw [16]byte
	if !s.atInto(raw[:8], off) {
		return box{}, false
	}
	b := box{offset: off, hdr: minBoxBytes}
	b.size = int64(binary.BigEndian.Uint32(raw[0:4]))
	copy(b.typ[:], raw[4:8])
	switch b.size {
	case 1:
		if !s.atInto(raw[8:16], off+8) {
			return box{}, false
		}
		large := binary.BigEndian.Uint64(raw[8:16])
		if large > uint64(limit-off) {
			return box{}, false
		}
		b.size, b.hdr = int64(large), 16
	case 0:
		b.size = limit - off
	}
	if b.size < b.hdr || b.size > limit-off {
		return box{}, false
	}
	return b, true
}

// forEachBox walks the children of [start, end), stopping when fn says so, on a
// malformed header, or at the box cap.
func forEachBox(s *src, start, end int64, fn func(box) bool) {
	cur := start
	for range maxBoxes {
		if cur >= end {
			return
		}
		b, ok := readBox(s, cur, end)
		if !ok {
			return
		}
		if !fn(b) {
			return
		}
		cur += b.size
	}
}

// findBox returns the first child of [start, end) with the given type.
func findBox(s *src, start, end int64, typ string) (box, bool) {
	var (
		found box
		ok    bool
	)
	forEachBox(s, start, end, func(b box) bool {
		if b.is(typ) {
			found, ok = b, true
			return false
		}
		return true
	})
	return found, ok
}

// isVideoBrand reports the ftyp brands of movies. Everything else with an ftyp
// is treated as an image container: a brand this package does not know cannot
// become a movie just because it parses as boxes.
func isVideoBrand(brand string) bool {
	switch brand {
	case "qt  ", "isom", "iso2", "iso4", "iso5", "iso6", "mp41", "mp42", "M4V ", "3gp4":
		return true
	}
	return false
}

func isMP4Type(t [4]byte) bool {
	for _, c := range t {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}

// isTrailerType reports the boxes Samsung appends after the video inside mpvd.
// They are valid 4CCs, so the generic box walk would otherwise swallow them and
// report a length that includes trailer bytes.
func isTrailerType(t [4]byte) bool {
	switch string(t[:]) {
	case "sefd", "SEFH", "SEFT":
		return true
	}
	return false
}

// verifyMP4 checks that off begins a real movie. The window requirement is ftyp
// plus at least one of moov/mdat; a bare ftyp match is not enough, because JPEG
// payloads and arbitrary padding can contain the bytes "ftyp".
func verifyMP4(s *src, off, limit int64) bool {
	if off < 0 || off > limit || limit-off < minFileBytes {
		return false
	}
	first, ok := readBox(s, off, limit)
	if !ok {
		return false
	}
	cur := off
	needsMoov := true
	if first.is("ftyp") {
		if first.size < 12 || first.size > maxFTYPBytes {
			return false
		}
		var brand [ftypBrandSize]byte
		if !s.atInto(brand[:], off+ftypBrandAt) {
			return false
		}
		cur = off + first.size
		needsMoov = false
	} else if !first.is("moov") && !first.is("mdat") &&
		!first.is("wide") && !first.is("free") && !first.is("skip") {
		// QuickTime writes no ftyp; the chain must still open with a box a
		// movie can start with, not with whatever bytes happen to parse.
		return false
	}
	for range maxBoxes {
		if cur >= limit {
			break
		}
		b, ok := readBox(s, cur, limit)
		if !ok {
			return false
		}
		switch {
		case b.is("moov"):
			return true
		case b.is("mdat") && !needsMoov:
			return true
		case isTrailerType(b.typ):
			return false
		}
		cur += b.size
	}
	return false
}

// mp4Length measures the box chain that starts at off, stopping at the first
// header that is not a plausible box. It exists for the vendors that store no
// length: the chain ends where the container's own trailer begins.
func mp4Length(s *src, off, limit int64) int64 {
	if off < 0 || off > limit {
		return 0
	}
	cur := off
	for range maxBoxes {
		if cur >= limit {
			break
		}
		b, ok := readBox(s, cur, limit)
		if !ok || !isMP4Type(b.typ) || isTrailerType(b.typ) {
			return cur - off
		}
		cur += b.size
	}
	return cur - off
}

// findFTYP searches [from, end) for a validating movie start. It is the last
// resort for files whose XMP claims a video but declares no length (the S24 FE
// class): the ftyp sits at the video's start, which can be megabytes from EOF,
// so the search walks blocks instead of a fixed tail window.
func findFTYP(s *src, from, end int64) (int64, bool) {
	var (
		found   int64
		matched bool
		tries   int
	)
	s.scan(from, end, []byte("ftyp"), false, func(pos int64) bool {
		if pos < 4 || tries >= 32 {
			return true
		}
		tries++
		cand := pos - 4 // the box size precedes the type
		if verifyMP4(s, cand, end) {
			found, matched = cand, true
			return true
		}
		return false
	})
	return found, matched
}
