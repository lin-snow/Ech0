package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"
)

func TestOIDCProfileVerifiesIDToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	const kid = "test-key"
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{{
				"kty": "RSA", "kid": kid, "use": "sig", "alg": "RS256",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes()),
			}},
		})
	}))
	defer jwks.Close()

	claims := jwt.MapClaims{
		"iss":                jwks.URL,
		"aud":                "client",
		"sub":                "user-1",
		"exp":                time.Now().Add(time.Hour).Unix(),
		"iat":                time.Now().Unix(),
		"nonce":              "nonce-1",
		"email":              "alice@example.com",
		"preferred_username": "alice",
	}
	raw := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	raw.Header["kid"] = kid
	signed, err := raw.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	svc := &OAuthLoginService{}
	cfg := oauthConfig{
		ClientID: "client", IsOIDC: true,
		Issuer: jwks.URL, JWKSURL: jwks.URL,
	}
	token := (&oauth2.Token{AccessToken: "access"}).WithExtra(map[string]any{"id_token": signed})
	profile, err := svc.oidcProfile(context.Background(), cfg, token, "nonce-1")
	if err != nil {
		t.Fatal(err)
	}
	if profile.Subject != "user-1" || profile.Handle != "alice" || profile.Email != "alice@example.com" {
		t.Fatalf("profile = %+v", profile)
	}

	if _, err := svc.oidcProfile(context.Background(), cfg, token, "wrong"); err == nil {
		t.Fatal("nonce mismatch accepted")
	}

	claims["email_verified"] = false
	unverified := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	unverified.Header["kid"] = kid
	signedUnverified, err := unverified.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	unverifiedToken := (&oauth2.Token{AccessToken: "access"}).
		WithExtra(map[string]any{"id_token": signedUnverified})
	if _, err := svc.oidcProfile(context.Background(), cfg, unverifiedToken, "nonce-1"); err == nil {
		t.Fatal("an explicitly unverified email was accepted")
	}

	delete(claims, "email_verified")
	missing := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	missing.Header["kid"] = kid
	signedMissing, err := missing.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	missingToken := (&oauth2.Token{AccessToken: "access"}).
		WithExtra(map[string]any{"id_token": signedMissing})
	if _, err := svc.oidcProfile(context.Background(), cfg, missingToken, "nonce-1"); err != nil {
		t.Fatalf("a provider that omits email_verified was rejected: %v", err)
	}
}
