package auth

import (
	"context"
	"testing"
	"time"

	"github.com/lin-snow/ech0/internal/entity"
)

type stubPasskeyStore struct {
	PasskeyStore
	passkeys []entity.Passkey
}

func (s *stubPasskeyStore) ListPasskeys(context.Context, entity.UserID) ([]entity.Passkey, error) {
	return s.passkeys, nil
}

func TestHasPasskeyCountsFlaggedCredentials(t *testing.T) {
	now := time.Now()
	service := &PasskeyService{
		store: &stubPasskeyStore{
			passkeys: []entity.Passkey{{CompromisedAt: &now}},
		},
	}

	ok, err := service.HasPasskey(context.Background(), entity.UserID{})
	if err != nil {
		t.Fatalf("HasPasskey: %v", err)
	}
	if !ok {
		t.Fatal("a flagged passkey still signs in, so HasPasskey must count it")
	}
}

func TestHasAnotherSignInMethod(t *testing.T) {
	tests := []struct {
		name        string
		hasPassword bool
		hasIdentity bool
		want        bool
	}{
		{name: "password", hasPassword: true, want: true},
		{name: "identity", hasIdentity: true, want: true},
		{name: "passkey only", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := hasAnotherSignInMethod(test.hasPassword, test.hasIdentity); got != test.want {
				t.Fatalf("hasAnotherSignInMethod = %v, want %v", got, test.want)
			}
		})
	}
}
