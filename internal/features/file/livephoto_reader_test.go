package file

import (
	"bytes"
	"io"
	"testing"
)

// TestObjectReaderStraddlingWindow reads the last 64 KiB of a file whose
// aligned 256 KiB block ends inside the request. The block cache used to slice
// past its own end there, which panicked the live photo endpoint.
func TestObjectReaderStraddlingWindow(t *testing.T) {
	data := make([]byte, 6_290_246)
	for i := range data {
		data[i] = byte(i * 31)
	}
	r := &objectReader{
		size: int64(len(data)),
		open: func(off, n int64) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(data[off : off+n])), nil
		},
	}

	off := int64(5_995_939) // 228771 into a 256 KiB block: the read crosses its end
	p := make([]byte, 65536)
	n, err := r.ReadAt(p, off)
	if err != nil {
		t.Fatalf("ReadAt(%d): %v", off, err)
	}
	if n != len(p) {
		t.Fatalf("read %d bytes, want %d", n, len(p))
	}
	if !bytes.Equal(p, data[off:off+int64(len(p))]) {
		t.Fatal("returned bytes differ from the file")
	}
}
