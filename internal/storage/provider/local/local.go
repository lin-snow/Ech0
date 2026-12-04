// Package local stores bytes on the host filesystem.
package local

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"github.com/lin-snow/ech0/internal/storage"
)

const caps = storage.CapRead | storage.CapWrite | storage.CapDelete | storage.CapStat

const tmpName = ".tmp"

// FS is a directory tree. Keys fan out two hex levels (ab/cd/<opaque><ext>) so
// no leaf directory grows past a few hundred entries.
type FS struct {
	id   string
	root string
}

var (
	_ storage.FS      = (*FS)(nil)
	_ storage.Reader  = (*FS)(nil)
	_ storage.Writer  = (*FS)(nil)
	_ storage.Deleter = (*FS)(nil)
	_ storage.Statter = (*FS)(nil)
)

// Config is one mount.
type Config struct {
	ID   string // key prefix; must be unique and stable
	Root string // directory; created if missing
}

func New(cfg Config) (*FS, error) {
	if cfg.ID == "" || cfg.Root == "" {
		return nil, errors.New("local: id and root are required")
	}
	root, err := filepath.Abs(cfg.Root)
	if err != nil {
		return nil, fmt.Errorf("local: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(root, tmpName), 0o755); err != nil {
		return nil, fmt.Errorf("local: %w", err)
	}
	return &FS{id: cfg.ID, root: root}, nil
}

func (f *FS) Describe() storage.Descriptor {
	return storage.Descriptor{ID: f.id, Kind: storage.KindLocal, Caps: caps}
}

// Ready reports whether the root directory is still present. It is a cheap
// stat, not a write probe.
func (f *FS) Ready() bool {
	info, err := os.Stat(f.root)
	return err == nil && info.IsDir()
}

// Close is a no-op: nothing is buffered beyond the per-Put temp file.
func (f *FS) Close() error { return nil }

func (f *FS) Put(ctx context.Context, p storage.Put) (storage.ObjectInfo, error) {
	segment, err := newSegment(extension(p.ContentType))
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	dst, err := f.path(segment)
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return storage.ObjectInfo{}, fmt.Errorf("local: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Join(f.root, tmpName), "put-*")
	if err != nil {
		return storage.ObjectInfo{}, fmt.Errorf("local: %w", err)
	}
	written, copyErr := copyContext(ctx, tmp, p.Body)
	closeErr := tmp.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		_ = os.Remove(tmp.Name())
		return storage.ObjectInfo{}, fmt.Errorf("local: %w", err)
	}
	if p.Size >= 0 && written != p.Size {
		_ = os.Remove(tmp.Name())
		return storage.ObjectInfo{}, fmt.Errorf("local: wrote %d bytes, declared %d", written, p.Size)
	}
	// The rename is the publish point: a reader never sees half an object.
	if err := os.Rename(tmp.Name(), dst); err != nil {
		_ = os.Remove(tmp.Name())
		return storage.ObjectInfo{}, fmt.Errorf("local: %w", err)
	}
	return f.stat(segment)
}

func (f *FS) Get(ctx context.Context, segment string, rng *storage.Range) (*storage.Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := f.stat(segment)
	if err != nil {
		return nil, err
	}
	path, err := f.path(segment)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	obj := &storage.Object{
		ObjectInfo:  info,
		ContentType: mime.TypeByExtension(filepath.Ext(path)),
	}
	if rng == nil {
		obj.Body = file
		return obj, nil
	}

	switch {
	case rng.Offset < 0 || rng.Length < 0:
		_ = file.Close()
		return nil, fmt.Errorf("%w: offset %d length %d", storage.ErrInvalidRange, rng.Offset, rng.Length)
	case rng.Offset >= info.Size:
		_ = file.Close()
		return nil, fmt.Errorf("%w: offset %d size %d", storage.ErrRangeNotSatisfiable, rng.Offset, info.Size)
	}
	length := rng.Length
	if length == 0 || length > info.Size-rng.Offset {
		length = info.Size - rng.Offset
	}
	if _, err := file.Seek(rng.Offset, io.SeekStart); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("local: %w", err)
	}
	served := storage.Range{Offset: rng.Offset, Length: length}
	obj.Range = &served
	obj.Body = struct {
		io.Reader
		io.Closer
	}{io.LimitReader(file, length), file}
	return obj, nil
}

func (f *FS) Stat(ctx context.Context, segment string) (storage.ObjectInfo, error) {
	if err := ctx.Err(); err != nil {
		return storage.ObjectInfo{}, err
	}
	return f.stat(segment)
}

func (f *FS) Delete(ctx context.Context, segment string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := f.path(segment)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("local: %w", err)
	}
	return nil
}

func (f *FS) stat(segment string) (storage.ObjectInfo, error) {
	path, err := f.path(segment)
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	fi, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return storage.ObjectInfo{}, storage.ErrNotFound
		}
		return storage.ObjectInfo{}, fmt.Errorf("local: %w", err)
	}
	if fi.IsDir() {
		return storage.ObjectInfo{}, storage.ErrNotFound
	}
	return storage.ObjectInfo{
		Key:     storage.Key(segment),
		Size:    fi.Size(),
		ModTime: fi.ModTime(),
	}, nil
}

// path maps a key segment to a file below root and refuses anything that
// escapes it: segments come from our own rows, but a corrupt row must not read
// outside the mount.
func (f *FS) path(segment string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(segment))
	if segment == "" || clean == "." || filepath.IsAbs(clean) ||
		clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", storage.ErrInvalidKey
	}
	return filepath.Join(f.root, clean), nil
}

func newSegment(ext string) (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("local: %w", err)
	}
	name := hex.EncodeToString(raw[:])
	return name[:2] + "/" + name[2:4] + "/" + name + ext, nil
}

// extension picks the on-disk suffix from the declared content type. Unknown
// types get .bin; the bytes stay self-describing because the row stores the
// sniffed MIME type.
func extension(contentType string) string {
	if contentType == "" {
		return ".bin"
	}
	exts, err := mime.ExtensionsByType(contentType)
	if err != nil {
		return ".bin"
	}
	for _, ext := range exts {
		if ext != "" && !strings.ContainsAny(ext, `/\`) {
			return ext
		}
	}
	return ".bin"
}

func copyContext(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	buf := make([]byte, 32<<10)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			w, writeErr := dst.Write(buf[:n])
			written += int64(w)
			if writeErr != nil {
				return written, writeErr
			}
			if w != n {
				return written, io.ErrShortWrite
			}
		}
		if readErr == io.EOF {
			return written, nil
		}
		if readErr != nil {
			return written, readErr
		}
	}
}
