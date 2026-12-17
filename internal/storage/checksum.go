package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
)

// checksumReader hashes what a provider reads through it. Put requires one
// full read, so a non-seekable body is hashed exactly once.
type checksumReader struct {
	r io.Reader
	h hash.Hash
}

func (r *checksumReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 {
		_, _ = r.h.Write(p[:n])
	}
	return n, err
}

// checksumSeeker keeps the Seeker of a seekable body, so providers that stream
// it directly (S3) still avoid a spool. A seek starts a new logical pass: the
// digest always describes the bytes read since the last seek, which is the
// pass a client signs and sends.
type checksumSeeker struct {
	checksumReader
}

func (r *checksumSeeker) Seek(offset int64, whence int) (int64, error) {
	pos, err := r.r.(io.Seeker).Seek(offset, whence)
	if err == nil {
		r.h.Reset()
	}
	return pos, err
}

// newChecksumReader returns the body a provider should read plus the hash the
// manager reports afterwards.
func newChecksumReader(r io.Reader) (io.Reader, hash.Hash) {
	h := sha256.New()
	base := checksumReader{r: r, h: h}
	if _, ok := r.(io.Seeker); ok {
		return &checksumSeeker{checksumReader: base}, h
	}
	return &base, h
}

func formatChecksum(h hash.Hash) string {
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}
