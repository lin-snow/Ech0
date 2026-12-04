package webhook

import (
	"encoding/json"
	"fmt"
	"time"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
	"github.com/lin-snow/ech0/pkg/common/id"
	eventpb "github.com/lin-snow/ech0/proto/gen/event"
)

// NewEventID allocates the stable id for one observed event.
func NewEventID() string { return id.Prefix("evt_").New() }

// Project maps one internal event to the external envelope. eventID is
// allocated by the dispatcher once, before fan-out, so every endpoint and
// retry sees the same value.
func Project(evt any, eventID string, now time.Time) (*eventpb.Envelope, error) {
	env := &eventpb.Envelope{Id: eventID, Version: 1}
	switch e := evt.(type) {
	case event.EchoCreated:
		env.Type = TypeEchoCreated
		env.OccurredAt = timestamp(occurredAt(e.Echo.CreatedAt, now))
		payload, err := echoPayload(e.Echo)
		if err != nil {
			return nil, err
		}
		env.Payload = &eventpb.Envelope_EchoCreated{EchoCreated: &eventpb.EchoCreated{Echo: payload}}
	case event.EchoUpdated:
		env.Type = TypeEchoUpdated
		env.OccurredAt = timestamp(occurredAt(e.Echo.UpdatedAt, now))
		payload, err := echoPayload(e.Echo)
		if err != nil {
			return nil, err
		}
		env.Payload = &eventpb.Envelope_EchoUpdated{EchoUpdated: &eventpb.EchoUpdated{Echo: payload}}
	case event.EchoDeleted:
		env.Type = TypeEchoDeleted
		env.OccurredAt = timestamp(now)
		env.Payload = &eventpb.Envelope_EchoDeleted{EchoDeleted: &eventpb.EchoDeleted{Id: e.Echo.ID.Format()}}
	case event.CommentCreated:
		env.Type = TypeCommentCreated
		env.OccurredAt = timestamp(occurredAt(e.Comment.CreatedAt, now))
		env.Payload = &eventpb.Envelope_CommentCreated{CommentCreated: &eventpb.CommentCreated{
			Comment: commentPayload(e.Comment),
		}}
	case event.CommentStatusUpdated:
		env.Type = TypeCommentStatusUpdated
		env.OccurredAt = timestamp(occurredAt(e.Comment.UpdatedAt, now))
		env.Payload = &eventpb.Envelope_CommentStatusUpdated{CommentStatusUpdated: &eventpb.CommentStatusUpdated{
			Id:        e.Comment.ID.Format(),
			EchoId:    e.Comment.EchoID.Format(),
			Status:    string(e.Comment.Status),
			Version:   e.Comment.Version,
			UpdatedAt: timestamp(e.Comment.UpdatedAt),
		}}
	case event.CommentDeleted:
		env.Type = TypeCommentDeleted
		env.OccurredAt = timestamp(now)
		env.Payload = &eventpb.Envelope_CommentDeleted{CommentDeleted: &eventpb.CommentDeleted{
			Id:     e.Comment.ID.Format(),
			EchoId: e.Comment.EchoID.Format(),
		}}
	default:
		return nil, fmt.Errorf("webhook: unsupported event %T", evt)
	}
	return env, nil
}

// TestEnvelope builds the synthetic probe payload. It is never published on
// the bus.
func TestEnvelope(webhookID, message string, now time.Time) *eventpb.Envelope {
	return &eventpb.Envelope{
		Id:         NewEventID(),
		Type:       TypeWebhookTest,
		Version:    1,
		OccurredAt: timestamp(now),
		Payload: &eventpb.Envelope_WebhookTest{WebhookTest: &eventpb.WebhookTest{
			WebhookId: webhookID,
			Message:   message,
		}},
	}
}

func echoPayload(echo entity.Echo) (*eventpb.Echo, error) {
	out := &eventpb.Echo{
		Id:         echo.ID.Format(),
		AuthorId:   echo.AuthorID.Format(),
		Content:    echo.Content,
		Layout:     string(echo.Layout),
		Visibility: string(echo.Visibility),
		CreatedAt:  timestamp(echo.CreatedAt),
		UpdatedAt:  timestamp(echo.UpdatedAt),
		Version:    echo.Version,
	}
	if len(echo.Attachments) > 0 {
		out.Attachments = make([]*eventpb.Attachment, 0, len(echo.Attachments))
		for _, a := range echo.Attachments {
			out.Attachments = append(out.Attachments, &eventpb.Attachment{
				FileId:   a.FileID.Format(),
				Position: int32(a.Position),
			})
		}
	}
	if len(echo.TagIDs) > 0 {
		out.TagIds = make([]string, 0, len(echo.TagIDs))
		for _, tagID := range echo.TagIDs {
			out.TagIds = append(out.TagIds, tagID.Format())
		}
	}
	if echo.Extension != nil {
		extension, err := extensionPayload(*echo.Extension)
		if err != nil {
			return nil, err
		}
		out.Extension = extension
	}
	return out, nil
}

func commentPayload(comment entity.Comment) *eventpb.Comment {
	out := &eventpb.Comment{
		Id:            comment.ID.Format(),
		EchoId:        comment.EchoID.Format(),
		AuthorName:    comment.AuthorName,
		AuthorWebsite: comment.AuthorWebsite,
		Content:       comment.Content,
		Source:        string(comment.Source),
		Hot:           comment.Hot,
		Deleted:       comment.Deleted(),
		CreatedAt:     timestamp(comment.CreatedAt),
		UpdatedAt:     timestamp(comment.UpdatedAt),
		Version:       comment.Version,
	}
	if comment.ParentID != nil {
		out.ParentId = comment.ParentID.Format()
	}
	return out
}

func extensionPayload(ext entity.EchoExtension) (*eventpb.Extension, error) {
	out := &eventpb.Extension{
		Type:          string(ext.Type),
		SchemaVersion: int32(ext.SchemaVersion),
	}
	if len(ext.Payload) == 0 {
		return out, nil
	}
	var value map[string]any
	if err := json.Unmarshal(ext.Payload, &value); err != nil {
		return nil, fmt.Errorf("webhook: extension payload: %w", err)
	}
	if value == nil {
		return out, nil
	}
	payload, err := structpb.NewStruct(value)
	if err != nil {
		return nil, fmt.Errorf("webhook: extension payload: %w", err)
	}
	out.Payload = payload
	return out, nil
}

func timestamp(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func occurredAt(t, fallback time.Time) time.Time {
	if t.IsZero() {
		return fallback
	}
	return t
}
