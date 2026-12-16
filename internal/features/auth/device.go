package auth

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/setting"
)

const (
	deviceCodeTTL     = 10 * time.Minute
	deviceInterval    = 5
	deviceTokenTTL    = 30 * 24 * time.Hour
	deviceUserCodeLen = 8
)

type DeviceService struct {
	settings Settings
	codes    DeviceCodeStore
	auth     *AuthService
	now      func() time.Time
}

func NewDeviceService(settings Settings, codes DeviceCodeStore, auth *AuthService) *DeviceService {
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

func (s *DeviceService) Start(ctx context.Context, clientID string, scopes []string, audience string) (DeviceStart, error) {
	granted, err := s.scopes(scopes)
	if err != nil {
		return DeviceStart{}, err
	}
	if strings.TrimSpace(audience) == "" {
		audience = "device"
	}
	deviceCode, err := randomToken()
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
		Scopes: granted, Audience: audience, ClientID: clientID, Status: "pending",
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

// Poll is the legacy JSON flow used by the SPA device page. Its tokens live
// longer because that flow has no refresh grant.
func (s *DeviceService) Poll(ctx context.Context, deviceCode string) (DevicePoll, error) {
	return s.poll(ctx, deviceCode, "", deviceTokenTTL)
}

// Grant is the RFC 8628 token endpoint flow. The device code is bound to the
// client that requested it, and the access token is short-lived because a
// refresh token is issued alongside it.
func (s *DeviceService) Grant(ctx context.Context, deviceCode, clientID string) (DevicePoll, error) {
	if strings.TrimSpace(clientID) == "" {
		return DevicePoll{}, apierror.InvalidField("client_id", "is required")
	}
	return s.poll(ctx, deviceCode, clientID, oauthTokenTTL)
}

func (s *DeviceService) poll(
	ctx context.Context,
	deviceCode string,
	clientID string,
	ttl time.Duration,
) (DevicePoll, error) {
	hash := authn.HashSecret(strings.TrimSpace(deviceCode))
	code, err := s.codes.GetByDeviceHash(ctx, hash)
	if err != nil {
		return DevicePoll{}, apierror.Unauthenticated("unknown device code")
	}
	if clientID != "" && code.ClientID != clientID {
		return DevicePoll{}, apierror.Unauthenticated("unknown device code")
	}
	now := s.now().UTC()
	if !now.Before(code.ExpiresAt) {
		if code.Status == "pending" || code.Status == "approved" {
			_ = s.codes.Expire(ctx, hash, now)
		}
		return DevicePoll{Status: "expired"}, nil
	}
	switch code.Status {
	case "approved":
		// The claim is the commit point: exactly one concurrent poll wins it,
		// and the token is issued only after that claim succeeded.
		claimed, claimErr := s.codes.Claim(ctx, hash, now)
		if claimErr != nil {
			if errors.Is(claimErr, entity.ErrNotFound) {
				return DevicePoll{Status: "expired"}, nil
			}
			return DevicePoll{}, claimErr
		}
		if claimed.UserID == nil {
			return DevicePoll{}, apierror.Internal(nil)
		}
		secret, credential, err := s.auth.IssueTokenForUser(
			ctx, *claimed.UserID, "device token", claimed.ClientID, claimed.Scopes, claimed.Audience, ttl,
		)
		if err != nil {
			return DevicePoll{}, err
		}
		return DevicePoll{Status: "approved", Token: secret, Credential: credential}, nil
	case "consumed":
		return DevicePoll{Status: "consumed"}, nil
	case "expired":
		return DevicePoll{Status: "expired"}, nil
	}
	if code.LastPolledAt != nil && now.Sub(*code.LastPolledAt) < time.Duration(code.IntervalSeconds)*time.Second {
		return DevicePoll{Status: "slow_down", RetryAfter: code.IntervalSeconds}, nil
	}
	_ = s.codes.SetLastPolledAt(ctx, hash, now)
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
	out := authz.ScopeSet{}
	for _, value := range values {
		scope := authz.Scope(value)
		if !authz.ValidScope(scope) {
			return nil, apierror.InvalidField("scopes", "unknown scope "+value)
		}
		out.Add(scope)
	}
	return out.List(), nil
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
			if errors.Is(err, entity.ErrNotFound) {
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

// randomToken returns 32 random bytes, URL-safe and unpadded: enough entropy
// for device codes, OAuth state, nonce and PKCE verifiers alike.
func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
