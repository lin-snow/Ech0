package livephoto

// analyzePair reads the Apple shape: one still and one movie that carry
// the same identifier. Analyze fixes the count at two; the bytes assign the
// roles, and the content identifier decides whether the halves belong together.
//
// The identifier is the one Apple writes into both halves: XMP
// ContentIdentifier in the still, com.apple.quicktime.content.identifier in
// the movie. Two halves with different identifiers are unrelated files, and a
// movie without the key is an ordinary recording; both are rejected.
// analyzePair reads the two-file form: one still and one MOV that carry
// the same identifier.
func analyzePair(sources []Source) (Result, error) {
	parts := make([]pairPart, 2)
	files := make([]FileResult, 2)
	for i, source := range sources {
		s, ok := newSrc(source.R, source.Size)
		if !ok {
			return Result{}, ErrNotLivePhoto
		}
		head, ok := s.head()
		if !ok {
			return Result{}, ErrNotLivePhoto
		}
		part, ok := probePair(s, head)
		if !ok {
			return Result{}, ErrWrongKind
		}
		parts[i], files[i] = part, FileResult{Role: part.role}
	}
	still, movie := -1, -1
	for i := range parts {
		switch parts[i].role {
		case RoleStill:
			still = i
		case RoleVideo:
			movie = i
		case RoleMotion:
			// A pair's halves are a still and a movie; a motion-only side
			// cannot complete the pair.
		}
	}
	if still < 0 || movie < 0 {
		return Result{}, ErrWrongKind
	}
	// A still that carries a clip of its own is ambiguous: it could be a
	// single-file Live Photo whose pair is a re-encoded copy.
	if parts[still].clip {
		return Result{}, ErrWrongKind
	}
	// An identifier is Apple's contract: both halves carry it and it must
	// agree. A missing identifier on either side is not a pair, however the
	// caller grouped the files.
	if parts[still].id == "" || parts[movie].id == "" {
		return Result{}, ErrIdentifierMissing
	}
	if parts[still].id != parts[movie].id {
		return Result{}, ErrIdentifierMismatch
	}
	files[still].Role, files[movie].Role = RoleStill, RoleVideo
	files[still].PairID, files[movie].PairID = parts[still].id, parts[movie].id
	return Result{Family: FamilyPair, Files: files}, nil
}

// pairPart is one side of a candidate pair.
type pairPart struct {
	role Role
	id   string // content identifier, empty when the file has none
	clip bool   // the still carries a clip of its own
}

// probePair classifies one file and reads its identifier. The brand decides
// image or movie; the identifier comes from the half the file actually is, so
// each side costs only the reads its own format needs.
func probePair(s *src, head []byte) (pairPart, bool) {
	kind, brand := sniff(head)
	if kind == containerISOBMFF && (brand == "" || isVideoBrand(brand)) {
		if !validMovie(s) {
			return pairPart{}, false
		}
		if id, ok := appleMovieID(s); ok && id != "" {
			return pairPart{role: RoleVideo, id: id}, true
		}
		return pairPart{}, false
	}
	if kind != containerJPEG && kind != containerISOBMFF {
		return pairPart{}, false
	}
	part, ok := probeAppleImage(s, head)
	if !ok {
		return pairPart{}, false
	}
	return part, true
}

// maxIDBytes bounds a content identifier. Apple's are UUIDs; anything longer is
// not one, and the cap keeps a hostile string out of memory and comparisons.
const maxIDBytes = 128

// maxMakerNoteBytes bounds the MakerNote an Exif IFD may point at. Apple's
// notes are a few kilobytes; the cap is the same order as the item cap.
const maxMakerNoteBytes = 64 << 10

func clampID(id string) string {
	if len(id) > maxIDBytes {
		return ""
	}
	return id
}
