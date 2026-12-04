package event_test

import (
	"testing"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
)

func TestEchoEventsCarryNameAndOrderingKey(t *testing.T) {
	id := entity.EchoID{}
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"created", event.EchoCreated{Echo: entity.Echo{}}.EventName(), "echo.created"},
		{"updated", event.EchoUpdated{Echo: entity.Echo{}}.EventName(), "echo.updated"},
		{"deleted", event.EchoDeleted{Echo: entity.Echo{}}.EventName(), "echo.deleted"},
		{"key", event.EchoUpdated{Echo: entity.Echo{Mutable: entity.Mutable[entity.EchoID]{Base: entity.Base[entity.EchoID]{ID: id}}}}.OrderingKey(), id.String()},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %q, want %q", tt.name, tt.got, tt.want)
		}
	}
}
