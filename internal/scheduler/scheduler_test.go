package scheduler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

func TestNewRunnerValidates(t *testing.T) {
	valid := Task{
		Name:     "valid",
		Schedule: Every(time.Minute),
		Timeout:  time.Minute,
		Run:      func(context.Context) error { return nil },
	}

	tests := []struct {
		name string
		task Task
	}{
		{name: "empty name", task: Task{Schedule: valid.Schedule, Timeout: valid.Timeout, Run: valid.Run}},
		{name: "whitespace name", task: Task{Name: "  ", Schedule: valid.Schedule, Timeout: valid.Timeout, Run: valid.Run}},
		{name: "nil run", task: Task{Name: "bad", Schedule: valid.Schedule, Timeout: valid.Timeout}},
		{name: "zero timeout", task: Task{Name: "bad", Schedule: valid.Schedule, Run: valid.Run}},
		{name: "zero schedule", task: Task{Name: "bad", Timeout: valid.Timeout, Run: valid.Run}},
		{name: "zero interval", task: Task{Name: "bad", Schedule: Every(0), Timeout: valid.Timeout, Run: valid.Run}},
		{name: "invalid cron", task: Task{Name: "bad", Schedule: Cron("not cron"), Timeout: valid.Timeout, Run: valid.Run}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewRunner(Options{Tasks: []Task{tt.task}}); err == nil {
				t.Fatal("NewRunner() error = nil, want error")
			}
		})
	}

	t.Run("duplicate name", func(t *testing.T) {
		if _, err := NewRunner(Options{Tasks: []Task{valid, valid}}); err == nil {
			t.Fatal("NewRunner() error = nil, want duplicate name error")
		}
	})
}

func TestRunnerRunsOnStartAndWaitsForShutdown(t *testing.T) {
	clock := newFakeClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	started := make(chan struct{})
	canceled := make(chan struct{})
	release := make(chan struct{})
	var runs atomic.Int32

	runner, err := newRunner(Options{
		Tasks: []Task{{
			Name:       "start",
			Schedule:   Every(time.Hour),
			RunOnStart: true,
			Timeout:    time.Minute,
			Run: func(ctx context.Context) error {
				runs.Add(1)
				close(started)
				<-ctx.Done()
				close(canceled)
				<-release
				return nil
			},
		}},
	}, clock)
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()

	waitSignal(t, started, "task start")
	if got := runs.Load(); got != 1 {
		t.Fatalf("runs = %d, want 1", got)
	}

	stop()
	waitSignal(t, canceled, "task cancellation")
	select {
	case err := <-done:
		t.Fatalf("Run returned before task released: %v", err)
	default:
	}

	close(release)
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestRunnerDoesNotOverlap(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	clock := newFakeClock(start)
	entered := make(chan struct{}, 2)
	release := make(chan struct{}, 2)
	var runs atomic.Int32

	runner, err := newRunner(Options{
		Tasks: []Task{{
			Name:     "serial",
			Schedule: Every(5 * time.Minute),
			Timeout:  time.Minute,
			Run: func(context.Context) error {
				runs.Add(1)
				entered <- struct{}{}
				<-release
				return nil
			},
		}},
	}, clock)
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()

	waitTimer(t, clock)
	clock.Advance(5 * time.Minute)
	waitSignal(t, entered, "first run")

	clock.Advance(5 * time.Minute)
	if got := runs.Load(); got != 1 {
		t.Fatalf("runs while first execution blocked = %d, want 1", got)
	}

	release <- struct{}{}
	waitTimer(t, clock)
	clock.Advance(5 * time.Minute)
	waitSignal(t, entered, "second run")
	if got := runs.Load(); got != 2 {
		t.Fatalf("runs = %d, want 2", got)
	}

	release <- struct{}{}
	stop()
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestRunnerRecoversPanic(t *testing.T) {
	clock := newFakeClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	second := make(chan struct{})
	var runs atomic.Int32

	runner, err := newRunner(Options{
		Tasks: []Task{{
			Name:       "panic",
			Schedule:   Every(time.Hour),
			RunOnStart: true,
			Timeout:    time.Minute,
			Run: func(context.Context) error {
				if runs.Add(1) == 1 {
					panic("boom")
				}
				close(second)
				return nil
			},
		}},
	}, clock)
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()

	waitTimer(t, clock)
	clock.Advance(time.Hour)
	waitSignal(t, second, "second run")

	stop()
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestRunnerTimeout(t *testing.T) {
	clock := newFakeClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	expired := make(chan error, 1)

	runner, err := newRunner(Options{
		Tasks: []Task{{
			Name:       "timeout",
			Schedule:   Every(time.Hour),
			RunOnStart: true,
			Timeout:    20 * time.Millisecond,
			Run: func(ctx context.Context) error {
				<-ctx.Done()
				expired <- ctx.Err()
				return ctx.Err()
			},
		}},
	}, clock)
	if err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()

	select {
	case err := <-expired:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("task context error = %v, want deadline exceeded", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for task timeout")
	}

	stop()
	if err := waitRun(t, done); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestRunnerIsSingleUse(t *testing.T) {
	runner, err := NewRunner(Options{})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	cancel()
	if err := waitRun(t, done); err != nil {
		t.Fatalf("first Run() error = %v", err)
	}

	if err := runner.Run(context.Background()); !errors.Is(err, ErrAlreadyStarted) {
		t.Fatalf("second Run() error = %v, want ErrAlreadyStarted", err)
	}
}

func TestScheduleCronUsesLocation(t *testing.T) {
	loc := time.FixedZone("UTC+8", 8*60*60)
	next, err := Cron("0 3 * * *").compile(loc)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 1, 1, 2, 0, 0, 0, loc)
	want := time.Date(2026, 1, 1, 3, 0, 0, 0, loc)
	if got := next(now); !got.Equal(want) {
		t.Fatalf("next = %v, want %v", got, want)
	}
}

func TestScheduleRejectsInvalid(t *testing.T) {
	for _, schedule := range []Schedule{
		{},
		Every(0),
		Cron(""),
		Cron("not cron"),
		Cron("TZ=UTC 0 3 * * *"),
	} {
		if _, err := schedule.compile(time.UTC); err == nil {
			t.Fatalf("compile(%+v) error = nil, want error", schedule)
		}
	}
}

func waitTimer(t *testing.T, clock *fakeClock) {
	t.Helper()
	select {
	case <-clock.added:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for timer")
	}
}

func waitSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func waitRun(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for Run to return")
		return nil
	}
}

type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
	added  chan struct{}
}

func newFakeClock(now time.Time) *fakeClock {
	return &fakeClock{now: now, added: make(chan struct{}, 16)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) NewTimer(d time.Duration) timer {
	c.mu.Lock()
	defer c.mu.Unlock()

	ft := &fakeTimer{clock: c, due: c.now.Add(d), ch: make(chan time.Time, 1)}
	c.timers = append(c.timers, ft)
	select {
	case c.added <- struct{}{}:
	default:
	}
	return ft
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
	now := c.now
	timers := c.timers[:0]
	for _, ft := range c.timers {
		if ft.stopped || ft.due.After(now) {
			timers = append(timers, ft)
			continue
		}
		select {
		case ft.ch <- now:
		default:
		}
	}
	c.timers = timers
}

type fakeTimer struct {
	clock   *fakeClock
	due     time.Time
	ch      chan time.Time
	stopped bool
}

func (t *fakeTimer) C() <-chan time.Time {
	return t.ch
}

func (t *fakeTimer) Stop() bool {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	if t.stopped {
		return false
	}
	t.stopped = true
	return true
}
