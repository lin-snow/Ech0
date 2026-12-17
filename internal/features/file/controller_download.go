package file

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/storage"
)

func (h *FileRoutes) content(w http.ResponseWriter, r *http.Request) {
	id, apiErr := parseFileID(r.PathValue("id"))
	if apiErr != nil {
		apierror.Write(w, r, apiErr)
		return
	}

	actor, _ := authz.From(r.Context())
	file, err := h.svc.Get(r.Context(), actor, id)
	if err != nil {
		apierror.Write(w, r, err)
		return
	}

	if r.URL.Query().Get("motion") == "true" {
		h.contentMotion(w, r, file)
		return
	}

	etag := file.ContentEtag()
	if etag != "" {
		w.Header().Set("ETag", etag)
	}
	if file.Kind == entity.FileKindManaged {
		// Private bytes: never shared, always revalidated. A 304 costs one row
		// read and never touches the mount.
		w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
		w.Header().Set("Accept-Ranges", "bytes")
	}
	if etag != "" && noneMatch(r, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	var byteRange *storage.Range
	if raw := r.Header.Get("Range"); raw != "" && file.Kind == entity.FileKindManaged {
		if ifRangeMatches(r.Header.Get("If-Range"), etag) {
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
	}

	source, err := h.svc.Open(r.Context(), file, byteRange)
	if err != nil {
		apierror.Write(w, r, err)
		return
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

// contentMotion serves the clip inside one managed object: the stored offsets
// are absolute, while Range and Content-Range are relative to the clip.
func (h *FileRoutes) contentMotion(w http.ResponseWriter, r *http.Request, file entity.File) {
	motion := (*entity.MotionMeta)(nil)
	if file.Meta != nil {
		motion = file.Meta.MotionMeta()
	}
	if file.Kind != entity.FileKindManaged || motion == nil ||
		motion.Role != entity.MotionRoleMotion ||
		motion.VideoOffset < 0 || motion.VideoLength <= 0 ||
		motion.VideoOffset > file.Size || motion.VideoLength > file.Size-motion.VideoOffset {
		apierror.Write(w, r, apierror.NotFound("file", file.ID.String()))
		return
	}

	etag := ""
	if base := file.ContentEtag(); base != "" {
		etag = base + "-motion"
		w.Header().Set("ETag", etag)
	}
	w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
	w.Header().Set("Accept-Ranges", "bytes")
	if etag != "" && noneMatch(r, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	window := motion.VideoLength
	start, end := int64(0), window-1
	status := http.StatusOK
	if raw := r.Header.Get("Range"); raw != "" && ifRangeMatches(r.Header.Get("If-Range"), etag) {
		parsed, result := parseRange(raw, window)
		switch result {
		case rangeIgnored:
			// No usable range: serve the whole clip.
		case rangeUnsatisfiable:
			w.Header().Set("Content-Range", "bytes */"+strconv.FormatInt(window, 10))
			apierror.Write(w, r, rangeNotSatisfiable())
			return
		case rangeOK:
			start = parsed.Offset
			end = parsed.Offset + parsed.Length - 1
			status = http.StatusPartialContent
		}
	}

	length := end - start + 1
	source, err := h.svc.Open(r.Context(), file, &storage.Range{
		Offset: motion.VideoOffset + start,
		Length: length,
	})
	if err != nil {
		apierror.Write(w, r, err)
		return
	}
	if source.Body == nil {
		apierror.Write(w, r, apierror.Internal(errors.New("file source has no body")))
		return
	}
	defer func() { _ = source.Body.Close() }()

	contentType := motion.VideoFormat
	if contentType == "" {
		contentType = "video/mp4"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", contentDisposition(file.Name, contentType))
	if !source.ModTime.IsZero() {
		w.Header().Set("Last-Modified", source.ModTime.UTC().Format(http.TimeFormat))
	}
	if status == http.StatusPartialContent {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, window))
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
