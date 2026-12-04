package lifecycle

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type testComponent struct {
	run  func(context.Context) error
	stop func(context.Context) error
}

func (c testComponent) Run(ctx context.Context) error { return c.run(ctx) }

func (c testComponent) Stop(ctx context.Context) error {
	if c.stop == nil {
		return nil
	}
	return c.stop(ctx)
}

func blocking(running *atomic.Int32, started chan struct{}) testComponent {
	return testComponent{run: func(ctx context.Context) error {
		running.Add(1)
		defer running.Add(-1)
		started <- struct{}{} // buffered: one signal per component
		<-ctx.Done()
		return nil
	}}
}

// The invariant that matters: no Stop runs while a Run is still alive, and a
// Closer adapter takes part in the same ordered list.
func TestStopRunsAfterEveryRunReturns(t *testing.T) {
	var running atomic.Int32
	started := make(chan struct{}, 1)
	a := New(0,
		blocking(&running, started),
		Closer(closerFunc(func() error {
			if n := running.Load(); n != 0 {
				t.Errorf("closer ran while %d component(s) were still running", n)
			}
			return nil
		})),
	)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()

	<-started
	cancel()

	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestStopsRunInReverseOrder(t *testing.T) {
	var order []string
	started := make(chan struct{}, 3)
	var running atomic.Int32
	build := func(name string) testComponent {
		c := blocking(&running, started)
		c.stop = func(context.Context) error {
			order = append(order, name)
			return nil
		}
		return c
	}
	a := New(0, build("a"), build("b"), build("c"))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	for range 3 {
		<-started
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}

	want := []string{"c", "b", "a"}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("stop order = %v, want %v", order, want)
		}
	}
}

// Stop must see a fresh context with the shutdown budget, not the cancelled
// run context.
func TestStopGetsBudgetedContext(t *testing.T) {
	var errAtEntry, errAtDeadline error
	a := New(20*time.Millisecond, testComponent{
		run: func(ctx context.Context) error {
			<-ctx.Done()
			return nil
		},
		stop: func(ctx context.Context) error {
			errAtEntry = ctx.Err()
			<-ctx.Done()
			errAtDeadline = ctx.Err()
			return nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := a.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if errAtEntry != nil {
		t.Fatalf("Stop context was already dead: %v", errAtEntry)
	}
	if !errors.Is(errAtDeadline, context.DeadlineExceeded) {
		t.Fatalf("Stop context deadline = %v, want DeadlineExceeded", errAtDeadline)
	}
}

// The first failure must cancel the others, and Run must return that error.
func TestRunCancelsOthersOnFirstFailure(t *testing.T) {
	boom := errors.New("boom")
	stopped := make(chan struct{})

	a := New(0,
		testComponent{run: func(context.Context) error { return boom }},
		testComponent{run: func(ctx context.Context) error {
			<-ctx.Done()
			close(stopped)
			return nil
		}},
	)

	if err := a.Run(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("Run = %v, want %v", err, boom)
	}
	<-stopped
}

// A component that returns nil before any cancellation is a contract violation;
// it must surface as an error, not a silent success.
func TestRunTreatsEarlyNilAsFailure(t *testing.T) {
	a := New(0, testComponent{run: func(context.Context) error { return nil }})

	if err := a.Run(context.Background()); err == nil {
		t.Fatal("Run = nil, want failure")
	}
}

// A failing Stop must not prevent the remaining components from stopping.
func TestStopErrorDoesNotSkipOthers(t *testing.T) {
	stopErr := errors.New("stop failed")
	stopped := make(chan struct{})

	a := New(0,
		testComponent{
			run: func(ctx context.Context) error { <-ctx.Done(); return nil },
			stop: func(context.Context) error {
				close(stopped)
				return nil
			},
		},
		testComponent{
			run:  func(ctx context.Context) error { <-ctx.Done(); return nil },
			stop: func(context.Context) error { return stopErr },
		},
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := a.Run(ctx); !errors.Is(err, stopErr) {
		t.Fatalf("Run = %v, want %v", err, stopErr)
	}
	<-stopped
}

type closerFunc func() error

func (f closerFunc) Close() error { return f() }
