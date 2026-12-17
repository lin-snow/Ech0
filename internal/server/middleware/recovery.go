package middleware

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/lin-snow/ech0/internal/apierror"
)

// writeRecorder reports whether the response has started.
type writeRecorder struct {
	http.ResponseWriter
	started bool
}

func (w *writeRecorder) WriteHeader(code int) {
	w.started = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *writeRecorder) Write(b []byte) (int, error) {
	w.started = true
	return w.ResponseWriter.Write(b)
}

func (w *writeRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Recover turns a handler panic into the INTERNAL envelope. ErrAbortHandler
// and panics after the response started are rethrown: the first is the
// net/http contract for a quiet abort, the second can no longer produce a
// clean body.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &writeRecorder{ResponseWriter: w}
		requestID := RequestIDFromContext(r.Context())
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(v)
			}
			if rec.started {
				panic(v)
			}
			slog.Error("panic recovered",
				"request_id", requestID,
				"error", fmt.Sprint(v),
				"stack", string(debug.Stack()),
			)
			apierror.Write(rec, r, apierror.Internal(errors.New("handler panic")))
		}()
		next.ServeHTTP(rec, r)
	})
}
