package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

func TestDeviceCodeContract(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	user := newTestUser(t, store)
	now := time.Now().UTC()
	hash := []byte("device-1")

	code := entity.DeviceCode{
		DeviceHash:      hash,
		UserCode:        "ABCD-EFGH",
		Scopes:          []string{"echo:read"},
		Audience:        "device",
		Status:          "pending",
		IntervalSeconds: 5,
		ExpiresAt:       now.Add(time.Minute),
		CreatedAt:       now,
	}
	if err := store.DeviceCodes.Create(ctx, code); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := store.DeviceCodes.GetByDeviceHash(ctx, hash)
	if err != nil {
		t.Fatalf("GetByDeviceHash: %v", err)
	}
	if got.UserCode != code.UserCode || got.Status != "pending" || len(got.Scopes) != 1 {
		t.Fatalf("code = %+v", got)
	}
	if _, err := store.DeviceCodes.GetByUserCode(ctx, code.UserCode); err != nil {
		t.Fatalf("GetByUserCode: %v", err)
	}
	if _, err := store.DeviceCodes.GetByUserCode(ctx, "NOPE"); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("GetByUserCode missing = %v, want entity.ErrNotFound", err)
	}

	if err := store.DeviceCodes.Approve(ctx, hash, user.ID, now); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	got, err = store.DeviceCodes.GetByDeviceHash(ctx, hash)
	if err != nil {
		t.Fatalf("Get after approve: %v", err)
	}
	if got.Status != "approved" || got.UserID == nil || *got.UserID != user.ID || got.ApprovedAt == nil {
		t.Fatalf("approved code = %+v", got)
	}
	// Approval is single-shot: only a pending row can be approved.
	if err := store.DeviceCodes.Approve(ctx, hash, user.ID, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("second Approve = %v, want entity.ErrNotFound", err)
	}

	polled := now.Add(10 * time.Second)
	if err := store.DeviceCodes.SetLastPolledAt(ctx, hash, polled); err != nil {
		t.Fatalf("Poll: %v", err)
	}
	got, err = store.DeviceCodes.GetByDeviceHash(ctx, hash)
	if err != nil {
		t.Fatalf("Get after poll: %v", err)
	}
	if got.LastPolledAt == nil || got.LastPolledAt.UnixMilli() != polled.UnixMilli() {
		t.Fatalf("last_polled_at = %v, want %v", got.LastPolledAt, polled)
	}

	claimed, err := store.DeviceCodes.Claim(ctx, hash, now)
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}
	if claimed.Status != "consumed" || claimed.UserID == nil || *claimed.UserID != user.ID || len(claimed.Scopes) != 1 {
		t.Fatalf("claimed code = %+v", claimed)
	}
	// Exactly one poll may claim an approved code; a second claim finds no row.
	if _, err := store.DeviceCodes.Claim(ctx, hash, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("second Claim = %v, want entity.ErrNotFound", err)
	}

	pendingHash := []byte("device-pending")
	if err := store.DeviceCodes.Create(ctx, entity.DeviceCode{
		DeviceHash:      pendingHash,
		UserCode:        "PEND-IING",
		Audience:        "device",
		Status:          "pending",
		IntervalSeconds: 5,
		ExpiresAt:       now.Add(time.Minute),
		CreatedAt:       now,
	}); err != nil {
		t.Fatalf("Create pending: %v", err)
	}
	if _, err := store.DeviceCodes.Claim(ctx, pendingHash, now); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("claim pending = %v, want entity.ErrNotFound", err)
	}

	expiredHash := []byte("device-2")
	if err := store.DeviceCodes.Create(ctx, entity.DeviceCode{
		DeviceHash:      expiredHash,
		UserCode:        "IJKL-MNOP",
		Audience:        "device",
		Status:          "pending",
		IntervalSeconds: 5,
		ExpiresAt:       now.Add(-time.Second),
		CreatedAt:       now.Add(-time.Minute),
	}); err != nil {
		t.Fatalf("Create expired: %v", err)
	}
	if err := store.DeviceCodes.DeleteExpired(ctx, now); err != nil {
		t.Fatalf("DeleteExpired: %v", err)
	}
	if _, err := store.DeviceCodes.GetByDeviceHash(ctx, expiredHash); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("Get deleted = %v, want entity.ErrNotFound", err)
	}
	if _, err := store.DeviceCodes.GetByDeviceHash(ctx, hash); err != nil {
		t.Fatalf("DeleteExpired removed a live row: %v", err)
	}
}
