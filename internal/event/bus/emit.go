package bus

import (
	"context"
	"log/slog"
	"reflect"

	"github.com/lin-snow/ech0/internal/event"
	"github.com/lin-snow/ech0/pkg/busen"
)

// Emit publishes synchronously and returns the joined handler error. Use it
// when the caller must know that a side effect happened; a sync subscriber
// runs before Emit returns.
func (b *Bus) Emit[T any](ctx context.Context, evt T) error {
	var opts []busen.PublishOption
	if keyed, ok := any(evt).(event.Keyed); ok {
		if key := keyed.OrderingKey(); key != "" {
			opts = append(opts, busen.WithKey(key))
		}
	}

	return b.core.Publish(ctx, evt, opts...)
}

// Notify is best-effort delivery: it logs the failure and returns nothing. Use
// it for side effects the request outcome does not depend on, such as a
// webhook or an index refresh. Never use it to invalidate a cache or to
// release a resource the caller still owns. A nil bus is a no-op, so a
// component wired without events can still call Notify.
func (b *Bus) Notify[T any](ctx context.Context, evt T) {
	if b == nil {
		return
	}
	if err := b.Emit(ctx, evt); err != nil {
		b.log.Warn("event publish failed",
			slog.String("event", eventName(evt)),
			slog.Any("error", err))
	}
}

func eventName[T any](evt T) string {
	if named, ok := any(evt).(event.Named); ok {
		return named.EventName()
	}
	return reflect.TypeFor[T]().String()
}
