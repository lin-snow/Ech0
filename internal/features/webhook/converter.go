package webhook

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func parseWebhookID(raw string) (entity.WebhookID, error) {
	id, ok := entity.ParseWebhookID(raw)
	if !ok {
		return entity.WebhookID{}, apierror.InvalidField("id", "must be a webhook id")
	}
	return id, nil
}

func toProtoWebhook(hook entity.Webhook) *apipb.Webhook {
	view := &apipb.Webhook{
		Id:               hook.ID.Format(),
		Label:            hook.Name,
		Url:              hook.URL,
		Events:           hook.Events,
		Enabled:          &hook.Enabled,
		LastStatusCode:   hook.LastStatusCode,
		LastErrorMessage: hook.LastError,
		CreateTime:       timestamppb.New(hook.CreatedAt),
		UpdateTime:       timestamppb.New(hook.UpdatedAt),
		Version:          int64(hook.Version),
	}
	if hook.LastAttemptAt != nil {
		view.LastAttemptTime = timestamppb.New(*hook.LastAttemptAt)
	}
	return view
}

// versionPtr converts a resource version into the expected-version pointer; zero
// means the caller did not ask for a concurrency check.
func versionPtr(version int64) *int64 {
	if version <= 0 {
		return nil
	}
	return &version
}
