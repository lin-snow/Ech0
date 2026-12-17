package reconciler

import (
	"context"
	"testing"
)

type fakeService struct {
	next       chan string
	reconciled chan string
}

func (f *fakeService) Next(ctx context.Context) (string, bool) {
	select {
	case key := <-f.next:
		return key, true
	case <-ctx.Done():
		return "", false
	}
}

func (f *fakeService) Reconcile(_ context.Context, key string) error {
	f.reconciled <- key
	return nil
}

// The worker drains one key at a time and exits when the context ends.
func TestDrainsThenStops(t *testing.T) {
	svc := &fakeService{
		next:       make(chan string, 1),
		reconciled: make(chan string, 1),
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- New(svc).Run(ctx) }()

	svc.next <- "setting.storage"
	select {
	case got := <-svc.reconciled:
		if got != "setting.storage" {
			t.Fatalf("reconciled %q, want setting.storage", got)
		}
	case <-ctx.Done():
		t.Fatal("worker did not reconcile")
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
}
