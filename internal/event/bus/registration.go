package bus

import (
	"context"

	"github.com/lin-snow/ech0/pkg/busen"
)

// Registration subscribes one handler and returns its unsubscribe function.
// The registrar supplies the bus; a subscriber never holds it.
type Registration func(*busen.Bus) (func(), error)

// Subscriber is a group of registrations owned by one component. Registrations
// are declared, not executed, until the composition root calls Register, so a
// bad topic pattern or a nil handler fails app.New instead of the first
// publish.
type Subscriber interface {
	Registrations() []Registration
}

// On adapts a handler that only needs the event value. Pass busen options for
// delivery policy, for example busen.Async() and busen.WithBuffer(...).
func On[T any](handler func(context.Context, T) error, opts ...busen.SubscribeOption) Registration {
	return func(b *busen.Bus) (func(), error) {
		return b.Subscribe(func(ctx context.Context, e busen.Event[T]) error {
			return handler(ctx, e.Value)
		}, opts...)
	}
}
