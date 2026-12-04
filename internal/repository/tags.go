package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

// Tags owns the shared label rows. Usage counts are never stored: they are
// counted from echo_tags under the caller's read authority.
type Tags struct {
	db *sql.DB
}

func NewTags(db *sql.DB) *Tags { return &Tags{db: db} }

// TagUsage is a tag plus its visible usage count.
type TagUsage struct {
	Tag   entity.Tag
	Count int
}

func (r *Tags) List(ctx context.Context, viewer *entity.UserID, authenticated bool) ([]TagUsage, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT t.id, t.name, t.slug, t.version, t.created_at, t.updated_at, COUNT(e.id)
		FROM tags t
		LEFT JOIN echo_tags et ON et.tag_id = t.id
		LEFT JOIN echoes e ON e.id = et.echo_id AND `+tagEchoAccess+`
		GROUP BY t.id
		ORDER BY COUNT(e.id) DESC, lower(t.name) ASC`,
		boolValue(authenticated), viewerValue(viewer),
	)
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]TagUsage, 0)
	for rows.Next() {
		t, count, err := scanTagUsage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, TagUsage{Tag: t, Count: count})
	}
	return out, wrap(rows.Err())
}

// UsageCounts returns visible counts for every tag, keyed by id.
func (r *Tags) UsageCounts(ctx context.Context, viewer *entity.UserID, authenticated bool) (map[entity.TagID]int, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT t.id, COUNT(e.id)
		FROM tags t
		LEFT JOIN echo_tags et ON et.tag_id = t.id
		LEFT JOIN echoes e ON e.id = et.echo_id AND `+tagEchoAccess+`
		GROUP BY t.id`,
		boolValue(authenticated), viewerValue(viewer),
	)
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[entity.TagID]int)
	for rows.Next() {
		var raw string
		var count int
		if err := rows.Scan(&raw, &count); err != nil {
			return nil, wrap(err)
		}
		id, ok := entity.ParseTagID(raw)
		if !ok {
			return nil, fmt.Errorf("repository: bad tag id %q", raw)
		}
		out[id] = count
	}
	return out, wrap(rows.Err())
}

func (r *Tags) Get(ctx context.Context, id entity.TagID) (entity.Tag, error) {
	return r.getBy(ctx, `id = ?`, id.String())
}

func (r *Tags) GetByName(ctx context.Context, name string) (entity.Tag, error) {
	return r.getBy(ctx, `lower(name) = lower(?)`, name)
}

// GetMany returns tags in no particular order; callers build their own index.
func (r *Tags) GetMany(ctx context.Context, ids []entity.TagID) ([]entity.Tag, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id.String())
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, slug, version, created_at, updated_at FROM tags WHERE id IN (`+
			placeholders(len(ids))+`)`, args...)
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]entity.Tag, 0, len(ids))
	for rows.Next() {
		t, err := scanTag(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, wrap(rows.Err())
}

func (r *Tags) Create(ctx context.Context, t entity.Tag) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO tags (id, name, slug, version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		t.ID.String(), t.Name, t.Slug, int64(t.Version),
		t.CreatedAt.UnixNano(), t.UpdatedAt.UnixNano(),
	)
	return wrap(err)
}

func (r *Tags) Delete(ctx context.Context, id entity.TagID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM tags WHERE id = ?`, id.String())
	if err != nil {
		return wrap(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

const tagEchoAccess = `(e.visibility = 'public'
	OR (e.visibility = 'protected' AND ? = 1)
	OR (e.visibility = 'private' AND e.author_id = ?))`

func (r *Tags) getBy(ctx context.Context, predicate string, arg any) (entity.Tag, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, name, slug, version, created_at, updated_at FROM tags WHERE `+predicate, arg)
	return scanTag(row)
}

type tagScanner interface {
	Scan(dest ...any) error
}

func scanTag(row tagScanner) (entity.Tag, error) {
	var (
		id, name, slug   string
		version          int64
		created, updated int64
	)
	if err := row.Scan(&id, &name, &slug, &version, &created, &updated); err != nil {
		return entity.Tag{}, wrap(err)
	}
	tagID, ok := entity.ParseTagID(id)
	if !ok {
		return entity.Tag{}, fmt.Errorf("repository: bad tag id %q", id)
	}
	return entity.Tag{
		Mutable: entity.Mutable[entity.TagID]{
			Base:      entity.Base[entity.TagID]{ID: tagID, CreatedAt: time.Unix(0, created).UTC()},
			UpdatedAt: time.Unix(0, updated).UTC(),
			Version:   uint64(version),
		},
		Name: name,
		Slug: slug,
	}, nil
}

func scanTagUsage(row tagScanner) (entity.Tag, int, error) {
	var (
		id, name, slug   string
		version          int64
		created, updated int64
		count            int
	)
	if err := row.Scan(&id, &name, &slug, &version, &created, &updated, &count); err != nil {
		return entity.Tag{}, 0, wrap(err)
	}
	tagID, ok := entity.ParseTagID(id)
	if !ok {
		return entity.Tag{}, 0, fmt.Errorf("repository: bad tag id %q", id)
	}
	return entity.Tag{
		Mutable: entity.Mutable[entity.TagID]{
			Base:      entity.Base[entity.TagID]{ID: tagID, CreatedAt: time.Unix(0, created).UTC()},
			UpdatedAt: time.Unix(0, updated).UTC(),
			Version:   uint64(version),
		},
		Name: name,
		Slug: slug,
	}, count, nil
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
