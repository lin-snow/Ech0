// Package apierror is the single API error value shared by the gRPC gateway
// and the hand-written HTTP surface.
package apierror

import (
	"strconv"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/protoadapt"
	"google.golang.org/protobuf/types/known/durationpb"
)

// Domain scopes every reason value on the wire.
const Domain = "ech0.api"

// Reason is a stable, machine-readable sub-case. Values are never reused or
// renamed.
type Reason string

// Error is an API error. It renders as google.rpc.Status over both transports.
type Error struct {
	st         *status.Status
	reason     Reason
	httpStatus int
	cause      error
}

func (e *Error) Error() string {
	if e == nil || e.st == nil {
		return "api error"
	}
	return e.st.Message()
}

func (e *Error) GRPCStatus() *status.Status {
	if e == nil || e.st == nil {
		return status.New(codes.Internal, "internal error")
	}
	return e.st
}

func (e *Error) Unwrap() error { return e.cause }

func (e *Error) Reason() Reason { return e.reason }

// HTTPStatus returns the explicit status override, or 0 when the status should
// be derived from the gRPC code.
func (e *Error) HTTPStatus() int { return e.httpStatus }

// WithHTTPStatus returns a copy carrying an explicit HTTP status.
func (e *Error) WithHTTPStatus(httpStatus int) *Error {
	c := *e
	c.httpStatus = httpStatus
	return &c
}

// WithRetryAfter returns a copy carrying RetryInfo.
func (e *Error) WithRetryAfter(d time.Duration) *Error {
	if d <= 0 {
		return e
	}
	st, err := e.st.WithDetails(&errdetails.RetryInfo{RetryDelay: durationpb.New(d)})
	if err != nil {
		return e
	}
	c := *e
	c.st = st
	return &c
}

func attach(st *status.Status, details ...protoadapt.MessageV1) *status.Status {
	out, err := st.WithDetails(details...)
	if err != nil {
		return st
	}
	return out
}

func newWithInfo(code codes.Code, message string, info *errdetails.ErrorInfo) *Error {
	st := status.New(code, message)
	st = attach(st, info)
	return &Error{st: st, reason: Reason(info.Reason)}
}

// SessionStale refuses a freshness-gated action and advertises the maximum
// accepted proof age (RFC 9470 max_age semantics) so a client can step up
// before acting instead of retrying after a refusal.
func SessionStale(maxAge time.Duration) *Error {
	return newWithInfo(codes.PermissionDenied, "confirm this action by signing in again", &errdetails.ErrorInfo{
		Reason:   string(ReasonSessionStale),
		Domain:   Domain,
		Metadata: map[string]string{"max_age": strconv.FormatInt(int64(maxAge/time.Second), 10)},
	})
}

// New builds an error with an ErrorInfo detail.
func New(code codes.Code, reason Reason, message string) *Error {
	return newWithInfo(code, message, &errdetails.ErrorInfo{
		Reason: string(reason),
		Domain: Domain,
	})
}

// InvalidField reports a malformed request field.
func InvalidField(field, description string) *Error {
	reason := ReasonFieldInvalid
	st := status.New(codes.InvalidArgument, "invalid request")
	st = attach(st, &errdetails.BadRequest{
		FieldViolations: []*errdetails.BadRequest_FieldViolation{{
			Field:       field,
			Description: description,
		}},
	})
	st = attach(st, &errdetails.ErrorInfo{
		Reason:   string(reason),
		Domain:   Domain,
		Metadata: map[string]string{"field": field},
	})
	return &Error{st: st, reason: reason}
}

// Unauthenticated reports a missing or invalid credential.
func Unauthenticated(message string) *Error {
	return New(codes.Unauthenticated, ReasonUnauthenticated, message)
}

// PermissionDenied reports an explicit denial.
func PermissionDenied(reason Reason, message string) *Error {
	return New(codes.PermissionDenied, reason, message)
}

// NotFound reports a missing resource. The reason is <RESOURCE>_NOT_FOUND.
// An empty resource keeps the reason generic: a hidden record must not leak
// its type to a caller that was never allowed to see it.
func NotFound(resource, id string) *Error {
	if resource == "" {
		resource = "resource"
	}
	reason := Reason(strings.ToUpper(resource) + "_NOT_FOUND")
	return newWithInfo(codes.NotFound, resource+" not found", &errdetails.ErrorInfo{
		Reason: string(reason),
		Domain: Domain,
		Metadata: map[string]string{
			"resource_type": resource,
			"resource_id":   id,
		},
	})
}

// RouteNotFound reports a path that matches no route. The router and the
// gateway's routing-error handler use it; resource lookups use NotFound.
func RouteNotFound() *Error {
	return New(codes.NotFound, "NOT_FOUND", "not found")
}

// AlreadyExists reports a duplicate resource.
func AlreadyExists(resource, id string) *Error {
	reason := Reason(strings.ToUpper(resource) + "_ALREADY_EXISTS")
	return newWithInfo(codes.AlreadyExists, resource+" already exists", &errdetails.ErrorInfo{
		Reason: string(reason),
		Domain: Domain,
		Metadata: map[string]string{
			"resource_type": resource,
			"resource_id":   id,
		},
	})
}

// Aborted reports a conflicting state transition.
func Aborted(reason Reason, message string) *Error {
	st := status.New(codes.Aborted, message)
	st = attach(st, &errdetails.PreconditionFailure{
		Violations: []*errdetails.PreconditionFailure_Violation{{
			Type:        string(reason),
			Description: message,
		}},
	})
	st = attach(st, &errdetails.ErrorInfo{Reason: string(reason), Domain: Domain})
	return &Error{st: st, reason: reason}
}

// ResourceExhausted reports quota or rate pressure.
func ResourceExhausted(reason Reason, d time.Duration) *Error {
	st := status.New(codes.ResourceExhausted, "resource exhausted")
	if d > 0 {
		st = attach(st, &errdetails.RetryInfo{RetryDelay: durationpb.New(d)})
	}
	st = attach(st, &errdetails.ErrorInfo{Reason: string(reason), Domain: Domain})
	return &Error{st: st, reason: reason}
}

// RateLimited reports a denied request budget with its retry metadata.
func RateLimited(retryAfter time.Duration, metadata map[string]string) *Error {
	if retryAfter <= 0 {
		retryAfter = time.Second
	}
	st := status.New(codes.ResourceExhausted, "rate limit exceeded")
	st = attach(st, &errdetails.ErrorInfo{
		Reason:   string(ReasonRateLimited),
		Domain:   Domain,
		Metadata: metadata,
	})
	st = attach(st, &errdetails.RetryInfo{RetryDelay: durationpb.New(retryAfter)})
	return &Error{st: st, reason: ReasonRateLimited}
}

// FailedPrecondition reports a state or precondition violation.
func FailedPrecondition(reason Reason, message string) *Error {
	st := status.New(codes.FailedPrecondition, message)
	st = attach(st, &errdetails.PreconditionFailure{
		Violations: []*errdetails.PreconditionFailure_Violation{{
			Type:        string(reason),
			Description: message,
		}},
	})
	st = attach(st, &errdetails.ErrorInfo{Reason: string(reason), Domain: Domain})
	return &Error{st: st, reason: reason}
}

// Unimplemented reports an unsupported operation.
func Unimplemented(message string) *Error {
	return New(codes.Unimplemented, ReasonUnimplemented, message)
}

// Internal wraps an unexpected error. The cause stays local; the public message
// is scrubbed.
func Internal(cause error) *Error {
	return &Error{
		st:     status.New(codes.Internal, "internal error"),
		reason: ReasonInternal,
		cause:  cause,
	}
}
