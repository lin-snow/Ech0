package livephoto

// candidate is a window a vendor parser proposed. Every candidate is verified
// against the bytes before it is reported, so a parser may propose a
// speculative window without risking a false positive.
type candidate struct {
	offset int64
	length int64
}

// fromEnd resolves the "length measured from the end of the file" form shared
// by the legacy MicroVideoOffset and the OPPO/vivo VideoLength tags.
func fromEnd(end, declared int64) (candidate, bool) {
	if declared <= 0 || declared > end {
		return candidate{}, false
	}
	return candidate{offset: end - declared, length: declared}, true
}

// firstVideo returns the first candidate that is inside the file and starts an
// MP4. The window is verified against its own end, not the file's, so a
// declared length that stops before moov is rejected instead of half reported.
func firstVideo(s *src, cands []candidate, end int64, x xmpFacts) (Motion, bool) {
	for _, c := range cands {
		if c.offset < 0 || c.offset > end || c.length < minFileBytes || c.length > end-c.offset {
			continue
		}
		// Motion Photo 1.0 requires a primary video track in the clip, so a
		// chain that only parses as boxes is not enough.
		if !validMovieIn(s, c.offset, c.offset+c.length) {
			continue
		}
		return Motion{
			VideoOffset:  c.offset,
			VideoLength:  c.length,
			TimestampUS:  x.presentationUS,
			HasTimestamp: x.hasPresentation,
		}, true
	}
	return Motion{}, false
}
