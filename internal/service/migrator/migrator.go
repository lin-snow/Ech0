// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lin-snow/ech0/internal/event"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/internal/job"
	coreMigrator "github.com/lin-snow/ech0/internal/migrator"
	"github.com/lin-snow/ech0/internal/migrator/artifact"
	snapshot "github.com/lin-snow/ech0/internal/migrator/snapshot"
	commonModel "github.com/lin-snow/ech0/internal/model/common"
	jobModel "github.com/lin-snow/ech0/internal/model/job"
	migratorModel "github.com/lin-snow/ech0/internal/model/migrator"
	uuidUtil "github.com/lin-snow/ech0/internal/util/uuid"
	"github.com/lin-snow/ech0/pkg/busen"
	"github.com/lin-snow/ech0/pkg/viewer"
)

const exportDownloadTicketTTL = 2 * time.Minute

type exportDownloadTicket struct {
	format    string
	expiresAt time.Time
}

type MigratorService struct {
	commonService CommonService
	jobManager    *job.Manager
	bus           *busen.Bus

	ticketMu sync.Mutex
	tickets  map[string]exportDownloadTicket
}

func NewMigratorService(
	commonService CommonService,
	jobManager *job.Manager,
	busProvider func() *busen.Bus,
) *MigratorService {
	return &MigratorService{
		commonService: commonService,
		jobManager:    jobManager,
		bus:           busProvider(),
	}
}

func (s *MigratorService) DownloadExport(ctx *gin.Context, reqCtx context.Context, format string) error {
	if _, err := s.ensureAdmin(reqCtx); err != nil {
		return err
	}
	return s.serveExportArtifact(ctx, format)
}

func (s *MigratorService) IssueExportDownloadTicket(ctx context.Context, format string) (migratorModel.ExportDownloadTicketDTO, error) {
	if _, err := s.ensureAdmin(ctx); err != nil {
		return migratorModel.ExportDownloadTicketDTO{}, err
	}

	format, err := normalizeExportFormat(format)
	if err != nil {
		return migratorModel.ExportDownloadTicketDTO{}, err
	}

	if _, err := latestArtifactPath(format); err != nil {
		return migratorModel.ExportDownloadTicketDTO{}, err
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return migratorModel.ExportDownloadTicketDTO{}, fmt.Errorf("generate download ticket: %w", err)
	}
	ticket := hex.EncodeToString(raw)
	now := time.Now().UTC()
	expiresAt := now.Add(exportDownloadTicketTTL)

	s.ticketMu.Lock()
	if s.tickets == nil {
		s.tickets = make(map[string]exportDownloadTicket)
	}
	for k, v := range s.tickets {
		if now.After(v.expiresAt) {
			delete(s.tickets, k)
		}
	}
	s.tickets[ticket] = exportDownloadTicket{
		format:    format,
		expiresAt: expiresAt,
	}
	s.ticketMu.Unlock()

	return migratorModel.ExportDownloadTicketDTO{
		Ticket:    ticket,
		Format:    format,
		ExpiresAt: expiresAt.Unix(),
	}, nil
}

func (s *MigratorService) DownloadExportWithTicket(ctx *gin.Context, format string, ticket string) error {
	ticket = strings.TrimSpace(ticket)
	if ticket == "" {
		return errors.New("下载凭证无效或已过期")
	}

	format, err := normalizeExportFormat(format)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	s.ticketMu.Lock()
	entry, ok := s.tickets[ticket]
	if ok && now.After(entry.expiresAt) {
		delete(s.tickets, ticket)
		ok = false
	}
	s.ticketMu.Unlock()

	if !ok || entry.format != format {
		return errors.New("下载凭证无效或已过期")
	}

	return s.serveExportArtifact(ctx, format)
}

func latestArtifactPath(format string) (string, error) {
	slot := artifact.Snapshots()
	if format == migratorModel.ExportFormatCapsule {
		slot = artifact.Capsules()
	}

	artifactPath, err := slot.Latest()
	if errors.Is(err, artifact.ErrNone) {
		return "", errors.New("暂无可下载的产物，请先创建导出")
	}
	if err != nil {
		return "", err
	}
	return artifactPath, nil
}

func (s *MigratorService) serveExportArtifact(ctx *gin.Context, format string) error {
	format, err := normalizeExportFormat(format)
	if err != nil {
		return err
	}

	artifactPath, err := latestArtifactPath(format)
	if err != nil {
		return err
	}

	info, err := os.Stat(artifactPath)
	if err != nil {
		return err
	}

	filename := fmt.Sprintf("ech0-%s-%s.zip", format, time.Now().UTC().Format("2006-01-02-150405"))

	ctx.Writer.Header().Set("Content-Type", "application/zip")
	ctx.Writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	ctx.Writer.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	ctx.Writer.Header().Set("Referrer-Policy", "no-referrer")
	ctx.File(artifactPath)

	eventbus.Notify(context.Background(), s.bus, event.SystemExport{Info: "System export completed", Size: info.Size()})

	return nil
}

func (s *MigratorService) UploadSourceZip(
	ctx context.Context,
	sourceType string,
	file *multipart.FileHeader,
) (migratorModel.UploadMigrationSourceZipResponse, error) {
	if err := validateSourceType(sourceType); err != nil {
		return migratorModel.UploadMigrationSourceZipResponse{}, err
	}
	if file == nil {
		return migratorModel.UploadMigrationSourceZipResponse{}, errors.New(commonModel.INVALID_REQUEST_BODY)
	}

	userID := viewer.MustFromContext(ctx).UserID()
	user, err := s.commonService.CommonGetUserByUserId(ctx, userID)
	if err != nil {
		return migratorModel.UploadMigrationSourceZipResponse{}, err
	}
	if !user.IsAdmin {
		return migratorModel.UploadMigrationSourceZipResponse{}, errors.New(commonModel.NO_PERMISSION_DENIED)
	}
	if _, err := s.jobManager.Get(ctx, jobModel.Migration); err == nil {
		return migratorModel.UploadMigrationSourceZipResponse{}, errors.New("请先结束/清理当前迁移")
	} else if !errors.Is(err, job.ErrNotFound) {
		return migratorModel.UploadMigrationSourceZipResponse{}, err
	}

	if !strings.HasSuffix(strings.ToLower(file.Filename), ".zip") {
		return migratorModel.UploadMigrationSourceZipResponse{}, errors.New(commonModel.INVALID_REQUEST_BODY)
	}

	baseTmpDir := artifact.TmpRoot()
	if err := os.MkdirAll(baseTmpDir, 0o755); err != nil {
		return migratorModel.UploadMigrationSourceZipResponse{}, fmt.Errorf("create migration tmp dir: %w", err)
	}

	uploadID := uuidUtil.NewV7()
	folderName := fmt.Sprintf("%s_%s", strings.TrimSpace(sourceType), uploadID)
	zipPath := filepath.Join(baseTmpDir, folderName+".zip")
	extractDir := filepath.Join(baseTmpDir, folderName)

	if err := saveMultipartFile(file, zipPath); err != nil {
		return migratorModel.UploadMigrationSourceZipResponse{}, fmt.Errorf("save uploaded zip: %w", err)
	}
	defer func() {
		_ = os.Remove(zipPath)
	}()

	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return migratorModel.UploadMigrationSourceZipResponse{}, fmt.Errorf("create extract dir: %w", err)
	}
	if err := snapshot.Unpack(zipPath, extractDir); err != nil {
		_ = os.RemoveAll(extractDir)
		return migratorModel.UploadMigrationSourceZipResponse{}, fmt.Errorf("unpack migration zip: %w", err)
	}

	relativeTmpDir := filepath.ToSlash(filepath.Join(artifact.TmpDir, folderName))
	return migratorModel.UploadMigrationSourceZipResponse{
		SourceType:    sourceType,
		TmpDir:        relativeTmpDir,
		SourcePayload: map[string]any{"tmp_dir": relativeTmpDir},
	}, nil
}

func (s *MigratorService) StartGlobalMigration(
	ctx context.Context,
	req migratorModel.StartGlobalMigrationRequest,
) (migratorModel.GlobalMigrationStateDTO, error) {
	if err := validateStartRequest(req); err != nil {
		return migratorModel.GlobalMigrationStateDTO{}, err
	}
	adminUserID, err := s.ensureAdmin(ctx)
	if err != nil {
		return migratorModel.GlobalMigrationStateDTO{}, err
	}

	sourcePayload := cloneMap(req.SourcePayload)
	if _, ok := sourcePayload["created_by"]; !ok {
		sourcePayload["created_by"] = adminUserID
	}
	jb, err := s.jobManager.Submit(ctx, jobModel.Migration, migratorModel.MigrationPayload{
		SourceType:    strings.TrimSpace(req.SourceType),
		SourcePayload: sourcePayload,
	})
	if err != nil {
		_ = coreMigrator.CleanupTmpDirFromPayload(req.SourcePayload)
		if errors.Is(err, job.ErrAlreadyRunning) {
			return migratorModel.GlobalMigrationStateDTO{}, errors.New("请先结束/清理当前迁移")
		}
		return migratorModel.GlobalMigrationStateDTO{}, err
	}
	return s.jobToDTO(jb), nil
}

func (s *MigratorService) GetGlobalMigrationStatus(ctx context.Context) (migratorModel.GlobalMigrationStateDTO, error) {
	if _, err := s.ensureAdmin(ctx); err != nil {
		return migratorModel.GlobalMigrationStateDTO{}, err
	}
	jb, err := s.jobManager.Get(ctx, jobModel.Migration)
	if errors.Is(err, job.ErrNotFound) {
		return migratorModel.GlobalMigrationStateDTO{Version: 1, Status: migratorModel.MigrationStatusIdle}, nil
	}
	if err != nil {
		return migratorModel.GlobalMigrationStateDTO{}, err
	}
	return s.jobToDTO(jb), nil
}

func (s *MigratorService) CancelGlobalMigration(ctx context.Context) (migratorModel.GlobalMigrationStateDTO, error) {
	if _, err := s.ensureAdmin(ctx); err != nil {
		return migratorModel.GlobalMigrationStateDTO{}, err
	}
	jb, err := s.jobManager.Get(ctx, jobModel.Migration)
	if errors.Is(err, job.ErrNotFound) {
		return migratorModel.GlobalMigrationStateDTO{}, errors.New(commonModel.INVALID_REQUEST_BODY)
	}
	if err != nil {
		return migratorModel.GlobalMigrationStateDTO{}, err
	}
	if jb.Status != jobModel.StatusPending && jb.Status != jobModel.StatusRunning {
		return migratorModel.GlobalMigrationStateDTO{}, errors.New(commonModel.INVALID_REQUEST_BODY)
	}
	_ = s.jobManager.Cancel(jobModel.Migration)
	jb, err = s.jobManager.Get(ctx, jobModel.Migration)
	if err != nil {
		return migratorModel.GlobalMigrationStateDTO{}, err
	}
	return s.jobToDTO(jb), nil
}

func (s *MigratorService) CleanupGlobalMigration(ctx context.Context) error {
	if _, err := s.ensureAdmin(ctx); err != nil {
		return err
	}
	jb, err := s.jobManager.Get(ctx, jobModel.Migration)
	if errors.Is(err, job.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if jb.Status == jobModel.StatusPending || jb.Status == jobModel.StatusRunning {
		return errors.New("迁移进行中，无法清理")
	}
	var payload migratorModel.MigrationPayload
	if jb.Payload != "" {
		_ = json.Unmarshal([]byte(jb.Payload), &payload)
	}
	if err := coreMigrator.CleanupTmpDirFromPayload(payload.SourcePayload); err != nil {
		return fmt.Errorf("cleanup migration tmp dir: %w", err)
	}
	return s.jobManager.Delete(ctx, jobModel.Migration)
}

func (s *MigratorService) StartExport(
	ctx context.Context,
	req migratorModel.StartExportRequest,
) (migratorModel.ExportStateDTO, error) {
	if _, err := s.ensureAdmin(ctx); err != nil {
		return migratorModel.ExportStateDTO{}, err
	}
	format, err := normalizeExportFormat(req.Format)
	if err != nil {
		return migratorModel.ExportStateDTO{}, err
	}
	jb, err := s.jobManager.Submit(ctx, jobModel.Export, migratorModel.ExportPayload{
		Format:         format,
		IncludePrivate: format == migratorModel.ExportFormatCapsule && req.IncludePrivate,
	})
	if err != nil {
		if errors.Is(err, job.ErrAlreadyRunning) {
			return migratorModel.ExportStateDTO{}, errors.New("导出进行中，请稍候")
		}
		return migratorModel.ExportStateDTO{}, err
	}
	return s.jobExportToDTO(jb), nil
}

func (s *MigratorService) GetExportStatus(ctx context.Context) (migratorModel.ExportStateDTO, error) {
	if _, err := s.ensureAdmin(ctx); err != nil {
		return migratorModel.ExportStateDTO{}, err
	}
	jb, err := s.jobManager.Get(ctx, jobModel.Export)
	if errors.Is(err, job.ErrNotFound) {
		return migratorModel.ExportStateDTO{Version: 1, Status: migratorModel.MigrationStatusIdle}, nil
	}
	if err != nil {
		return migratorModel.ExportStateDTO{}, err
	}
	return s.jobExportToDTO(jb), nil
}

func (s *MigratorService) CancelExport(ctx context.Context) (migratorModel.ExportStateDTO, error) {
	if _, err := s.ensureAdmin(ctx); err != nil {
		return migratorModel.ExportStateDTO{}, err
	}
	jb, err := s.jobManager.Get(ctx, jobModel.Export)
	if errors.Is(err, job.ErrNotFound) {
		return migratorModel.ExportStateDTO{}, errors.New(commonModel.INVALID_REQUEST_BODY)
	}
	if err != nil {
		return migratorModel.ExportStateDTO{}, err
	}
	if jb.Status != jobModel.StatusPending && jb.Status != jobModel.StatusRunning {
		return migratorModel.ExportStateDTO{}, errors.New(commonModel.INVALID_REQUEST_BODY)
	}
	_ = s.jobManager.Cancel(jobModel.Export)
	jb, err = s.jobManager.Get(ctx, jobModel.Export)
	if err != nil {
		return migratorModel.ExportStateDTO{}, err
	}
	return s.jobExportToDTO(jb), nil
}

func (s *MigratorService) jobExportToDTO(jb jobModel.Job) migratorModel.ExportStateDTO {
	dto := migratorModel.ExportStateDTO{
		Version:      1,
		Status:       string(jb.Status),
		Phase:        jb.Phase,
		ErrorMessage: jb.Error,
		StartedAt:    jb.StartedAt,
		FinishedAt:   jb.FinishedAt,
	}
	if jb.Payload != "" {
		var outcome struct {
			FileName string `json:"file_name"`
			Size     int64  `json:"size"`
			Format   string `json:"format"`
		}
		if err := json.Unmarshal([]byte(jb.Payload), &outcome); err == nil {
			dto.FileName = outcome.FileName
			dto.Size = outcome.Size
			dto.Format = outcome.Format
		}
	}
	if dto.Format == "" {
		dto.Format = migratorModel.ExportFormatSnapshot
	}
	if jb.UpdatedAt != 0 {
		updatedAt := jb.UpdatedAt
		dto.UpdatedAt = &updatedAt
	}
	return dto
}

func (s *MigratorService) jobToDTO(jb jobModel.Job) migratorModel.GlobalMigrationStateDTO {
	var payload migratorModel.MigrationPayload
	if jb.Payload != "" {
		_ = json.Unmarshal([]byte(jb.Payload), &payload)
	}
	dto := migratorModel.GlobalMigrationStateDTO{
		Version:       1,
		SourceType:    payload.SourceType,
		Status:        string(jb.Status),
		Phase:         jb.Phase,
		ErrorMessage:  jb.Error,
		SourcePayload: payload.SourcePayload,
		StartedAt:     jb.StartedAt,
		FinishedAt:    jb.FinishedAt,
	}
	if jb.UpdatedAt != 0 {
		updatedAt := jb.UpdatedAt
		dto.UpdatedAt = &updatedAt
	}
	return dto
}

func validateStartRequest(req migratorModel.StartGlobalMigrationRequest) error {
	if err := validateSourceType(req.SourceType); err != nil {
		return err
	}
	tmpDir, ok := req.SourcePayload["tmp_dir"].(string)
	if !ok || strings.TrimSpace(tmpDir) == "" {
		return errors.New(commonModel.INVALID_REQUEST_BODY)
	}
	return nil
}

func (s *MigratorService) ensureAdmin(ctx context.Context) (string, error) {
	userID := viewer.MustFromContext(ctx).UserID()
	user, err := s.commonService.CommonGetUserByUserId(ctx, userID)
	if err != nil {
		return "", err
	}
	if !user.IsAdmin {
		return "", errors.New(commonModel.NO_PERMISSION_DENIED)
	}
	return userID, nil
}

func validateSourceType(sourceType string) error {
	switch strings.TrimSpace(sourceType) {
	case migratorModel.MigrationSourceMemos,
		migratorModel.MigrationSourceEch0,
		migratorModel.MigrationSourceCapsule:
		return nil
	default:
		return errors.New(commonModel.INVALID_REQUEST_BODY)
	}
}

func normalizeExportFormat(format string) (string, error) {
	switch strings.TrimSpace(format) {
	case "", migratorModel.ExportFormatSnapshot:
		return migratorModel.ExportFormatSnapshot, nil
	case migratorModel.ExportFormatCapsule:
		return migratorModel.ExportFormatCapsule, nil
	default:
		return "", errors.New(commonModel.INVALID_REQUEST_BODY)
	}
}

func saveMultipartFile(file *multipart.FileHeader, dstPath string) error {
	src, err := file.Open()
	if err != nil {
		return err
	}
	defer func() {
		_ = src.Close()
	}()

	dst, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer func() {
		_ = dst.Close()
	}()

	_, err = io.Copy(dst, src)
	return err
}

func cloneMap(input map[string]any) map[string]any {
	if len(input) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(input))
	maps.Copy(out, input)
	return out
}
