package notification

import (
	"context"
	"errors"
	"strings"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/mail"
	"github.com/lin-snow/ech0/internal/setting"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func (h *Handler) QueryNotifications(ctx context.Context, req *apipb.QueryNotificationsRequest) (*apipb.QueryNotificationsResponse, error) {
	actor, err := authz.Require(ctx, authz.NotificationList)
	if err != nil {
		return nil, err
	}
	page, err := h.svc.List(ctx, actor.UserID(), ListInput{
		PageSize:   req.GetPageSize(),
		PageToken:  req.GetPageToken(),
		UnreadOnly: req.GetUnreadOnly(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]*apipb.Notification, 0, len(page.Items))
	for _, item := range page.Items {
		out = append(out, toProtoNotification(item))
	}
	return &apipb.QueryNotificationsResponse{
		Notifications: out,
		NextPageToken: page.NextPageToken,
	}, nil
}

func (h *Handler) CountUnreadNotifications(ctx context.Context, _ *apipb.CountUnreadNotificationsRequest) (*apipb.CountUnreadNotificationsResponse, error) {
	actor, err := authz.Require(ctx, authz.NotificationList)
	if err != nil {
		return nil, err
	}
	count, err := h.svc.UnreadCount(ctx, actor.UserID())
	if err != nil {
		return nil, err
	}
	return &apipb.CountUnreadNotificationsResponse{Count: int32(count)}, nil
}

func (h *Handler) AcknowledgeNotification(ctx context.Context, req *apipb.AcknowledgeNotificationRequest) (*apipb.AcknowledgeNotificationResponse, error) {
	actor, err := authz.Require(ctx, authz.NotificationRead)
	if err != nil {
		return nil, err
	}
	id, err := parseNotificationName(req.GetName())
	if err != nil {
		return nil, err
	}
	item, err := h.svc.MarkRead(ctx, actor.UserID(), id)
	if err != nil {
		return nil, err
	}
	return &apipb.AcknowledgeNotificationResponse{Notification: toProtoNotification(item)}, nil
}

func (h *Handler) AcknowledgeAllNotifications(ctx context.Context, _ *apipb.AcknowledgeAllNotificationsRequest) (*apipb.AcknowledgeAllNotificationsResponse, error) {
	actor, err := authz.Require(ctx, authz.NotificationRead)
	if err != nil {
		return nil, err
	}
	updated, err := h.svc.MarkAllRead(ctx, actor.UserID())
	if err != nil {
		return nil, err
	}
	return &apipb.AcknowledgeAllNotificationsResponse{Updated: int32(updated)}, nil
}

// TestNotification sends to the caller's own mailbox, but it probes the mail
// settings group, so only an operator who may edit mail configuration can run
// it; that also keeps ordinary members from using the server as a relay.
func (h *Handler) TestNotification(ctx context.Context, _ *apipb.TestNotificationRequest) (*apipb.TestNotificationResponse, error) {
	actor, err := authz.Require(ctx, authz.SettingUpdate(setting.KeyMail))
	if err != nil {
		return nil, err
	}
	if err := h.svc.TestMail(ctx, actor.UserID()); err != nil {
		switch {
		case errors.Is(err, ErrNoEmail):
			return nil, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "your account has no email address")
		case errors.Is(err, mail.ErrNotConfigured):
			return nil, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "mail is not configured")
		default:
			return nil, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, err.Error())
		}
	}
	return &apipb.TestNotificationResponse{}, nil
}

func (h *Handler) QueryNotificationPreferences(ctx context.Context, _ *apipb.QueryNotificationPreferencesRequest) (*apipb.QueryNotificationPreferencesResponse, error) {
	actor, err := authz.Require(ctx, authz.NotificationPrefs)
	if err != nil {
		return nil, err
	}
	preferences, err := h.svc.Preferences(ctx, actor.UserID())
	if err != nil {
		return nil, err
	}
	out := make([]*apipb.NotificationPreference, 0, len(preferences))
	for _, preference := range preferences {
		out = append(out, toProtoPreference(preference))
	}
	return &apipb.QueryNotificationPreferencesResponse{Preferences: out}, nil
}

func (h *Handler) ConfigureNotificationPreference(ctx context.Context, req *apipb.ConfigureNotificationPreferenceRequest) (*apipb.ConfigureNotificationPreferenceResponse, error) {
	actor, err := authz.Require(ctx, authz.NotificationPrefs)
	if err != nil {
		return nil, err
	}
	category := entity.NotificationCategory(strings.TrimSpace(req.GetCategory()))
	channel := entity.NotificationChannel(strings.TrimSpace(req.GetChannel()))
	var enabled *bool
	if req.Enabled != nil {
		value := req.GetEnabled()
		enabled = &value
	}
	preference, err := h.svc.SetPreference(ctx, actor.UserID(), category, channel, enabled)
	if err != nil {
		return nil, err
	}
	return &apipb.ConfigureNotificationPreferenceResponse{Preference: toProtoPreference(preference)}, nil
}

// parseNotificationName accepts the AIP-127 full name "notifications/{id}" and
// rejects a bare id, so the route binding stays unambiguous.
func parseNotificationName(name string) (entity.NotificationID, error) {
	const prefix = "notifications/"
	raw, ok := strings.CutPrefix(strings.TrimSpace(name), prefix)
	if !ok || raw == "" {
		return entity.NotificationID{}, apierror.InvalidField("name", "must be notifications/{notification}")
	}
	return parseNotificationID(raw)
}
