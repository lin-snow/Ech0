package files

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/storage"
)

func (h *Handler) content(w http.ResponseWriter, r *http.Request) {
	id, apiErr := parseFileID(r.PathValue("id"))
	if apiErr != nil {
		apierror.Write(w, r, apiErr)
		return
	}

	actor, _ := authz.From(r.Context())
	var file entity.File
	var source *storage.Object
	var byteRange *storage.Range

	if raw := r.Header.Get("Range"); raw != "" {
		var err error
		file, err = h.svc.Get(r.Context(), actor, id)
		if err != nil {
			apierror.Write(w, r, err)
			return
		}
		etag := file.ContentEtag()
		if etag != "" {
			w.Header().Set("ETag", etag)
		}
		w.Header().Set("Accept-Ranges", "bytes")
		if etag != "" && noneMatch(r, etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if file.Kind != entity.FileKindLinked && ifRangeMatches(r.Header.Get("If-Range"), etag) {
			parsed, result := parseRange(raw, file.Size)
			switch result {
			case rangeIgnored:
				// No usable range: serve the whole file.
			case rangeUnsatisfiable:
				w.Header().Set("Content-Range", "bytes */"+strconv.FormatInt(file.Size, 10))
				apierror.Write(w, r, rangeNotSatisfiable())
				return
			case rangeOK:
				byteRange = parsed
			}
		}
		_, source, err = h.svc.Content(r.Context(), actor, id, byteRange)
		if err != nil {
			apierror.Write(w, r, err)
			return
		}
	} else {
		var err error
		file, source, err = h.svc.Content(r.Context(), actor, id, nil)
		if err != nil {
			apierror.Write(w, r, err)
			return
		}
		etag := file.ContentEtag()
		if etag != "" {
			w.Header().Set("ETag", etag)
		}
		w.Header().Set("Accept-Ranges", "bytes")
		if etag != "" && noneMatch(r, etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	if source.Body != nil {
		defer func() { _ = source.Body.Close() }()
	}

	if source.URL != "" {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Location", source.URL)
		w.WriteHeader(http.StatusFound)
		return
	}
	if source.Body == nil {
		apierror.Write(w, r, apierror.Internal(errors.New("file source has neither body nor URL")))
		return
	}

	contentType := source.ContentType
	if contentType == "" {
		contentType = file.MIMEType
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", contentDisposition(file.Name, contentType))
	if !source.ModTime.IsZero() {
		w.Header().Set("Last-Modified", source.ModTime.UTC().Format(http.TimeFormat))
	}
	if source.ETag != "" {
		w.Header().Set("ETag", source.ETag)
	}

	size := source.Size
	if size <= 0 {
		size = file.Size
	}

	status := http.StatusOK
	length := size
	if source.Range != nil && source.Range.Length > 0 {
		status = http.StatusPartialContent
		length = source.Range.Length
		end := source.Range.Offset + source.Range.Length - 1
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", source.Range.Offset, end, size))
	}
	w.Header().Set("Content-Length", strconv.FormatInt(length, 10))

	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.Copy(w, source.Body)
}

func contentDisposition(name, contentType string) string {
	disposition := "attachment"
	switch {
	case strings.HasPrefix(contentType, "image/") && contentType != "image/svg+xml",
		strings.HasPrefix(contentType, "audio/"),
		strings.HasPrefix(contentType, "video/"):
		disposition = "inline"
	}
	if name == "" {
		name = "file"
	}
	value := mime.FormatMediaType(disposition, map[string]string{"filename": name})
	if value == "" {
		return disposition
	}
	return value
}
