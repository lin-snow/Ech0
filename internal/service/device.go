package service

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/setting"
)

const (
	deviceCodeTTL     = 10 * time.Minute
	deviceInterval    = 5
	deviceTokenTTL    = 30 * 24 * time.Hour
	deviceUserCodeLen = 8
)

type DeviceService struct {
	settings *SettingService
	codes    *repository.DeviceCodes
	auth     *AuthService
	now      func() time.Time
}

func NewDeviceService(settings *SettingService, codes *repository.DeviceCodes, auth *AuthService) *DeviceService {
	return &DeviceService{settings: settings, codes: codes, auth: auth, now: time.Now}
}

type DeviceStart struct {
	DeviceCode      string
	UserCode        string
	VerificationURI string
	ExpiresIn       int64
	Interval        int
}

type DevicePoll struct {
	Status     string
	Token      string
	Credential entity.Credential
	RetryAfter int
}

func (s *DeviceService) Start(ctx context.Context, scopes []string, audience string) (DeviceStart, error) {
	granted, err := s.scopes(scopes)
	if err != nil {
		return DeviceStart{}, err
	}
	if strings.TrimSpace(audience) == "" {
		audience = "device"
	}
	deviceCode, err := randomToken(32)
	if err != nil {
		return DeviceStart{}, apierror.Internal(err)
	}
	userCode, err := s.userCode(ctx)
	if err != nil {
		return DeviceStart{}, err
	}
	now := s.now().UTC()
	if err := s.codes.Create(ctx, entity.DeviceCode{
		DeviceHash: authn.HashSecret(deviceCode), UserCode: userCode,
		Scopes: granted, Audience: audience, Status: "pending",
		IntervalSeconds: deviceInterval, ExpiresAt: now.Add(deviceCodeTTL), CreatedAt: now,
	}); err != nil {
		return DeviceStart{}, err
	}
	return DeviceStart{
		DeviceCode:      deviceCode,
		UserCode:        userCode,
		VerificationURI: s.verificationURI(),
		ExpiresIn:       int64(deviceCodeTTL.Seconds()),
		Interval:        deviceInterval,
	}, nil
}

func (s *DeviceService) Poll(ctx context.Context, deviceCode string) (DevicePoll, error) {
	hash := authn.HashSecret(strings.TrimSpace(deviceCode))
	code, err := s.codes.GetByDeviceHash(ctx, hash)
	if err != nil {
		return DevicePoll{}, apierror.Unauthenticated("unknown device code")
	}
	now := s.now().UTC()
	if !now.Before(code.ExpiresAt) && code.Status == "pending" {
		_ = s.codes.Expire(ctx, hash, now)
		return DevicePoll{Status: "expired"}, nil
	}
	switch code.Status {
	case "approved":
		if code.UserID == nil {
			return DevicePoll{}, apierror.Internal(nil)
		}
		secret, credential, err := s.auth.IssueTokenForUser(ctx, *code.UserID, "device token", code.Scopes, code.Audience, deviceTokenTTL)
		if err != nil {
			return DevicePoll{}, err
		}
		_ = s.codes.Delete(ctx, hash)
		return DevicePoll{Status: "approved", Token: secret, Credential: credential}, nil
	case "expired":
		return DevicePoll{Status: "expired"}, nil
	}
	if code.LastPolledAt != nil && now.Sub(*code.LastPolledAt) < time.Duration(code.IntervalSeconds)*time.Second {
		return DevicePoll{Status: "slow_down", RetryAfter: code.IntervalSeconds}, nil
	}
	_ = s.codes.Poll(ctx, hash, now)
	return DevicePoll{Status: "authorization_pending"}, nil
}

func (s *DeviceService) Approve(ctx context.Context, actor authz.Actor, userCode string) error {
	if err := authz.Authorize(actor, authz.DeviceApprove, authz.Resource{}); err != nil {
		return err
	}
	code, err := s.codes.GetByUserCode(ctx, normalizeUserCode(userCode))
	if err != nil {
		return apierror.NotFound("device code", userCode)
	}
	now := s.now().UTC()
	if code.Status != "pending" || !now.Before(code.ExpiresAt) {
		return apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "device code is not pending")
	}
	return s.codes.Approve(ctx, code.DeviceHash, actor.UserID(), now)
}

func (s *DeviceService) scopes(values []string) ([]string, error) {
	if len(values) == 0 {
		values = []string{string(authz.ScopeEchoRead)}
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		scope := authz.Scope(value)
		if !authz.ValidScope(scope) {
			return nil, apierror.InvalidField("scopes", "unknown scope "+value)
		}
		out = append(out, string(scope))
	}
	return out, nil
}

func (s *DeviceService) userCode(ctx context.Context) (string, error) {
	for range 5 {
		raw := make([]byte, 5)
		if _, err := rand.Read(raw); err != nil {
			return "", err
		}
		encoded := strings.ToUpper(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw))
		code := encoded[:4] + "-" + encoded[4:8]
		if _, err := s.codes.GetByUserCode(ctx, code); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return code, nil
			}
			return "", err
		}
	}
	return "", apierror.Internal(nil)
}

func (s *DeviceService) verificationURI() string {
	if s.settings != nil {
		if system, ok := setting.Value[setting.System](s.settings.Snapshot(), setting.KeySystem); ok && system.ServerURL != "" {
			return strings.TrimRight(system.ServerURL, "/") + "/device"
		}
	}
	return "/device"
}

func normalizeUserCode(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if len(value) == 8 && !strings.Contains(value, "-") {
		return value[:4] + "-" + value[4:]
	}
	return value
}

func randomToken(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
