package apierror

// Reason values are stable on the wire.
const (
	ReasonFieldInvalid        Reason = "FIELD_INVALID"
	ReasonUnauthenticated     Reason = "UNAUTHENTICATED"
	ReasonPermissionDenied    Reason = "PERMISSION_DENIED"
	ReasonEchoNotFound        Reason = "ECHO_NOT_FOUND"
	ReasonFileNotFound        Reason = "FILE_NOT_FOUND"
	ReasonFileInUse           Reason = "FILE_IN_USE"
	ReasonRateLimited         Reason = "RATE_LIMITED"
	ReasonQuotaExceeded       Reason = "QUOTA_EXCEEDED"
	ReasonStorageFull         Reason = "STORAGE_FULL"
	ReasonStorageUnavailable  Reason = "STORAGE_UNAVAILABLE"
	ReasonStorageDisabled     Reason = "STORAGE_DISABLED"
	ReasonNoStorage           Reason = "NO_STORAGE"
	ReasonPreconditionFailed  Reason = "PRECONDITION_FAILED"
	ReasonInternal            Reason = "INTERNAL"
	ReasonUnavailable         Reason = "UNAVAILABLE"
	ReasonUnimplemented       Reason = "UNIMPLEMENTED"
	ReasonRangeNotSatisfiable Reason = "RANGE_NOT_SATISFIABLE"
	ReasonPayloadTooLarge     Reason = "PAYLOAD_TOO_LARGE"
	ReasonLengthRequired      Reason = "LENGTH_REQUIRED"
	ReasonConflict            Reason = "CONFLICT"
	ReasonUploadExpired       Reason = "UPLOAD_EXPIRED"
	ReasonUploadOffset        Reason = "UPLOAD_OFFSET"
	ReasonUploadIncomplete    Reason = "UPLOAD_INCOMPLETE"
	ReasonUploadComplete      Reason = "UPLOAD_COMPLETE"
)
