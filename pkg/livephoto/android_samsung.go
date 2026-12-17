package livephoto

import (
	"bytes"
	"encoding/binary"
)

// Samsung writes the motion video in two places: inside a JPEG as an SEF tag,
// and inside a HEIC as the mpvd box.
const (
	// The SEF tag is a 24-byte header (4-byte tag id, 4-byte total length,
	// 16-byte tag name) followed by the video and, after it, further tags.
	sefHeaderBytes = 24
	sefNameOffset  = 8 // the name sits after the id and the length
	sefMaxTagBytes = 64 << 20

	// The SEF directory that ends a file registers the motion video as entry
	// type 0x0a30, with a name-carrying header in front of the video box.
	sefVideoType       = 0x0a30
	sefTrailerMaxBytes = 0x10000
)

// sefCandidates proposes the video window of a Samsung JPEG.
//
// The header is found by scanning backwards for the MotionPhoto_Data name: the
// video in front of the footer can be megabytes away from EOF (the S24 FE class
// puts it at 1.9 MB of 6.2 MB), so a fixed tail read cannot see it. The scan is
// bounded by maxScanBytes and only runs when the tail carries the SEF footer
// that identifies the format.
func sefCandidates(s *src, end int64, tail []byte) []candidate {
	if !bytes.Contains(tail, []byte("SEFH")) {
		return nil
	}
	var out []candidate
	s.scan(0, end, []byte("MotionPhoto_Data"), true, func(pos int64) bool {
		tag := pos - sefNameOffset
		if tag < 0 {
			return false
		}
		header, ok := s.at(tag, sefHeaderBytes)
		if !ok {
			return false
		}
		declared := int64(binary.BigEndian.Uint32(header[4:]))
		if declared <= sefHeaderBytes || declared > sefMaxTagBytes {
			return false
		}
		off := tag + sefHeaderBytes
		// The length counts the whole tag in Samsung's writer; at least one
		// other writer counts the body alone. Propose both and let MP4
		// verification pick the reading that is self-consistent.
		out = append(out,
			candidate{off, declared - sefHeaderBytes},
			candidate{off, declared})
		return true
	})
	return out
}

// sefTrailerWindow locates the clip Samsung appends behind an SEF directory.
// The directory ends the file: a payload of "SEFH", a version, a count and
// 12-byte entries, closed by a little-endian length and "SEFT". Entry type
// 0x0a30 names the motion video; its data is a name length, a name and then
// the video box itself, which is where the returned window starts.
func sefTrailerWindow(s *src, tail []byte) (candidate, bool) {
	if len(tail) < 8 {
		return candidate{}, false
	}
	end := len(tail)
	if string(tail[end-4:]) != "SEFT" {
		return candidate{}, false
	}
	dirLen := int64(binary.LittleEndian.Uint32(tail[end-8 : end-4]))
	if dirLen < 12 || dirLen >= sefTrailerMaxBytes || dirLen > s.size-8 {
		return candidate{}, false
	}
	dirPos := s.size - 8 - dirLen
	payload, ok := s.at(dirPos, dirLen)
	if !ok || string(payload[:4]) != "SEFH" {
		return candidate{}, false
	}
	count := int64(binary.LittleEndian.Uint32(payload[8:12]))
	if count <= 0 || 12+12*count > dirLen {
		return candidate{}, false
	}
	for i := range count {
		entry := payload[12+12*i:]
		if binary.LittleEndian.Uint16(entry[2:4]) != sefVideoType {
			continue
		}
		noff := int64(binary.LittleEndian.Uint32(entry[4:8]))
		size := int64(binary.LittleEndian.Uint32(entry[8:12]))
		if noff <= 0 || size < 8 || size > noff {
			return candidate{}, false
		}
		block := dirPos - noff
		header, ok := s.at(block, 8)
		if !ok {
			return candidate{}, false
		}
		nameLen := int64(binary.LittleEndian.Uint32(header[4:8]))
		if nameLen > size-8 {
			return candidate{}, false
		}
		off, length := block+8+nameLen, size-8-nameLen
		return candidate{off, length}, length > 0
	}
	return candidate{}, false
}

// mpvdWindow finds the clip inside Samsung's mpvd box: the video comes first,
// then the sefd box and the footer tags. The box therefore spans more than the
// clip, and its end cannot be used as the video end; the clip is found by
// walking the boxes from the payload start and stopping at the first non-video
// box.
func mpvdWindow(s *src, b box) (candidate, bool) {
	start, end := b.data()
	if end <= start {
		return candidate{}, false
	}
	off, ok := findFTYP(s, start, end)
	if !ok {
		return candidate{}, false
	}
	length := mp4Length(s, off, end)
	if length <= 0 {
		return candidate{}, false
	}
	return candidate{off, length}, true
}

func samsungMotion(s *src, end int64, tail []byte, x xmpFacts) (Motion, bool) {
	sef := sefCandidates(s, end, tail)
	if len(sef) == 0 {
		return Motion{}, false
	}
	return firstVideo(s, sef, end, x)
}
