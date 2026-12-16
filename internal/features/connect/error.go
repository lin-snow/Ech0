package connect

import (
	"net/http"

	"google.golang.org/grpc/codes"

	"github.com/lin-snow/ech0/internal/apierror"
)

// reasonCursorExpired is the stable wire sub-case for a feed session that
// expired or was evicted. It lives with the feature, not in apierror: the
// generic package carries only vocabulary shared across features.
const reasonCursorExpired apierror.Reason = "CONNECT_CURSOR_EXPIRED"

// cursorExpired reports a merge session that expired or was evicted. The
// client restarts the scroll from the first page; resuming is not possible.
func cursorExpired() *apierror.Error {
	return apierror.New(codes.FailedPrecondition, reasonCursorExpired,
		"connect cursor expired; restart from the first page").WithHTTPStatus(http.StatusGone)
}
