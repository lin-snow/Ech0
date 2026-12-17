package event

import (
	"github.com/lin-snow/ech0/internal/entity"
)

// Echo events carry the aggregate as it stood after the write. Attachments
// and TagIDs are shared with the producer; subscribers read them, never sort
// or append.
type (
	EchoCreated   struct{ Echo entity.Echo }
	EchoPublished struct{ Echo entity.Echo }
	EchoUpdated   struct{ Echo entity.Echo }
	EchoDeleted   struct{ Echo entity.Echo }
	EchoLiked     struct {
		Echo    entity.Echo
		ActorID entity.UserID
	}
)

func (EchoCreated) EventName() string   { return "echo.created" }
func (EchoPublished) EventName() string { return "echo.published" }
func (EchoUpdated) EventName() string   { return "echo.updated" }
func (EchoDeleted) EventName() string   { return "echo.deleted" }
func (EchoLiked) EventName() string     { return "echo.liked" }

// OrderingKey keeps per-echo delivery ordered when subscribers run in
// parallel: every event about one echo shares a key.
func (e EchoCreated) OrderingKey() string   { return e.Echo.ID.String() }
func (e EchoPublished) OrderingKey() string { return e.Echo.ID.String() }
func (e EchoUpdated) OrderingKey() string   { return e.Echo.ID.String() }
func (e EchoDeleted) OrderingKey() string   { return e.Echo.ID.String() }
func (e EchoLiked) OrderingKey() string     { return e.Echo.ID.String() }
