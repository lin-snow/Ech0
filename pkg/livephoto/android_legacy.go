package livephoto

// legacyCandidates is the MicroVideo form still written by Xiaomi, older
// Pixels and some OPPO builds: the offset is the clip length measured from EOF.
func legacyCandidates(x xmpFacts, end int64) []candidate {
	c, ok := fromEnd(end, x.microOffset)
	if !ok {
		return nil
	}
	return []candidate{c}
}

// searchMotion is the last resort for a file whose XMP claims a clip but
// declares no length (the S24 FE class): the ftyp sits at the clip's start,
// which can be megabytes from EOF.
func searchMotion(s *src, end int64, x xmpFacts) (Motion, bool) {
	if !x.declaresMotion() {
		return Motion{}, false
	}
	off, ok := findFTYP(s, 0, end)
	if !ok {
		return Motion{}, false
	}
	length := mp4Length(s, off, end)
	if length <= 0 {
		length = end - off
	}
	return firstVideo(s, []candidate{{off, length}}, end, x)
}
