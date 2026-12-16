package user

import (
	"strings"

	"google.golang.org/protobuf/types/known/fieldmaskpb"

	"github.com/lin-snow/ech0/internal/apierror"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// profilePaths is the writable self-service profile mask. It mirrors the
// writable fields on User and excludes role, status, id, and version.
var profilePaths = []string{"username", "nickname", "email", "avatar_file_id", "locale", "time_zone"}

// maskPaths drops the fields that identify the resource, carry its
// optimistic-concurrency token, or are output-only. grpc-gateway derives an
// update mask from the request body when a client omits one, and that derived
// mask includes whatever the client put in the body, including id and
// timestamps, so a strict switch would reject a legitimate mask-less PATCH.
func maskPaths(mask *fieldmaskpb.FieldMask, ignore ...string) (paths []string, hadMask bool) {
	all := mask.GetPaths()
	if len(all) == 0 {
		return nil, false
	}
	skip := make(map[string]struct{}, len(ignore))
	for _, field := range ignore {
		skip[field] = struct{}{}
	}
	paths = make([]string, 0, len(all))
	for _, path := range all {
		path = fieldPath(path)
		if _, ok := skip[path]; ok {
			continue
		}
		paths = append(paths, path)
	}
	return paths, true
}

// updateTargets classifies a canonical update mask. Profile edits and
// role/status edits go through different use cases; mixing them would let the
// first write commit before the second is denied, so the mask is rejected
// instead of partially applied.
func updateTargets(paths []string, in *apipb.User) (role, status string, profile map[string]bool, err error) {
	profile = make(map[string]bool, len(paths))
	hasRole, hasStatus := false, false
	for _, path := range paths {
		switch path {
		case "role":
			hasRole = true
			role = in.GetRole()
		case "status":
			hasStatus = true
			status = in.GetStatus()
		case "username", "nickname", "email", "avatar_file_id", "locale", "time_zone":
			profile[path] = true
		default:
			return "", "", nil, apierror.InvalidField("update_mask", "unsupported path "+path)
		}
	}
	if hasRole && hasStatus {
		return "", "", nil, apierror.InvalidField("update_mask", "set role or status, not both")
	}
	if hasRole && strings.TrimSpace(role) == "" {
		return "", "", nil, apierror.InvalidField("role", "must not be empty")
	}
	if hasStatus && strings.TrimSpace(status) == "" {
		return "", "", nil, apierror.InvalidField("status", "must not be empty")
	}
	if len(profile) > 0 && (hasRole || hasStatus) {
		return "", "", nil, apierror.InvalidField("update_mask", "profile fields cannot be combined with role or status")
	}
	return role, status, profile, nil
}

// expectedVersionOpt maps the wire's optimistic-concurrency version onto the
// optional form expectedVersionPtr takes. Zero means "no check", because a
// stored version starts at 1 and the wire has no way to ask for version 0.
func expectedVersionOpt(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

// expectedVersionPtr converts the optional version into the repository's token;
// nil means the caller asked for no check. A negative wire value is not
// rejected: it wraps to a value no stored version can equal, so the write still
// conflicts instead of silently skipping it.
func expectedVersionPtr(v *int64) *uint64 {
	if v == nil {
		return nil
	}
	u := uint64(*v)
	return &u
}

// fieldPath canonicalizes a mask path to the protobuf field spelling, so a
// client may send either timeZone or time_zone.
func fieldPath(path string) string {
	var b strings.Builder
	b.Grow(len(path) + 4)
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c >= 'A' && c <= 'Z' {
			if b.Len() > 0 {
				b.WriteByte('_')
			}
			b.WriteByte(c + ('a' - 'A'))
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}
