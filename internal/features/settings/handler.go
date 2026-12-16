package settings

import (
	"context"

	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// LogoFiles is the consumer-side slice of the file service settings needs:
// claiming a freshly uploaded upload as the instance logo.
type LogoFiles interface {
	ClaimSystem(ctx context.Context, fileID string) error
}

// Handler adapts SettingService to the protobuf SettingsService contract.
type Handler struct {
	apipb.UnimplementedSettingsServiceServer
	svc   *SettingService
	files LogoFiles
}

func NewHandler(svc *SettingService, files LogoFiles) *Handler {
	return &Handler{svc: svc, files: files}
}
