package file

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
)

type rollbackStub struct {
	Transport
	uploads int
	deleted int
}

func (s *rollbackStub) Upload(context.Context, authz.Actor, UploadInput) (entity.File, error) {
	s.uploads++
	if s.uploads == 2 {
		return entity.File{}, apierror.Internal(errors.New("boom"))
	}
	return entity.File{}, nil
}

func (s *rollbackStub) Delete(context.Context, authz.Actor, entity.FileID) error {
	s.deleted++
	return nil
}

func TestMultipartRollsBackEarlierParts(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, name := range []string{"a.txt", "b.txt"} {
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatalf("create part: %v", err)
		}
		if _, err := part.Write([]byte("x")); err != nil {
			t.Fatalf("write part: %v", err)
		}
	}
	if err := writer.WriteField("storage", "mem"); err != nil {
		t.Fatalf("write field: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/files/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	actor := authz.NewActor(auth.IdentityFromCredential(entity.CredentialRecord{
		Credential: entity.Credential{
			UserID:   entity.UserID{1},
			Kind:     entity.CredentialKindSession,
			Audience: "web",
		},
		Role:   entity.UserRoleMember,
		Status: entity.UserStatusActive,
	}))
	req = req.WithContext(authz.WithActor(req.Context(), actor))

	stub := &rollbackStub{}
	rec := httptest.NewRecorder()
	NewFileRoutes(stub, uploadStub{}, Limits{
		MaxMultipartBytes:    64 << 20,
		MultipartMemoryBytes: 4 << 20,
		MaxChunkBytes:        8 << 20,
	}, nil).uploadMultipart(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if stub.deleted != 1 {
		t.Fatalf("deleted = %d, want 1", stub.deleted)
	}
}
