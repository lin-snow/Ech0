package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
)

func TestWebAuthnContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)
	now := time.Now().UTC()

	passkey := entity.Passkey{
		Base:           entity.Base[entity.PasskeyID]{ID: entity.PasskeyID(uuid.NewV7()), CreatedAt: now},
		UserID:         user.ID,
		CredentialID:   []byte("credential-1"),
		PublicKey:      []byte("public-key"),
		SignCount:      1,
		Transports:     []string{"usb", "nfc"},
		BackupEligible: true,
	}
	if err := store.WebAuthn.CreatePasskey(ctx, passkey); err != nil {
		t.Fatalf("CreatePasskey: %v", err)
	}

	list, err := store.WebAuthn.ListPasskeys(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListPasskeys: %v", err)
	}
	if len(list) != 1 || list[0].UserID != user.ID || len(list[0].Transports) != 2 {
		t.Fatalf("passkeys = %+v", list)
	}
	if !list[0].BackupEligible {
		t.Fatal("backup_eligible was not round-tripped")
	}

	passkey.SignCount = 7
	passkey.BackupState = true
	passkey.LastUsedAt = &now
	if err := store.WebAuthn.UpdatePasskey(ctx, passkey); err != nil {
		t.Fatalf("UpdatePasskey: %v", err)
	}
	list, err = store.WebAuthn.ListPasskeys(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListPasskeys after update: %v", err)
	}
	if list[0].SignCount != 7 || !list[0].BackupState || list[0].LastUsedAt == nil {
		t.Fatalf("updated passkey = %+v", list[0])
	}

	duplicate := passkey
	duplicate.ID = entity.PasskeyID(uuid.NewV7())
	if err := store.WebAuthn.CreatePasskey(ctx, duplicate); !errors.Is(err, entity.ErrDuplicate) {
		t.Fatalf("duplicate credential = %v, want entity.ErrDuplicate", err)
	}

	ceremony := entity.WebAuthnCeremony{
		ID:        "ceremony-1",
		Kind:      "login",
		Data:      []byte(`{"challenge":"abc"}`),
		ExpiresAt: now.Add(time.Hour),
		CreatedAt: now,
	}
	if err := store.WebAuthn.CreateCeremony(ctx, ceremony); err != nil {
		t.Fatalf("CreateCeremony: %v", err)
	}
	got, err := store.WebAuthn.ConsumeCeremony(ctx, ceremony.ID, now)
	if err != nil {
		t.Fatalf("ConsumeCeremony: %v", err)
	}
	if got.Kind != "login" || string(got.Data) != `{"challenge":"abc"}` || got.UserID != nil {
		t.Fatalf("ceremony = %+v", got)
	}
	// A ceremony is single-use: the row is gone after the first consume, so a
	// replayed finish can never verify against the same challenge.
	if _, err := store.WebAuthn.ConsumeCeremony(ctx, ceremony.ID, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("second ConsumeCeremony = %v, want entity.ErrNotFound", err)
	}

	if err := store.WebAuthn.CreateCeremony(ctx, entity.WebAuthnCeremony{
		ID:        "ceremony-2",
		Kind:      "login",
		Data:      []byte(`{}`),
		ExpiresAt: now.Add(-time.Hour),
		CreatedAt: now.Add(-time.Hour),
	}); err != nil {
		t.Fatalf("CreateCeremony expired: %v", err)
	}
	if _, err := store.WebAuthn.ConsumeCeremony(ctx, "ceremony-2", now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("expired ConsumeCeremony = %v, want entity.ErrNotFound", err)
	}

	mark := time.Now().UTC()
	if err := store.WebAuthn.MarkPasskeyCompromised(ctx, passkey.ID, mark); err != nil {
		t.Fatalf("MarkPasskeyCompromised: %v", err)
	}
	list, err = store.WebAuthn.ListPasskeys(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListPasskeys after compromise: %v", err)
	}
	if list[0].CompromisedAt == nil || list[0].CompromisedAt.UnixMilli() != mark.UnixMilli() {
		t.Fatalf("compromised_at = %v, want %v", list[0].CompromisedAt, mark)
	}
}
