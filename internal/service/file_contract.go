package service

import (
	"io"
	"time"
)

// UploadLimits are the resumable-session budgets. They are resolved from
// config once; the object cap lives on FileService because every managed
// write enforces it.
type UploadLimits struct {
	MaxChunkBytes        int64
	SessionTTL           time.Duration
	SessionsPerUser      int
	ReservedBytesPerUser int64
	ReservedBytesTotal   int64
}

// UploadInput stores one managed object. Size is the declared object size; the
// provider may report a different stored size after transfer.
type UploadInput struct {
	StorageID   string
	Name        string
	Size        int64
	ContentType string
	Body        io.Reader
}

// LinkInput stores a URL as a linked file. Nothing is fetched from the URL.
type LinkInput struct {
	URL         string
	Name        string
	ContentType string
}

// BeginUploadInput reserves an upload session. No File row exists until
// CompleteUpload succeeds.
type BeginUploadInput struct {
	StorageID   string
	Name        string
	Size        int64
	ContentType string
}

// UploadSession is the resumable upload state exposed to clients. Offset is
// the number of bytes appended so far; FileID is set once complete.
type UploadSession struct {
	ID        string
	Offset    int64
	Size      int64
	ChunkSize int64
	ExpiresAt time.Time
	FileID    string
}
