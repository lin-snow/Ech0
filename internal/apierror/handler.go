package apierror

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/lin-snow/ech0/internal/auth/audit"
	"github.com/lin-snow/ech0/internal/auth/authz"
)

// ErrorHandler is the gateway error entry point.
func ErrorHandler(_ context.Context, _ *runtime.ServeMux, _ runtime.Marshaler, w http.ResponseWriter, r *http.Request, err error) {
	Write(w, r, err)
}

// RoutingErrorHandler renders gateway routing failures in the same body shape.
func RoutingErrorHandler(_ context.Context, _ *runtime.ServeMux, _ runtime.Marshaler, w http.ResponseWriter, r *http.Request, httpStatus int) {
	var err error
	switch httpStatus {
	case http.StatusBadRequest:
		err = InvalidField("request", "invalid request")
	case http.StatusNotFound:
		err = RouteNotFound()
	case http.StatusMethodNotAllowed:
		err = Unimplemented("method not allowed").WithHTTPStatus(http.StatusMethodNotAllowed)
	default:
		err = Internal(fmt.Errorf("routing error: %d", httpStatus))
	}
	Write(w, r, err)
}

// Write renders an API error. Everything that is not recognized becomes
// INTERNAL, and the cause is never exposed.
func Write(w http.ResponseWriter, r *http.Request, err error) {
	if err == nil {
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	if r != nil && errors.Is(r.Context().Err(), context.Canceled) {
		return
	}

	// Evidence: this function is the one funnel every refusal passes through,
	// on both the gateway and the hand-written surfaces.
	if r != nil {
		if d, ok := errors.AsType[*authz.DenialError](err); ok {
			audit.Denied(r.Context(), d)
		}
	}

	st, httpStatus := normalize(err)
	header := w.Header()
	header.Set("Content-Type", "application/json")
	header.Set("Cache-Control", "no-store")
	header.Del("Trailer")
	if httpStatus == http.StatusUnauthorized && header.Get("WWW-Authenticate") == "" {
		header.Set("WWW-Authenticate", `Bearer realm="ech0"`)
	}
	if seconds := retryAfterSeconds(st); seconds > 0 {
		header.Set("Retry-After", strconv.FormatInt(seconds, 10))
	}

	w.WriteHeader(httpStatus)
	if r != nil && r.Method == http.MethodHead {
		return
	}

	body := []byte(`{"code":13,"message":"internal error"}`)
	if b, marshalErr := protojson.Marshal(st.Proto()); marshalErr == nil {
		body = b
	}
	_, _ = w.Write(body)
}

func normalize(err error) (*status.Status, int) {
	// Decision errors come first: they are the only values that already carry
	// their cause, and mapping them later would let a wrapped store error
	// masquerade as one.
	if _, ok := errors.AsType[*authz.IndeterminateError](err); ok {
		apiErr := New(codes.Unavailable, ReasonUnavailable, "authentication unavailable")
		return apiErr.GRPCStatus(), http.StatusServiceUnavailable
	}
	if d, ok := errors.AsType[*authz.DenialError](err); ok {
		return apiStatus(denialError(d))
	}

	if apiErr, ok := errors.AsType[*Error](err); ok {
		return apiStatus(apiErr)
	}

	if httpErr, ok := errors.AsType[*runtime.HTTPStatusError](err); ok {
		st := status.Convert(httpErr.Err)
		if st.Code() == codes.OK {
			st = status.New(codes.Internal, "internal error")
		}
		if httpErr.HTTPStatus != 0 {
			return st, httpErr.HTTPStatus
		}
		return st, runtime.HTTPStatusFromCode(st.Code())
	}

	if st, ok := status.FromError(err); ok {
		return st, runtime.HTTPStatusFromCode(st.Code())
	}

	return status.New(codes.Internal, "internal error"), http.StatusInternalServerError
}

// apiStatus renders an *Error through its gRPC status and HTTP override.
func apiStatus(apiErr *Error) (*status.Status, int) {
	st := apiErr.GRPCStatus()
	if apiErr.HTTPStatus() != 0 {
		return st, apiErr.HTTPStatus()
	}
	return st, runtime.HTTPStatusFromCode(st.Code())
}

// denialError is the only place a refusal cause becomes a wire reason. Every
// Reason must be listed: an unmapped cause falling back to PERMISSION_DENIED
// would silently lose the distinction the vocabulary exists to carry.
func denialError(d *authz.DenialError) *Error {
	switch d.Reason {
	case authz.ReasonUnauthenticated:
		return Unauthenticated("authentication required")
	case authz.ReasonScopeMissing:
		return PermissionDenied(ReasonScopeMissing, "credential lacks a required scope")
	case authz.ReasonSessionRequired:
		return PermissionDenied(ReasonSessionRequired, "this action requires a browser session")
	case authz.ReasonSessionStale:
		return SessionStale(authz.MaxAuthAge)
	case authz.ReasonNotOwner:
		return PermissionDenied(ReasonNotOwner, "only the owner may perform this action")
	case authz.ReasonRoleInsufficient:
		return PermissionDenied(ReasonRoleInsufficient, "role does not permit this action")
	case authz.ReasonHidden:
		return NotFound(string(d.Resource), "")
	}
	return PermissionDenied(ReasonPermissionDenied, "permission denied")
}

func retryAfterSeconds(st *status.Status) int64 {
	for _, detail := range st.Details() {
		info, ok := detail.(*errdetails.RetryInfo)
		if !ok || info.RetryDelay == nil {
			continue
		}
		d := info.RetryDelay.AsDuration()
		if d <= 0 {
			return 1
		}
		seconds := int64((d + time.Second - 1) / time.Second)
		if seconds < 1 {
			return 1
		}
		return seconds
	}
	return 0
}
