package bus

import (
	"context"
	"slices"
	"sync/atomic"
)

// Draining is implemented by a subscriber that owns work busen cannot see, for
// example its own worker pool. Stop begins the shutdown and Wait blocks until
// the work is finished; both run after the bus has stopped handing it events.
type Draining interface {
	Stop()
	Wait()
}

// EventRegistrar owns the subscription set for the process. Register runs once
// during construction; Stop runs once during shutdown.
type EventRegistrar struct {
	bus         *Bus
	subscribers []Subscriber
	unsub       []func()
	registered  atomic.Bool
}

// NewEventRegistry returns a registrar over subscribers in registration order.
// Nil entries are skipped so a component that has nothing to subscribe can
// still be passed unconditionally.
func NewEventRegistry(bus *Bus, subscribers []Subscriber) *EventRegistrar {
	return &EventRegistrar{
		bus:         bus,
		subscribers: slices.Clone(subscribers),
	}
}

// Register subscribes every handler. A failure tears down what earlier
// registrations installed and leaves the registrar reusable: the composition
// root decides whether to abort or retry.
func (er *EventRegistrar) Register() error {
	if er.registered.Load() {
		return nil
	}

	for _, sub := range er.subscribers {
		if sub == nil {
			continue
		}
		for _, reg := range sub.Registrations() {
			unsub, err := reg(er.bus.Core())
			if err != nil {
				er.stopSubscriptions()
				return err
			}
			er.unsub = append(er.unsub, unsub)
		}
	}

	er.registered.Store(true)
	return nil
}

// Stop closes the bus first: new publishes fail fast, and async subscribers
// with accepted work are drained within the context budget. Subscribers that
// own additional queues stop and wait afterwards, so the bus never hands work
// to a queue that is already closed. Unsubscribing first would remove the
// subscription from the bus registry and make its queued work invisible to the
// drain; rollback in Register uses stopSubscriptions for that reason.
func (er *EventRegistrar) Stop(ctx context.Context) error {
	err := er.bus.Close(ctx)
	er.unsub = nil

	for _, sub := range er.subscribers {
		if draining, ok := sub.(Draining); ok {
			draining.Stop()
			draining.Wait()
		}
	}
	return err
}

func (er *EventRegistrar) stopSubscriptions() {
	for _, unsub := range slices.Backward(er.unsub) {
		unsub()
	}
	er.unsub = nil
}
