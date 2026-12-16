package event

import (
	"github.com/lin-snow/ech0/internal/entity"
)

// User events carry the profile row as it stood after the write. Credentials
// and passwords are separate aggregates and never appear here.
type (
	UserCreated struct{ User entity.User }
	UserUpdated struct{ User entity.User }
	UserPurged  struct{ User entity.User }
)

func (UserCreated) EventName() string { return "user.created" }
func (UserUpdated) EventName() string { return "user.updated" }
func (UserPurged) EventName() string  { return "user.purged" }

func (e UserCreated) OrderingKey() string { return e.User.ID.String() }
func (e UserUpdated) OrderingKey() string { return e.User.ID.String() }
func (e UserPurged) OrderingKey() string  { return e.User.ID.String() }
