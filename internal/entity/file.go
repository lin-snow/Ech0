package entity

import (
	"fmt"
	"time"
)

// FileKind separates bytes we own from a URL we merely reference.
type FileKind string

const (
	FileKindManaged FileKind = "managed" // StorageID + StorageKey locate bytes
	FileKindLinked  FileKind = "linked"  // URL locates an upstream resource
)

// File is one stored object or one URL reference and its lifetime metadata.
// Read authority comes from the FileOwner relation, not from a visibility
// column.
type File struct {
	Mutable[FileID]

	UploaderID UserID    // zero only for legacy rows created before auth
	Owner      FileOwner // the row's single authorization parent

	Kind     FileKind
	Name     string // origin name, user-visible
	Alt      string // authored description for assistive technology; never a label
	MIMEType string
	Size     int64
	Checksum string // <algorithm>:<digest>; empty for linked files

	StorageID  string // managed: mount id
	StorageKey string // managed: object key
	URL        string // linked: absolute http(s) URL

	DeletingAt   *time.Time // non-nil = no new references
	PurgeAt      *time.Time // nil = retained; due = destroyable
	GCLeaseUntil *time.Time // sweep-private

	// Meta is display metadata from the uploader (or the server when the
	// uploader sent none). It is never nil-checked into a policy decision.
	Meta *FileMeta
}

func (f File) Validate() error {
	switch f.Kind {
	case FileKindManaged:
		if f.StorageID == "" || f.StorageKey == "" || f.URL != "" {
			return fmt.Errorf("file %s: managed file needs storage_id and storage_key, and no url", f.ID)
		}
	case FileKindLinked:
		if f.StorageID != "" || f.StorageKey != "" || f.URL == "" {
			return fmt.Errorf("file %s: linked file needs a url and no storage address", f.ID)
		}
		if f.Size != 0 || f.Checksum != "" {
			return fmt.Errorf("file %s: linked file must not carry byte metadata", f.ID)
		}
	default:
		return fmt.Errorf("file %s: unknown kind %q", f.ID, f.Kind)
	}
	return nil
}

type FileStatus string

const (
	StatusActive   FileStatus = "active"
	StatusDeleting FileStatus = "deleting"
)

// Status is derived, never stored: the deletion timestamp is the single
// source of truth.
func (f File) Status() FileStatus {
	if f.DeletingAt != nil {
		return StatusDeleting
	}
	return StatusActive
}

// ContentEtag is the byte's strong validator, derived from the upload-time
// checksum. Every managed file carries one; a linked file has none.
func (f File) ContentEtag() string {
	if f.Checksum == "" {
		return ""
	}
	return `"` + f.Checksum + `"`
}

func (f File) ResourceETag() string {
	return fmt.Sprintf(`"%d"`, f.Version)
}

// FileOwnerKind is the single authorization parent of a file.
type FileOwnerKind string

const (
	FileOwnerUpload FileOwnerKind = "upload" // unbound: uploader-only
	FileOwnerEcho   FileOwnerKind = "echo"   // follows the Echo's visibility
	FileOwnerAvatar FileOwnerKind = "avatar" // public profile image
	FileOwnerSystem FileOwnerKind = "system" // public instance asset, e.g. logo
)

// FileOwner is the relation that decides how a file is read. One file has at
// most one owner, so two business rows can never disagree about its access.
type FileOwner struct {
	FileID  FileID
	Kind    FileOwnerKind
	OwnerID string
	Since   time.Time // when this binding was last made
}

// NewFile starts a pending file at version 1.
func NewFile(id FileID, now time.Time) File {
	return File{Mutable: NewMutable(id, now)}
}
