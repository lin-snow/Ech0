package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/lin-snow/ech0/internal/db/sqlcgen"
	"github.com/lin-snow/ech0/internal/entity"
)

type DeviceCodes struct{ kernel }

func (r *DeviceCodes) Create(ctx context.Context, code entity.DeviceCode) error {
	scopes, err := json.Marshal(code.Scopes)
	if err != nil {
		return err
	}
	var userID *string
	if code.UserID != nil {
		v := code.UserID.String()
		userID = &v
	}
	return wrap(r.q.CreateDeviceCode(ctx, sqlcgen.CreateDeviceCodeParams{
		DeviceHash:      code.DeviceHash,
		UserCode:        code.UserCode,
		UserID:          userID,
		Scopes:          string(scopes),
		Audience:        code.Audience,
		ClientID:        code.ClientID,
		Status:          code.Status,
		IntervalSeconds: int64(code.IntervalSeconds),
		ExpiresAt:       code.ExpiresAt.UnixMilli(),
		LastPolledAt:    millis(code.LastPolledAt),
		CreatedAt:       code.CreatedAt.UnixMilli(),
		ApprovedAt:      millis(code.ApprovedAt),
	}))
}

func (r *DeviceCodes) GetByDeviceHash(ctx context.Context, hash []byte) (entity.DeviceCode, error) {
	row, err := r.q.GetDeviceCodeByHash(ctx, hash)
	if err != nil {
		return entity.DeviceCode{}, wrap(err)
	}
	return deviceCodeFromRow(row)
}

func (r *DeviceCodes) GetByUserCode(ctx context.Context, code string) (entity.DeviceCode, error) {
	row, err := r.q.GetDeviceCodeByUserCode(ctx, code)
	if err != nil {
		return entity.DeviceCode{}, wrap(err)
	}
	return deviceCodeFromRow(row)
}

func (r *DeviceCodes) Approve(ctx context.Context, hash []byte, userID entity.UserID, now time.Time) error {
	uid := userID.String()
	n, err := r.q.ApproveDeviceCode(ctx, sqlcgen.ApproveDeviceCodeParams{
		UserID:     &uid,
		Now:        milliPtr(now),
		DeviceHash: hash,
	})
	if err != nil {
		return wrap(err)
	}
	if n == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func (r *DeviceCodes) SetLastPolledAt(ctx context.Context, hash []byte, now time.Time) error {
	return wrap(r.q.SetDeviceCodeLastPolledAt(ctx, sqlcgen.SetDeviceCodeLastPolledAtParams{
		Now:        milliPtr(now),
		DeviceHash: hash,
	}))
}

func (r *DeviceCodes) Expire(ctx context.Context, hash []byte, now time.Time) error {
	return wrap(r.q.ExpireDeviceCode(ctx, sqlcgen.ExpireDeviceCodeParams{
		DeviceHash: hash,
		Now:        now.UnixMilli(),
	}))
}

// Claim marks an approved code consumed and returns it. Exactly one concurrent
// poll can ever win; later polls see no row.
func (r *DeviceCodes) Claim(ctx context.Context, hash []byte, now time.Time) (entity.DeviceCode, error) {
	row, err := r.q.ClaimDeviceCode(ctx, sqlcgen.ClaimDeviceCodeParams{
		DeviceHash: hash,
		Now:        now.UnixMilli(),
	})
	if err != nil {
		return entity.DeviceCode{}, wrap(err)
	}
	return deviceCodeFromRow(row)
}

func (r *DeviceCodes) DeleteExpired(ctx context.Context, now time.Time) error {
	return wrap(r.q.DeleteExpiredDeviceCodes(ctx, now.UnixMilli()))
}

func deviceCodeFromRow(row sqlcgen.DeviceCode) (entity.DeviceCode, error) {
	out := entity.DeviceCode{
		DeviceHash:      row.DeviceHash,
		UserCode:        row.UserCode,
		Audience:        row.Audience,
		ClientID:        row.ClientID,
		Status:          row.Status,
		IntervalSeconds: int(row.IntervalSeconds),
		ExpiresAt:       time.UnixMilli(row.ExpiresAt),
		CreatedAt:       time.UnixMilli(row.CreatedAt),
		LastPolledAt:    timeOf(row.LastPolledAt),
		ApprovedAt:      timeOf(row.ApprovedAt),
	}
	if row.UserID != nil {
		id, ok := entity.ParseUserID(*row.UserID)
		if !ok {
			return entity.DeviceCode{}, entity.ErrNotFound
		}
		out.UserID = &id
	}
	if err := json.Unmarshal([]byte(row.Scopes), &out.Scopes); err != nil {
		return entity.DeviceCode{}, err
	}
	return out, nil
}
