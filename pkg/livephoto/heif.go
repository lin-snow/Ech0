package livephoto

import (
	"encoding/binary"
	"math"
	"strings"
)

// itemInfo is one entry of the HEIF item information box.
type itemInfo struct {
	id    uint32
	typ   [4]byte
	ctype string // MIME content type, when typ is "mime"
}

// extent is one item's file window. Multiple extents are folded into one only
// when they are contiguous, so a fragmented item is never reported as a single
// range that would read the wrong bytes.
type extent struct {
	off    int64
	length int64
}

const maxInfoEntries = 64

type topLevel struct {
	meta, mpvd     box
	metaOK, mpvdOK bool
}

// scanTopLevel finds the two boxes the HEIF path needs. Every other box is
// jumped over by its declared size, so an image mdat of several megabytes costs
// one header read.
func scanTopLevel(s *src) topLevel {
	var top topLevel
	forEachBox(s, 0, s.size, func(b box) bool {
		switch {
		case b.is("meta") && !top.metaOK:
			top.meta, top.metaOK = b, true
		case b.is("mpvd") && !top.mpvdOK:
			top.mpvd, top.mpvdOK = b, true
		}
		return !top.metaOK || !top.mpvdOK
	})
	return top
}

// parseMeta reads the item table out of the meta box. Only iinf and iloc are
// used; pitm, iprp and the image properties are irrelevant to locating an item.
func parseMeta(s *src, meta box) (map[uint32]itemInfo, map[uint32]extent) {
	start, end := meta.data()
	if end-start < 4 {
		return nil, nil
	}
	var iinfBox, ilocBox box
	var okInfo, okLoc bool
	forEachBox(s, start+4, end, func(b box) bool {
		switch {
		case b.is("iinf") && !okInfo:
			iinfBox, okInfo = b, true
		case b.is("iloc") && !okLoc:
			ilocBox, okLoc = b, true
		}
		return true
	})
	var infos map[uint32]itemInfo
	var extents map[uint32]extent
	if okInfo {
		infos = parseIINF(s, iinfBox)
	}
	if okLoc {
		extents = parseILOC(s, ilocBox)
	}
	return infos, extents
}

func parseIINF(s *src, b box) map[uint32]itemInfo {
	start, end := b.data()
	p, ok := s.at(start, min(end-start, maxMetaBytes))
	if !ok || len(p) < 6 {
		return nil
	}
	ver := p[0]
	off := 4
	var count int
	switch ver {
	case 0:
		if off+2 > len(p) {
			return nil
		}
		count = int(binary.BigEndian.Uint16(p[off:]))
		off += 2
	case 1:
		if off+4 > len(p) {
			return nil
		}
		count = int(binary.BigEndian.Uint32(p[off:]))
		off += 4
	default:
		return nil
	}
	infos := make(map[uint32]itemInfo, min(count, 8))
	for range min(count, maxInfoEntries) {
		if off+minBoxBytes > len(p) {
			return infos
		}
		size := int(binary.BigEndian.Uint32(p[off:]))
		if size < minBoxBytes || size > len(p)-off {
			return infos
		}
		if info, ok := parseINFE(p[off : off+size]); ok {
			infos[info.id] = info
		}
		off += size
	}
	return infos
}

// parseINFE reads an item info entry. Versions 0 and 1 carry no item type, only
// a content type; versions 2 and 3 add the 4CC type that tells mime items what
// their content type means.
func parseINFE(p []byte) (itemInfo, bool) {
	if len(p) < minBoxBytes+4 || string(p[4:8]) != "infe" {
		return itemInfo{}, false
	}
	body := p[minBoxBytes:]
	ver := body[0]
	rest := body[4:]
	switch ver {
	case 0, 1:
		if len(rest) < 4 {
			return itemInfo{}, false
		}
		info := itemInfo{id: uint32(binary.BigEndian.Uint16(rest))}
		_, afterName, ok := cstring(rest[4:])
		if !ok {
			return itemInfo{}, false
		}
		ctype, _, ok := cstring(afterName)
		if !ok {
			return info, true
		}
		info.ctype = ctype
		return info, true
	case 2, 3:
		idSize := 2
		if ver == 3 {
			idSize = 4
		}
		// item_ID, then a 16-bit protection index, then the type: the
		// protection index is the same width in every version.
		if len(rest) < idSize+6 {
			return itemInfo{}, false
		}
		var id uint32
		if idSize == 4 {
			id = binary.BigEndian.Uint32(rest)
		} else {
			id = uint32(binary.BigEndian.Uint16(rest))
		}
		info := itemInfo{id: id}
		copy(info.typ[:], rest[idSize+2:idSize+6])
		_, afterName, ok := cstring(rest[idSize+6:])
		if !ok {
			return info, true
		}
		if info.isMime() {
			ctype, _, ok := cstring(afterName)
			if ok {
				info.ctype = ctype
			}
		}
		return info, true
	}
	return itemInfo{}, false
}

func (i itemInfo) isMime() bool {
	return i.typ == [4]byte{'m', 'i', 'm', 'e'}
}

func cstring(p []byte) (string, []byte, bool) {
	i := indexByte(p, 0)
	if i < 0 || i > maxXMPValueBytes {
		return "", nil, false
	}
	return string(p[:i]), p[i+1:], true
}

func indexByte(p []byte, c byte) int {
	for i := range p {
		if p[i] == c {
			return i
		}
	}
	return -1
}

// parseILOC reads the item location box. construction_method 0 (a file offset)
// is the only form a still can use; the other methods address data through
// idat or another item and are skipped rather than guessed at.
func parseILOC(s *src, b box) map[uint32]extent {
	start, end := b.data()
	p, ok := s.at(start, min(end-start, maxMetaBytes))
	if !ok || len(p) < 8 {
		return nil
	}
	ver := p[0]
	off := 4
	offSize := int(p[off] >> 4)
	lenSize := int(p[off] & 0x0f)
	baseSize := int(p[off+1] >> 4)
	indexSize := int(p[off+1] & 0x0f)
	off += 2
	if !validFieldSize(offSize) || !validFieldSize(lenSize) ||
		!validFieldSize(baseSize) || !validFieldSize(indexSize) {
		return nil
	}
	var count uint32
	if ver < 2 {
		if off+2 > len(p) {
			return nil
		}
		count = uint32(binary.BigEndian.Uint16(p[off:]))
		off += 2
	} else {
		if off+4 > len(p) {
			return nil
		}
		count = binary.BigEndian.Uint32(p[off:])
		off += 4
	}
	if count == 0 || count > maxInfoEntries {
		return nil
	}
	out := make(map[uint32]extent, count)
	for range count {
		var id uint32
		if ver < 2 {
			if off+2 > len(p) {
				return out
			}
			id = uint32(binary.BigEndian.Uint16(p[off:]))
			off += 2
		} else {
			if off+4 > len(p) {
				return out
			}
			id = binary.BigEndian.Uint32(p[off:])
			off += 4
		}
		method := uint16(0)
		if ver == 1 || ver == 2 {
			if off+2 > len(p) {
				return out
			}
			method = binary.BigEndian.Uint16(p[off:]) & 0x0f
			off += 2
		}
		if off+2 > len(p) {
			return out
		}
		dataRef := binary.BigEndian.Uint16(p[off:])
		off += 2
		base, ok := readN(p, &off, baseSize)
		if !ok || off+2 > len(p) {
			return out
		}
		extentCount := int(binary.BigEndian.Uint16(p[off:]))
		off += 2
		if extentCount == 0 || extentCount > maxInfoEntries {
			continue
		}
		var (
			first, total int64
			contiguous   = true
			valid        = true
		)
		for j := range extentCount {
			if (ver == 1 || ver == 2) && indexSize > 0 {
				off += indexSize // extent_index, meaningless for method 0
			}
			extOff, ok1 := readN(p, &off, offSize)
			extLen, ok2 := readN(p, &off, lenSize)
			if !ok1 || !ok2 {
				return out
			}
			abs, ok := addInt64(base, extOff)
			if !ok {
				valid = false
				break
			}
			if j == 0 {
				first = abs
			} else if abs != first+total {
				contiguous = false
			}
			if total > math.MaxInt64-extLen {
				valid = false
				break
			}
			total += extLen
		}
		// An entry that addresses idat or another item has no file window;
		// it is skipped, not fatal, so the entries after it still parse.
		if method != 0 || !valid || !contiguous || dataRef != 0 || total <= 0 {
			continue
		}
		out[id] = extent{off: first, length: total}
	}
	return out
}

func validFieldSize(n int) bool {
	switch n {
	case 0, 1, 2, 4, 8:
		return true
	}
	return false
}

func readN(p []byte, off *int, n int) (int64, bool) {
	if n == 0 {
		return 0, true
	}
	if *off < 0 || n > len(p)-*off {
		return 0, false
	}
	var v int64
	switch n {
	case 1:
		v = int64(p[*off])
	case 2:
		v = int64(binary.BigEndian.Uint16(p[*off:]))
	case 4:
		v = int64(binary.BigEndian.Uint32(p[*off:]))
	case 8:
		u := binary.BigEndian.Uint64(p[*off:])
		if u > math.MaxInt64 {
			return 0, false
		}
		v = int64(u)
	default:
		return 0, false
	}
	*off += n
	return v, true
}

func addInt64(a, b int64) (int64, bool) {
	if a < 0 || b < 0 || a > math.MaxInt64-b {
		return 0, false
	}
	return a + b, true
}

func pickItem(infos map[uint32]itemInfo, extents map[uint32]extent, want func(itemInfo) bool) (int64, int64, bool) {
	var (
		best   uint32
		picked extent
		found  bool
	)
	for id, info := range infos {
		if !want(info) {
			continue
		}
		ex, ok := extents[id]
		if !ok || ex.length <= 0 {
			continue
		}
		if !found || id < best {
			best, picked, found = id, ex, true
		}
	}
	return picked.off, picked.length, found
}

func isVideoType(info itemInfo) bool {
	return strings.HasPrefix(strings.ToLower(info.ctype), "video/")
}

// isVideoItem also accepts the coded video item types. A HEIC that carries a
// clip names the item hvc1 (or the codec's own 4CC) instead of declaring a
// mime type, and only some writers add the content type as well.
func isVideoItem(info itemInfo) bool {
	switch string(info.typ[:]) {
	case "hvc1", "hev1", "avc1", "avc3", "mp4v":
		return true
	}
	return isVideoType(info)
}

func isXMPType(info itemInfo) bool {
	ctype := strings.ToLower(info.ctype)
	return strings.Contains(ctype, "rdf+xml") || strings.Contains(ctype, "xmp")
}

// isExifType reports the item Apple stores the Exif block in. The 4CC is "Exif"
// in current writers; older ones declare it as a mime item.
func isExifType(info itemInfo) bool {
	if info.typ == [4]byte{'E', 'x', 'i', 'f'} {
		return true
	}
	return strings.Contains(strings.ToLower(info.ctype), "exif")
}
