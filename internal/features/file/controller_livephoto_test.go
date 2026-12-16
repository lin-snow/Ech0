package file

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

type livePhotoStub struct {
	Transport
	input  AnalyzeInput
	result LivePhotoResult
	calls  int
}

func (s *livePhotoStub) AnalyzeLivePhoto(_ context.Context, _ authz.Actor, in AnalyzeInput) (LivePhotoResult, error) {
	s.calls++
	s.input = in
	return s.result, nil
}

func actorRequest(t *testing.T, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/files/livephoto", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	actor := authz.NewActor(auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			UserID:   entity.UserID{1},
			Kind:     entity.CredentialKindSession,
			Audience: "web",
		},
		Role:   entity.UserRoleMember,
		Status: entity.UserStatusActive,
	}))
	return req.WithContext(authz.WithActor(req.Context(), actor))
}

func TestLivePhotoReturnsCommittedMotion(t *testing.T) {
	id := entity.FileID(uuid.NewV7())
	file := entity.NewFile(id, time.Now())
	stub := &livePhotoStub{result: LivePhotoResult{
		Detected: true,
		Files: []LivePhotoFile{{
			File: file,
			Role: entity.MotionRoleMotion,
			Motion: entity.MotionMeta{
				Family: entity.MotionFamilySingle, Role: entity.MotionRoleMotion,
				VideoOffset: 600, VideoLength: 300, VideoFormat: "video/mp4",
			},
		}},
	}}
	h := newContentHandler(stub)

	rec := httptest.NewRecorder()
	h.livePhoto(rec, actorRequest(t, `{"family":"android","files":["`+id.Format()+`"]}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var body struct {
		Detected bool   `json:"detected"`
		Family   string `json:"family"`
		Files    []struct {
			FileID string `json:"fileId"`
			Role   string `json:"role"`
			Motion struct {
				VideoOffset int64 `json:"videoOffset"`
				VideoLength int64 `json:"videoLength"`
			} `json:"motion"`
		} `json:"files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !body.Detected || body.Family != "android" || len(body.Files) != 1 {
		t.Fatalf("response = %+v", body)
	}
	if body.Files[0].FileID != id.Format() || body.Files[0].Role != "motion" {
		t.Fatalf("file = %+v", body.Files[0])
	}
	if body.Files[0].Motion.VideoOffset != 600 || body.Files[0].Motion.VideoLength != 300 {
		t.Fatalf("motion = %+v", body.Files[0].Motion)
	}
	if stub.calls != 1 || stub.input.Family != "android" || len(stub.input.IDs) != 1 || stub.input.IDs[0] != id {
		t.Fatalf("service input = %+v", stub.input)
	}
}

func TestLivePhotoHidesUnparsableID(t *testing.T) {
	stub := &livePhotoStub{}
	h := newContentHandler(stub)

	rec := httptest.NewRecorder()
	h.livePhoto(rec, actorRequest(t, `{"family":"android","files":["files/nope"]}`))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if stub.calls != 0 {
		t.Fatalf("service called with an unparsable id")
	}
}
