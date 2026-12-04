// Package bus is the application's window onto busen: it owns the process bus
// instance, maps its hooks onto slog, and decides how an event is emitted.
// Producers call Emit or Notify; subscribers implement Subscriber. Nothing
// outside this package and internal/app/event.go imports busen directly.
package bus

import (
	"context"
	"log/slog"
	"reflect"

	"github.com/lin-snow/ech0/pkg/busen"
)

// Options configures the process bus. A zero value is usable: the bus then
// takes busen's defaults and logs through slog.Default().
type Options struct {
	DefaultBuffer   int
	DefaultOverflow busen.OverflowPolicy
	Logger          *slog.Logger
}

// Bus wraps the process bus with a logger. It is safe for concurrent use.
type Bus struct {
	core *busen.Bus
	log  *slog.Logger
}

// New builds the process bus. It starts no goroutine; async subscribers start
// their workers when they register.
func New(opts Options) *Bus {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	busOpts := make([]busen.Option, 0, 3)
	if opts.DefaultBuffer > 0 {
		busOpts = append(busOpts, busen.WithDefaultBuffer(opts.DefaultBuffer))
	}
	busOpts = append(busOpts,
		busen.WithDefaultOverflow(opts.DefaultOverflow),
		busen.WithHooks(hooks(logger)),
	)

	return &Bus{core: busen.New(busOpts...), log: logger}
}

// Core exposes the underlying bus for subscription registration and for tests.
// Producers use Emit or Notify instead.
func (b *Bus) Core() *busen.Bus { return b.core }

// Close tears down subscriptions and drains in-flight deliveries within the
// context's budget. It is the last call the process makes on the bus.
func (b *Bus) Close(ctx context.Context) error { return b.core.Close(ctx) }

// hooks reports what the bus would otherwise swallow: an async handler's
// error or panic, a dropped or rejected event, and a publish that partially
// failed. A sync subscriber's error is returned to the publisher, so it does
// not need a hook to be visible.
func hooks(logger *slog.Logger) busen.Hooks {
	return busen.Hooks{
		OnHandlerError: func(info busen.HandlerError) {
			logger.Error("event handler failed",
				slog.String("event_type", typeName(info.EventType)),
				slog.String("key", info.Key),
				slog.Bool("async", info.Async),
				slog.Any("error", info.Err))
		},
		OnHandlerPanic: func(info busen.HandlerPanic) {
			logger.Error("event handler panicked",
				slog.String("event_type", typeName(info.EventType)),
				slog.String("key", info.Key),
				slog.Bool("async", info.Async),
				slog.Any("panic", info.Value))
		},
		OnPublishDone: func(info busen.PublishDone) {
			if info.Err == nil {
				return
			}
			logger.Warn("event publish partially failed",
				slog.String("event_type", typeName(info.EventType)),
				slog.Int("matched", info.MatchedSubscribers),
				slog.Int("delivered", info.DeliveredSubscribers),
				slog.Any("error", info.Err))
		},
		OnEventDropped: func(info busen.DroppedEvent) {
			logger.Warn("event dropped",
				slog.String("event_type", typeName(info.EventType)),
				slog.String("key", info.Key),
				slog.Int("queue_len", info.QueueLen),
				slog.Int("queue_cap", info.QueueCap),
				slog.Any("error", info.Reason))
		},
		OnEventRejected: func(info busen.RejectedEvent) {
			logger.Warn("event rejected",
				slog.String("event_type", typeName(info.EventType)),
				slog.String("key", info.Key),
				slog.Int("queue_len", info.QueueLen),
				slog.Int("queue_cap", info.QueueCap),
				slog.Any("error", info.Reason))
		},
	}
}

// MapOverflow maps the configured policy name to busen's value. An unknown
// name is rejected by config.Load, so this falls back to blocking.
func MapOverflow(policy string) busen.OverflowPolicy {
	switch policy {
	case "fail_fast":
		return busen.OverflowFailFast
	case "drop_newest":
		return busen.OverflowDropNewest
	case "drop_oldest":
		return busen.OverflowDropOldest
	default:
		return busen.OverflowBlock
	}
}

func typeName(t reflect.Type) string {
	if t == nil {
		return ""
	}
	return t.String()
}
