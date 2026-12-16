package notification

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/mail"
	"github.com/lin-snow/ech0/internal/pagination"
	"github.com/lin-snow/ech0/internal/pagination/cursor"
	"github.com/lin-snow/ech0/internal/setting"
)

const (
	maxDeliveryAttempts = 5
	maxLastErrorRunes   = 240
)

var (
	// ErrNoEmail means the recipient row has no address to send to.
	ErrNoEmail = errors.New("notification: recipient has no email")
	// ErrUnknownChannel means a delivery row names a channel with no
	// implementation. It is permanent: retrying cannot add a channel.
	ErrUnknownChannel = errors.New("notification: channel is not implemented")
)

var deliveryBackoff = []time.Duration{
	time.Minute,
	5 * time.Minute,
	30 * time.Minute,
	2 * time.Hour,
	12 * time.Hour,
}

// Service owns notification creation, the inbox read model, and outbound
// delivery. Kind definitions are pure data; this type supplies the policy.
type Service struct {
	store    Store
	users    UserReader
	settings Settings
	router   *Router
	registry *Registry
	mailer   MailSender
	prefs    *preferenceCache
	now      func() time.Time
}

func NewService(store Store, users UserReader, settings Settings, registry *Registry, mailer MailSender) *Service {
	switch {
	case store == nil:
		panic("notification: store is required")
	case users == nil:
		panic("notification: user reader is required")
	case settings == nil:
		panic("notification: settings are required")
	case registry == nil:
		panic("notification: channel registry is required")
	}
	return &Service{
		store:    store,
		users:    users,
		settings: settings,
		router:   NewRouter(users),
		registry: registry,
		mailer:   mailer,
		prefs:    newPreferenceCache(),
		now:      time.Now,
	}
}

// CreateInput is one notification request. The router resolves the audience;
// explicit recipients are used by kinds whose target is the event's author.
type CreateInput struct {
	Definition  Definition
	ActorID     *entity.UserID
	SubjectType string
	SubjectID   string
	Payload     any
	Recipients  []entity.User
}

// Create writes one notification and its inbox/outbox rows. It returns false
// when the policy disables every channel, so no orphan row is stored.
func (s *Service) Create(ctx context.Context, in CreateInput) (entity.Notification, bool, error) {
	if in.Definition.Name == "" {
		return entity.Notification{}, false, errors.New("notification: definition is required")
	}
	audience, err := s.router.Recipients(ctx, in.Definition, in.Recipients)
	if err != nil {
		return entity.Notification{}, false, err
	}
	audience = uniqueActive(audience, in.ActorID)
	if len(audience) == 0 {
		return entity.Notification{}, false, nil
	}

	payload, err := json.Marshal(in.Payload)
	if err != nil {
		return entity.Notification{}, false, fmt.Errorf("notification: encode payload: %w", err)
	}
	now := s.now()
	n := entity.Notification{
		Base:           entity.Base[entity.NotificationID]{ID: entity.NewNotificationID(), CreatedAt: now},
		Kind:           in.Definition.Name,
		Category:       in.Definition.Category,
		ActorID:        in.ActorID,
		SubjectType:    in.SubjectType,
		SubjectID:      in.SubjectID,
		Payload:        payload,
		PayloadVersion: entity.NotificationPayloadVersion,
	}

	policy := s.policy()
	var recipients []entity.NotificationRecipient
	if policy.InAppEnabled {
		recipients = make([]entity.NotificationRecipient, 0, len(audience))
		for _, user := range audience {
			recipients = append(recipients, entity.NotificationRecipient{
				NotificationID: n.ID,
				UserID:         user.ID,
				CreatedAt:      now,
			})
		}
	}

	var deliveries []entity.NotificationDelivery
	for _, channel := range in.Definition.Channels {
		if !s.channelEnabled(policy, in.Definition.Category, channel) {
			continue
		}
		for _, user := range audience {
			if channel == entity.NotificationChannelEmail && strings.TrimSpace(user.Email) == "" {
				continue
			}
			allowed, prefErr := s.userAllows(ctx, user.ID, in.Definition.Category, channel)
			if prefErr != nil {
				return entity.Notification{}, false, prefErr
			}
			if !allowed {
				continue
			}
			deliveries = append(deliveries, entity.NotificationDelivery{
				NotificationID: n.ID,
				UserID:         user.ID,
				Channel:        channel,
				Status:         entity.NotificationDeliveryPending,
				NextAttemptAt:  now,
			})
		}
	}

	if len(recipients) == 0 && len(deliveries) == 0 {
		return entity.Notification{}, false, nil
	}
	if err := s.store.Create(ctx, n, recipients, deliveries); err != nil {
		return entity.Notification{}, false, err
	}
	return n, true, nil
}

func (s *Service) channelEnabled(policy setting.Notification, category entity.NotificationCategory, channel entity.NotificationChannel) bool {
	if !s.registry.Implemented(channel) {
		return false
	}
	switch channel {
	case entity.NotificationChannelEmail:
		if !policy.EmailEnabled {
			return false
		}
		if category == entity.NotificationCategoryComment && !policy.EmailComment {
			return false
		}
		return true
	case entity.NotificationChannelPush, entity.NotificationChannelSMS:
		return false
	default:
		return false
	}
}

func uniqueActive(users []entity.User, actor *entity.UserID) []entity.User {
	seen := make(map[entity.UserID]struct{}, len(users))
	out := make([]entity.User, 0, len(users))
	for _, user := range users {
		if user.Status != entity.UserStatusActive {
			continue
		}
		if actor != nil && user.ID == *actor {
			continue
		}
		if _, ok := seen[user.ID]; ok {
			continue
		}
		seen[user.ID] = struct{}{}
		out = append(out, user)
	}
	return out
}

// userAllows applies one user's override. It can only narrow a channel the
// site policy already enabled; it can never enable a disabled channel. Security
// notifications cannot be muted.
func (s *Service) userAllows(ctx context.Context, userID entity.UserID,
	category entity.NotificationCategory, channel entity.NotificationChannel,
) (bool, error) {
	if category == entity.NotificationCategorySecurity {
		return true, nil
	}
	state, err := s.cachedPreference(ctx, userID, category, channel)
	if err != nil {
		return false, apierror.Internal(err)
	}
	return state.Enabled, nil
}

// Preference is one effective user setting: the override when present, else the
// site policy.
type Preference struct {
	Category    entity.NotificationCategory
	Channel     entity.NotificationChannel
	Enabled     bool
	Overridden  bool
	SiteEnabled bool
}

var preferenceCategories = []entity.NotificationCategory{
	entity.NotificationCategoryComment,
	entity.NotificationCategoryLike,
	entity.NotificationCategoryAccount,
	entity.NotificationCategorySecurity,
	entity.NotificationCategorySystem,
}

// Preferences returns every implemented outbound channel for every category,
// with the caller's override applied.
func (s *Service) Preferences(ctx context.Context, userID entity.UserID) ([]Preference, error) {
	stored, err := s.store.ListPreferences(ctx, userID)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	overrides := make(map[preferenceKey]entity.NotificationPreference, len(stored))
	for _, preference := range stored {
		overrides[preferenceKey{preference.Category, preference.Channel}] = preference
	}
	policy := s.policy()
	out := make([]Preference, 0, len(preferenceCategories))
	for _, category := range preferenceCategories {
		for _, channel := range s.implementedChannels() {
			siteEnabled := s.channelEnabled(policy, category, channel)
			view := Preference{
				Category:    category,
				Channel:     channel,
				Enabled:     siteEnabled,
				SiteEnabled: siteEnabled,
			}
			if preference, ok := overrides[preferenceKey{category, channel}]; ok {
				view.Enabled = preference.Enabled
				view.Overridden = true
			}
			out = append(out, view)
		}
	}
	return out, nil
}

// SetPreference writes or clears one override. A nil enabled clears it, so the
// caller follows the site policy again.
func (s *Service) SetPreference(ctx context.Context, userID entity.UserID,
	category entity.NotificationCategory, channel entity.NotificationChannel, enabled *bool,
) (Preference, error) {
	if !category.Valid() {
		return Preference{}, apierror.InvalidField("category", "must be comment, like, account, security, or system")
	}
	if !channel.Valid() || !s.registry.Implemented(channel) {
		return Preference{}, apierror.InvalidField("channel", "channel is not implemented")
	}
	if category == entity.NotificationCategorySecurity {
		return Preference{}, apierror.FailedPrecondition(apierror.ReasonPreconditionFailed, "security notifications cannot be muted")
	}
	if enabled == nil {
		if err := s.store.DeletePreference(ctx, userID, category, channel); err != nil {
			return Preference{}, apierror.Internal(err)
		}
	} else {
		preference := entity.NotificationPreference{
			UserID:    userID,
			Category:  category,
			Channel:   channel,
			Enabled:   *enabled,
			UpdatedAt: s.now(),
		}
		if err := s.store.SetPreference(ctx, preference); err != nil {
			return Preference{}, apierror.Internal(err)
		}
	}
	s.invalidatePreference(userID, category, channel)
	return s.preference(ctx, userID, category, channel)
}

func (s *Service) preference(ctx context.Context, userID entity.UserID,
	category entity.NotificationCategory, channel entity.NotificationChannel,
) (Preference, error) {
	siteEnabled := s.channelEnabled(s.policy(), category, channel)
	view := Preference{
		Category:    category,
		Channel:     channel,
		Enabled:     siteEnabled,
		SiteEnabled: siteEnabled,
	}
	preference, err := s.cachedPreference(ctx, userID, category, channel)
	if err != nil {
		return Preference{}, apierror.Internal(err)
	}
	if preference.Found {
		view.Enabled = preference.Enabled
		view.Overridden = true
	}
	return view, nil
}

func (s *Service) implementedChannels() []entity.NotificationChannel {
	out := make([]entity.NotificationChannel, 0, 1)
	for _, channel := range []entity.NotificationChannel{
		entity.NotificationChannelEmail,
		entity.NotificationChannelPush,
		entity.NotificationChannelSMS,
	} {
		if s.registry.Implemented(channel) {
			out = append(out, channel)
		}
	}
	return out
}

type preferenceKey struct {
	category entity.NotificationCategory
	channel  entity.NotificationChannel
}

// policy reads setting.notification. A missing group means the defaults.
func (s *Service) policy() setting.Notification {
	cfg, ok := setting.Value[setting.Notification](s.settings.Snapshot(), setting.KeyNotification)
	if !ok {
		cfg = setting.DefaultNotification()
	}
	return cfg
}

// ListInput is one inbox page request.
type ListInput struct {
	PageSize   int32
	PageToken  string
	UnreadOnly bool
}

// Page is one inbox page.
type Page struct {
	Items         []InboxItem
	NextPageToken string
}

// List returns the caller's inbox, newest first.
func (s *Service) List(ctx context.Context, userID entity.UserID, in ListInput) (Page, error) {
	limit, err := pagination.Limit(in.PageSize)
	if err != nil {
		return Page{}, apierror.InvalidField("page_size", "must not be negative")
	}
	order := pagination.NormalizedSort{By: "created_at", Order: pagination.OrderDesc}
	hash := pagination.Hash(
		pagination.KindNotification,
		order.TokenOrder(),
		userID.String(),
		strconv.FormatBool(in.UnreadOnly),
	)
	token, err := cursor.Decode(in.PageToken, pagination.KindNotification, order.TokenOrder(), hash)
	if err != nil {
		return Page{}, apierror.InvalidField("page_token", "page_token does not match the request")
	}
	items, next, err := s.store.ListForUser(ctx, userID, ListQuery{
		After:      token.After(),
		Limit:      limit,
		UnreadOnly: in.UnreadOnly,
	})
	if err != nil {
		return Page{}, apierror.Internal(err)
	}
	nextToken := ""
	if next != nil {
		nextToken, err = cursor.Encode(pagination.Token{
			Version:    pagination.Version,
			Kind:       pagination.KindNotification,
			Order:      order.TokenOrder(),
			Key:        *next,
			FilterHash: hash,
		})
		if err != nil {
			return Page{}, apierror.Internal(err)
		}
	}
	return Page{Items: items, NextPageToken: nextToken}, nil
}

// UnreadCount returns the caller's unread total.
func (s *Service) UnreadCount(ctx context.Context, userID entity.UserID) (int, error) {
	count, err := s.store.UnreadCount(ctx, userID)
	if err != nil {
		return 0, apierror.Internal(err)
	}
	return count, nil
}

// MarkRead marks one notification read and returns its inbox view.
func (s *Service) MarkRead(ctx context.Context, userID entity.UserID, id entity.NotificationID) (InboxItem, error) {
	if err := s.store.MarkRead(ctx, userID, id, s.now()); err != nil {
		return InboxItem{}, notificationError(err, id)
	}
	item, err := s.store.GetForUser(ctx, userID, id)
	if err != nil {
		return InboxItem{}, notificationError(err, id)
	}
	return item, nil
}

// MarkAllRead marks every unread notification read and reports the count.
func (s *Service) MarkAllRead(ctx context.Context, userID entity.UserID) (int, error) {
	updated, err := s.store.MarkAllRead(ctx, userID, s.now())
	if err != nil {
		return 0, apierror.Internal(err)
	}
	return updated, nil
}

// TestMail sends one message to the caller's own mailbox. It is synchronous so
// the settings screen can report the exact failure.
func (s *Service) TestMail(ctx context.Context, userID entity.UserID) error {
	if s.mailer == nil {
		return mail.ErrNotConfigured
	}
	user, err := s.users.Get(ctx, userID)
	if err != nil {
		return notificationError(err, entity.NotificationID{})
	}
	if strings.TrimSpace(user.Email) == "" {
		return ErrNoEmail
	}
	return s.mailer.Send(ctx, mail.Message{
		To:      []mail.Address{{Name: displayName(user), Email: user.Email}},
		Subject: "Ech0 test email",
		Text:    "This is a test email from your Ech0 instance.",
	})
}

// DeliverDue claims and sends one batch of due deliveries. It is called by a
// scheduler task; each run is bounded by the caller's context.
func (s *Service) DeliverDue(ctx context.Context, limit int) error {
	if limit <= 0 {
		limit = 50
	}
	if err := s.store.ResetSendingDeliveries(ctx); err != nil {
		return err
	}
	due, err := s.store.ListDueDeliveries(ctx, s.now(), limit)
	if err != nil {
		return err
	}
	var errs []error
	for _, delivery := range due {
		claimed, err := s.store.ClaimDelivery(ctx, delivery)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !claimed {
			continue
		}
		if err := s.deliverOne(ctx, delivery); err != nil {
			errs = append(errs, err)
			if recordErr := s.recordFailure(ctx, delivery, err); recordErr != nil {
				errs = append(errs, recordErr)
			}
			continue
		}
		if err := s.recordSuccess(ctx, delivery); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) deliverOne(ctx context.Context, delivery entity.NotificationDelivery) error {
	n, err := s.store.Get(ctx, delivery.NotificationID)
	if err != nil {
		return fmt.Errorf("notification: load delivery fact: %w", err)
	}
	user, err := s.users.Get(ctx, delivery.UserID)
	if err != nil {
		return fmt.Errorf("notification: load delivery recipient: %w", err)
	}
	channel, ok := s.registry.Get(delivery.Channel)
	if !ok {
		return unregisteredChannel(delivery.Channel)
	}
	return channel.Deliver(ctx, delivery, n, user)
}

func (s *Service) recordSuccess(ctx context.Context, delivery entity.NotificationDelivery) error {
	now := s.now()
	delivery.Attempts++
	delivery.Status = entity.NotificationDeliverySent
	delivery.SentAt = &now
	delivery.NextAttemptAt = now
	delivery.LastError = ""
	return s.store.SetDeliveryStatus(ctx, delivery)
}

func (s *Service) recordFailure(ctx context.Context, delivery entity.NotificationDelivery, cause error) error {
	now := s.now()
	delivery.Attempts++
	delivery.LastError = truncateRunes(headerSafe(cause.Error()), maxLastErrorRunes)
	if permanentDeliveryError(cause) || delivery.Attempts >= maxDeliveryAttempts {
		delivery.Status = entity.NotificationDeliveryFailed
		delivery.NextAttemptAt = now
	} else {
		delivery.Status = entity.NotificationDeliveryPending
		delivery.NextAttemptAt = now.Add(deliveryBackoffFor(delivery.Attempts))
	}
	return s.store.SetDeliveryStatus(ctx, delivery)
}

func permanentDeliveryError(err error) bool {
	// An unconfigured transport is a deployment state that can be fixed at any
	// time, so keep the row retryable instead of dropping it on the first run.
	if errors.Is(err, mail.ErrNotConfigured) {
		return false
	}
	return mail.IsPermanent(err) ||
		errors.Is(err, entity.ErrNotFound) ||
		errors.Is(err, ErrUnknownChannel)
}

func deliveryBackoffFor(attempt int) time.Duration {
	if attempt <= 0 {
		return deliveryBackoff[0]
	}
	if attempt > len(deliveryBackoff) {
		return deliveryBackoff[len(deliveryBackoff)-1]
	}
	return deliveryBackoff[attempt-1]
}

// Prune removes notifications older than before. Recipients and deliveries
// cascade, so one statement reclaims all three tables.
func (s *Service) Prune(ctx context.Context, before time.Time) error {
	return s.store.DeleteBefore(ctx, before)
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit])
}

// notificationError maps repository sentinels to the wire error. An id the
// caller was not addressed by is indistinguishable from a missing one.
func notificationError(err error, id entity.NotificationID) error {
	switch {
	case errors.Is(err, entity.ErrNotFound):
		return apierror.NotFound("notification", id.Format())
	case errors.Is(err, entity.ErrConflict):
		return apierror.Aborted(apierror.ReasonConflict, "notification changed; reload and retry")
	default:
		return apierror.Internal(err)
	}
}

func headerSafe(value string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(value)
}
