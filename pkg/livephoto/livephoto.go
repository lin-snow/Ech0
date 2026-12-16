// Package livephoto extracts a Live Photo: the still and the video that
// belong together.
//
// Two shapes are supported. Single is one Android file: the JPEG, HEIC or AVIF
// the camera wrote, followed by an MP4 clip, and the clip is a window inside
// it. Pair is Apple's two files: a still (JPEG or HEIC) and a MOV that carry
// the same ContentIdentifier, which is what proves they belong together. A
// movie without that key is an ordinary recording, and a still whose
// identifier the movie does not repeat is rejected.
//
// Family is what the caller declares, not what the bytes say: it selects the
// shape and the number of sources, and Analyze reports false when the bytes do
// not fit it. A wrong count is an error returned before any byte is read.
// There is no fallback to the other shape. Result.Family echoes the
// declaration; it is not guessed from the file.
//
// The package is stateless: every call allocates its own buffers, holds no
// locks, and may run concurrently. It depends only on the standard library. It
// does not copy, transcode or store anything; it reports offsets and lengths,
// and the caller reads them with io.NewSectionReader.
//
// Detection reports errors, never panics. A file that is not a Live Photo, a
// vendor this package does not know, and a truncated or hostile file all return
// ErrNotLivePhoto, because every caller answers all three the same way: serve
// the still. A wrong source count is ErrSourceCount, and an unknown family is
// ErrUnsupportedFamily; both are caller mistakes, reported before detection.
package livephoto

import (
	"bytes"
	"io"
	"os"
)

// Family is the shape the caller asks Analyze to read. It names the container
// layout, not the vendor: the single shape is how Android writes it, the pair
// shape is how Apple writes it.
type Family string

const (
	// FamilySingle is one file that carries its clip.
	FamilySingle Family = "single"
	// FamilyPair is a still and a MOV, matched by the caller (one capture,
	// one upload group) and verified by their shared ContentIdentifier.
	FamilyPair Family = "pair"
)

// Role names what one input file is in the result.
type Role string

const (
	// RoleMotion is the single file of the single shape: the still and the
	// clip live in it.
	RoleMotion Role = "motion"
	// RoleStill is the image half of a pair.
	RoleStill Role = "still"
	// RoleVideo is the movie half of a pair. The whole file is the clip, so
	// its Motion stays zero; consumers must branch on Role, never on
	// VideoLength, to tell whether a file carries a clip.
	RoleVideo Role = "video"
)

// Motion is the clip inside one file. Both VideoOffset and VideoLength are
// zero when the file carries no clip of its own.
type Motion struct {
	// VideoOffset is the absolute offset of the clip in the file.
	VideoOffset int64
	// VideoLength is the length of the clip in bytes. VideoOffset +
	// VideoLength never exceeds the file size. For RoleMotion it is also the
	// end of the still: [0, VideoOffset) is the image the camera wrote.
	VideoLength int64
	// TimestampUS is where the still frame sits inside the clip, in
	// microseconds. It is read from Android XMP only; Apple stores it in a
	// timed metadata track this package does not parse.
	TimestampUS int64
	// HasTimestamp reports whether the camera wrote one. Zero is a legal
	// timestamp (the first frame), so it cannot double as absent.
	HasTimestamp bool
}

// FileResult is one input file and what it is.
type FileResult struct {
	// Role is what the file is: the still, the movie, or both in one.
	Role Role
	// Motion is the clip the file carries. It is zero when the whole file is
	// the asset, which is the case for both halves of an Apple pair.
	Motion Motion
	// PairID is the ContentIdentifier both halves of an Apple pair carry. It
	// is reported only for a pair that passed verification: two halves that
	// disagree are rejected whole.
	PairID string
}

// Result is what Analyze found. Files follows the input order; for the pair
// shape the roles are read from the bytes, so the still may come second.
type Result struct {
	Family Family
	Files  []FileResult
}

// Source is one file handed to Analyze. Size must be the file's true length;
// it is what makes every offset check exact, and it is never guessed.
type Source struct {
	R    io.ReaderAt
	Size int64
}

// File adapts an open file. Analyze never closes it; the caller owns it.
func File(f *os.File) (Source, error) {
	info, err := f.Stat()
	if err != nil {
		return Source{}, err
	}
	return Source{R: f, Size: info.Size()}, nil
}

// Bytes adapts an in-memory file.
func Bytes(b []byte) Source {
	return Source{R: bytes.NewReader(b), Size: int64(len(b))}
}
