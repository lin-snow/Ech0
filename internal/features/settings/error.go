package settings

import (
	"errors"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/setting"
)

// settingError translates the settings domain's sentinel errors into the wire
// vocabulary. It lives with the feature, not in apierror: the generic error
// package must not import a domain just to recognize its sentinels.
func settingError(err error, key string) *apierror.Error {
	switch {
	case errors.Is(err, setting.ErrGroupNotFound):
		return apierror.NotFound("setting", key)
	case errors.Is(err, setting.ErrRevisionConflict):
		return apierror.Aborted(apierror.ReasonConflict, "settings revision conflict")
	default:
		if validation, ok := errors.AsType[*setting.ValidationError](err); ok {
			return apierror.InvalidField(validation.Field, validation.Message)
		}
		return apierror.Internal(err)
	}
}
