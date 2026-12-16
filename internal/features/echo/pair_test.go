// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package echo

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lin-snow/ech0/internal/entity"
)

var (
	stillID = entity.FileID(uuid.MustParse("00000000-0000-7000-8000-000000000001"))
	clipID  = entity.FileID(uuid.MustParse("00000000-0000-7000-8000-000000000002"))
)

func TestLivePhotoPair(t *testing.T) {
	file := func(id entity.FileID, mime string, meta *entity.FileMeta) entity.File {
		return entity.File{ID: id, MIMEType: mime, Meta: meta}
	}
	meta := func(t *testing.T, id entity.FileID, motion *entity.MotionMeta) *entity.FileMeta {
		t.Helper()
		if motion != nil && motion.Role == entity.MotionRoleVideo {
			result, err := entity.NewFileMeta(id, entity.MetaKindVideo, &entity.VideoMeta{
				Width: 4, Height: 3, DurationMS: 1, Motion: motion,
			}, time.Now())
			if err != nil {
				t.Fatalf("NewFileMeta(%s): %v", id, err)
			}
			return result
		}
		result, err := entity.NewFileMeta(id, entity.MetaKindImage, &entity.ImageMeta{
			Width: 4, Height: 3, Motion: motion,
		}, time.Now())
		if err != nil {
			t.Fatalf("NewFileMeta(%s): %v", id, err)
		}
		return result
	}
	still := &entity.MotionMeta{
		Family:  entity.MotionFamilyPair,
		Role:    entity.MotionRoleStill,
		GroupID: "group-1",
	}
	clip := &entity.MotionMeta{
		Family:      entity.MotionFamilyPair,
		Role:        entity.MotionRoleVideo,
		GroupID:     "group-1",
		VideoFormat: "video/quicktime",
	}
	otherClip := &entity.MotionMeta{
		Family:      entity.MotionFamilyPair,
		Role:        entity.MotionRoleVideo,
		GroupID:     "group-2",
		VideoFormat: "video/quicktime",
	}

	tests := []struct {
		name  string
		files map[entity.FileID]entity.File
		want  bool
	}{
		{
			name: "still and clip",
			files: map[entity.FileID]entity.File{
				stillID: file(stillID, "image/heic", meta(t, stillID, still)),
				clipID:  file(clipID, "video/quicktime", meta(t, clipID, clip)),
			},
			want: true,
		},
		{
			name: "different groups",
			files: map[entity.FileID]entity.File{
				stillID: file(stillID, "image/heic", meta(t, stillID, still)),
				clipID:  file(clipID, "video/quicktime", meta(t, clipID, otherClip)),
			},
			want: false,
		},
		{
			name: "two stills",
			files: map[entity.FileID]entity.File{
				stillID: file(stillID, "image/heic", meta(t, stillID, still)),
				clipID:  file(clipID, "image/heic", meta(t, clipID, still)),
			},
			want: false,
		},
		{
			name: "ordinary image and video",
			files: map[entity.FileID]entity.File{
				stillID: file(stillID, "image/heic", meta(t, stillID, nil)),
				clipID:  file(clipID, "video/quicktime", meta(t, clipID, nil)),
			},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := livePhotoPair([]entity.FileID{stillID, clipID}, tc.files); got != tc.want {
				t.Fatalf("livePhotoPair = %v, want %v", got, tc.want)
			}
		})
	}
}
