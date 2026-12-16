// Package lifecycle is the process kernel: components run together and stop in
// reverse order, after every one has returned. It knows nothing about the
// application's objects or business rules.
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"golang.org/x/sync/errgroup"
)

// Component is a part of the process with a bounded lifetime.
//
// Run blocks until the process context ends and the component has finished
// executing, or until it fails; it never returns nil while still running.
// Stop releases what Run left behind. The kernel calls Stop once per component,
// in reverse declaration order, after every Run has returned, with a context
// that carries the shutdown budget. A component that never started must
// tolerate Stop.
type Component interface {
	Run(ctx context.Context) error
	Stop(ctx context.Context) error
}

// App owns the process's component list.
type App struct {
	components  []Component
	stopTimeout time.Duration
}

// New returns an App over components declared in dependency order: Run starts
// them together, Stop stops them in reverse, so a user stops before what it
// uses. A non-positive stopTimeout leaves Stop with the unbounded process
// context.
func New(stopTimeout time.Duration, components ...Component) *App {
	return &App{
		components:  slices.Clone(components),
		stopTimeout: stopTimeout,
	}
}

// Run starts every component and returns when all have stopped: the first
// failure or the process context cancels the rest. Components then stop in
// reverse order within the shutdown budget.
func (a *App) Run(ctx context.Context) error {
	g, ctx := errgroup.WithContext(ctx)
	for _, c := range a.components {
		g.Go(func() error {
			err := c.Run(ctx)
			// A nil return before any cancellation means the component died
			// silently; treat that as a failure so the others still stop.
			if err == nil && ctx.Err() == nil {
				return fmt.Errorf("%T stopped without cancellation", c)
			}
			return err
		})
	}

	errs := []error{g.Wait()}

	// Shutdown must not inherit the cancelled run context: a dead parent would
	// abort the drain instead of bounding it.
	sctx := context.WithoutCancel(ctx)
	if a.stopTimeout > 0 {
		var cancel context.CancelFunc
		sctx, cancel = context.WithTimeout(sctx, a.stopTimeout)
		defer cancel()
	}
	for _, c := range slices.Backward(a.components) {
		if err := c.Stop(sctx); err != nil {
			errs = append(errs, fmt.Errorf("%T stop: %w", c, err))
		}
	}

	return errors.Join(errs...)
}

// Closer adapts a resource whose shutdown cannot be cancelled. Run idles until
// the process context ends; Stop closes the resource.
func Closer(c io.Closer) Component { return closer{c} }

type closer struct{ io.Closer }

func (c closer) Run(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (c closer) Stop(context.Context) error { return c.Close() }
