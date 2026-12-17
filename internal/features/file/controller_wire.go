package file

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
)

type storageResponse struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Label         string `json:"label,omitempty"`
	Enabled       bool   `json:"enabled"`
	Ready         bool   `json:"ready"`
	MaxObjectSize int64  `json:"maxObjectSize,omitempty"`
}

// storageListResponse is the mount list. Default is the instance's configured
// upload mount and is present only on the uploader view.
type storageListResponse struct {
	Storages []storageResponse `json:"storages"`
	Default  string            `json:"default,omitempty"`
}

// metaBody is the wire shape of display metadata: kind selects how payload is
// read, payload is the typed object for that kind. An entry that does not
// decode, or does not survive clamping, is dropped — metadata never fails an
// upload.
type metaBody struct {
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

func (b *metaBody) entity() *entity.FileMeta {
	if b == nil || b.Kind == "" || len(b.Payload) == 0 {
		return nil
	}
	kind := entity.MetaKind(b.Kind)
	typed, err := entity.DecodePayload(kind, b.Payload)
	if err != nil {
		return nil
	}
	meta, err := entity.NewFileMeta(entity.FileID{}, kind, typed, time.Now())
	if err != nil {
		return nil
	}
	return meta
}

// decodeMetaList parses the optional `meta` multipart field: a JSON array
// aligned with the `file` parts. A length mismatch is a client bug, so the
// whole request is refused rather than half-attributed.
func decodeMetaList(raw string, count int) ([]*entity.FileMeta, *apierror.Error) {
	out := make([]*entity.FileMeta, count)
	if raw == "" {
		return out, nil
	}
	if len(raw) > 64<<10 {
		return nil, apierror.InvalidField("meta", "too large")
	}
	var listed []*metaBody
	if err := json.Unmarshal([]byte(raw), &listed); err != nil {
		return nil, apierror.InvalidField("meta", "must be a JSON array")
	}
	if len(listed) != count {
		return nil, apierror.InvalidField("meta", "one entry per file is required")
	}
	for i, body := range listed {
		out[i] = body.entity()
	}
	return out, nil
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

// writeProto answers with the gateway's encoding so a hand-written route and a
// transcoded RPC render the same message to identical JSON.
func writeProto(w http.ResponseWriter, r *http.Request, status int, message proto.Message) {
	body, err := protojson.MarshalOptions{EmitDefaultValues: true}.Marshal(message)
	if err != nil {
		apierror.Write(w, r, apierror.Internal(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
