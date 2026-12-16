package event

import (
	"github.com/lin-snow/ech0/internal/entity"
)

// Comment events carry the row as it stood after the write. The comment
// entity includes private fields; subscribers must project only the public
// view before leaving the process.
type (
	CommentCreated       struct{ Comment entity.Comment }
	CommentStatusUpdated struct{ Comment entity.Comment }
	CommentDeleted       struct{ Comment entity.Comment }
)

func (CommentCreated) EventName() string       { return "comment.created" }
func (CommentStatusUpdated) EventName() string { return "comment.status.updated" }
func (CommentDeleted) EventName() string       { return "comment.deleted" }

func (e CommentCreated) OrderingKey() string       { return e.Comment.ID.String() }
func (e CommentStatusUpdated) OrderingKey() string { return e.Comment.ID.String() }
func (e CommentDeleted) OrderingKey() string       { return e.Comment.ID.String() }
