package entity

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"
)

// FileMetadata is one extracted description of a File, written by a
// versioned extractor. Attributes is opaque JSON decoded by Kind.
type FileMetadata struct {
	FileID uuid.UUID

	Kind       MetadataKind
	Attributes json.RawMessage

	ExtractedAt      time.Time
	ExtractorVersion string
}

type MetadataKind string

const (
	MetadataKindImage    MetadataKind = "image"
	MetadataKindAudio    MetadataKind = "audio"
	MetadataKindVideo    MetadataKind = "video"
	MetadataKindDocument MetadataKind = "document"
)

// Image
type ImageMetadata struct {
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Format     string `json:"format"`
	HasAlpha   bool   `json:"has_alpha"`
	ColorSpace string `json:"color_space,omitempty"`
}

// Audio
type AudioMetadata struct {
	DurationMs int64  `json:"duration_ms"`
	Codec      string `json:"codec"`
	SampleRate int    `json:"sample_rate"`
	Channels   int    `json:"channels"`
}

// Video
type VideoMetadata struct {
	Width      int       `json:"width"`
	Height     int       `json:"height"`
	DurationMs int64     `json:"duration_ms"`
	Codec      string    `json:"codec"`
	FrameRate  FrameRate `json:"frame_rate"`
}

// Document
type DocumentMetadata struct {
	Format      string `json:"format"`
	PageCount   int    `json:"page_count,omitempty"`
	Title       string `json:"title,omitempty"`
	Author      string `json:"author,omitempty"`
	WordCount   int64  `json:"word_count,omitempty"`
	IsEncrypted bool   `json:"is_encrypted"`
}

type FrameRate struct {
	Numerator   int64 `json:"numerator"`
	Denominator int64 `json:"denominator"`
}

func decodeMetadata[T any](m *FileMetadata, expected MetadataKind) (T, error) {
	var result T

	if m == nil {
		return result, errors.New("nil file metadata")
	}

	if m.Kind != expected {
		return result, fmt.Errorf(
			"metadata kind mismatch: expected %q, got %q",
			expected,
			m.Kind,
		)
	}

	if len(m.Attributes) == 0 {
		return result, errors.New("empty metadata attributes")
	}

	if err := json.Unmarshal(m.Attributes, &result); err != nil {
		return result, fmt.Errorf("decode metadata: %w", err)
	}

	return result, nil
}

func (m *FileMetadata) Image() (ImageMetadata, error) {
	return decodeMetadata[ImageMetadata](m, MetadataKindImage)
}

func (m *FileMetadata) Audio() (AudioMetadata, error) {
	return decodeMetadata[AudioMetadata](m, MetadataKindAudio)
}

func (m *FileMetadata) Video() (VideoMetadata, error) {
	return decodeMetadata[VideoMetadata](m, MetadataKindVideo)
}

func (m *FileMetadata) Document() (DocumentMetadata, error) {
	return decodeMetadata[DocumentMetadata](m, MetadataKindDocument)
}
