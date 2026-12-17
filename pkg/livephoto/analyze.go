package livephoto

import (
	"errors"
	"fmt"
)

var (
	// ErrNotLivePhoto reports sources that were read but hold no Live Photo
	// this package can extract.
	ErrNotLivePhoto = errors.New("livephoto: not a live photo")

	// ErrSourceCount reports a source count the family does not accept. It is
	// returned before a single byte is read.
	ErrSourceCount = errors.New("livephoto: wrong number of sources")

	// ErrUnsupportedFamily reports a family that is neither single nor pair.
	ErrUnsupportedFamily = errors.New("livephoto: unsupported family")

	// ErrNoVideo reports a single-shape file whose bytes hold no clip.
	ErrNoVideo = fmt.Errorf("%w: no embedded video", ErrNotLivePhoto)

	// ErrWrongKind reports pair sources that are not one still and one movie,
	// or a still that carries a clip of its own.
	ErrWrongKind = fmt.Errorf("%w: not one still and one movie", ErrNotLivePhoto)

	// ErrIdentifierMissing reports a pair half without the content identifier
	// that proves the two belong together.
	ErrIdentifierMissing = fmt.Errorf("%w: content identifier missing", ErrNotLivePhoto)

	// ErrIdentifierMismatch reports two halves whose identifiers differ.
	ErrIdentifierMismatch = fmt.Errorf("%w: content identifiers differ", ErrNotLivePhoto)
)

// Analyze reads exactly one file in the single shape or exactly two in the
// pair shape, and reports what each file contributes and where the clip is.
// The number of sources is part of the contract: a wrong count is rejected
// with ErrSourceCount before any byte is read, never reinterpreted as the
// other shape.
//
// Every source must expose the bytes in [0, Size) at their absolute offsets and
// Size must be the file's true length; both are what os.File and the multipart
// part of an upload already provide. Analyze reads at most maxDirectedBytes per
// file at known offsets, plus at most maxScanBytes per file of block scanning
// when the vendor stored no usable length. It never reads concurrently, never
// mutates its input, and may be called from several goroutines at once.
//
// A source that is not a Live Photo yields ErrNotLivePhoto and the zero Result.
// A nil ReaderAt is reported the same way. A ReaderAt whose concrete value is
// nil (a typed nil) cannot be detected and will panic inside ReadAt, like any
// other Go interface holding a nil pointer.
func Analyze(family Family, sources ...Source) (Result, error) {
	switch family {
	case FamilySingle:
		if len(sources) != 1 {
			return Result{}, fmt.Errorf("%w: single needs 1 source, got %d", ErrSourceCount, len(sources))
		}
		return analyzeAndroid(sources[0])
	case FamilyPair:
		if len(sources) != 2 {
			return Result{}, fmt.Errorf("%w: pair needs 2 sources, got %d", ErrSourceCount, len(sources))
		}
		return analyzePair(sources)
	}
	return Result{}, fmt.Errorf("%w: %q", ErrUnsupportedFamily, family)
}
