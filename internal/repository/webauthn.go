package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

type WebAuthn struct {
	db *sql.DB
}

func NewWebAuthn(db *sql.DB) *WebAuthn { return &WebAuthn{db: db} }

func (r *WebAuthn) CreatePasskey(ctx context.Context, p entity.Passkey) error {
	transports, err := json.Marshal(p.Transports)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO webauthn_credentials (
			id, user_id, credential_id, public_key, sign_count, transports,
			backup_eligible, backup_state, created_at, last_used_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID.String(), p.UserID.String(), p.CredentialID, p.PublicKey, int64(p.SignCount),
		string(transports), boolInt(p.BackupEligible), boolInt(p.BackupState),
		p.CreatedAt.UnixNano(), nanos(p.LastUsedAt),
	)
	return wrap(err)
}

func (r *WebAuthn) ListPasskeys(ctx context.Context, userID entity.UserID) ([]entity.Passkey, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, credential_id, public_key, sign_count, transports,
			backup_eligible, backup_state, created_at, last_used_at
		FROM webauthn_credentials WHERE user_id = ? ORDER BY created_at`, userID.String())
	if err != nil {
		return nil, wrap(err)
	}
	defer func() { _ = rows.Close() }()
	var out []entity.Passkey
	for rows.Next() {
		p, err := scanPasskey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, wrap(rows.Err())
}

func (r *WebAuthn) UpdatePasskey(ctx context.Context, p entity.Passkey) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE webauthn_credentials
		SET sign_count = ?, backup_state = ?, last_used_at = ?
		WHERE id = ?`,
		int64(p.SignCount), boolInt(p.BackupState), nanos(p.LastUsedAt), p.ID.String(),
	)
	return wrap(err)
}

func (r *WebAuthn) CreateCeremony(ctx context.Context, c entity.WebAuthnCeremony) error {
	var userID *string
	if c.UserID != nil {
		v := c.UserID.String()
		userID = &v
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO webauthn_sessions (ceremony_id, kind, user_id, data, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		c.ID, c.Kind, userID, string(c.Data), c.ExpiresAt.UnixNano(), c.CreatedAt.UnixNano(),
	)
	return wrap(err)
}

func (r *WebAuthn) Ceremony(ctx context.Context, id string) (entity.WebAuthnCeremony, error) {
	var (
		kind, data string
		userID     sql.NullString
		expires    int64
		created    int64
	)
	err := r.db.QueryRowContext(ctx, `
		SELECT kind, user_id, data, expires_at, created_at FROM webauthn_sessions
		WHERE ceremony_id = ? AND expires_at > ?`, id, time.Now().UnixNano(),
	).Scan(&kind, &userID, &data, &expires, &created)
	if err != nil {
		return entity.WebAuthnCeremony{}, wrap(err)
	}
	c := entity.WebAuthnCeremony{
		ID: id, Kind: kind, Data: []byte(data),
		ExpiresAt: time.Unix(0, expires), CreatedAt: time.Unix(0, created),
	}
	if userID.Valid {
		parsed, ok := entity.ParseUserID(userID.String)
		if !ok {
			return entity.WebAuthnCeremony{}, ErrNotFound
		}
		c.UserID = &parsed
	}
	return c, nil
}

func (r *WebAuthn) DeleteCeremony(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM webauthn_sessions WHERE ceremony_id = ?`, id)
	return wrap(err)
}

func (r *WebAuthn) DeleteExpiredCeremonies(ctx context.Context, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM webauthn_sessions WHERE expires_at <= ?`, now.UnixNano())
	return wrap(err)
}

func scanPasskey(row scanner) (entity.Passkey, error) {
	var (
		id, userID, transports  string
		credentialID, publicKey []byte
		signCount               int64
		backupEligible          int64
		backupState             int64
		created                 int64
		lastUsed                sql.NullInt64
	)
	if err := row.Scan(&id, &userID, &credentialID, &publicKey, &signCount, &transports,
		&backupEligible, &backupState, &created, &lastUsed); err != nil {
		return entity.Passkey{}, wrap(err)
	}
	parsedID, ok := entity.ParsePasskeyID(id)
	if !ok {
		return entity.Passkey{}, ErrNotFound
	}
	parsedUser, ok := entity.ParseUserID(userID)
	if !ok {
		return entity.Passkey{}, ErrNotFound
	}
	var values []string
	if transports != "" {
		if err := json.Unmarshal([]byte(transports), &values); err != nil {
			return entity.Passkey{}, err
		}
	}
	return entity.Passkey{
		Base:           entity.Base[entity.PasskeyID]{ID: parsedID, CreatedAt: time.Unix(0, created)},
		UserID:         parsedUser,
		CredentialID:   credentialID,
		PublicKey:      publicKey,
		SignCount:      uint32(signCount),
		Transports:     values,
		BackupEligible: backupEligible != 0,
		BackupState:    backupState != 0,
		LastUsedAt:     timeOfNull(lastUsed),
	}, nil
}

func boolInt(v bool) int64 {
	if v {
		return 1
	}
	return 0
}
