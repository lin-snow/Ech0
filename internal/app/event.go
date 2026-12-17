package app

import (
	"context"
	"log/slog"

	"github.com/lin-snow/ech0/internal/app/lifecycle"
	"github.com/lin-snow/ech0/internal/config"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
)

var _ lifecycle.Component = (*eventRuntime)(nil)

// eventRuntime owns the bus's lifetime. Subscriptions are installed during
// construction, so a bad registration fails app.New instead of the first
// publish. Run idles: the bus works from the goroutines its subscribers own.
type eventRuntime struct {
	bus *eventbus.Bus
	reg *eventbus.EventRegistrar
}

// buildEvents builds the bus and installs every subscription in subscriber
// order.
func buildEvents(cfg *config.Config, subscribers ...eventbus.Subscriber) (*eventRuntime, error) {
	bus := eventbus.New(eventbus.Options{
		DefaultBuffer:   cfg.Event.DefaultBuffer,
		DefaultOverflow: eventbus.MapOverflow(cfg.Event.DefaultOverflow),
		Logger:          slog.Default(),
	})

	reg := eventbus.NewEventRegistry(bus, subscribers)
	if err := reg.Register(); err != nil {
		_ = bus.Close(context.Background())
		return nil, err
	}

	return &eventRuntime{bus: bus, reg: reg}, nil
}

func (e *eventRuntime) Run(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

// Stop closes the bus, which rejects new publishes and drains work already
// accepted by async subscribers within the budget, then drains subscribers
// that own extra queues. A handler that outlives the budget fails the stop
// instead of hanging the process.
func (e *eventRuntime) Stop(ctx context.Context) error {
	return e.reg.Stop(ctx)
}
