// Package scheduler runs a fixed set of background tasks on time-based
// schedules. It owns scheduling and lifecycle, not business logic or task
// persistence.
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ErrAlreadyStarted is returned when Run is called more than once.
var ErrAlreadyStarted = errors.New("scheduler: already started")

// Task is one scheduled unit of work.
type Task struct {
	// Name identifies the task in logs and must be unique within a Runner.
	Name string
	// Schedule defines when the task runs. The zero value is invalid.
	Schedule Schedule
	// RunOnStart runs the task once before waiting for the first scheduled
	// occurrence. It is not a catch-up mechanism.
	RunOnStart bool
	// Timeout bounds one execution. It must be positive and shorter than any
	// lease the task relies on.
	Timeout time.Duration
	// Run executes the task. It must honor ctx and must not leave goroutines
	// running after it returns.
	Run func(context.Context) error
}

// Options configures a Runner.
type Options struct {
	// Location is the timezone used by Cron schedules. It defaults to UTC.
	Location *time.Location
	// Tasks is the fixed task set. Task order is irrelevant; tasks must be
	// independent.
	Tasks []Task
}

// Runner runs a fixed set of Tasks as a lifecycle component. It is
// single-use: once Run returns, it cannot be started again.
type Runner struct {
	tasks   []compiledTask
	clock   clock
	started atomic.Bool
}

type compiledTask struct {
	name       string
	next       func(time.Time) time.Time
	runOnStart bool
	timeout    time.Duration
	run        func(context.Context) error
}

// NewRunner validates opts and builds a Runner.
func NewRunner(opts Options) (*Runner, error) {
	return newRunner(opts, systemClock{})
}

func newRunner(opts Options, clk clock) (*Runner, error) {
	if clk == nil {
		return nil, errors.New("scheduler: nil clock")
	}

	loc := opts.Location
	if loc == nil {
		loc = time.UTC
	}

	r := &Runner{
		clock: clk,
		tasks: make([]compiledTask, 0, len(opts.Tasks)),
	}
	names := make(map[string]struct{}, len(opts.Tasks))
	for i, task := range opts.Tasks {
		name := strings.TrimSpace(task.Name)
		if name == "" {
			return nil, fmt.Errorf("scheduler: task %d: empty name", i)
		}
		if _, exists := names[name]; exists {
			return nil, fmt.Errorf("scheduler: duplicate task %q", name)
		}
		names[name] = struct{}{}

		if task.Run == nil {
			return nil, fmt.Errorf("scheduler: task %q: nil run function", name)
		}
		if task.Timeout <= 0 {
			return nil, fmt.Errorf("scheduler: task %q: timeout must be positive", name)
		}

		next, err := task.Schedule.compile(loc)
		if err != nil {
			return nil, fmt.Errorf("scheduler: task %q: %w", name, err)
		}

		r.tasks = append(r.tasks, compiledTask{
			name:       name,
			next:       next,
			runOnStart: task.RunOnStart,
			timeout:    task.Timeout,
			run:        task.Run,
		})
	}
	return r, nil
}

// Run starts one goroutine per Task and blocks until ctx is canceled and every
// task goroutine has returned. A task that ignores ctx can block shutdown.
func (r *Runner) Run(ctx context.Context) error {
	if !r.started.CompareAndSwap(false, true) {
		return ErrAlreadyStarted
	}

	var wg sync.WaitGroup
	for _, task := range r.tasks {
		wg.Go(func() { r.loop(ctx, task) })
	}

	<-ctx.Done()
	wg.Wait()
	return nil
}

// Stop is a no-op. Run owns the task goroutines and waits for them before
// returning.
func (r *Runner) Stop(context.Context) error {
	return nil
}

func (r *Runner) loop(ctx context.Context, task compiledTask) {
	if ctx.Err() != nil {
		return
	}

	if task.runOnStart {
		r.execute(ctx, task)
		if ctx.Err() != nil {
			return
		}
	}

	for {
		if ctx.Err() != nil {
			return
		}

		now := r.clock.Now()
		next := task.next(now)
		if next.IsZero() || !next.After(now) {
			slog.Error("scheduled task has no future occurrence", "task", task.name)
			return
		}

		timer := r.clock.NewTimer(next.Sub(now))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C():
		}
		if ctx.Err() != nil {
			return
		}

		r.execute(ctx, task)
	}
}

func (r *Runner) execute(ctx context.Context, task compiledTask) {
	start := r.clock.Now()
	runCtx, cancel := context.WithTimeout(ctx, task.timeout)
	defer cancel()

	var (
		err        error
		panicValue any
		panicStack []byte
		panicked   bool
	)
	func() {
		defer func() {
			if v := recover(); v != nil {
				panicked = true
				panicValue = v
				panicStack = debug.Stack()
			}
		}()
		err = task.run(runCtx)
	}()

	outcome := "success"
	switch {
	case panicked:
		outcome = "panic"
	case errors.Is(runCtx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		outcome = "timeout"
	case errors.Is(runCtx.Err(), context.Canceled):
		outcome = "canceled"
	case err != nil:
		outcome = "error"
	}

	attrs := []any{
		"task", task.name,
		"outcome", outcome,
		"duration", r.clock.Now().Sub(start),
	}
	switch outcome {
	case "panic":
		attrs = append(attrs, "panic", panicValue, "stack", string(panicStack))
		slog.Error("scheduled task panicked", attrs...)
	case "timeout", "error":
		if err != nil {
			attrs = append(attrs, "error", err)
		}
		slog.Error("scheduled task failed", attrs...)
	case "canceled":
		slog.Debug("scheduled task canceled", attrs...)
	default:
		slog.Debug("scheduled task completed", attrs...)
	}
}

type clock interface {
	Now() time.Time
	NewTimer(time.Duration) timer
}

type timer interface {
	C() <-chan time.Time
	Stop() bool
}

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now()
}

func (systemClock) NewTimer(d time.Duration) timer {
	return &systemTimer{timer: time.NewTimer(d)}
}

type systemTimer struct {
	timer *time.Timer
}

func (t *systemTimer) C() <-chan time.Time {
	return t.timer.C
}

func (t *systemTimer) Stop() bool {
	return t.timer.Stop()
}
