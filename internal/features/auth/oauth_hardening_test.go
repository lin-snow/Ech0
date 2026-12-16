package auth

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/setting"
)

type staticDeviceCodes struct{ code entity.DeviceCode }

func (s *staticDeviceCodes) Create(context.Context, entity.DeviceCode) error { return nil }

func (s *staticDeviceCodes) GetByDeviceHash(context.Context, []byte) (entity.DeviceCode, error) {
	return s.code, nil
}

func (s *staticDeviceCodes) GetByUserCode(context.Context, string) (entity.DeviceCode, error) {
	return s.code, nil
}

func (s *staticDeviceCodes) Approve(context.Context, []byte, entity.UserID, time.Time) error {
	return nil
}

func (s *staticDeviceCodes) SetLastPolledAt(context.Context, []byte, time.Time) error { return nil }

func (s *staticDeviceCodes) Expire(context.Context, []byte, time.Time) error { return nil }

func (s *staticDeviceCodes) Claim(context.Context, []byte, time.Time) (entity.DeviceCode, error) {
	return entity.DeviceCode{}, entity.ErrNotFound
}

func TestOAuthMetadataAdvertisesDeviceAndRevocation(t *testing.T) {
	registry, err := setting.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{settings: loginSettings{registry.Snapshot()}}
	req := httptest.NewRequestWithContext(
		context.Background(), "GET", "/.well-known/oauth-authorization-server", nil,
	)
	req.Host = "ech0.example"
	rec := httptest.NewRecorder()

	srv.oauthMetadata(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var doc authorizationServerMetadata
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Issuer != "http://ech0.example" {
		t.Fatalf("issuer = %q", doc.Issuer)
	}
	if doc.DeviceAuthorizationEndpoint != "http://ech0.example/oauth/device_authorization" {
		t.Fatalf("device_authorization_endpoint = %q", doc.DeviceAuthorizationEndpoint)
	}
	if doc.RevocationEndpoint != "http://ech0.example/oauth/revoke" {
		t.Fatalf("revocation_endpoint = %q", doc.RevocationEndpoint)
	}
	if len(doc.GrantTypesSupported) != 3 || doc.GrantTypesSupported[2] != deviceGrantType {
		t.Fatalf("grant_types_supported = %v", doc.GrantTypesSupported)
	}
	if len(doc.RevocationEndpointAuthMethodsSupported) != 1 ||
		doc.RevocationEndpointAuthMethodsSupported[0] != "none" {
		t.Fatalf("revocation auth methods = %v", doc.RevocationEndpointAuthMethodsSupported)
	}
}

func TestDeviceGrantBindsCodeToRequestingClient(t *testing.T) {
	svc := &DeviceService{
		codes: &staticDeviceCodes{code: entity.DeviceCode{
			ClientID:  "client-a",
			Status:    "pending",
			ExpiresAt: time.Now().Add(time.Minute),
		}},
		auth: &AuthService{},
		now:  time.Now,
	}
	if _, err := svc.Grant(context.Background(), "device-code", "client-b"); err == nil {
		t.Fatal("a different client redeemed the device code")
	}
}

func TestDeviceGrantDoesNotRedeemAConsumedCode(t *testing.T) {
	svc := &DeviceService{
		codes: &staticDeviceCodes{code: entity.DeviceCode{
			ClientID:  "client-a",
			Status:    "consumed",
			ExpiresAt: time.Now().Add(time.Minute),
		}},
		auth: &AuthService{},
		now:  time.Now,
	}
	poll, err := svc.Grant(context.Background(), "device-code", "client-a")
	if err != nil {
		t.Fatal(err)
	}
	if poll.Status != "consumed" || poll.Token != "" {
		t.Fatalf("poll = %+v, want a consumed status without a token", poll)
	}
}
