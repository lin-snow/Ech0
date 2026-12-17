package notification

import (
	"context"
	"fmt"

	"github.com/lin-snow/ech0/internal/entity"
)

// Channel performs one outbound delivery. In-app is not a channel: the
// recipient row is the inbox, and it is written at creation time.
type Channel interface {
	Name() entity.NotificationChannel
	Deliver(ctx context.Context, d entity.NotificationDelivery, n entity.Notification, u entity.User) error
}

// Registry holds the implemented outbound channels. Push and SMS are accepted
// channel names but have no entry, so routing never produces them.
type Registry struct {
	channels map[entity.NotificationChannel]Channel
}

func NewRegistry(channels ...Channel) *Registry {
	out := make(map[entity.NotificationChannel]Channel, len(channels))
	for _, channel := range channels {
		out[channel.Name()] = channel
	}
	return &Registry{channels: out}
}

// Get returns the implementation, or false for a declared-but-unimplemented
// channel.
func (r *Registry) Get(name entity.NotificationChannel) (Channel, bool) {
	channel, ok := r.channels[name]
	return channel, ok
}

// Implemented reports whether a channel can be delivered today.
func (r *Registry) Implemented(name entity.NotificationChannel) bool {
	_, ok := r.channels[name]
	return ok
}

func unregisteredChannel(name entity.NotificationChannel) error {
	return fmt.Errorf("%w: %s", ErrUnknownChannel, name)
}
