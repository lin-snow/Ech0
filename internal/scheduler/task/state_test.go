package task

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	calls int
	err   error
}

func (f *fakeStore) DeleteExpired(context.Context, time.Time) error {
	f.calls++
	return f.err
}

func TestStateSweepRunsEveryStoreAndJoinsErrors(t *testing.T) {
	boom := errors.New("boom")
	ok := &fakeStore{}
	failing := &fakeStore{err: boom}

	got := stateSweep(State{
		Credentials:        failing,
		OAuthCodes:         ok,
		OAuthStates:        ok,
		OAuthRefreshTokens: ok,
		DeviceCodes:        ok,
		WebAuthn:           ok,
		KV:                 ok,
	})
	if got.Name != "state.expire" {
		t.Fatalf("name = %q", got.Name)
	}
	err := got.Run(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if failing.calls != 1 || ok.calls != 6 {
		t.Fatalf("calls = %d, %d; want 1, 6", failing.calls, ok.calls)
	}
}
