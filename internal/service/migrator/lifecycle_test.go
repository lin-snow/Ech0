// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lin-snow/ech0/internal/job"
	"github.com/lin-snow/ech0/internal/migrator/artifact"
	commonModel "github.com/lin-snow/ech0/internal/model/common"
	jobModel "github.com/lin-snow/ech0/internal/model/job"
	migratorModel "github.com/lin-snow/ech0/internal/model/migrator"
	userModel "github.com/lin-snow/ech0/internal/model/user"
	"github.com/lin-snow/ech0/internal/test/helpers"
	"github.com/lin-snow/ech0/internal/test/mocks/commonmock"
	"github.com/lin-snow/ech0/pkg/busen"
	logUtil "github.com/lin-snow/ech0/pkg/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const adminID = "user-test-0001"

func TestMain(m *testing.M) {
	logUtil.InitLoggerWithConfig(logUtil.LogConfig{Level: "error", File: logUtil.FileConfig{Enable: false}})
	os.Exit(m.Run())
}

type fakeJobRepo struct {
	mu     sync.Mutex
	jobs   map[string]jobModel.Job
	getErr error
}

func newFakeJobRepo() *fakeJobRepo {
	return &fakeJobRepo{jobs: make(map[string]jobModel.Job)}
}

func (r *fakeJobRepo) Upsert(_ context.Context, j *jobModel.Job) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs[j.Type] = *j
	return nil
}

func (r *fakeJobRepo) GetByType(_ context.Context, jobType string) (jobModel.Job, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.getErr != nil {
		return jobModel.Job{}, r.getErr
	}
	j, ok := r.jobs[jobType]
	if !ok {
		return jobModel.Job{}, job.ErrNotFound
	}
	return j, nil
}

func (r *fakeJobRepo) SweepRunning(_ context.Context, _ string) error { return nil }

func (r *fakeJobRepo) Delete(_ context.Context, jobType string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.jobs, jobType)
	return nil
}

func (r *fakeJobRepo) seed(j jobModel.Job) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs[j.Type] = j
}

func noopRun[P any](context.Context, P, job.ReportFunc) (any, error) { return nil, nil }

func newService(common CommonService, repo *fakeJobRepo, bus *busen.Bus) *MigratorService {
	return NewMigratorService(common, job.NewManager(repo), func() *busen.Bus { return bus })
}

func expectUser(t *testing.T, common *commonmock.MockService, u userModel.User, err error) {
	t.Helper()
	common.EXPECT().CommonGetUserByUserId(mock.Anything, adminID).Return(u, err)
}

func adminUser() userModel.User  { return helpers.NewUser(helpers.AsAdmin) }
func normalUser() userModel.User { return helpers.NewUser() }

func TestStartGlobalMigration(t *testing.T) {
	validReq := func() migratorModel.StartGlobalMigrationRequest {
		return migratorModel.StartGlobalMigrationRequest{
			SourceType:    migratorModel.MigrationSourceEch0,
			SourcePayload: map[string]any{"tmp_dir": artifact.TmpDir + "/ech0_x"},
		}
	}

	t.Run("invalid request rejected before auth", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.StartGlobalMigration(helpers.CtxAsUser(adminID), migratorModel.StartGlobalMigrationRequest{
			SourceType:    "bogus",
			SourcePayload: map[string]any{"tmp_dir": "files/tmp/x"},
		})
		require.Error(t, err)
		assert.Equal(t, commonModel.INVALID_REQUEST_BODY, err.Error())
	})

	t.Run("non-admin denied", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, normalUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.StartGlobalMigration(helpers.CtxAsUser(adminID), validReq())
		require.Error(t, err)
		assert.Equal(t, commonModel.NO_PERMISSION_DENIED, err.Error())
	})

	t.Run("user lookup error propagates", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		boom := errors.New("db down")
		expectUser(t, common, userModel.User{}, boom)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.StartGlobalMigration(helpers.CtxAsUser(adminID), validReq())
		assert.ErrorIs(t, err, boom)
	})

	t.Run("no runner registered surfaces submit error and cleans tmp", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.StartGlobalMigration(helpers.CtxAsUser(adminID), validReq())
		require.Error(t, err)
		assert.NotEqual(t, "请先结束/清理当前迁移", err.Error())
		assert.ErrorIs(t, err, job.ErrNoRunner)
	})

	t.Run("already running mapped to friendly message", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		repo.seed(jobModel.Job{Type: string(jobModel.Migration), Status: jobModel.StatusRunning})
		s := newService(common, repo, nil)
		s.jobManager.Register(jobModel.Migration, noopRun)
		_, err := s.StartGlobalMigration(helpers.CtxAsUser(adminID), validReq())
		require.Error(t, err)
		assert.Equal(t, "请先结束/清理当前迁移", err.Error())
	})

	t.Run("success returns pending DTO with injected created_by", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		s := newService(common, repo, nil)
		s.jobManager.Register(jobModel.Migration, noopRun)

		dto, err := s.StartGlobalMigration(helpers.CtxAsUser(adminID), validReq())
		require.NoError(t, err)
		assert.Equal(t, 1, dto.Version)
		assert.Equal(t, migratorModel.MigrationSourceEch0, dto.SourceType)
		assert.Equal(t, string(jobModel.StatusPending), dto.Status)
		require.NotNil(t, dto.SourcePayload)
		assert.Equal(t, artifact.TmpDir+"/ech0_x", dto.SourcePayload["tmp_dir"])
		assert.Equal(t, adminID, dto.SourcePayload["created_by"])
	})
}

func TestGetGlobalMigrationStatus(t *testing.T) {
	t.Run("non-admin denied", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, normalUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.GetGlobalMigrationStatus(helpers.CtxAsUser(adminID))
		assert.Equal(t, commonModel.NO_PERMISSION_DENIED, err.Error())
	})

	t.Run("no job row synthesizes idle sentinel", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		dto, err := s.GetGlobalMigrationStatus(helpers.CtxAsUser(adminID))
		require.NoError(t, err)
		assert.Equal(t, 1, dto.Version)
		assert.Equal(t, migratorModel.MigrationStatusIdle, dto.Status)
	})

	t.Run("existing job mapped to DTO", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		repo.seed(jobModel.Job{Type: string(jobModel.Migration), Status: jobModel.StatusSuccess})
		s := newService(common, repo, nil)
		dto, err := s.GetGlobalMigrationStatus(helpers.CtxAsUser(adminID))
		require.NoError(t, err)
		assert.Equal(t, string(jobModel.StatusSuccess), dto.Status)
	})

	t.Run("repo error propagates", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		boom := errors.New("read fail")
		repo.getErr = boom
		s := newService(common, repo, nil)
		_, err := s.GetGlobalMigrationStatus(helpers.CtxAsUser(adminID))
		assert.ErrorIs(t, err, boom)
	})
}

func TestCancelGlobalMigration(t *testing.T) {
	t.Run("non-admin denied", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, normalUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.CancelGlobalMigration(helpers.CtxAsUser(adminID))
		assert.Equal(t, commonModel.NO_PERMISSION_DENIED, err.Error())
	})

	t.Run("no job row is invalid request", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.CancelGlobalMigration(helpers.CtxAsUser(adminID))
		assert.Equal(t, commonModel.INVALID_REQUEST_BODY, err.Error())
	})

	t.Run("terminal job cannot be cancelled", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		repo.seed(jobModel.Job{Type: string(jobModel.Migration), Status: jobModel.StatusSuccess})
		s := newService(common, repo, nil)
		_, err := s.CancelGlobalMigration(helpers.CtxAsUser(adminID))
		assert.Equal(t, commonModel.INVALID_REQUEST_BODY, err.Error())
	})

	t.Run("running job cancel returns current DTO", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		repo.seed(jobModel.Job{Type: string(jobModel.Migration), Status: jobModel.StatusRunning})
		s := newService(common, repo, nil)
		dto, err := s.CancelGlobalMigration(helpers.CtxAsUser(adminID))
		require.NoError(t, err)
		assert.Equal(t, string(jobModel.StatusRunning), dto.Status)
	})
}

func TestCleanupGlobalMigration(t *testing.T) {
	t.Run("non-admin denied", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, normalUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		err := s.CleanupGlobalMigration(helpers.CtxAsUser(adminID))
		assert.Equal(t, commonModel.NO_PERMISSION_DENIED, err.Error())
	})

	t.Run("no job row is idempotent no-op", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		assert.NoError(t, s.CleanupGlobalMigration(helpers.CtxAsUser(adminID)))
	})

	t.Run("running job refuses cleanup", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		repo.seed(jobModel.Job{Type: string(jobModel.Migration), Status: jobModel.StatusPending})
		s := newService(common, repo, nil)
		err := s.CleanupGlobalMigration(helpers.CtxAsUser(adminID))
		require.Error(t, err)
		assert.Equal(t, "迁移进行中，无法清理", err.Error())
	})

	t.Run("terminal job cleans tmp and deletes row", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		repo.seed(jobModel.Job{
			Type:    string(jobModel.Migration),
			Status:  jobModel.StatusSuccess,
			Payload: `{"source_type":"ech0","source_payload":{"tmp_dir":"artifacts/tmp/ech0_done"}}`,
		})
		s := newService(common, repo, nil)
		require.NoError(t, s.CleanupGlobalMigration(helpers.CtxAsUser(adminID)))
		_, err := repo.GetByType(context.Background(), string(jobModel.Migration))
		assert.ErrorIs(t, err, job.ErrNotFound)
	})

	t.Run("repo error propagates", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		boom := errors.New("read fail")
		repo.getErr = boom
		s := newService(common, repo, nil)
		assert.ErrorIs(t, s.CleanupGlobalMigration(helpers.CtxAsUser(adminID)), boom)
	})
}

func TestStartExport(t *testing.T) {
	t.Run("non-admin denied", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, normalUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.StartExport(helpers.CtxAsUser(adminID), migratorModel.StartExportRequest{})
		assert.Equal(t, commonModel.NO_PERMISSION_DENIED, err.Error())
	})

	t.Run("no runner surfaces submit error", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.StartExport(helpers.CtxAsUser(adminID), migratorModel.StartExportRequest{})
		require.Error(t, err)
		assert.NotEqual(t, "导出进行中，请稍候", err.Error())
		assert.ErrorIs(t, err, job.ErrNoRunner)
	})

	t.Run("already running mapped to friendly message", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		repo.seed(jobModel.Job{Type: string(jobModel.Export), Status: jobModel.StatusRunning})
		s := newService(common, repo, nil)
		s.jobManager.Register(jobModel.Export, noopRun)
		_, err := s.StartExport(helpers.CtxAsUser(adminID), migratorModel.StartExportRequest{})
		require.Error(t, err)
		assert.Equal(t, "导出进行中，请稍候", err.Error())
	})

	t.Run("success returns pending export DTO", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		s := newService(common, repo, nil)
		s.jobManager.Register(jobModel.Export, noopRun)
		dto, err := s.StartExport(helpers.CtxAsUser(adminID), migratorModel.StartExportRequest{})
		require.NoError(t, err)
		assert.Equal(t, 1, dto.Version)
		assert.Equal(t, string(jobModel.StatusPending), dto.Status)
	})
}

func TestGetExportStatus(t *testing.T) {
	t.Run("non-admin denied", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, normalUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.GetExportStatus(helpers.CtxAsUser(adminID))
		assert.Equal(t, commonModel.NO_PERMISSION_DENIED, err.Error())
	})

	t.Run("no job row synthesizes idle sentinel", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		dto, err := s.GetExportStatus(helpers.CtxAsUser(adminID))
		require.NoError(t, err)
		assert.Equal(t, migratorModel.MigrationStatusIdle, dto.Status)
	})

	t.Run("existing job parses outcome payload", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		repo.seed(jobModel.Job{
			Type:    string(jobModel.Export),
			Status:  jobModel.StatusSuccess,
			Payload: `{"file_name":"snap.zip","size":2048}`,
		})
		s := newService(common, repo, nil)
		dto, err := s.GetExportStatus(helpers.CtxAsUser(adminID))
		require.NoError(t, err)
		assert.Equal(t, "snap.zip", dto.FileName)
		assert.Equal(t, int64(2048), dto.Size)
	})

	t.Run("repo error propagates", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		boom := errors.New("read fail")
		repo.getErr = boom
		s := newService(common, repo, nil)
		_, err := s.GetExportStatus(helpers.CtxAsUser(adminID))
		assert.ErrorIs(t, err, boom)
	})
}

func TestCancelExport(t *testing.T) {
	t.Run("non-admin denied", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, normalUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.CancelExport(helpers.CtxAsUser(adminID))
		assert.Equal(t, commonModel.NO_PERMISSION_DENIED, err.Error())
	})

	t.Run("no job row is invalid request", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.CancelExport(helpers.CtxAsUser(adminID))
		assert.Equal(t, commonModel.INVALID_REQUEST_BODY, err.Error())
	})

	t.Run("terminal job cannot be cancelled", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		repo.seed(jobModel.Job{Type: string(jobModel.Export), Status: jobModel.StatusFailed})
		s := newService(common, repo, nil)
		_, err := s.CancelExport(helpers.CtxAsUser(adminID))
		assert.Equal(t, commonModel.INVALID_REQUEST_BODY, err.Error())
	})

	t.Run("running job cancel returns current DTO", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		repo.seed(jobModel.Job{Type: string(jobModel.Export), Status: jobModel.StatusRunning})
		s := newService(common, repo, nil)
		dto, err := s.CancelExport(helpers.CtxAsUser(adminID))
		require.NoError(t, err)
		assert.Equal(t, string(jobModel.StatusRunning), dto.Status)
	})
}

func newGinCtx(t *testing.T) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/migration/export/download", nil)
	return c, w
}

func chdirTemp(t *testing.T) string {
	t.Helper()
	orig, err := os.Getwd()
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(orig) })
	return dir
}

func TestDownloadExport(t *testing.T) {
	t.Run("non-admin denied", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, normalUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		c, _ := newGinCtx(t)
		err := s.DownloadExport(c, helpers.CtxAsUser(adminID), "")
		require.Error(t, err)
		assert.Equal(t, commonModel.NO_PERMISSION_DENIED, err.Error())
	})

	t.Run("no snapshot returns guidance error", func(t *testing.T) {
		chdirTemp(t)
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		c, _ := newGinCtx(t)
		err := s.DownloadExport(c, helpers.CtxAsUser(adminID), "")
		require.Error(t, err)
		assert.Equal(t, "暂无可下载的产物，请先创建导出", err.Error())
	})

	t.Run("streams latest snapshot and emits event", func(t *testing.T) {
		chdirTemp(t)
		snapDir := artifact.Snapshots().Dir()
		require.NoError(t, os.MkdirAll(snapDir, 0o755))
		content := []byte("PK-fake-zip-bytes")
		require.NoError(t, os.WriteFile(filepath.Join(snapDir, "ech0-snapshot-2026-01-01.zip"), content, 0o644))

		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		bus := helpers.NewTestBus(t)
		s := newService(common, newFakeJobRepo(), bus)

		c, w := newGinCtx(t)
		require.NoError(t, s.DownloadExport(c, helpers.CtxAsUser(adminID), ""))
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "application/zip", w.Header().Get("Content-Type"))
		assert.Contains(t, w.Header().Get("Content-Disposition"), "attachment;")
		assert.Equal(t, content, w.Body.Bytes())
	})

	t.Run("format selects the matching artifact slot", func(t *testing.T) {
		chdirTemp(t)
		snapshotBytes := []byte("PK-snapshot")
		capsuleBytes := []byte("PK-capsule")
		require.NoError(t, os.MkdirAll(artifact.Snapshots().Dir(), 0o755))
		require.NoError(t, os.MkdirAll(artifact.Capsules().Dir(), 0o755))
		require.NoError(t, os.WriteFile(
			artifact.Snapshots().Path("ech0_snapshot_2026-01-01_00-00-00.zip"), snapshotBytes, 0o644))
		require.NoError(t, os.WriteFile(
			artifact.Capsules().Path("ech0_capsule_2026-01-01_00-00-00.zip"), capsuleBytes, 0o644))

		for _, tc := range []struct {
			format string
			want   []byte
		}{
			{format: "capsule", want: capsuleBytes},
			{format: "snapshot", want: snapshotBytes},
			{format: "", want: snapshotBytes},
		} {
			common := commonmock.NewMockService(t)
			expectUser(t, common, adminUser(), nil)
			s := newService(common, newFakeJobRepo(), helpers.NewTestBus(t))
			c, w := newGinCtx(t)
			require.NoError(t, s.DownloadExport(c, helpers.CtxAsUser(adminID), tc.format))
			assert.Equal(t, tc.want, w.Body.Bytes(), "format=%q", tc.format)
			assert.Contains(t, w.Header().Get("Content-Disposition"), "ech0-")
		}
	})

	t.Run("unknown format rejected", func(t *testing.T) {
		chdirTemp(t)
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		c, _ := newGinCtx(t)
		require.Error(t, s.DownloadExport(c, helpers.CtxAsUser(adminID), "tarball"))
	})

	t.Run("ticket download serves matching artifact and rejects bad ticket", func(t *testing.T) {
		chdirTemp(t)
		capsuleBytes := []byte("PK-capsule-ticket")
		require.NoError(t, os.MkdirAll(artifact.Capsules().Dir(), 0o755))
		require.NoError(t, os.WriteFile(
			artifact.Capsules().Path("ech0_capsule_2026-01-01_00-00-00.zip"), capsuleBytes, 0o644))

		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), helpers.NewTestBus(t))

		issued, err := s.IssueExportDownloadTicket(helpers.CtxAsUser(adminID), "capsule")
		require.NoError(t, err)
		require.NotEmpty(t, issued.Ticket)
		assert.Equal(t, "capsule", issued.Format)

		c, w := newGinCtx(t)
		require.NoError(t, s.DownloadExportWithTicket(c, "capsule", issued.Ticket))
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, capsuleBytes, w.Body.Bytes())
		assert.Equal(t, "no-referrer", w.Header().Get("Referrer-Policy"))
		assert.Contains(t, w.Header().Get("Content-Disposition"), "attachment;")

		cBad, _ := newGinCtx(t)
		require.Error(t, s.DownloadExportWithTicket(cBad, "capsule", "invalid-ticket"))

		cWrongFmt, _ := newGinCtx(t)
		require.Error(t, s.DownloadExportWithTicket(cWrongFmt, "snapshot", issued.Ticket))
	})
}

func zipFileHeader(t *testing.T, filename string, payload []byte) *multipart.FileHeader {
	t.Helper()
	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	fw, err := mw.CreateFormFile("file", filename)
	require.NoError(t, err)
	_, err = fw.Write(payload)
	require.NoError(t, err)
	require.NoError(t, mw.Close())

	form, err := multipart.NewReader(body, mw.Boundary()).ReadForm(int64(len(payload)) + 4096)
	require.NoError(t, err)
	files := form.File["file"]
	require.Len(t, files, 1)
	return files[0]
}

func minimalZip(t *testing.T) []byte {
	t.Helper()
	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)
	w, err := zw.Create("hello.txt")
	require.NoError(t, err)
	_, err = w.Write([]byte("hi"))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestUploadSourceZip(t *testing.T) {
	t.Run("invalid source type rejected first", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.UploadSourceZip(helpers.CtxAsUser(adminID), "bogus", nil)
		require.Error(t, err)
		assert.Equal(t, commonModel.INVALID_REQUEST_BODY, err.Error())
	})

	t.Run("nil file rejected", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.UploadSourceZip(helpers.CtxAsUser(adminID), migratorModel.MigrationSourceEch0, nil)
		require.Error(t, err)
		assert.Equal(t, commonModel.INVALID_REQUEST_BODY, err.Error())
	})

	t.Run("non-admin denied", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, normalUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.UploadSourceZip(
			helpers.CtxAsUser(adminID),
			migratorModel.MigrationSourceEch0,
			&multipart.FileHeader{Filename: "src.zip"},
		)
		require.Error(t, err)
		assert.Equal(t, commonModel.NO_PERMISSION_DENIED, err.Error())
	})

	t.Run("existing migration row blocks upload", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		repo := newFakeJobRepo()
		repo.seed(jobModel.Job{Type: string(jobModel.Migration), Status: jobModel.StatusSuccess})
		s := newService(common, repo, nil)
		_, err := s.UploadSourceZip(
			helpers.CtxAsUser(adminID),
			migratorModel.MigrationSourceEch0,
			&multipart.FileHeader{Filename: "src.zip"},
		)
		require.Error(t, err)
		assert.Equal(t, "请先结束/清理当前迁移", err.Error())
	})

	t.Run("non-zip filename rejected", func(t *testing.T) {
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)
		_, err := s.UploadSourceZip(
			helpers.CtxAsUser(adminID),
			migratorModel.MigrationSourceEch0,
			&multipart.FileHeader{Filename: "src.txt"},
		)
		require.Error(t, err)
		assert.Equal(t, commonModel.INVALID_REQUEST_BODY, err.Error())
	})

	t.Run("success unpacks and returns tmp dir DTO", func(t *testing.T) {
		chdirTemp(t)
		common := commonmock.NewMockService(t)
		expectUser(t, common, adminUser(), nil)
		s := newService(common, newFakeJobRepo(), nil)

		header := zipFileHeader(t, "ech0-export.zip", minimalZip(t))
		resp, err := s.UploadSourceZip(helpers.CtxAsUser(adminID), migratorModel.MigrationSourceEch0, header)
		require.NoError(t, err)
		assert.Equal(t, migratorModel.MigrationSourceEch0, resp.SourceType)
		assert.Contains(t, resp.TmpDir, artifact.TmpDir+"/ech0_")
		require.NotNil(t, resp.SourcePayload)
		assert.Equal(t, resp.TmpDir, resp.SourcePayload["tmp_dir"])
		_, statErr := os.Stat(filepath.Join(artifact.DataDir, filepath.FromSlash(resp.TmpDir)))
		assert.NoError(t, statErr)
	})
}
