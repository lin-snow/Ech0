package livephoto

// oplusCandidates is the OPPO, OnePlus and realme form: VideoLength is the clip
// length measured from EOF.
func oplusCandidates(x xmpFacts, end int64) []candidate {
	c, ok := fromEnd(end, x.videoLength)
	if !ok {
		return nil
	}
	return []candidate{c}
}
