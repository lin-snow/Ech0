package notification

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// toProtoNotification renders one inbox item. Payload decoding is lenient: an
// unknown kind or a corrupt projection keeps the fact and omits the variant,
// so one bad row cannot break the whole page.
func toProtoNotification(item InboxItem) *apipb.Notification {
	n := item.Notification
	view := &apipb.Notification{
		Id:          n.ID.Format(),
		Kind:        n.Kind,
		Category:    string(n.Category),
		SubjectType: n.SubjectType,
		SubjectId:   n.SubjectID,
		CreateTime:  timestamppb.New(n.CreatedAt),
	}
	if n.ActorID != nil {
		view.ActorId = n.ActorID.Format()
	}
	if item.ReadAt != nil {
		view.ReadTime = timestamppb.New(*item.ReadAt)
	}
	def, ok := DefinitionFor(n.Kind)
	if !ok {
		return view
	}
	data, err := DecodePayload(def, n.Payload)
	if err != nil {
		return view
	}
	switch payload := data.(type) {
	case CommentCreatedPayload:
		view.Payload = &apipb.Notification_CommentCreated{CommentCreated: &apipb.CommentCreatedNotification{
			CommentId: payload.CommentID,
			EchoId:    payload.EchoID,
			Author:    payload.AuthorName,
			Content:   payload.Content,
		}}
	case CommentModeratedPayload:
		view.Payload = &apipb.Notification_CommentModerated{CommentModerated: &apipb.CommentModeratedNotification{
			CommentId: payload.CommentID,
			EchoId:    payload.EchoID,
			Status:    payload.Status,
		}}
	case EchoLikedPayload:
		view.Payload = &apipb.Notification_EchoLiked{EchoLiked: &apipb.EchoLikedNotification{
			EchoId:  payload.EchoID,
			Actor:   payload.ActorName,
			Excerpt: payload.Excerpt,
		}}
	}
	return view
}

func parseNotificationID(raw string) (entity.NotificationID, error) {
	id, ok := entity.ParseNotificationID(raw)
	if !ok {
		return entity.NotificationID{}, apierror.InvalidField("id", "must be a notification id")
	}
	return id, nil
}

func toProtoPreference(preference Preference) *apipb.NotificationPreference {
	return &apipb.NotificationPreference{
		Category:    string(preference.Category),
		Channel:     string(preference.Channel),
		Enabled:     preference.Enabled,
		Overridden:  preference.Overridden,
		SiteEnabled: preference.SiteEnabled,
	}
}
