package notification

import (
	"context"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/pkg/busen"
)

const (
	dispatcherBuffer  = 128
	maxCommentExcerpt = 500
	maxLikeExcerpt    = 200
)

// Dispatcher translates domain events into notification kinds. It is one bus
// subscriber; the bus logs a returned error and the publisher is never blocked.
type Dispatcher struct {
	svc   *Service
	users UserReader
}

func NewDispatcher(svc *Service, users UserReader) *Dispatcher {
	if svc == nil || users == nil {
		panic("notification: dispatcher dependencies are required")
	}
	return &Dispatcher{svc: svc, users: users}
}

// Registrations wires the dispatcher as one bus subscriber.
func (d *Dispatcher) Registrations() []eventbus.Registration {
	return []eventbus.Registration{
		eventbus.On[event.CommentCreated](d.onCommentCreated,
			busen.Async(), busen.WithBuffer(dispatcherBuffer)),
		eventbus.On[event.CommentStatusUpdated](d.onCommentStatusUpdated,
			busen.Async(), busen.WithBuffer(dispatcherBuffer)),
		eventbus.On[event.EchoLiked](d.onEchoLiked,
			busen.Async(), busen.WithBuffer(dispatcherBuffer)),
	}
}

func (d *Dispatcher) onCommentCreated(ctx context.Context, e event.CommentCreated) error {
	// The bus delivers asynchronously, after the request that published the
	// event has returned; the request context is already canceled by then.
	ctx = context.WithoutCancel(ctx)
	def, ok := DefinitionFor(KindCommentCreated)
	if !ok {
		return nil
	}
	_, _, err := d.svc.Create(ctx, CreateInput{
		Definition:  def,
		ActorID:     e.Comment.AuthorID,
		SubjectType: "comment",
		SubjectID:   e.Comment.ID.String(),
		Payload:     commentCreatedPayload(e.Comment),
	})
	return err
}

func (d *Dispatcher) onCommentStatusUpdated(ctx context.Context, e event.CommentStatusUpdated) error {
	ctx = context.WithoutCancel(ctx)
	if e.Comment.AuthorID == nil || e.Comment.Status == entity.CommentStatusPending {
		return nil
	}
	author, err := d.users.Get(ctx, *e.Comment.AuthorID)
	if err != nil {
		// A deleted or disabled author has no inbox to deliver to.
		return nil //nolint:nilerr // the event is undeliverable, not a handler failure
	}
	def, ok := DefinitionFor(KindCommentModerated)
	if !ok {
		return nil
	}
	_, _, err = d.svc.Create(ctx, CreateInput{
		Definition:  def,
		SubjectType: "comment",
		SubjectID:   e.Comment.ID.String(),
		Payload: CommentModeratedPayload{
			CommentID: e.Comment.ID.String(),
			EchoID:    e.Comment.EchoID.String(),
			Status:    string(e.Comment.Status),
		},
		Recipients: []entity.User{author},
	})
	return err
}

func commentCreatedPayload(c entity.Comment) CommentCreatedPayload {
	author := c.AuthorName
	if author == "" {
		author = "Guest"
	}
	return CommentCreatedPayload{
		CommentID:  c.ID.String(),
		EchoID:     c.EchoID.String(),
		AuthorName: author,
		Content:    truncateComment(c.Content),
	}
}

// onEchoLiked notifies the Echo author about a member's first like. The event
// is only published for a new member row, so a repeat like cannot re-notify.
func (d *Dispatcher) onEchoLiked(ctx context.Context, e event.EchoLiked) error {
	ctx = context.WithoutCancel(ctx)
	if e.Echo.AuthorID == e.ActorID {
		return nil
	}
	author, err := d.users.Get(ctx, e.Echo.AuthorID)
	if err != nil {
		// A deleted or disabled author has no inbox to deliver to.
		return nil //nolint:nilerr // the event is undeliverable, not a handler failure
	}
	actor, err := d.users.Get(ctx, e.ActorID)
	if err != nil {
		return nil //nolint:nilerr // a purged actor has no name to show
	}
	def, ok := DefinitionFor(KindEchoLiked)
	if !ok {
		return nil
	}
	_, _, err = d.svc.Create(ctx, CreateInput{
		Definition:  def,
		ActorID:     &e.ActorID,
		SubjectType: "echo",
		SubjectID:   e.Echo.ID.String(),
		Payload: EchoLikedPayload{
			EchoID:    e.Echo.ID.String(),
			ActorName: displayName(actor),
			Excerpt:   truncateRunes(e.Echo.Content, maxLikeExcerpt),
		},
		Recipients: []entity.User{author},
	})
	return err
}

func truncateComment(value string) string {
	return truncateRunes(value, maxCommentExcerpt)
}
