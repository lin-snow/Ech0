package file

import (
	"net/http"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/ratelimit"
)

// livePhotoRequest names the shape and the already-stored files. The family
// selects the walk; the bytes still decide the roles and the verdict.
type livePhotoRequest struct {
	Family string   `json:"family"`
	Files  []string `json:"files"`
}

type livePhotoResponse struct {
	Detected bool            `json:"detected"`
	Family   string          `json:"family"`
	Reason   string          `json:"reason,omitempty"`
	GroupID  string          `json:"groupId,omitempty"`
	Files    []livePhotoFile `json:"files,omitempty"`
}

type livePhotoFile struct {
	FileID string          `json:"fileId"`
	Role   string          `json:"role"`
	Motion livePhotoMotion `json:"motion"`
}

type livePhotoMotion struct {
	Family                  string `json:"family"`
	Role                    string `json:"role"`
	GroupID                 string `json:"groupId,omitempty"`
	PresentationTimestampUS int64  `json:"presentationTimestampUs,omitempty"`
	VideoOffset             int64  `json:"videoOffset,omitempty"`
	VideoLength             int64  `json:"videoLength,omitempty"`
	VideoFormat             string `json:"videoFormat,omitempty"`
}

func (h *FileRoutes) livePhoto(w http.ResponseWriter, r *http.Request) {
	actor, err := require(r.Context(), authz.FileUpdate)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if _, ok := h.limitUser(w, r, ratelimit.ScopeUploadUser, actor); !ok {
		return
	}

	var body livePhotoRequest
	if apiErr := decodeJSON(w, r, &body); apiErr != nil {
		apierror.Write(w, r, apiErr)
		return
	}
	ids := make([]entity.FileID, len(body.Files))
	for i, raw := range body.Files {
		id, ok := entity.ParseFileID(raw)
		if !ok {
			// An unparsable id is indistinguishable from a missing file.
			apierror.Write(w, r, apierror.NotFound("file", raw))
			return
		}
		ids[i] = id
	}

	result, err := h.svc.AnalyzeLivePhoto(r.Context(), actor, AnalyzeInput{
		Family: body.Family,
		IDs:    ids,
	})
	if err != nil {
		apierror.Write(w, r, err)
		return
	}

	response := livePhotoResponse{
		Detected: result.Detected,
		Family:   body.Family,
		Reason:   result.Reason,
		GroupID:  result.GroupID,
	}
	if result.Detected {
		response.Files = make([]livePhotoFile, 0, len(result.Files))
		for _, file := range result.Files {
			response.Files = append(response.Files, livePhotoFile{
				FileID: file.File.ID.Format(),
				Role:   string(file.Role),
				Motion: livePhotoMotion{
					Family:                  string(file.Motion.Family),
					Role:                    string(file.Motion.Role),
					GroupID:                 file.Motion.GroupID,
					PresentationTimestampUS: file.Motion.PresentationTimestampUS,
					VideoOffset:             file.Motion.VideoOffset,
					VideoLength:             file.Motion.VideoLength,
					VideoFormat:             file.Motion.VideoFormat,
				},
			})
		}
	}
	writeJSON(w, http.StatusOK, response)
}
