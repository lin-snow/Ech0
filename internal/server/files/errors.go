package files

import (
	"net/http"

	"google.golang.org/grpc/codes"

	"github.com/lin-snow/ech0/internal/apierror"
)

func payloadTooLarge() *apierror.Error {
	return apierror.New(codes.ResourceExhausted, apierror.ReasonPayloadTooLarge, "payload too large").
		WithHTTPStatus(http.StatusRequestEntityTooLarge)
}

func rangeNotSatisfiable() *apierror.Error {
	return apierror.New(codes.OutOfRange, apierror.ReasonRangeNotSatisfiable, "range not satisfiable").
		WithHTTPStatus(http.StatusRequestedRangeNotSatisfiable)
}
