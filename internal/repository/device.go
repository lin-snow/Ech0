package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

type DeviceCodes struct {
	db *sql.DB
}

func NewDeviceCodes(db *sql.DB) *DeviceCodes { return &DeviceCodes{db: db} }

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
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO device_codes (
			device_hash, user_code, user_id, scopes, audience, status,
			interval_seconds, expires_at, last_polled_at, created_at, approved_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		code.DeviceHash, code.UserCode, userID, string(scopes), code.Audience,
		code.Status, code.IntervalSeconds, code.ExpiresAt.UnixNano(),
		nanos(code.LastPolledAt), code.CreatedAt.UnixNano(), nanos(code.ApprovedAt),
	)
	return wrap(err)
}

func (r *DeviceCodes) GetByDeviceHash(ctx context.Context, hash []byte) (entity.DeviceCode, error) {
	return r.get(ctx, `WHERE device_hash = ?`, hash)
}

func (r *DeviceCodes) GetByUserCode(ctx context.Context, code string) (entity.DeviceCode, error) {
	return r.get(ctx, `WHERE user_code = ?`, code)
}

func (r *DeviceCodes) get(ctx context.Context, where string, arg any) (entity.DeviceCode, error) {
	var (
		hash, scopes       []byte
		userCode, audience string
		status             string
		userID             sql.NullString
		interval           int64
		expires, created   int64
		lastPolled         sql.NullInt64
		approved           sql.NullInt64
	)
	err := r.db.QueryRowContext(ctx, `
		SELECT device_hash, user_code, user_id, scopes, audience, status,
			interval_seconds, expires_at, last_polled_at, created_at, approved_at
		FROM device_codes `+where, arg,
	).Scan(&hash, &userCode, &userID, &scopes, &audience, &status, &interval,
		&expires, &lastPolled, &created, &approved)
	if err != nil {
		return entity.DeviceCode{}, wrap(err)
	}
	out := entity.DeviceCode{
		DeviceHash: hash, UserCode: userCode, Audience: audience, Status: status,
		IntervalSeconds: int(interval), ExpiresAt: time.Unix(0, expires),
		CreatedAt: time.Unix(0, created), LastPolledAt: timeOfNull(lastPolled),
		ApprovedAt: timeOfNull(approved),
	}
	if userID.Valid {
		id, ok := entity.ParseUserID(userID.String)
		if !ok {
			return entity.DeviceCode{}, ErrNotFound
		}
		out.UserID = &id
	}
	if err := json.Unmarshal(scopes, &out.Scopes); err != nil {
		return entity.DeviceCode{}, err
	}
	return out, nil
}

func (r *DeviceCodes) Approve(ctx context.Context, hash []byte, userID entity.UserID, now time.Time) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE device_codes SET user_id = ?, status = 'approved', approved_at = ?
		WHERE device_hash = ? AND status = 'pending' AND expires_at > ?`,
		userID.String(), now.UnixNano(), hash, now.UnixNano(),
	)
	if err != nil {
		return wrap(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *DeviceCodes) Poll(ctx context.Context, hash []byte, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `UPDATE device_codes SET last_polled_at = ? WHERE device_hash = ?`,
		now.UnixNano(), hash)
	return wrap(err)
}

func (r *DeviceCodes) Expire(ctx context.Context, hash []byte, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `UPDATE device_codes SET status = 'expired' WHERE device_hash = ? AND expires_at <= ?`,
		hash, now.UnixNano())
	return wrap(err)
}

func (r *DeviceCodes) Delete(ctx context.Context, hash []byte) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM device_codes WHERE device_hash = ?`, hash)
	return wrap(err)
}

func (r *DeviceCodes) DeleteExpired(ctx context.Context, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM device_codes WHERE expires_at <= ?`, now.UnixNano())
	return wrap(err)
}
