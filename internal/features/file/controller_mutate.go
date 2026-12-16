package file

import (
	"net/http"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/storage"
)

func (h *FileRoutes) storages(w http.ResponseWriter, r *http.Request) {
	actor, err := require(r.Context(), authz.FileManage)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	mounts, err := h.svc.Storages(r.Context(), actor)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeStorages(w, mounts, "")
}

// uploadStorages is the uploader's menu: only enabled, usable mounts that can
// accept a new object. The admin /storages view still lists every mount.
func (h *FileRoutes) uploadStorages(w http.ResponseWriter, r *http.Request) {
	actor, err := require(r.Context(), authz.FileCreate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	mounts, err := h.svc.UploadStorages(r.Context(), actor)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	writeStorages(w, mounts, h.svc.DefaultStorage())
}

func writeStorages(w http.ResponseWriter, mounts []storage.Mount, defaultID string) {
	out := make([]storageResponse, 0, len(mounts))
	for _, mount := range mounts {
		out = append(out, storageResponse{
			ID:            mount.ID,
			Type:          string(mount.Kind),
			Label:         mount.Label,
			Enabled:       mount.Enabled,
			Ready:         mount.Ready,
			MaxObjectSize: mount.MaxObjectSize,
		})
	}
	writeJSON(w, http.StatusOK, storageListResponse{Storages: out, Default: defaultID})
}
