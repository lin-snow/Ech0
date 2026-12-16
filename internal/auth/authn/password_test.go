package authn_test

import (
	"testing"

	"github.com/lin-snow/ech0/internal/auth/authn"
)

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := authn.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if err := authn.VerifyPassword(hash, "correct horse battery staple"); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := authn.VerifyPassword(hash, "wrong password"); err == nil {
		t.Fatal("wrong password verified")
	}
}

func TestSecretHashStable(t *testing.T) {
	first := authn.HashSecret("ech0_sess_example")
	second := authn.HashSecret("ech0_sess_example")
	if string(first) != string(second) || len(first) != 32 {
		t.Fatalf("hash = %x", first)
	}
}
