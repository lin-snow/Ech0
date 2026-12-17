package repository

import (
	"database/sql"
	"errors"
	"fmt"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/lin-snow/ech0/internal/entity"
)

// wrap is the single place driver errors become domain errors. Every
// repository and the transaction kernel return through it, so no caller has to
// know about sql.ErrNoRows or SQLite's extended result codes.
func wrap(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return entity.ErrNotFound
	}
	if se, ok := errors.AsType[*sqlite.Error](err); ok {
		switch se.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
			return fmt.Errorf("%w: %w", entity.ErrDuplicate, err)
		}
	}
	return err
}
