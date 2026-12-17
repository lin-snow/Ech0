package livephoto

import (
	"bytes"
	"encoding/binary"
)

// The still half of an Apple pair is a JPEG or a HEIC. Both can carry the
// content identifier twice, in XMP and in the Exif MakerNote; the Exif copy is
// what survives a re-encode, so it wins, and two copies that disagree mean the
// file was assembled from halves of different photos.

func probeAppleImage(s *src, head []byte) (pairPart, bool) {
	kind, brand := sniff(head)
	switch {
	case kind == containerJPEG:
		return appleJPEGPart(head), true
	case kind == containerISOBMFF && isImageBrand(brand):
		return appleHEICPart(s)
	}
	return pairPart{}, false
}

func isImageBrand(brand string) bool {
	switch brand {
	case "heic", "heix", "hevc", "heim", "heis", "mif1", "msf1", "avif", "avis":
		return true
	}
	return false
}

func appleJPEGPart(head []byte) pairPart {
	part := pairPart{role: RoleStill}
	x := parseXMP(jpegXMP(head))
	part.clip = x.declaresMotion()
	if tiff := jpegExif(head); tiff != nil {
		part.id = tiffPairID(tiff)
	}
	if xmpID := clampID(x.contentID); part.id == "" {
		part.id = xmpID
	} else if xmpID != "" && xmpID != part.id {
		part.id = ""
	}
	return part
}

func appleHEICPart(s *src) (pairPart, bool) {
	top := scanTopLevel(s)
	if !top.metaOK {
		return pairPart{}, false
	}
	infos, extents := parseMeta(s, top.meta)
	part := pairPart{role: RoleStill}
	var (
		xmpID, exifID  string
		declaresMotion bool
	)
	if off, n, ok := pickItem(infos, extents, isXMPType); ok && n <= maxItemBytes {
		if p, ok := s.at(off, n); ok {
			x := parseXMP(p)
			xmpID = clampID(x.contentID)
			declaresMotion = x.declaresMotion()
		}
	}
	if off, n, ok := pickItem(infos, extents, isExifType); ok && n <= maxItemBytes {
		if p, ok := s.at(off, n); ok {
			exifID = tiffPairID(heicExif(p))
		}
	}
	switch {
	case exifID != "" && xmpID != "" && exifID != xmpID:
		return part, true // disagreement leaves no id, and the pair fails
	case exifID != "":
		part.id = exifID
	default:
		part.id = xmpID
	}
	// A video item in a still is the image's own coding (HEVC tiles are hvc1),
	// so only the XMP directory marks a still that carries a clip.
	part.clip = declaresMotion
	return part, true
}

// heicExif unwraps the item payload: the Exif item starts with a 32-bit offset
// that measures from the end of the field itself, so the TIFF header sits at
// 4+offset. Writers that embed the JPEG APP1 prefix instead are tolerated.
func heicExif(p []byte) []byte {
	if len(p) > 4 {
		off := int64(binary.BigEndian.Uint32(p))
		for _, start := range [2]int64{4 + off, off} {
			if start >= 0 && start+8 <= int64(len(p)) && isTIFFHeader(p[start:]) {
				return p[start:]
			}
		}
	}
	if bytes.HasPrefix(p, exifAPP1) {
		if tiff := p[len(exifAPP1):]; isTIFFHeader(tiff) {
			return tiff
		}
	}
	return nil
}

func isTIFFHeader(p []byte) bool {
	return len(p) >= 4 && (string(p[:4]) == "II*\x00" || string(p[:4]) == "MM\x00*")
}

// appleMakerNoteIFD reads the layout iPhones actually write: a fixed 26-byte
// header, then the IFD, with values addressed from the start of the note. The
// header holds the byte order at 12 but no TIFF magic, which is why newTIFF
// rejects it; the tags are ordinary TIFF entries after that.
func appleMakerNoteIFD(note []byte) string {
	const header = 26
	if len(note) < header+2 {
		return ""
	}
	var bo binary.ByteOrder
	switch string(note[12:14]) {
	case "MM":
		bo = binary.BigEndian
	case "II":
		bo = binary.LittleEndian
	default:
		return ""
	}
	n := int(bo.Uint16(note[header:]))
	if n == 0 || n > maxInfoEntries || header+2+n*12 > len(note) {
		return ""
	}
	for i := range n {
		p := header + 2 + i*12
		if bo.Uint16(note[p:]) != 0x0011 {
			continue
		}
		if bo.Uint16(note[p+2:]) != 2 { // ASCII
			return ""
		}
		count := int64(bo.Uint32(note[p+4:]))
		off := int64(bo.Uint32(note[p+8:]))
		if count == 0 || count > maxIDBytes || off < 0 || off+count > int64(len(note)) {
			return ""
		}
		return clampID(string(bytes.TrimRight(note[off:off+count], "\x00")))
	}
	return ""
}

// tiff is a byte order view of one TIFF block. Every offset is validated
// against the block before it is followed, so a MakerNote with a hostile IFD
// cannot read outside its own bytes.
type tiff struct {
	p  []byte
	bo binary.ByteOrder
}

func newTIFF(p []byte) (tiff, bool) {
	if len(p) < 8 {
		return tiff{}, false
	}
	var bo binary.ByteOrder
	switch string(p[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return tiff{}, false
	}
	if bo.Uint16(p[2:]) != 42 {
		return tiff{}, false
	}
	return tiff{p: p, bo: bo}, true
}

type tiffEntry struct {
	tag   uint16
	typ   uint16
	count uint32
	val   [4]byte
}

func (t tiff) ifd(off int64) ([]tiffEntry, bool) {
	if off < 0 || off+2 > int64(len(t.p)) {
		return nil, false
	}
	n := int(t.bo.Uint16(t.p[off:]))
	if n == 0 || n > 256 || off+2+int64(n)*12 > int64(len(t.p)) {
		return nil, false
	}
	entries := make([]tiffEntry, n)
	for i := range entries {
		b := t.p[off+2+int64(i)*12:]
		entries[i] = tiffEntry{
			tag:   t.bo.Uint16(b),
			typ:   t.bo.Uint16(b[2:]),
			count: t.bo.Uint32(b[4:]),
		}
		copy(entries[i].val[:], b[8:12])
	}
	return entries, true
}

func typeSize(typ uint16) int {
	switch typ {
	case 1, 2, 6, 7: // BYTE, ASCII, SBYTE, UNDEFINED
		return 1
	case 3, 8: // SHORT, SSHORT
		return 2
	case 4, 9, 11: // LONG, SLONG, FLOAT
		return 4
	case 5, 10, 12: // RATIONAL, SRATIONAL, DOUBLE
		return 8
	}
	return 0
}

// value returns the bytes an entry points at. Up to four bytes live in the
// entry itself; anything longer is an offset into the same TIFF block.
func (t tiff) value(e tiffEntry) ([]byte, bool) {
	return t.valueOf(e, maxIDBytes)
}

// valueOf reads an entry whose payload may be larger than an identifier, such
// as the MakerNote itself. The caller names the cap; value keeps the small one
// for everything that should be a string.
func (t tiff) valueOf(e tiffEntry, limit int64) ([]byte, bool) {
	size := int64(e.count) * int64(typeSize(e.typ))
	if size <= 0 || size > limit {
		return nil, false
	}
	if size <= 4 {
		return e.val[:size], true
	}
	off := int64(t.bo.Uint32(e.val[:]))
	if off < 0 || off+size > int64(len(t.p)) {
		return nil, false
	}
	return t.p[off : off+size], true
}

func findEntry(entries []tiffEntry, tag uint16) (tiffEntry, bool) {
	for _, e := range entries {
		if e.tag == tag {
			return e, true
		}
	}
	return tiffEntry{}, false
}

// tiffPairID reads IFD0 → Exif IFD (0x8769) → MakerNote (0x927C) → Apple's
// identifier tag (0x0011), which is the layout Apple and every camera that
// copies its Exif writes.
func tiffPairID(tiffBytes []byte) string {
	t, ok := newTIFF(tiffBytes)
	if !ok {
		return ""
	}
	ifd0, ok := t.ifd(int64(t.bo.Uint32(t.p[4:])))
	if !ok {
		return ""
	}
	exifPtr, ok := findEntry(ifd0, 0x8769)
	if !ok {
		return ""
	}
	exifIFD, ok := t.ifd(int64(t.bo.Uint32(exifPtr.val[:])))
	if !ok {
		return ""
	}
	noteEntry, ok := findEntry(exifIFD, 0x927C)
	if !ok {
		return ""
	}
	note, ok := t.valueOf(noteEntry, maxMakerNoteBytes)
	if !ok {
		return ""
	}
	return appleMakerNoteID(note)
}

// appleMakerNoteID reads the identifier out of a MakerNote. The block starts
// with a fixed signature; the TIFF header that follows it is normally at the
// signature's end, but a few writers pad it, so a short search is used.
func appleMakerNoteID(note []byte) string {
	const signature = "Apple iOS\x00"
	if !bytes.HasPrefix(note, []byte(signature)) {
		return ""
	}
	if id := appleMakerNoteIFD(note); id != "" {
		return id
	}
	rest := note[len(signature):]
	for start := 0; start < len(rest) && start < 16; start++ {
		t, ok := newTIFF(rest[start:])
		if !ok {
			continue
		}
		entries, ok := t.ifd(int64(t.bo.Uint32(t.p[4:])))
		if !ok {
			continue
		}
		e, ok := findEntry(entries, 0x0011)
		if !ok {
			continue
		}
		if v, ok := t.value(e); ok {
			return clampID(string(bytes.TrimRight(v, "\x00")))
		}
	}
	return ""
}
