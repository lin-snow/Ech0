package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/pagination"
)

// Echoes is the timeline aggregate. One transaction writes the Echo row and
// its attachment, tag, and extension rows; the links belong to the Echo and
// die with it.
type Echoes struct {
	db *sql.DB
}

func NewEchoes(db *sql.DB) *Echoes { return &Echoes{db: db} }

// EchoFilter is one page query. ViewerID and Authenticated are the caller's
// resolved read authority; the repository never re-derives policy.
type EchoFilter struct {
	ViewerID      *entity.UserID
	Authenticated bool

	AuthorID   *entity.UserID
	Visibility *entity.Visibility
	Search     string
	TagIDs     []entity.TagID
	From, To   *time.Time

	Desc  bool
	After *pagination.Key
	Limit int
}

func (r *Echoes) Create(ctx context.Context, e entity.Echo) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, insertEcho, echoArgs(e)...); err != nil {
		return wrap(err)
	}
	if err := insertLinks(ctx, tx, e); err != nil {
		return err
	}
	return wrap(tx.Commit())
}

func (r *Echoes) Get(ctx context.Context, id entity.EchoID) (entity.Echo, error) {
	row := r.db.QueryRowContext(ctx, echoSelect+` WHERE id = ?`, id.String())
	e, err := scanEcho(row)
	if err != nil {
		return entity.Echo{}, err
	}
	echoes := []entity.Echo{e}
	if err := r.loadLinks(ctx, echoes); err != nil {
		return entity.Echo{}, err
	}
	return echoes[0], nil
}

// Update replaces the writable aggregate in one transaction. The version
// check makes concurrent edits fail instead of silently overwriting.
func (r *Echoes) Update(ctx context.Context, e entity.Echo, expected uint64, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
		UPDATE echoes SET content = ?, layout = ?, visibility = ?,
			version = version + 1, updated_at = ?
		WHERE id = ? AND version = ?`,
		e.Content, string(e.Layout), string(e.Visibility), now.UnixNano(),
		e.ID.String(), int64(expected),
	)
	if err != nil {
		return wrap(err)
	}
	if err := requireOne(res); err != nil {
		return err
	}
	old, err := linkedFileIDs(ctx, tx, e.ID)
	if err != nil {
		return err
	}
	for _, id := range old {
		if err := releaseEchoOwner(ctx, tx, id, e.ID, now); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM echo_files WHERE echo_id = ?`, e.ID.String()); err != nil {
		return wrap(err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM echo_tags WHERE echo_id = ?`, e.ID.String()); err != nil {
		return wrap(err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM echo_extensions WHERE echo_id = ?`, e.ID.String()); err != nil {
		return wrap(err)
	}
	if err := insertLinks(ctx, tx, e); err != nil {
		return err
	}
	return wrap(tx.Commit())
}

func (r *Echoes) Delete(ctx context.Context, id entity.EchoID) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UTC()
	files, err := linkedFileIDs(ctx, tx, id)
	if err != nil {
		return err
	}
	for _, fileID := range files {
		if err := releaseEchoOwner(ctx, tx, fileID, id, now); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM echoes WHERE id = ?`, id.String())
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
	return wrap(tx.Commit())
}

// Access returns only the fields needed to authorize a file read. It avoids
// hydrating an Echo aggregate on every media request.
func (r *Echoes) Access(ctx context.Context, id entity.EchoID) (entity.Echo, error) {
	var rawID, authorID, visibility string
	err := r.db.QueryRowContext(ctx, `SELECT id, author_id, visibility FROM echoes WHERE id = ?`, id.String()).
		Scan(&rawID, &authorID, &visibility)
	if err != nil {
		return entity.Echo{}, wrap(err)
	}
	author, ok := entity.ParseUserID(authorID)
	if !ok {
		return entity.Echo{}, fmt.Errorf("repository: bad user id %q", authorID)
	}
	return entity.Echo{
		Mutable:    entity.NewMutable(id, time.Time{}),
		AuthorID:   author,
		Visibility: entity.Visibility(visibility),
	}, nil
}

// PutAttachment adds or moves one file and returns the Echo to its next
// version. Positions are renumbered densely; expected=0 skips the check.
func (r *Echoes) PutAttachment(ctx context.Context, id entity.EchoID, fileID entity.FileID, position int, expected uint64, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	version, err := echoVersion(ctx, tx, id)
	if err != nil {
		return err
	}
	if expected != 0 && version != expected {
		return ErrConflict
	}
	files, err := linkedFileIDs(ctx, tx, id)
	if err != nil {
		return err
	}
	next := make([]entity.FileID, 0, len(files)+1)
	for _, existing := range files {
		if existing != fileID {
			next = append(next, existing)
		}
	}
	if position < 0 {
		position = 0
	}
	if position > len(next) {
		position = len(next)
	}
	next = append(next, entity.FileID{})
	copy(next[position+1:], next[position:])
	next[position] = fileID
	if err := replaceLinks(ctx, tx, id, next); err != nil {
		return err
	}
	if err := claimEchoOwner(ctx, tx, fileID, id, now); err != nil {
		return err
	}
	if err := bumpEcho(ctx, tx, id, now); err != nil {
		return err
	}
	return wrap(tx.Commit())
}

// DeleteAttachment detaches one file, if present, and bumps the Echo version.
// An absent attachment is a successful no-op.
func (r *Echoes) DeleteAttachment(ctx context.Context, id entity.EchoID, fileID entity.FileID, expected uint64, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	version, err := echoVersion(ctx, tx, id)
	if err != nil {
		return err
	}
	if expected != 0 && version != expected {
		return ErrConflict
	}
	files, err := linkedFileIDs(ctx, tx, id)
	if err != nil {
		return err
	}
	next := make([]entity.FileID, 0, len(files))
	found := false
	for _, existing := range files {
		if existing == fileID {
			found = true
			continue
		}
		next = append(next, existing)
	}
	if !found {
		return nil
	}
	if err := replaceLinks(ctx, tx, id, next); err != nil {
		return err
	}
	if err := releaseEchoOwner(ctx, tx, fileID, id, now); err != nil {
		return err
	}
	if err := bumpEcho(ctx, tx, id, now); err != nil {
		return err
	}
	return wrap(tx.Commit())
}

// Page returns one keyset page ordered by (created_at, id) in the requested
// direction. The caller passes limit+1 and trims.
func (r *Echoes) Page(ctx context.Context, in EchoFilter) ([]entity.Echo, error) {
	if in.Limit <= 0 {
		return nil, nil
	}
	query, args := echoPageQuery(in)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()

	echoes := make([]entity.Echo, 0, in.Limit)
	for rows.Next() {
		e, err := scanEcho(rows)
		if err != nil {
			return nil, err
		}
		echoes = append(echoes, e)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap(err)
	}
	if err := r.loadLinks(ctx, echoes); err != nil {
		return nil, err
	}
	return echoes, nil
}

// Random returns one readable Echo, or ErrNotFound for an empty timeline.
func (r *Echoes) Random(ctx context.Context, in EchoFilter) (entity.Echo, error) {
	query := echoSelect + ` WHERE ` + echoAccessPredicate + ` ORDER BY RANDOM() LIMIT 1`
	row := r.db.QueryRowContext(ctx, query, boolValue(in.Authenticated), viewerValue(in.ViewerID))
	e, err := scanEcho(row)
	if err != nil {
		return entity.Echo{}, err
	}
	echoes := []entity.Echo{e}
	if err := r.loadLinks(ctx, echoes); err != nil {
		return entity.Echo{}, err
	}
	return echoes[0], nil
}

const (
	echoSelect = `SELECT id, author_id, content, layout, visibility, version, created_at, updated_at
		FROM echoes`

	echoAccessPredicate = `(visibility = 'public'
		OR (visibility = 'protected' AND ? = 1)
		OR (visibility = 'private' AND author_id = ?))`

	insertEcho = `INSERT INTO echoes (
			id, author_id, content, layout, visibility, version, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
)

func echoArgs(e entity.Echo) []any {
	return []any{
		e.ID.String(), e.AuthorID.String(), e.Content, string(e.Layout), string(e.Visibility),
		int64(e.Version), e.CreatedAt.UnixNano(), e.UpdatedAt.UnixNano(),
	}
}

func echoPageQuery(in EchoFilter) (string, []any) {
	where := []string{echoAccessPredicate}
	args := []any{boolValue(in.Authenticated), viewerValue(in.ViewerID)}

	if in.Visibility != nil {
		where = append(where, `visibility = ?`)
		args = append(args, string(*in.Visibility))
	}
	if in.AuthorID != nil {
		where = append(where, `author_id = ?`)
		args = append(args, in.AuthorID.String())
	}
	if in.Search != "" {
		where = append(where, `content LIKE ? ESCAPE '\'`)
		args = append(args, "%"+escapeLike(in.Search)+"%")
	}
	if len(in.TagIDs) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(in.TagIDs)), ",")
		where = append(where, `EXISTS (
			SELECT 1 FROM echo_tags WHERE echo_tags.echo_id = echoes.id
			AND echo_tags.tag_id IN (`+placeholders+`))`)
		for _, id := range in.TagIDs {
			args = append(args, id.String())
		}
	}
	if in.From != nil {
		where = append(where, `created_at >= ?`)
		args = append(args, in.From.UnixNano())
	}
	if in.To != nil {
		where = append(where, `created_at <= ?`)
		args = append(args, in.To.UnixNano())
	}
	if in.After != nil {
		if in.Desc {
			where = append(where, `(created_at < ? OR (created_at = ? AND id < ?))`)
		} else {
			where = append(where, `(created_at > ? OR (created_at = ? AND id > ?))`)
		}
		args = append(args, in.After.Sort, in.After.Sort, in.After.ID)
	}

	order := "ASC"
	if in.Desc {
		order = "DESC"
	}
	query := echoSelect + ` WHERE ` + strings.Join(where, ` AND `) +
		` ORDER BY created_at ` + order + `, id ` + order + ` LIMIT ?`
	args = append(args, in.Limit)
	return query, args
}

func echoVersion(ctx context.Context, tx *sql.Tx, id entity.EchoID) (uint64, error) {
	var version int64
	if err := tx.QueryRowContext(ctx, `SELECT version FROM echoes WHERE id = ?`, id.String()).Scan(&version); err != nil {
		return 0, wrap(err)
	}
	return uint64(version), nil
}

func bumpEcho(ctx context.Context, tx *sql.Tx, id entity.EchoID, now time.Time) error {
	res, err := tx.ExecContext(ctx, `UPDATE echoes SET version = version + 1, updated_at = ? WHERE id = ?`,
		now.UnixNano(), id.String())
	if err != nil {
		return wrap(err)
	}
	return requireOne(res)
}

func linkedFileIDs(ctx context.Context, tx *sql.Tx, id entity.EchoID) ([]entity.FileID, error) {
	rows, err := tx.QueryContext(ctx, `SELECT file_id FROM echo_files WHERE echo_id = ? ORDER BY position`, id.String())
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	var ids []entity.FileID
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, wrap(err)
		}
		fileID, ok := entity.ParseFileID(raw)
		if !ok {
			return nil, fmt.Errorf("repository: bad file id %q", raw)
		}
		ids = append(ids, fileID)
	}
	return ids, wrap(rows.Err())
}

func replaceLinks(ctx context.Context, tx *sql.Tx, id entity.EchoID, files []entity.FileID) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM echo_files WHERE echo_id = ?`, id.String()); err != nil {
		return wrap(err)
	}
	for position, fileID := range files {
		if _, err := tx.ExecContext(ctx, `INSERT INTO echo_files (echo_id, file_id, position) VALUES (?, ?, ?)`,
			id.String(), fileID.String(), position); err != nil {
			return wrap(err)
		}
	}
	return nil
}

func insertLinks(ctx context.Context, tx *sql.Tx, e entity.Echo) error {
	for _, a := range e.Attachments {
		if err := claimEchoOwner(ctx, tx, a.FileID, e.ID, e.UpdatedAt); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO echo_files (echo_id, file_id, position) VALUES (?, ?, ?)`,
			e.ID.String(), a.FileID.String(), a.Position,
		); err != nil {
			return wrap(err)
		}
	}
	for _, id := range e.TagIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO echo_tags (echo_id, tag_id) VALUES (?, ?)`,
			e.ID.String(), id.String(),
		); err != nil {
			return wrap(err)
		}
	}
	if e.Extension != nil {
		payload, err := json.Marshal(e.Extension.Payload)
		if err != nil {
			return fmt.Errorf("repository: encode echo extension: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO echo_extensions (echo_id, type, schema_version, payload, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			e.ID.String(), string(e.Extension.Type), e.Extension.SchemaVersion,
			string(payload), e.CreatedAt.UnixNano(), e.UpdatedAt.UnixNano(),
		); err != nil {
			return wrap(err)
		}
	}
	return nil
}

func (r *Echoes) loadLinks(ctx context.Context, echoes []entity.Echo) error {
	if len(echoes) == 0 {
		return nil
	}
	ids := make([]any, 0, len(echoes))
	index := make(map[string]int, len(echoes))
	for i := range echoes {
		raw := echoes[i].ID.String()
		ids = append(ids, raw)
		index[raw] = i
	}
	in := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")

	if err := r.loadAttachments(ctx, in, ids, index, echoes); err != nil {
		return err
	}
	if err := r.loadTags(ctx, in, ids, index, echoes); err != nil {
		return err
	}
	return r.loadExtensions(ctx, in, ids, index, echoes)
}

func (r *Echoes) loadAttachments(ctx context.Context, in string, ids []any, index map[string]int, echoes []entity.Echo) error {
	rows, err := r.db.QueryContext(ctx, `
		SELECT echo_id, file_id, position FROM echo_files
		WHERE echo_id IN (`+in+`) ORDER BY echo_id, position`, ids...)
	if err != nil {
		return wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var echoID, fileID string
		var position int
		if err := rows.Scan(&echoID, &fileID, &position); err != nil {
			return wrap(err)
		}
		i, ok := index[echoID]
		if !ok {
			continue
		}
		id, ok := entity.ParseFileID(fileID)
		if !ok {
			return fmt.Errorf("repository: bad file id %q", fileID)
		}
		echoes[i].Attachments = append(echoes[i].Attachments, entity.Attachment{FileID: id, Position: position})
	}
	return wrap(rows.Err())
}

func (r *Echoes) loadTags(ctx context.Context, in string, ids []any, index map[string]int, echoes []entity.Echo) error {
	rows, err := r.db.QueryContext(ctx, `
		SELECT echo_id, tag_id FROM echo_tags WHERE echo_id IN (`+in+`)`, ids...)
	if err != nil {
		return wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var echoID, tagID string
		if err := rows.Scan(&echoID, &tagID); err != nil {
			return wrap(err)
		}
		i, ok := index[echoID]
		if !ok {
			continue
		}
		id, ok := entity.ParseTagID(tagID)
		if !ok {
			return fmt.Errorf("repository: bad tag id %q", tagID)
		}
		echoes[i].TagIDs = append(echoes[i].TagIDs, id)
	}
	return wrap(rows.Err())
}

func (r *Echoes) loadExtensions(ctx context.Context, in string, ids []any, index map[string]int, echoes []entity.Echo) error {
	rows, err := r.db.QueryContext(ctx, `
		SELECT echo_id, type, schema_version, payload FROM echo_extensions
		WHERE echo_id IN (`+in+`)`, ids...)
	if err != nil {
		return wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var echoID, typ, payload string
		var schemaVersion int
		if err := rows.Scan(&echoID, &typ, &schemaVersion, &payload); err != nil {
			return wrap(err)
		}
		i, ok := index[echoID]
		if !ok {
			continue
		}
		echoes[i].Extension = &entity.EchoExtension{
			Type:          entity.ExtensionType(typ),
			SchemaVersion: schemaVersion,
			Payload:       json.RawMessage(payload),
		}
	}
	return wrap(rows.Err())
}

type echoScanner interface {
	Scan(dest ...any) error
}

func scanEcho(row echoScanner) (entity.Echo, error) {
	var (
		id, authorID, content, layout, visibility string
		version, created, updated                 int64
	)
	if err := row.Scan(&id, &authorID, &content, &layout, &visibility, &version, &created, &updated); err != nil {
		return entity.Echo{}, wrap(err)
	}
	echoID, ok := entity.ParseEchoID(id)
	if !ok {
		return entity.Echo{}, fmt.Errorf("repository: bad echo id %q", id)
	}
	author, ok := entity.ParseUserID(authorID)
	if !ok {
		return entity.Echo{}, fmt.Errorf("repository: bad echo author id %q", authorID)
	}
	return entity.Echo{
		Mutable: entity.Mutable[entity.EchoID]{
			Base:      entity.Base[entity.EchoID]{ID: echoID, CreatedAt: time.Unix(0, created).UTC()},
			UpdatedAt: time.Unix(0, updated).UTC(),
			Version:   uint64(version),
		},
		AuthorID:   author,
		Content:    content,
		Layout:     entity.Layout(layout),
		Visibility: entity.Visibility(visibility),
	}, nil
}

func viewerValue(id *entity.UserID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func boolValue(v bool) int {
	if v {
		return 1
	}
	return 0
}

func escapeLike(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `%`, `\%`)
	return strings.ReplaceAll(v, `_`, `\_`)
}
