package livephoto

import "io"

// Read budgets. A directed read is one the parser asks for at an offset it
// already trusts; a scan read is a block walked by the search. They are counted
// apart so a scan can never starve the verification that follows it, and every
// read in the package passes through one of the two.
const (
	maxHeadBytes     = 256 << 10 // XMP and the HEIC meta box
	minFileBytes     = 12        // SOI or ftyp; nothing smaller can be a photo
	maxTailBytes     = 64 << 10  // SEF footer, LIVE_ trailer
	maxDirectedBytes = 768 << 10 // head + trailer + meta + packet, with slack
	maxScanBytes     = 64 << 20  // the whole-file cap of the reverse search
	scanBlockBytes   = 1 << 20
	scanOverlapBytes = 32
	scanStep         = 1 // a marker sits at an arbitrary offset; a step must not skip one
)

// src is the only reader the parsers see. It enforces the file bounds and both
// budgets, so no parser can read outside the file or run unbounded even when a
// size field in the input is hostile.
type src struct {
	ra       io.ReaderAt
	size     int64
	directed int64
	scanned  int64
}

func newSrc(ra io.ReaderAt, size int64) (*src, bool) {
	if ra == nil || size < minFileBytes {
		return nil, false
	}
	return &src{ra: ra, size: size}, true
}

// readWithin is the single read primitive. A short read is a failure even when
// the ReaderAt reports success, and the arithmetic is subtraction only, so a
// hostile size cannot make off+n wrap.
func (s *src) readWithin(p []byte, off int64, used *int64, limit int64) bool {
	n := int64(len(p))
	if off < 0 || off > s.size || n > s.size-off || *used+n > limit {
		return false
	}
	read, _ := s.ra.ReadAt(p, off)
	if int64(read) != n {
		return false
	}
	*used += n
	return true
}

func (s *src) atInto(p []byte, off int64) bool {
	return s.readWithin(p, off, &s.directed, maxDirectedBytes)
}

func (s *src) scanInto(p []byte, off int64) bool {
	return s.readWithin(p, off, &s.scanned, maxScanBytes)
}

func (s *src) at(off, n int64) ([]byte, bool) {
	if n <= 0 {
		return nil, false
	}
	p := make([]byte, n)
	if !s.atInto(p, off) {
		return nil, false
	}
	return p, true
}

// head returns the first window. It is the only whole-window allocation a
// detection always pays.
func (s *src) head() ([]byte, bool) {
	n := min(s.size, int64(maxHeadBytes))
	p := make([]byte, n)
	if !s.atInto(p, 0) {
		return nil, false
	}
	return p, true
}

// tail returns the last window. When head already reaches EOF it is sliced out
// of head instead of read twice, which is the common case for a small fixture
// and for a clip too short to matter.
func (s *src) tail(head []byte) []byte {
	n := min(s.size, int64(maxTailBytes))
	if int64(len(head)) == s.size {
		return head[len(head)-int(n):]
	}
	p, ok := s.at(s.size-n, n)
	if !ok {
		return nil
	}
	return p
}

// scan walks [from, to) in blocks, forward or backward, and calls match at each
// aligned occurrence of pat. match validates the candidate with its own bounded
// reads; the block bytes only keep the candidate count down. Walking stops when
// match says so, or when the scan budget is spent.
func (s *src) scan(from, to int64, pat []byte, backwards bool, match func(int64) bool) {
	if len(pat) == 0 || from < 0 || to > s.size || from+int64(len(pat)) > to {
		return
	}
	block := make([]byte, min(int64(scanBlockBytes), to-from))
	for {
		var start, end int64
		if backwards {
			end = to
			start = max(from, end-int64(len(block)))
		} else {
			start = from
			end = min(to, start+int64(len(block)))
		}
		n := end - start
		p := block[:n]
		if !s.scanInto(p, start) {
			return
		}
		if backwards {
			if s.matchBlock(p, start, pat, -scanStep, match) {
				return
			}
			if start == from {
				return
			}
			to = start + scanOverlapBytes
			continue
		}
		if s.matchBlock(p, start, pat, scanStep, match) {
			return
		}
		if end == to {
			return
		}
		from = end - scanOverlapBytes
	}
}

// matchBlock scans one block in direction step, at aligned absolute offsets.
func (s *src) matchBlock(p []byte, base int64, pat []byte, step int, match func(int64) bool) bool {
	i := 0
	if step < 0 {
		i = len(p) - len(pat)
	}
	if i < 0 {
		return false
	}
	// Align the first candidate on the file offset, not the block offset.
	if rem := int((base + int64(i)) % scanStep); rem != 0 {
		if step < 0 {
			i -= rem
		} else {
			i += scanStep - rem
		}
	}
	for ; i >= 0 && i+len(pat) <= len(p); i += step {
		if !equalAt(p, i, pat) {
			continue
		}
		if match(base + int64(i)) {
			return true
		}
	}
	return false
}

func equalAt(p []byte, i int, pat []byte) bool {
	if i < 0 || i+len(pat) > len(p) {
		return false
	}
	for j, c := range pat {
		if p[i+j] != c {
			return false
		}
	}
	return true
}
