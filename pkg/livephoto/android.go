package livephoto

type container int

const (
	containerUnknown container = iota
	containerJPEG
	containerISOBMFF
)

// sniff names the container from the first bytes and, for an ISO base media
// file, its major brand. The brand decides whether the file is a movie or an
// image container; the extension never does.
func sniff(head []byte) (container, string) {
	if len(head) >= 3 && head[0] == 0xff && head[1] == jpegSOI && head[2] == 0xff {
		return containerJPEG, ""
	}
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		return containerISOBMFF, string(head[8:12])
	}
	// QuickTime movies from a camera carry no ftyp at all: the chain opens
	// with wide, or straight with moov or mdat. The brand is unknown, and an
	// unknown brand is never treated as an image container.
	if len(head) >= 8 {
		switch string(head[4:8]) {
		case "wide", "moov", "mdat", "free", "skip":
			return containerISOBMFF, ""
		}
	}
	return containerUnknown, ""
}

func analyzeAndroid(source Source) (Result, error) {
	s, ok := newSrc(source.R, source.Size)
	if !ok {
		return Result{}, ErrNoVideo
	}
	head, ok := s.head()
	if !ok {
		return Result{}, ErrNoVideo
	}
	var m Motion
	switch kind, brand := sniff(head); kind {
	case containerJPEG:
		m, ok = androidJPEG(s, head)
	case containerISOBMFF:
		if brand == "" || isVideoBrand(brand) {
			// A bare movie carries no still, so it is not a single-file
			// Live Photo however it was named.
			return Result{}, ErrNoVideo
		}
		m, ok = androidHEIF(s, head)
	case containerUnknown:
		return Result{}, ErrNoVideo
	}
	if !ok {
		return Result{}, ErrNoVideo
	}
	return Result{
		Family: FamilySingle,
		Files:  []FileResult{{Role: RoleMotion, Motion: m}},
	}, nil
}

// androidJPEG resolves the JPEG vendors in order of evidence quality: a
// declared directory first (it names every item), then the trailer-length
// tags, then Samsung's SEF segment, and only when nothing was declared at all,
// a search for the video's own ftyp.
func androidJPEG(s *src, head []byte) (Motion, bool) {
	tail := s.tail(head)
	end := s.size
	if hasLIVETail(tail) {
		end -= huaweiTailBytes
	}
	x := parseXMP(jpegXMP(head))
	if x.motionVeto() {
		return Motion{}, false
	}
	// A directory that names its video but does not put it last is not the
	// Motion Photo 1.0 layout; the bytes after it cannot be trusted as a clip.
	if x.hasMotionItem() && !x.motionItemValid() {
		return Motion{}, false
	}
	cands := googleCandidates(x, end)
	if c, ok := sefTrailerWindow(s, tail); ok {
		cands = append(cands, c)
	}
	cands = append(cands, oplusCandidates(x, end)...)
	cands = append(cands, legacyCandidates(x, end)...)
	if m, ok := firstVideo(s, cands, end, x); ok {
		return m, true
	}

	// Samsung puts the clip megabytes before EOF, so it costs a bounded scan.
	// The footer gate keeps that scan off every other JPEG.
	if m, ok := samsungMotion(s, end, tail, x); ok {
		return m, true
	}

	// A declared length that does not verify means the file is truncated or
	// the declaration is wrong. Searching then would report a short window as
	// if the upload were complete, so the search only runs when nothing was
	// declared.
	if len(cands) > 0 {
		return Motion{}, false
	}
	return searchMotion(s, end, x)
}

// androidHEIF resolves HEIC and AVIF. Offsets there are absolute item extents,
// so no cumulative arithmetic is needed; the mpvd box is Samsung's container
// and is tried after the item table.
func androidHEIF(s *src, head []byte) (Motion, bool) {
	top := scanTopLevel(s)
	var (
		infos   map[uint32]itemInfo
		extents map[uint32]extent
	)
	if top.metaOK {
		infos, extents = parseMeta(s, top.meta)
	}
	var x xmpFacts
	if off, length, ok := pickItem(infos, extents, isXMPType); ok {
		if packet, ok := s.at(off, min(length, maxItemBytes)); ok {
			x = parseXMP(packet)
		}
	}
	if x.motionVeto() {
		return Motion{}, false
	}

	var cands []candidate
	if c, ok := sefTrailerWindow(s, s.tail(head)); ok {
		cands = append(cands, c)
	}
	// Motion Photo 1.0 keeps the whole clip in the mpvd box, so it is the
	// standard source; item extents and the directory are vendor fallbacks.
	if top.mpvdOK {
		if c, ok := mpvdWindow(s, top.mpvd); ok {
			cands = append(cands, c)
		}
	}
	if off, length, ok := pickItem(infos, extents, isVideoItem); ok {
		cands = append(cands, candidate{off, length})
	}
	cands = append(cands, googleCandidates(x, s.size)...)
	return firstVideo(s, cands, s.size, x)
}
