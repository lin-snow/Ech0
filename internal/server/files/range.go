package files

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/lin-snow/ech0/internal/storage"
)

type rangeResult int

const (
	rangeIgnored rangeResult = iota
	rangeOK
	rangeUnsatisfiable
)

// parseRange parses one byte range. Multiple ranges are ignored, which makes
// the response a normal 200.
func parseRange(header string, size int64) (*storage.Range, rangeResult) {
	const unit = "bytes="
	if !strings.HasPrefix(header, unit) {
		return nil, rangeIgnored
	}

	spec := strings.TrimSpace(strings.TrimPrefix(header, unit))
	if spec == "" || strings.Contains(spec, ",") {
		return nil, rangeIgnored
	}

	startText, endText, ok := strings.Cut(spec, "-")
	if !ok {
		return nil, rangeIgnored
	}
	startText = strings.TrimSpace(startText)
	endText = strings.TrimSpace(endText)

	if size <= 0 {
		return nil, rangeUnsatisfiable
	}

	if startText == "" {
		suffix, err := strconv.ParseInt(endText, 10, 64)
		if err != nil || suffix <= 0 {
			return nil, rangeUnsatisfiable
		}
		if suffix > size {
			suffix = size
		}
		return &storage.Range{Offset: size - suffix, Length: suffix}, rangeOK
	}

	start, err := strconv.ParseInt(startText, 10, 64)
	if err != nil || start < 0 || start >= size {
		return nil, rangeUnsatisfiable
	}

	end := size - 1
	if endText != "" {
		end, err = strconv.ParseInt(endText, 10, 64)
		if err != nil || end < start {
			return nil, rangeUnsatisfiable
		}
		if end >= size {
			end = size - 1
		}
	}

	return &storage.Range{Offset: start, Length: end - start + 1}, rangeOK
}

func noneMatch(r *http.Request, etag string) bool {
	value := r.Header.Get("If-None-Match")
	if value == "" {
		return false
	}
	for candidate := range strings.SplitSeq(value, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" {
			return true
		}
		if strings.TrimPrefix(candidate, "W/") == strings.TrimPrefix(etag, "W/") {
			return true
		}
	}
	return false
}

func ifRangeMatches(value, etag string) bool {
	if value == "" {
		return true
	}
	value = strings.TrimSpace(value)
	return strings.TrimPrefix(value, "W/") == etag
}
