package entity

import (
	"encoding/json"
	"testing"
	"time"
	"uuid"
)

func motionPayload(t *testing.T, kind MetaKind, payload any) *FileMeta {
	t.Helper()
	meta, err := NewFileMeta(FileID(uuid.NewV7()), kind, payload, time.Now())
	if err != nil {
		t.Fatalf("NewFileMeta: %v", err)
	}
	return meta
}

func TestMotionSurvivesClamp(t *testing.T) {
	meta := motionPayload(t, MetaKindImage, &ImageMeta{
		Width: 4, Height: 3, Format: "jpeg",
		Motion: &MotionMeta{
			Family: MotionFamilySingle, Role: MotionRoleMotion,
			VideoOffset: 600, VideoLength: 300, VideoFormat: "video/quicktime",
		},
	})
	payload, err := meta.DecodePayload()
	if err != nil {
		t.Fatalf("DecodePayload: %v", err)
	}
	image, ok := payload.(*ImageMeta)
	if !ok || image.Motion == nil {
		t.Fatalf("motion dropped by clamp: %#v", payload)
	}
	if got := image.Motion.VideoFormat; got != "video/quicktime" {
		t.Fatalf("video_format = %q", got)
	}
}

func TestClientMotionIsStripped(t *testing.T) {
	raw := json.RawMessage(`{"width":4,"height":3,"motion":{"family":"single","role":"motion","video_offset":1,"video_length":1}}`)
	payload, err := DecodePayload(MetaKindImage, raw)
	if err != nil {
		t.Fatalf("DecodePayload: %v", err)
	}
	if image := payload.(*ImageMeta); image.Motion != nil {
		t.Fatalf("client motion survived: %#v", image.Motion)
	}
}

func TestMotionClampRejectsMismatchedShapes(t *testing.T) {
	cases := map[string]*MotionMeta{
		"single as still": {Family: MotionFamilySingle, Role: MotionRoleStill, VideoOffset: 0, VideoLength: 1},
		"pair without id": {Family: MotionFamilyPair, Role: MotionRoleStill, VideoOffset: 0, VideoLength: 1},
		"negative offset": {Family: MotionFamilySingle, Role: MotionRoleMotion, VideoOffset: -1, VideoLength: 1},
		"zero length":     {Family: MotionFamilySingle, Role: MotionRoleMotion, VideoOffset: 0, VideoLength: 0},
	}
	for name, motion := range cases {
		t.Run(name, func(t *testing.T) {
			meta := motionPayload(t, MetaKindImage, &ImageMeta{Width: 4, Height: 3, Motion: motion})
			payload, err := meta.DecodePayload()
			if err != nil {
				t.Fatalf("DecodePayload: %v", err)
			}
			if image := payload.(*ImageMeta); image.Motion != nil {
				t.Fatalf("illegal motion survived: %#v", image.Motion)
			}
		})
	}
}

func TestMotionAllowsUnmeasuredImage(t *testing.T) {
	meta := motionPayload(t, MetaKindImage, &ImageMeta{
		Motion: &MotionMeta{
			Family: MotionFamilySingle, Role: MotionRoleMotion,
			VideoOffset: 0, VideoLength: 12,
		},
	})
	payload, err := meta.DecodePayload()
	if err != nil {
		t.Fatalf("DecodePayload: %v", err)
	}
	if image := payload.(*ImageMeta); image.Motion == nil {
		t.Fatal("motion dropped when dimensions are unknown")
	} else if image.Motion.VideoFormat != "video/mp4" {
		t.Fatalf("video_format = %q, want the mp4 default", image.Motion.VideoFormat)
	}
}
