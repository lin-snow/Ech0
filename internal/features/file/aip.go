package file

import (
	"strings"

	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

// maskPaths drops the fields that identify the resource or carry its
// optimistic-concurrency token. grpc-gateway derives an update mask from the
// request body when a client omits one, and that derived mask always includes
// id and version, so a strict switch would reject every mask-less PATCH.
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
