package entity

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"
	"unicode/utf8"
)

// MetaKind names the shape of FileMeta.Payload. It is stored in the kind
// column, so a reader knows how to decode the bytes without inspecting them.
type MetaKind string

const (
	MetaKindImage    MetaKind = "image"
	MetaKindVideo    MetaKind = "video"
	MetaKindAudio    MetaKind = "audio"
	MetaKindDocument MetaKind = "document"
)

// ErrMetaPayload reports a payload that cannot be displayed. Nothing about a
// file is decided by it, so callers may drop it instead of failing the write.
var ErrMetaPayload = errors.New("file meta: payload is not displayable")

const (
	// MaxMetaPayload bounds one payload. It is a policy bound, enforced here
	// rather than in the schema, so widening it never alters a table.
	MaxMetaPayload = 4 << 10
	maxDimension   = 65535
	maxDurationMS  = 86_400_000
	maxShortText   = 32
	maxLongText    = 256
	maxCount       = 1_000_000
	maxSampleRate  = 768_000
	maxChannels    = 64
	maxGroupID     = 128
	maxTimestampUS = 86_400_000_000 // 24h
)

// FileMeta mirrors one file_metadata row, field for field. Payload is JSON
// selected by Kind (ImageMeta, VideoMeta, AudioMeta or DocumentMeta); keeping
// it in one column means a new display field never touches the table.
type FileMeta struct {
	FileID    FileID
	Kind      MetaKind
	Payload   json.RawMessage
	UpdatedAt time.Time
}

// MotionFamily names the shape a Live Photo is stored in: one Android file
// whose tail is a video, or an Apple still and movie that form a pair.
type MotionFamily string

const (
	MotionFamilyPair   MotionFamily = "pair"
	MotionFamilySingle MotionFamily = "single"
)

// MotionRole names what one file contributes to a Live Photo.
type MotionRole string

const (
	MotionRoleMotion MotionRole = "motion" // the file itself carries the clip at VideoOffset
	MotionRoleStill  MotionRole = "still"  // the image half of a pair
	MotionRoleVideo  MotionRole = "video"  // the movie half of a pair
)

// MotionMeta describes a Live Photo without moving or copying its bytes. It is
// display-only, so it lives in the payload rather than in a column. Offsets are
// absolute positions in the stored object.
type MotionMeta struct {
	Family                  MotionFamily `json:"family"`
	Role                    MotionRole   `json:"role"`
	GroupID                 string       `json:"group_id,omitempty"`                  // shared by both halves of a pair
	PresentationTimestampUS int64        `json:"presentation_timestamp_us,omitempty"` // still's position in the clip; 0 is the first frame
	VideoOffset             int64        `json:"video_offset,omitempty"`              // start of the clip inside the file
	VideoLength             int64        `json:"video_length,omitempty"`              // bytes of the clip
	VideoFormat             string       `json:"video_format,omitempty"`              // "video/mp4" or "video/quicktime"
}

// ImageMeta is the payload of an image, as measured by the uploader or read
// from the header by the server.
type ImageMeta struct {
	Width      int         `json:"width"`
	Height     int         `json:"height"`
	Format     string      `json:"format,omitempty"`
	HasAlpha   bool        `json:"has_alpha,omitempty"`
	ColorSpace string      `json:"color_space,omitempty"`
	Exif       *ExifMeta   `json:"exif,omitempty"`
	Motion     *MotionMeta `json:"motion,omitempty"`
}

// ExifMeta is the photographic header a browser reads without decoding pixels.
// GPS is deliberately absent: coordinates are physical-safety data, and the
// stored bytes still carry the original header anyway.
type ExifMeta struct {
	Orientation      int     `json:"orientation,omitempty"`        // 1..8, how the raster must be rotated
	CapturedAt       string  `json:"captured_at,omitempty"`        // local wall time, no zone invented
	CapturedAtOffset string  `json:"captured_at_offset,omitempty"` // "+08:00" when the camera wrote one
	CameraMake       string  `json:"camera_make,omitempty"`
	CameraModel      string  `json:"camera_model,omitempty"`
	LensModel        string  `json:"lens_model,omitempty"`
	FNumber          float64 `json:"f_number,omitempty"`
	ExposureTimeS    float64 `json:"exposure_time_s,omitempty"`
	ISO              int     `json:"iso,omitempty"`
	FocalLengthMM    float64 `json:"focal_length_mm,omitempty"`
}

// VideoMeta is the payload of a video: pixel size, running time, or both.
type VideoMeta struct {
	Width      int         `json:"width,omitempty"`
	Height     int         `json:"height,omitempty"`
	DurationMS int64       `json:"duration_ms,omitempty"`
	Codec      string      `json:"codec,omitempty"`
	FrameRate  *FrameRate  `json:"frame_rate,omitempty"`
	Motion     *MotionMeta `json:"motion,omitempty"`
}

type FrameRate struct {
	Numerator   int64 `json:"numerator"`
	Denominator int64 `json:"denominator"`
}

type AudioMeta struct {
	DurationMS int64  `json:"duration_ms"`
	Codec      string `json:"codec,omitempty"`
	SampleRate int    `json:"sample_rate,omitempty"`
	Channels   int    `json:"channels,omitempty"`
}

type DocumentMeta struct {
	Format      string `json:"format"`
	PageCount   int    `json:"page_count,omitempty"`
	Title       string `json:"title,omitempty"`
	Author      string `json:"author,omitempty"`
	WordCount   int64  `json:"word_count,omitempty"`
	IsEncrypted bool   `json:"is_encrypted,omitempty"`
}

// NewFileMeta clamps a typed payload and returns the row that stores it.
// Out-of-range values are zeroed, not rejected: metadata never fails an
// upload, and a renderer treats a zero as absent.
func NewFileMeta(fileID FileID, kind MetaKind, payload any, now time.Time) (*FileMeta, error) {
	clamped, err := clampPayload(kind, payload)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(clamped)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMetaPayload, err)
	}
	if len(raw) > MaxMetaPayload {
		return nil, fmt.Errorf("%w: %d bytes", ErrMetaPayload, len(raw))
	}
	return &FileMeta{
		FileID:    fileID,
		Kind:      kind,
		Payload:   raw,
		UpdatedAt: now,
	}, nil
}

// DecodePayload returns the typed payload for the row's kind. It is the only
// place that maps bytes back to a type.
func (m FileMeta) DecodePayload() (any, error) {
	if len(m.Payload) == 0 {
		return nil, nil
	}
	out, err := newPayload(m.Kind)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(m.Payload, out); err != nil {
		return nil, fmt.Errorf("%w: decode %s: %w", ErrMetaPayload, m.Kind, err)
	}
	return out, nil
}

// DecodePayload decodes client JSON for kind before it is clamped.
func DecodePayload(kind MetaKind, raw json.RawMessage) (any, error) {
	out, err := newPayload(kind)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return nil, fmt.Errorf("%w: decode %s: %w", ErrMetaPayload, kind, err)
	}
	// Motion is server-written: a client that sends it never observed the
	// offsets, so it is dropped before clamping.
	switch p := out.(type) {
	case *ImageMeta:
		p.Motion = nil
	case *VideoMeta:
		p.Motion = nil
	}
	return out, nil
}

// MotionMeta returns the Live Photo block stored with this file, or nil when
// the file has none or its payload is unreadable. Metadata is display-only, so
// an unreadable payload degrades to "no motion" instead of an error.
func (m FileMeta) MotionMeta() *MotionMeta {
	payload, err := m.DecodePayload()
	if err != nil {
		return nil
	}
	switch p := payload.(type) {
	case *ImageMeta:
		return p.Motion
	case *VideoMeta:
		return p.Motion
	}
	return nil
}

func newPayload(kind MetaKind) (any, error) {
	switch kind {
	case MetaKindImage:
		return &ImageMeta{}, nil
	case MetaKindVideo:
		return &VideoMeta{}, nil
	case MetaKindAudio:
		return &AudioMeta{}, nil
	case MetaKindDocument:
		return &DocumentMeta{}, nil
	default:
		return nil, fmt.Errorf("%w: kind %q", ErrMetaPayload, kind)
	}
}

func clampPayload(kind MetaKind, payload any) (any, error) {
	switch kind {
	case MetaKindImage:
		v, ok := payload.(*ImageMeta)
		if !ok {
			return nil, ErrMetaPayload
		}
		motion := clampMotion(v.Motion, MetaKindImage)
		if !plausibleDimensions(v.Width, v.Height) {
			// An analyzed Live Photo may have no measured dimensions: motion
			// is the only fact the server has, and it is still displayable.
			if motion == nil {
				return nil, ErrMetaPayload
			}
			v = &ImageMeta{Motion: motion}
		}
		return &ImageMeta{
			Width:      v.Width,
			Height:     v.Height,
			Format:     shortText(v.Format),
			HasAlpha:   v.HasAlpha,
			ColorSpace: shortText(v.ColorSpace),
			Exif:       clampExif(v.Exif),
			Motion:     motion,
		}, nil

	case MetaKindVideo:
		v, ok := payload.(*VideoMeta)
		if !ok {
			return nil, ErrMetaPayload
		}
		out := &VideoMeta{
			DurationMS: duration(v.DurationMS),
			Codec:      shortText(v.Codec),
			Motion:     clampMotion(v.Motion, MetaKindVideo),
		}
		if plausibleDimensions(v.Width, v.Height) {
			out.Width, out.Height = v.Width, v.Height
		}
		if v.FrameRate != nil && v.FrameRate.Numerator > 0 && v.FrameRate.Denominator > 0 {
			rate := float64(v.FrameRate.Numerator) / float64(v.FrameRate.Denominator)
			if rate >= 1 && rate <= 1000 {
				out.FrameRate = &FrameRate{Numerator: v.FrameRate.Numerator, Denominator: v.FrameRate.Denominator}
			}
		}
		if out.Width == 0 && out.DurationMS == 0 && out.Motion == nil {
			return nil, ErrMetaPayload
		}
		return out, nil

	case MetaKindAudio:
		v, ok := payload.(*AudioMeta)
		if !ok || duration(v.DurationMS) == 0 {
			return nil, ErrMetaPayload
		}
		out := &AudioMeta{DurationMS: duration(v.DurationMS), Codec: shortText(v.Codec)}
		if v.SampleRate > 0 && v.SampleRate <= maxSampleRate {
			out.SampleRate = v.SampleRate
		}
		if v.Channels > 0 && v.Channels <= maxChannels {
			out.Channels = v.Channels
		}
		return out, nil

	case MetaKindDocument:
		v, ok := payload.(*DocumentMeta)
		if !ok || v.Format == "" {
			return nil, ErrMetaPayload
		}
		return &DocumentMeta{
			Format:      shortText(v.Format),
			PageCount:   count(v.PageCount),
			Title:       longText(v.Title),
			Author:      longText(v.Author),
			WordCount:   int64(count(int(v.WordCount))),
			IsEncrypted: v.IsEncrypted,
		}, nil

	default:
		return nil, fmt.Errorf("%w: kind %q", ErrMetaPayload, kind)
	}
}

// clampMotion keeps a motion block only when it fits the payload kind: the
// single shape lives on an image, the pair's still on an image and its movie
// on a video. A pair always shares a group id; a single file never has one.
func clampMotion(m *MotionMeta, kind MetaKind) *MotionMeta {
	if m == nil {
		return nil
	}
	out := &MotionMeta{Family: m.Family, Role: m.Role, GroupID: motionGroup(m.GroupID)}
	switch {
	case kind == MetaKindVideo && m.Family == MotionFamilyPair && m.Role == MotionRoleVideo:
		if out.GroupID == "" {
			return nil
		}
		out.VideoFormat = motionFormat(m.VideoFormat)
	case kind == MetaKindImage && m.Family == MotionFamilyPair && m.Role == MotionRoleStill:
		if out.GroupID == "" {
			return nil
		}
	case kind == MetaKindImage && m.Family == MotionFamilySingle && m.Role == MotionRoleMotion:
		if out.GroupID != "" || m.VideoOffset < 0 || m.VideoLength <= 0 {
			return nil
		}
		out.VideoOffset = m.VideoOffset
		out.VideoLength = m.VideoLength
		out.VideoFormat = motionFormat(m.VideoFormat)
	default:
		return nil
	}
	if m.PresentationTimestampUS > 0 && m.PresentationTimestampUS <= maxTimestampUS {
		out.PresentationTimestampUS = m.PresentationTimestampUS
	}
	return out
}

// motionGroup accepts the identifier alphabet as-is and leaves the hashing
// choice to the writer: an Apple UUID fits, longer identifiers are hashed
// before they reach this function.
func motionGroup(id string) string {
	if id == "" || len(id) > maxGroupID {
		return ""
	}
	for i := range len(id) {
		c := id[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			continue
		}
		return ""
	}
	return id
}

func motionFormat(s string) string {
	if s == "video/quicktime" {
		return s
	}
	return "video/mp4"
}

// clampExif keeps only fields a renderer or a details panel would show, in
// the ranges a camera can actually produce. An unreadable header yields nil.
func clampExif(in *ExifMeta) *ExifMeta {
	if in == nil {
		return nil
	}
	out := &ExifMeta{
		CameraMake:  shortText(in.CameraMake),
		CameraModel: longText(in.CameraModel),
		LensModel:   longText(in.LensModel),
	}
	if in.Orientation >= 1 && in.Orientation <= 8 {
		out.Orientation = in.Orientation
	}
	if t, err := time.Parse("2006-01-02T15:04:05", in.CapturedAt); err == nil {
		out.CapturedAt = t.Format("2006-01-02T15:04:05")
	}
	if validZoneOffset(in.CapturedAtOffset) {
		out.CapturedAtOffset = in.CapturedAtOffset
	}
	if bounded(in.FNumber, 1000) {
		out.FNumber = in.FNumber
	}
	if bounded(in.ExposureTimeS, 3600) {
		out.ExposureTimeS = in.ExposureTimeS
	}
	if in.ISO >= 1 && in.ISO <= 1_000_000 {
		out.ISO = in.ISO
	}
	if bounded(in.FocalLengthMM, 10_000) {
		out.FocalLengthMM = in.FocalLengthMM
	}
	if *out == (ExifMeta{}) {
		return nil
	}
	return out
}

func bounded(v float64, limit float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 && v <= limit
}

// validZoneOffset accepts exactly "+HH:MM" or "-HH:MM", never beyond ±14:00.
func validZoneOffset(s string) bool {
	if len(s) != 6 || (s[0] != '+' && s[0] != '-') || s[3] != ':' {
		return false
	}
	hours := (int(s[1]-'0') * 10) + int(s[2]-'0')
	minutes := (int(s[4]-'0') * 10) + int(s[5]-'0')
	if s[1] < '0' || s[1] > '9' || s[2] < '0' || s[2] > '9' || s[4] < '0' || s[4] > '9' || s[5] < '0' || s[5] > '9' {
		return false
	}
	if minutes > 59 {
		return false
	}
	return hours < 14 || (hours == 14 && minutes == 0)
}

func plausibleDimensions(width, height int) bool {
	if width < 1 || height < 1 || width > maxDimension || height > maxDimension {
		return false
	}
	ratio := float64(width) / float64(height)
	return ratio >= 1.0/16 && ratio <= 16
}

func duration(ms int64) int64 {
	if ms <= 0 || ms > maxDurationMS {
		return 0
	}
	return ms
}

func count(n int) int {
	if n < 0 || n > maxCount {
		return 0
	}
	return n
}

func shortText(s string) string { return clip(s, maxShortText) }

func longText(s string) string { return clip(s, maxLongText) }

// clip cuts on a rune boundary so a truncated title is still valid UTF-8.
func clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}
