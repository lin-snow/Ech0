package blob

import (
	"strings"
	"testing"
)

func TestPostgresSQL(t *testing.T) {
	schema := DialectPostgres.schema()
	for _, want := range []string{"BYTEA", "BIGINT"} {
		if !strings.Contains(schema, want) {
			t.Errorf("postgres schema misses %s:\n%s", want, schema)
		}
	}
	if strings.Contains(schema, "BLOB") {
		t.Errorf("postgres schema still says BLOB:\n%s", schema)
	}

	q := newQueries(DialectPostgres)
	for _, stmt := range []string{q.insert, q.get, q.stat, q.delete} {
		if strings.Contains(stmt, "?") {
			t.Errorf("unbound placeholder left in %q", stmt)
		}
	}
	if !strings.Contains(q.insert, "$5") {
		t.Errorf("insert = %q, want five placeholders", q.insert)
	}
}

func TestSQLiteSQL(t *testing.T) {
	if schema := DialectSQLite.schema(); !strings.Contains(schema, "BLOB") || strings.Contains(schema, "BYTEA") {
		t.Errorf("sqlite schema = %q", schema)
	}
	if got := bind(DialectSQLite, qGet); got != qGet {
		t.Errorf("sqlite query was rewritten: %q", got)
	}
	if got := newQueries(DialectSQLite).insert; got != qInsert {
		t.Errorf("insert = %q", got)
	}
}
