// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

func TestSetupClaimIsOneShot(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	initialized, err := store.Setup.Initialized(ctx)
	if err != nil {
		t.Fatalf("initialized: %v", err)
	}
	if initialized {
		t.Fatal("fresh store is initialized")
	}

	owner := newUser(t, "owner", entity.UserRoleOwner, now)
	if err := store.Setup.Claim(ctx, owner, "hash", "ins_test", now); err != nil {
		t.Fatalf("claim: %v", err)
	}
	if got, ok, err := store.KV.InstanceID(ctx, now); err != nil || !ok || got != "ins_test" {
		t.Fatalf("instance id = %q, %v, %v; want ins_test", got, ok, err)
	}
	if initialized, err = store.Setup.Initialized(ctx); err != nil || !initialized {
		t.Fatalf("initialized = %v, %v; want true", initialized, err)
	}
	got, err := store.Users.GetOwner(ctx)
	if err != nil || got.ID != owner.ID {
		t.Fatalf("owner = %v, %v; want %v", got.ID, err, owner.ID)
	}
	password, err := store.Passwords.Get(ctx, owner.ID)
	if err != nil || password.Hash != "hash" {
		t.Fatalf("password = %q, %v; want hash", password.Hash, err)
	}

	second := newUser(t, "second", entity.UserRoleOwner, now.Add(time.Second))
	err = store.Setup.Claim(ctx, second, "hash", "ins_test", now.Add(time.Second))
	if !errors.Is(err, entity.ErrAlreadyInitialized) {
		t.Fatalf("second claim = %v; want entity.ErrAlreadyInitialized", err)
	}
	count, err := store.Users.Count(ctx)
	if err != nil || count != 1 {
		t.Fatalf("count = %d, %v; want 1", count, err)
	}
}

// A member provisioned by OAuth before setup must not block the owner claim:
// the backstop is the owner role, not any existing user.
func TestSetupClaimIgnoresExistingMembers(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	member := newUser(t, "member", entity.UserRoleMember, now)
	if err := store.Users.Create(ctx, member); err != nil {
		t.Fatalf("create member: %v", err)
	}
	owner := newUser(t, "owner", entity.UserRoleOwner, now.Add(time.Second))
	if err := store.Setup.Claim(ctx, owner, "hash", "ins_test", now.Add(time.Second)); err != nil {
		t.Fatalf("claim: %v", err)
	}
	if got, err := store.Users.GetOwner(ctx); err != nil || got.ID != owner.ID {
		t.Fatalf("owner = %v, %v; want %v", got.ID, err, owner.ID)
	}
}
