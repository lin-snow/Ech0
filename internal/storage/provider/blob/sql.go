package blob

import (
	"fmt"
	"strings"
)

// The mount owns this table end to end: created here, queried here, evolved
// here. internal/db never sees it, so the domain schema and blob bytes cannot
// drift into each other's migrations.

// Dialect selects the DDL and the placeholder spelling. It is data, not an
// abstraction: no interface, no per-dialect code path, bound once at open.
type Dialect string

const (
	DialectSQLite   Dialect = "sqlite"
	DialectPostgres Dialect = "postgres"
)

// schema is frozen for v1. A future column is an ALTER run at open, next to
// the CREATE, and nowhere else.
const (
	schemaSQLite = `CREATE TABLE IF NOT EXISTS storage_blob (
	key          TEXT PRIMARY KEY,
	size         INTEGER NOT NULL,
	content_type TEXT    NOT NULL DEFAULT '',
	mod_time     INTEGER NOT NULL,
	data         BLOB    NOT NULL
)`

	// mod_time holds UnixMilli, so Postgres needs BIGINT: INTEGER there is
	// 32-bit and would overflow silently. BYTEA stands in for BLOB.
	schemaPostgres = `CREATE TABLE IF NOT EXISTS storage_blob (
	key          TEXT PRIMARY KEY,
	size         BIGINT NOT NULL,
	content_type TEXT   NOT NULL DEFAULT '',
	mod_time     BIGINT NOT NULL,
	data         BYTEA  NOT NULL
)`
)

// Statements are written in the SQLite spelling; bind() respells them for
// Postgres. Adding a statement means adding it here and to queries.
const (
	qInsert = `INSERT INTO storage_blob (key, size, content_type, mod_time, data) VALUES (?, ?, ?, ?, ?)`
	qGet    = `SELECT size, content_type, mod_time, data FROM storage_blob WHERE key = ?`
	qStat   = `SELECT size, mod_time FROM storage_blob WHERE key = ?`
	qDelete = `DELETE FROM storage_blob WHERE key = ?`
)

// queries is one statement set, already spelled for the mount's dialect.
type queries struct {
	insert, get, stat, delete string
}

func (d Dialect) schema() string {
	if d == DialectPostgres {
		return schemaPostgres
	}
	return schemaSQLite
}

// bind rewrites ? into $1..$n for Postgres. SQLite keeps ? untouched, so the
// common path pays nothing.
func bind(d Dialect, q string) string {
	if d != DialectPostgres {
		return q
	}
	var b strings.Builder
	b.Grow(len(q) + 8)
	n := 0
	for i := range len(q) {
		if q[i] == '?' {
			n++
			fmt.Fprintf(&b, "$%d", n)
			continue
		}
		b.WriteByte(q[i])
	}
	return b.String()
}

func newQueries(d Dialect) queries {
	return queries{
		insert: bind(d, qInsert),
		get:    bind(d, qGet),
		stat:   bind(d, qStat),
		delete: bind(d, qDelete),
	}
}
