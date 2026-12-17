package storage

import (
	"io"
	"time"
)

// Key is one provider's opaque object key. Pair it with a StorageID to
// address an object; a StorageKey stored on a File is this value, without
// any mount prefix.
type Key string

// Range is a byte interval; Offset counts from 0. Length 0 means "through
// EOF". Zero-byte reads do not exist: Length < 0 or Offset < 0 is
// ErrInvalidRange; Offset >= Size is ErrRangeNotSatisfiable.
type Range struct{ Offset, Length int64 }

// Put is one write. The provider assigns the key; it is not an input.
type Put struct {
	StorageID   string // target storage
	Size        int64  // -1 = unknown (streaming)
	ContentType string
	Body        io.Reader
}

type ObjectInfo struct {
	Key      Key
	Size     int64
	Checksum string // "<algorithm>:<hex>" of the bytes; set by Writer, empty on reads
	ModTime  time.Time
}

// Object is a Get result: bytes or URL, never both.
type Object struct {
	ObjectInfo
	ContentType string
	Body        io.ReadCloser // non-nil for a streamed read
	URL         string        // non-empty for a linked read; then Body == nil
	Range       *Range        // backfilled when the request was ranged
}
