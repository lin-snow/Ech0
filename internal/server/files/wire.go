package files

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
)

type fileResponse struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	ContentType string `json:"content_type"`
	URL         string `json:"url,omitempty"`
	ETag        string `json:"etag"`
	CreatedAt   string `json:"created_at"`
}

type uploadListResponse struct {
	Files []fileResponse `json:"files"`
}

type storageResponse struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Label         string `json:"label,omitempty"`
	Enabled       bool   `json:"enabled"`
	Ready         bool   `json:"ready"`
	MaxObjectSize int64  `json:"max_object_size,omitempty"`
}

type storageListResponse struct {
	Storages []storageResponse `json:"storages"`
}

func parseFileID(value string) (entity.FileID, *apierror.Error) {
	id, ok := entity.ParseFileID(value)
	if !ok {
		return entity.FileID{}, apierror.InvalidField("id", "invalid file id")
	}
	return id, nil
}

func toFileResponse(file entity.File) fileResponse {
	return fileResponse{
		ID:          file.ID.Format(),
		Kind:        string(file.Kind),
		Name:        file.Name,
		Size:        file.Size,
		ContentType: file.MIMEType,
		URL:         file.URL,
		ETag:        file.ResourceETag(),
		CreatedAt:   file.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) *apierror.Error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return payloadTooLarge()
		}
		return apierror.InvalidField("body", "invalid JSON body")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
