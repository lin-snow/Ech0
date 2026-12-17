package pagination

// Page is one keyset page plus the cursor for the following page. Next is nil
// when the page is known to be the last one.
type Page[T any] struct {
	Items []T
	Next  *Key
}

// NewPage trims a limit+1 result set and derives the next cursor from the
// last returned item. key must describe the same (sort, id) tuple the query
// ordered by.
func NewPage[T any](rows []T, limit int, key func(T) Key) Page[T] {
	if limit <= 0 || len(rows) == 0 {
		return Page[T]{}
	}
	if len(rows) <= limit {
		return Page[T]{Items: rows}
	}
	rows = rows[:limit]
	next := key(rows[limit-1])
	return Page[T]{Items: rows, Next: &next}
}
