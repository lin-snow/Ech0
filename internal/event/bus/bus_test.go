package bus

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/lin-snow/ech0/internal/event"
	"github.com/lin-snow/ech0/pkg/busen"
)

type ping struct{ N int }

type keyedPing struct{ Key string }

func (k keyedPing) OrderingKey() string { return k.Key }

type regs []Registration

func (r regs) Registrations() []Registration { return r }

func TestEmitDeliversKeyedEvent(t *testing.T) {
	b := New(Options{})
	t.Cleanup(func() { _ = b.Close(context.Background()) })

	var got busen.Event[keyedPing]
	unsub, err := b.Core().Subscribe(func(_ context.Context, e busen.Event[keyedPing]) error {
		got = e
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unsub)

	if err := b.Emit(context.Background(), keyedPing{Key: "echo-1"}); err != nil {
		t.Fatal(err)
	}
	if got.Key != "echo-1" {
		t.Fatalf("Event.Key = %q, want echo-1", got.Key)
	}
	if got.Value.Key != "echo-1" {
		t.Fatalf("Event.Value = %+v", got.Value)
	}
}

func TestEmitPropagatesHandlerError(t *testing.T) {
	b := New(Options{})
	t.Cleanup(func() { _ = b.Close(context.Background()) })

	sentinel := errors.New("boom")
	unsub, err := b.Core().Subscribe(func(context.Context, busen.Event[ping]) error {
		return sentinel
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unsub)

	if err := b.Emit(context.Background(), ping{N: 1}); !errors.Is(err, sentinel) {
		t.Fatalf("Emit error = %v, want %v", err, sentinel)
	}
}

func TestNotifyAfterCloseDoesNotPanic(t *testing.T) {
	b := New(Options{})
	if err := b.Close(context.Background()); err != nil {
		t.Fatal(err)
	}

	b.Notify(context.Background(), ping{N: 1})

	if err := b.Emit(context.Background(), ping{N: 2}); !errors.Is(err, busen.ErrClosed) {
		t.Fatalf("Emit after Close = %v, want %v", err, busen.ErrClosed)
	}
}

func TestNotifyOnNilBusIsNoOp(t *testing.T) {
	var b *Bus
	b.Notify(context.Background(), ping{N: 1})
}

// TestNotifyDeliversUnderConcreteType pins today's producer shape: call sites
// pass the event struct itself, never an any. Type-erasing the value before
// Notify routes it under interface {} and no typed subscriber fires.
func TestNotifyDeliversUnderConcreteType(t *testing.T) {
	b := New(Options{})
	t.Cleanup(func() { _ = b.Close(context.Background()) })

	var got []event.EchoCreated
	unsub, err := b.Core().Subscribe(func(_ context.Context, e busen.Event[event.EchoCreated]) error {
		got = append(got, e.Value)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unsub)

	b.Notify(context.Background(), event.EchoCreated{})
	if len(got) != 1 {
		t.Fatalf("echo.created deliveries = %d, want 1", len(got))
	}
}

func TestRegistrarRegistersOnceAndSkipsNil(t *testing.T) {
	b := New(Options{})
	t.Cleanup(func() { _ = b.Close(context.Background()) })

	calls := 0
	sub := regs{func(*busen.Bus) (func(), error) {
		calls++
		return func() {}, nil
	}}
	er := NewEventRegistry(b, []Subscriber{nil, sub})

	if err := er.Register(); err != nil {
		t.Fatal(err)
	}
	if err := er.Register(); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("registration ran %d times, want 1", calls)
	}
	t.Cleanup(func() { _ = er.Stop(context.Background()) })
}

func TestRegistrarRollsBackInReverseOnFailure(t *testing.T) {
	b := New(Options{})
	t.Cleanup(func() { _ = b.Close(context.Background()) })

	failErr := errors.New("bad pattern")
	delivered := 0
	var order []string
	sub := regs{
		unsubscribing(&order, "a", func(b *busen.Bus) (func(), error) {
			return b.Subscribe(func(context.Context, busen.Event[ping]) error {
				delivered++
				return nil
			})
		}),
		unsubscribing(&order, "b", func(b *busen.Bus) (func(), error) {
			return b.Subscribe(func(context.Context, busen.Event[ping]) error { return nil })
		}),
		func(*busen.Bus) (func(), error) { return nil, failErr },
	}
	er := NewEventRegistry(b, []Subscriber{sub})

	if err := er.Register(); !errors.Is(err, failErr) {
		t.Fatalf("Register error = %v, want %v", err, failErr)
	}
	if !slices.Equal(order, []string{"b", "a"}) {
		t.Fatalf("rollback order = %v, want [b a]", order)
	}
	if err := b.Emit(context.Background(), ping{N: 1}); err != nil {
		t.Fatal(err)
	}
	if delivered != 0 {
		t.Fatalf("rolled-back handler ran %d times", delivered)
	}
}

// TestRegistrarStopDrainsAcceptedEventsBeforeDrainingSubscribers pins the stop
// order: the bus drains its async queues before subscribers that own extra
// queues are stopped and waited. Unsubscribing first would hide the queued
// event from the drain.
func TestRegistrarStopDrainsAcceptedEventsBeforeDrainingSubscribers(t *testing.T) {
	b := New(Options{})
	t.Cleanup(func() { _ = b.Close(context.Background()) })

	var delivered []string
	draining := &drainingSubscriber{
		onWait: func() { delivered = append(delivered, "draining.wait") },
	}
	draining.sub = regs{On(func(context.Context, ping) error {
		delivered = append(delivered, "event")
		return nil
	}, busen.Async(), busen.WithBuffer(4))}

	er := NewEventRegistry(b, []Subscriber{draining})
	if err := er.Register(); err != nil {
		t.Fatal(err)
	}
	if err := b.Emit(context.Background(), ping{N: 1}); err != nil {
		t.Fatal(err)
	}
	if err := er.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}

	if want := []string{"event", "draining.wait"}; !slices.Equal(delivered, want) {
		t.Fatalf("stop order = %v, want %v", delivered, want)
	}
	if !draining.stopped || !draining.waited {
		t.Fatalf("draining subscriber = stopped:%v waited:%v", draining.stopped, draining.waited)
	}
}

func TestRegistrarStopWithoutRegister(t *testing.T) {
	b := New(Options{})

	if err := NewEventRegistry(b, nil).Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := b.Emit(context.Background(), ping{N: 1}); !errors.Is(err, busen.ErrClosed) {
		t.Fatalf("Emit after Stop = %v, want %v", err, busen.ErrClosed)
	}
}

type drainingSubscriber struct {
	sub     regs
	onWait  func()
	stopped bool
	waited  bool
}

func (d *drainingSubscriber) Registrations() []Registration { return d.sub }

func (d *drainingSubscriber) Stop() { d.stopped = true }

func (d *drainingSubscriber) Wait() {
	d.waited = true
	if d.onWait != nil {
		d.onWait()
	}
}

func unsubscribing(order *[]string, label string, subscribe func(*busen.Bus) (func(), error)) Registration {
	return func(b *busen.Bus) (func(), error) {
		unsub, err := subscribe(b)
		if err != nil {
			return nil, err
		}
		return func() {
			*order = append(*order, label)
			unsub()
		}, nil
	}
}
