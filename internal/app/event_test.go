package app

import (
	"context"
	"testing"

	"github.com/lin-snow/ech0/internal/config"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/pkg/busen"
)

type drainedEvent struct{}

// drainSubscriber delivers asynchronously, so Stop must drain the subscription
// queue instead of relying on the handler having already run.
type drainSubscriber struct {
	delivered chan struct{}
}

func (d drainSubscriber) Registrations() []eventbus.Registration {
	return []eventbus.Registration{eventbus.On(
		func(context.Context, drainedEvent) error {
			d.delivered <- struct{}{}
			return nil
		},
		busen.Async(),
		busen.WithBuffer(4),
	)}
}

func TestEventRuntimeDrainsQueuedAsyncEventsOnStop(t *testing.T) {
	sub := drainSubscriber{delivered: make(chan struct{}, 1)}
	runtime, err := buildEvents(&config.Config{}, sub)
	if err != nil {
		t.Fatal(err)
	}

	if err := runtime.bus.Emit(context.Background(), drainedEvent{}); err != nil {
		t.Fatal(err)
	}
	if err := runtime.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}

	select {
	case <-sub.delivered:
	default:
		t.Fatal("queued async event was dropped instead of drained by Stop")
	}
}
