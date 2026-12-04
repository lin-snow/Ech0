package service_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/storage/provider/mem"
)

func testUploadLimits() service.UploadLimits {
	return service.UploadLimits{
		MaxChunkBytes:        8 << 20,
		SessionTTL:           30 * time.Minute,
		SessionsPerUser:      4,
		ReservedBytesPerUser: 4 << 30,
		ReservedBytesTotal:   16 << 30,
	}
}

func newUploadService(t *testing.T, files *service.FileService) *service.UploadService {
	t.Helper()
	return service.NewUploadService(files, t.TempDir(), testUploadLimits())
}

func TestResumableUpload(t *testing.T) {
	fileSvc, _, _, _ := newFileService(t, mem.New("mem"))
	svc := newUploadService(t, fileSvc)
	ctx := context.Background()

	session, err := svc.BeginUpload(ctx, testActor, service.BeginUploadInput{
		StorageID:   "mem",
		Name:        "hello.txt",
		Size:        5,
		ContentType: "text/plain",
	})
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if session.Offset != 0 || session.Size != 5 || session.ChunkSize != testUploadLimits().MaxChunkBytes {
		t.Fatalf("session = %+v", session)
	}

	session, err = svc.AppendUpload(ctx, testActor, session.ID, 0, strings.NewReader("he"))
	if err != nil {
		t.Fatalf("append first: %v", err)
	}
	if session.Offset != 2 {
		t.Fatalf("offset after first append = %d, want 2", session.Offset)
	}

	session, err = svc.AppendUpload(ctx, testActor, session.ID, 2, strings.NewReader("llo"))
	if err != nil {
		t.Fatalf("append second: %v", err)
	}
	if session.Offset != 5 {
		t.Fatalf("offset after second append = %d, want 5", session.Offset)
	}

	file, err := svc.CompleteUpload(ctx, testActor, session.ID)
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if file.Kind != entity.FileKindManaged || file.Size != 5 || file.Name != "hello.txt" {
		t.Fatalf("file = %+v", file)
	}

	again, err := svc.CompleteUpload(ctx, testActor, session.ID)
	if err != nil {
		t.Fatalf("complete again: %v", err)
	}
	if again.ID != file.ID {
		t.Fatalf("second complete returned %s, want %s", again.ID, file.ID)
	}

	status, err := svc.UploadStatus(ctx, testActor, session.ID)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if status.FileID != file.ID.Format() || status.Offset != 5 {
		t.Fatalf("completed status = %+v", status)
	}

	_, object, err := fileSvc.Content(ctx, testActor, file.ID, nil)
	if err != nil {
		t.Fatalf("content: %v", err)
	}
	defer object.Body.Close()
	body, err := io.ReadAll(object.Body)
	if err != nil {
		t.Fatalf("read content: %v", err)
	}
	if string(body) != "hello" {
		t.Fatalf("content = %q, want hello", body)
	}
}

func TestResumableUploadRejectsWrongOffset(t *testing.T) {
	fileSvc, _, _, _ := newFileService(t, mem.New("mem"))
	svc := newUploadService(t, fileSvc)
	ctx := context.Background()

	session, err := svc.BeginUpload(ctx, testActor, service.BeginUploadInput{
		StorageID: "mem",
		Name:      "a.bin",
		Size:      3,
	})
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	_, err = svc.AppendUpload(ctx, testActor, session.ID, 1, strings.NewReader("x"))
	var apiErr *apierror.Error
	if !errors.As(err, &apiErr) || apiErr.Reason() != apierror.ReasonUploadOffset {
		t.Fatalf("append error = %v, want UPLOAD_OFFSET", err)
	}
	if err := svc.AbortUpload(ctx, testActor, session.ID); err != nil {
		t.Fatalf("abort: %v", err)
	}
	if _, err := svc.UploadStatus(ctx, testActor, session.ID); err == nil {
		t.Fatal("status after abort unexpectedly succeeded")
	}
}

func TestResumableUploadConcurrentAppend(t *testing.T) {
	fileSvc, _, _, _ := newFileService(t, mem.New("mem"))
	svc := newUploadService(t, fileSvc)
	ctx := context.Background()

	session, err := svc.BeginUpload(ctx, testActor, service.BeginUploadInput{
		StorageID: "mem",
		Name:      "a.bin",
		Size:      1,
	})
	if err != nil {
		t.Fatalf("begin: %v", err)
	}

	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, appendErr := svc.AppendUpload(ctx, testActor, session.ID, 0, strings.NewReader("x"))
			errs <- appendErr
		}()
	}
	successes := 0
	for range 2 {
		if appendErr := <-errs; appendErr == nil {
			successes++
		} else {
			var apiErr *apierror.Error
			if !errors.As(appendErr, &apiErr) || apiErr.Reason() != apierror.ReasonUploadOffset {
				t.Fatalf("losing append error = %v, want UPLOAD_OFFSET", appendErr)
			}
		}
	}
	if successes != 1 {
		t.Fatalf("successful appends = %d, want 1", successes)
	}

	file, err := svc.CompleteUpload(ctx, testActor, session.ID)
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	_, object, err := fileSvc.Content(ctx, testActor, file.ID, nil)
	if err != nil {
		t.Fatalf("content: %v", err)
	}
	defer object.Body.Close()
	body, err := io.ReadAll(object.Body)
	if err != nil {
		t.Fatalf("read content: %v", err)
	}
	if string(body) != "x" {
		t.Fatalf("content = %q, want x", body)
	}
}

func TestResumableUploadQuota(t *testing.T) {
	fileSvc, _, _, _ := newFileService(t, mem.New("mem"))
	svc := newUploadService(t, fileSvc)
	ctx := context.Background()

	var sessions []service.UploadSession
	for i := range 4 {
		session, err := svc.BeginUpload(ctx, testActor, service.BeginUploadInput{
			StorageID: "mem",
			Name:      "a.bin",
			Size:      1,
		})
		if err != nil {
			t.Fatalf("begin %d: %v", i, err)
		}
		sessions = append(sessions, session)
	}
	_, err := svc.BeginUpload(ctx, testActor, service.BeginUploadInput{
		StorageID: "mem",
		Name:      "a.bin",
		Size:      1,
	})
	var apiErr *apierror.Error
	if !errors.As(err, &apiErr) || apiErr.Reason() != apierror.ReasonQuotaExceeded {
		t.Fatalf("fifth begin error = %v, want QUOTA_EXCEEDED", err)
	}

	if err := svc.AbortUpload(ctx, testActor, sessions[0].ID); err != nil {
		t.Fatalf("abort: %v", err)
	}
	if _, err := svc.BeginUpload(ctx, testActor, service.BeginUploadInput{
		StorageID: "mem",
		Name:      "a.bin",
		Size:      1,
	}); err != nil {
		t.Fatalf("begin after abort: %v", err)
	}
}

func TestResumableUploadRejectsEmptyChunk(t *testing.T) {
	fileSvc, _, _, _ := newFileService(t, mem.New("mem"))
	svc := newUploadService(t, fileSvc)
	ctx := context.Background()

	session, err := svc.BeginUpload(ctx, testActor, service.BeginUploadInput{
		StorageID: "mem",
		Name:      "a.bin",
		Size:      2,
	})
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	_, err = svc.AppendUpload(ctx, testActor, session.ID, 0, strings.NewReader(""))
	var apiErr *apierror.Error
	if !errors.As(err, &apiErr) || apiErr.Reason() != apierror.ReasonFieldInvalid {
		t.Fatalf("empty append error = %v, want FIELD_INVALID", err)
	}
	if err := svc.AbortUpload(ctx, testActor, session.ID); err != nil {
		t.Fatalf("abort: %v", err)
	}
}

func TestResumableUploadAbort(t *testing.T) {
	fileSvc, _, _, _ := newFileService(t, mem.New("mem"))
	svc := newUploadService(t, fileSvc)
	ctx := context.Background()

	session, err := svc.BeginUpload(ctx, testActor, service.BeginUploadInput{
		StorageID: "mem",
		Name:      "a.bin",
		Size:      2,
	})
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := svc.AbortUpload(ctx, testActor, session.ID); err != nil {
		t.Fatalf("abort: %v", err)
	}
	if _, err := svc.AppendUpload(ctx, testActor, session.ID, 0, strings.NewReader("x")); err == nil {
		t.Fatal("append after abort unexpectedly succeeded")
	}
}
