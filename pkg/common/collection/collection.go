// Package collection holds the small generic helpers feature services share.
// Nothing here knows about entities, SQL, or wire types.
package collection

// Unique keeps the first occurrence of each value, preserving input order.
func Unique[T comparable](in []T) []T {
	seen := make(map[T]struct{}, len(in))
	out := make([]T, 0, len(in))
	for _, v := range in {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// BoolKey is the stable textual key of a boolean filter, used to bind cursors
// and cache entries to a query shape.
func BoolKey(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
