package middleware

import (
	"log/slog"
	"net/http"
	"time"
)

// statusWriter records the response status for the access log.
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	w.code = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// AccessLog writes one line per completed request. It wraps Recover so a
// recovered panic is logged with the 500 it produced, not with the status the
// handler never got to write.
func AccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := RequestIDFromContext(r.Context())
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		defer func() {
			attrs := []any{
				"request_id", requestID,
				"method", r.Method,
				"path", r.URL.Path,
				"status", sw.code,
				"duration_ms", time.Since(start).Milliseconds(),
			}
			if sw.code >= 500 {
				slog.Error("http request", attrs...)
			} else {
				slog.Info("http request", attrs...)
			}
		}()
		next.ServeHTTP(sw, r)
	})
}
