package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
)

type WebAuthn struct{ kernel }

func (r *WebAuthn) CreatePasskey(ctx context.Context, p entity.Passkey) error {
	transports, err := json.Marshal(p.Transports)
	if err != nil {
		return err
	}
	// AAGUID is NOT NULL in the schema: an authenticator that reports none is a
	// zero-length value, not SQL NULL.
	aaguid := p.AAGUID
	if aaguid == nil {
		aaguid = []byte{}
	}
	return wrap(r.q.CreatePasskey(ctx, sqlcgen.CreatePasskeyParams{
		ID:             p.ID.String(),
		UserID:         p.UserID.String(),
		CredentialID:   p.CredentialID,
		PublicKey:      p.PublicKey,
		SignCount:      int64(p.SignCount),
		Name:           p.Name,
		Aaguid:         aaguid,
		Transports:     string(transports),
		BackupEligible: boolInt(p.BackupEligible),
		BackupState:    boolInt(p.BackupState),
		CreatedAt:      p.CreatedAt.UnixMilli(),
		LastUsedAt:     millis(p.LastUsedAt),
	}))
}

func (r *WebAuthn) ListPasskeys(ctx context.Context, userID entity.UserID) ([]entity.Passkey, error) {
	rows, err := r.q.ListPasskeys(ctx, userID.String())
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]entity.Passkey, 0, len(rows))
	for _, row := range rows {
		p, err := passkeyFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (r *WebAuthn) UpdatePasskey(ctx context.Context, p entity.Passkey) error {
	return wrap(r.q.UpdatePasskey(ctx, sqlcgen.UpdatePasskeyParams{
		SignCount:   int64(p.SignCount),
		BackupState: boolInt(p.BackupState),
		LastUsedAt:  millis(p.LastUsedAt),
		ID:          p.ID.String(),
	}))
}

func (r *WebAuthn) RenamePasskey(ctx context.Context, id entity.PasskeyID, userID entity.UserID, name string) error {
	n, err := r.q.RenamePasskey(ctx, sqlcgen.RenamePasskeyParams{
		Name:   name,
		ID:     id.String(),
		UserID: userID.String(),
	})
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func (r *WebAuthn) DeletePasskey(ctx context.Context, id entity.PasskeyID, userID entity.UserID) error {
	n, err := r.q.DeletePasskey(ctx, sqlcgen.DeletePasskeyParams{
		ID:     id.String(),
		UserID: userID.String(),
	})
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func (r *WebAuthn) CreateCeremony(ctx context.Context, c entity.WebAuthnCeremony) error {
	var userID *string
	if c.UserID != nil {
		v := c.UserID.String()
		userID = &v
	}
	return wrap(r.q.CreateCeremony(ctx, sqlcgen.CreateCeremonyParams{
		CeremonyID: c.ID,
		Kind:       c.Kind,
		UserID:     userID,
		Data:       string(c.Data),
		ExpiresAt:  c.ExpiresAt.UnixMilli(),
		CreatedAt:  c.CreatedAt.UnixMilli(),
	}))
}

// ConsumeCeremony removes the row and returns it in one statement, so only one
// concurrent finish can ever see a given ceremony.
func (r *WebAuthn) ConsumeCeremony(ctx context.Context, id string, now time.Time) (entity.WebAuthnCeremony, error) {
	row, err := r.q.ConsumeCeremony(ctx, sqlcgen.ConsumeCeremonyParams{
		CeremonyID: id,
		Now:        now.UnixMilli(),
	})
	if err != nil {
		return entity.WebAuthnCeremony{}, wrap(err)
	}
	c := entity.WebAuthnCeremony{
		ID:        id,
		Kind:      row.Kind,
		Data:      []byte(row.Data),
		ExpiresAt: time.UnixMilli(row.ExpiresAt),
		CreatedAt: time.UnixMilli(row.CreatedAt),
	}
	if row.UserID != nil {
		parsed, ok := entity.ParseUserID(*row.UserID)
		if !ok {
			return entity.WebAuthnCeremony{}, entity.ErrNotFound
		}
		c.UserID = &parsed
	}
	return c, nil
}

func (r *WebAuthn) MarkPasskeyCompromised(ctx context.Context, id entity.PasskeyID, now time.Time) error {
	return wrap(r.q.MarkPasskeyCompromised(ctx, sqlcgen.MarkPasskeyCompromisedParams{
		Now: milliPtr(now),
		ID:  id.String(),
	}))
}

// DeleteExpired removes ceremony state whose lifetime has ended.
func (r *WebAuthn) DeleteExpired(ctx context.Context, now time.Time) error {
	return wrap(r.q.DeleteExpiredCeremonies(ctx, now.UnixMilli()))
}

func passkeyFromRow(row sqlcgen.WebauthnCredential) (entity.Passkey, error) {
	parsedID, ok := entity.ParsePasskeyID(row.ID)
	if !ok {
		return entity.Passkey{}, entity.ErrNotFound
	}
	parsedUser, ok := entity.ParseUserID(row.UserID)
	if !ok {
		return entity.Passkey{}, entity.ErrNotFound
	}
	var values []string
	if row.Transports != "" {
		if err := json.Unmarshal([]byte(row.Transports), &values); err != nil {
			return entity.Passkey{}, err
		}
	}
	return entity.Passkey{
		Base:           entity.Base[entity.PasskeyID]{ID: parsedID, CreatedAt: time.UnixMilli(row.CreatedAt)},
		UserID:         parsedUser,
		CredentialID:   row.CredentialID,
		PublicKey:      row.PublicKey,
		SignCount:      uint32(row.SignCount),
		Name:           row.Name,
		AAGUID:         row.Aaguid,
		Transports:     values,
		BackupEligible: row.BackupEligible != 0,
		BackupState:    row.BackupState != 0,
		LastUsedAt:     timeOf(row.LastUsedAt),
		CompromisedAt:  timeOf(row.CompromisedAt),
	}, nil
}

func boolInt(v bool) int64 {
	if v {
		return 1
	}
	return 0
}
