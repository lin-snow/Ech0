package livephoto

// googleCandidates is the Motion Photo 1.0 (Android 16) directory form. The
// directory puts the MotionPhoto item last and its Length is the distance from
// the end of the frame, so the clip starts at end-length; the primary's own
// Length is expected to be zero and is never needed. Writers that leave no
// valid last item are not the standard shape, so no candidate is produced.
func googleCandidates(x xmpFacts, end int64) []candidate {
	it, ok := x.motionItem()
	if !ok {
		return nil
	}
	c, ok := fromEnd(end, it.length)
	if !ok {
		return nil
	}
	return []candidate{c}
}
