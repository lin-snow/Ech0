package notification

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"testing"
	"time"
	"uuid"

	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/mail"
	"github.com/lin-snow/ech0/internal/pagination"
	"github.com/lin-snow/ech0/internal/setting"
)

func TestCreateProjectsSafeCommentPayload(t *testing.T) {
	settingsStore := setting.NewStore()
	settingsStore.Publish(setting.Entry{
		Key: setting.KeyNotification, Revision: 1,
		Value: setting.Notification{InAppEnabled: true, EmailEnabled: true, EmailComment: true},
	})
	users := newFakeUsers()
	actor := newTestUser(t, "admin", "admin@example.com")
	other := newTestUser(t, "admin2", "admin2@example.com")
	users.add(actor, other)
	store := newFakeStore()
	channel := &fakeChannel{name: entity.NotificationChannelEmail}
	svc := newTestService(t, store, settingsStore, users, channel)

	now := time.Now().UTC()
	svc.now = func() time.Time { return now }
	def, ok := DefinitionFor(KindCommentCreated)
	if !ok {
		t.Fatal("comment.created is missing from the catalog")
	}
	fact, created, err := svc.Create(context.Background(), CreateInput{
		Definition:  def,
		ActorID:     &actor.ID,
		SubjectType: "comment",
		SubjectID:   "comment-1",
		Payload: CommentCreatedPayload{
			CommentID: "comment-1", EchoID: "echo-1", AuthorName: "Guest", Content: "hello",
		},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !created {
		t.Fatal("notification was not stored")
	}

	// The actor never notifies itself, even though it holds the admin role.
	if _, ok := store.recipients[fact.ID][actor.ID]; ok {
		t.Fatal("actor received its own notification")
	}
	if _, ok := store.recipients[fact.ID][other.ID]; !ok {
		t.Fatal("the other admin did not receive the notification")
	}
	if len(store.deliveries) != 1 {
		t.Fatalf("deliveries = %+v", store.deliveries)
	}
	for _, delivery := range store.deliveries {
		if delivery.UserID != other.ID || delivery.Channel != entity.NotificationChannelEmail {
			t.Fatalf("delivery = %+v", delivery)
		}
	}

	var payload CommentCreatedPayload
	if err := json.Unmarshal(fact.Payload, &payload); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if payload.AuthorName != "Guest" || payload.Content != "hello" {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestCreateHonorsChannelPolicy(t *testing.T) {
	cases := []struct {
		name   string
		policy any
		email  bool
	}{
		{name: "default is in-app only", policy: nil, email: false},
		{
			name:   "comment email toggle off",
			policy: setting.Notification{InAppEnabled: true, EmailEnabled: true, EmailComment: false},
			email:  false,
		},
		{
			name:   "comment email toggle on",
			policy: setting.Notification{InAppEnabled: true, EmailEnabled: true, EmailComment: true},
			email:  true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settingsStore := setting.NewStore()
			if tc.policy != nil {
				settingsStore.Publish(setting.Entry{Key: setting.KeyNotification, Revision: 1, Value: tc.policy})
			}
			users := newFakeUsers()
			users.add(newTestUser(t, "admin", "admin@example.com"))
			store := newFakeStore()
			svc := newTestService(t, store, settingsStore, users, &fakeChannel{name: entity.NotificationChannelEmail})
			def, _ := DefinitionFor(KindCommentCreated)
			fact, created, err := svc.Create(context.Background(), CreateInput{
				Definition:  def,
				SubjectType: "comment",
				SubjectID:   "comment-1",
				Payload:     CommentCreatedPayload{},
			})
			if err != nil || !created {
				t.Fatalf("Create = %v, %v", created, err)
			}
			if len(store.recipients[fact.ID]) != 1 {
				t.Fatalf("recipients = %+v", store.recipients[fact.ID])
			}
			if gotEmail := len(store.deliveries) == 1; gotEmail != tc.email {
				t.Fatalf("email delivery = %t, want %t", gotEmail, tc.email)
			}
		})
	}
}

func TestCreateSkipsRecipientWithoutEmail(t *testing.T) {
	settingsStore := setting.NewStore()
	settingsStore.Publish(setting.Entry{
		Key: setting.KeyNotification, Revision: 1,
		Value: setting.Notification{InAppEnabled: true, EmailEnabled: true, EmailComment: true},
	})
	users := newFakeUsers()
	users.add(newTestUser(t, "admin", ""))
	store := newFakeStore()
	svc := newTestService(t, store, settingsStore, users, &fakeChannel{name: entity.NotificationChannelEmail})
	def, _ := DefinitionFor(KindCommentCreated)
	fact, created, err := svc.Create(context.Background(), CreateInput{
		Definition: def, SubjectType: "comment", SubjectID: "comment-1", Payload: CommentCreatedPayload{},
	})
	if err != nil || !created {
		t.Fatalf("Create = %v, %v", created, err)
	}
	// The inbox row is still written; only the mail delivery is skipped.
	if len(store.recipients[fact.ID]) != 1 {
		t.Fatalf("recipients = %+v", store.recipients[fact.ID])
	}
	if len(store.deliveries) != 0 {
		t.Fatalf("deliveries = %+v", store.deliveries)
	}
}

func TestDeliverDueRetriesThenSends(t *testing.T) {
	settingsStore := setting.NewStore()
	users := newFakeUsers()
	user := newTestUser(t, "admin", "admin@example.com")
	users.add(user)
	store := newFakeStore()
	channel := &fakeChannel{name: entity.NotificationChannelEmail, err: errors.New("smtp is down")}
	svc := newTestService(t, store, settingsStore, users, channel)

	now := time.Now().UTC()
	svc.now = func() time.Time { return now }
	fact := newTestNotification(t, now)
	store.seed(t, fact, user, entity.NotificationChannelEmail, now)

	if err := svc.DeliverDue(context.Background(), 10); err == nil {
		t.Fatal("DeliverDue should report the failed attempt")
	}
	delivery := store.onlyDelivery(t)
	if delivery.Status != entity.NotificationDeliveryPending || delivery.Attempts != 1 {
		t.Fatalf("delivery after failure = %+v", delivery)
	}
	if !delivery.NextAttemptAt.After(now) {
		t.Fatalf("next attempt = %v, want after %v", delivery.NextAttemptAt, now)
	}

	channel.err = nil
	svc.now = func() time.Time { return delivery.NextAttemptAt }
	if err := svc.DeliverDue(context.Background(), 10); err != nil {
		t.Fatalf("DeliverDue: %v", err)
	}
	delivery = store.onlyDelivery(t)
	if delivery.Status != entity.NotificationDeliverySent || delivery.SentAt == nil {
		t.Fatalf("delivery after success = %+v", delivery)
	}
	if len(channel.delivered) != 1 || channel.delivered[0] != user.ID {
		t.Fatalf("delivered = %+v", channel.delivered)
	}
}

func TestDeliverDueStopsOnPermanentError(t *testing.T) {
	settingsStore := setting.NewStore()
	users := newFakeUsers()
	user := newTestUser(t, "admin", "admin@example.com")
	users.add(user)
	store := newFakeStore()
	channel := &fakeChannel{name: entity.NotificationChannelEmail, err: mail.ErrInvalidConfig}
	svc := newTestService(t, store, settingsStore, users, channel)

	now := time.Now().UTC()
	svc.now = func() time.Time { return now }
	store.seed(t, newTestNotification(t, now), user, entity.NotificationChannelEmail, now)

	if err := svc.DeliverDue(context.Background(), 10); err == nil {
		t.Fatal("DeliverDue should report the permanent failure")
	}
	delivery := store.onlyDelivery(t)
	if delivery.Status != entity.NotificationDeliveryFailed || delivery.Attempts != 1 {
		t.Fatalf("delivery = %+v", delivery)
	}
}

func TestDeliverDueMarksUnknownChannelFailed(t *testing.T) {
	users := newFakeUsers()
	user := newTestUser(t, "admin", "admin@example.com")
	users.add(user)
	store := newFakeStore()
	svc := NewService(store, users, &fakeSettings{}, NewRegistry(), nil)

	now := time.Now().UTC()
	svc.now = func() time.Time { return now }
	store.seed(t, newTestNotification(t, now), user, entity.NotificationChannelPush, now)

	err := svc.DeliverDue(context.Background(), 10)
	if !errors.Is(err, ErrUnknownChannel) {
		t.Fatalf("DeliverDue = %v, want ErrUnknownChannel", err)
	}
	if delivery := store.onlyDelivery(t); delivery.Status != entity.NotificationDeliveryFailed {
		t.Fatalf("delivery = %+v", delivery)
	}
}

func TestUserPreferenceNarrowsSitePolicy(t *testing.T) {
	settingsStore := setting.NewStore()
	settingsStore.Publish(setting.Entry{
		Key: setting.KeyNotification, Revision: 1,
		Value: setting.Notification{InAppEnabled: true, EmailEnabled: true, EmailComment: true},
	})
	users := newFakeUsers()
	user := newTestUser(t, "admin", "admin@example.com")
	users.add(user)
	store := newFakeStore()
	channel := &fakeChannel{name: entity.NotificationChannelEmail}
	svc := newTestService(t, store, settingsStore, users, channel)
	disabled := false
	if _, err := svc.SetPreference(context.Background(), user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail, &disabled); err != nil {
		t.Fatalf("SetPreference: %v", err)
	}
	def, _ := DefinitionFor(KindCommentCreated)
	fact, created, err := svc.Create(context.Background(), CreateInput{
		Definition: def, SubjectType: "comment", SubjectID: "comment-1", Payload: CommentCreatedPayload{},
	})
	if err != nil || !created {
		t.Fatalf("Create = %v, %v", created, err)
	}
	if len(store.recipients[fact.ID]) != 1 {
		t.Fatalf("in-app row should survive a channel preference: %+v", store.recipients[fact.ID])
	}
	if len(store.deliveries) != 0 {
		t.Fatalf("disabled preference still queued email: %+v", store.deliveries)
	}
}

func TestUserPreferenceCannotEnableSiteDisabledChannel(t *testing.T) {
	settingsStore := setting.NewStore()
	users := newFakeUsers()
	user := newTestUser(t, "admin", "admin@example.com")
	users.add(user)
	store := newFakeStore()
	svc := newTestService(t, store, settingsStore, users, &fakeChannel{name: entity.NotificationChannelEmail})
	enabled := true
	if _, err := svc.SetPreference(context.Background(), user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail, &enabled); err != nil {
		t.Fatalf("SetPreference: %v", err)
	}
	def, _ := DefinitionFor(KindCommentCreated)
	_, created, err := svc.Create(context.Background(), CreateInput{
		Definition: def, SubjectType: "comment", SubjectID: "comment-1", Payload: CommentCreatedPayload{},
	})
	if err != nil || !created {
		t.Fatalf("Create = %v, %v", created, err)
	}
	if len(store.deliveries) != 0 {
		t.Fatalf("site policy was bypassed: %+v", store.deliveries)
	}
}

func TestPreferencesReportEffectiveValues(t *testing.T) {
	settingsStore := setting.NewStore()
	settingsStore.Publish(setting.Entry{
		Key: setting.KeyNotification, Revision: 1,
		Value: setting.Notification{InAppEnabled: true, EmailEnabled: true, EmailComment: true},
	})
	users := newFakeUsers()
	user := newTestUser(t, "admin", "admin@example.com")
	users.add(user)
	store := newFakeStore()
	svc := newTestService(t, store, settingsStore, users, &fakeChannel{name: entity.NotificationChannelEmail})
	disabled := false
	if _, err := svc.SetPreference(context.Background(), user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail, &disabled); err != nil {
		t.Fatalf("SetPreference: %v", err)
	}
	prefs, err := svc.Preferences(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("Preferences: %v", err)
	}
	if len(prefs) != 5 {
		t.Fatalf("preferences = %+v", prefs)
	}
	byCategory := make(map[entity.NotificationCategory]Preference, len(prefs))
	for _, preference := range prefs {
		byCategory[preference.Category] = preference
	}
	if comment := byCategory[entity.NotificationCategoryComment]; comment.Enabled || !comment.Overridden {
		t.Fatalf("comment preference = %+v", comment)
	}
	if account := byCategory[entity.NotificationCategoryAccount]; !account.Enabled || account.Overridden {
		t.Fatalf("account preference = %+v", account)
	}

	// Clearing the override returns to the site policy.
	if _, err := svc.SetPreference(context.Background(), user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail, nil); err != nil {
		t.Fatalf("clear preference: %v", err)
	}
	if preference, ok, err := store.GetPreference(context.Background(), user.ID,
		entity.NotificationCategoryComment, entity.NotificationChannelEmail); err != nil || ok {
		t.Fatalf("preference survived clear: %+v, %v, %v", preference, ok, err)
	}

	// Security mail cannot be muted.
	if _, err := svc.SetPreference(context.Background(), user.ID,
		entity.NotificationCategorySecurity, entity.NotificationChannelEmail, &disabled); err == nil {
		t.Fatal("security preference was accepted")
	}
}

// --- fixtures ---------------------------------------------------------------

type fakeSettings struct{ snap *setting.Snapshot }

func (s *fakeSettings) Snapshot() *setting.Snapshot {
	if s.snap == nil {
		return setting.NewStore().Snapshot()
	}
	return s.snap
}

type fakeUsers struct {
	byID  map[entity.UserID]entity.User
	owner entity.User
}

func newFakeUsers() *fakeUsers {
	return &fakeUsers{byID: make(map[entity.UserID]entity.User)}
}

func (u *fakeUsers) add(users ...entity.User) {
	for _, user := range users {
		u.byID[user.ID] = user
		if u.owner.ID == (entity.UserID{}) && user.Role == entity.UserRoleOwner {
			u.owner = user
		}
	}
}

func (u *fakeUsers) Get(_ context.Context, id entity.UserID) (entity.User, error) {
	user, ok := u.byID[id]
	if !ok {
		return entity.User{}, entity.ErrNotFound
	}
	return user, nil
}

func (u *fakeUsers) GetOwner(context.Context) (entity.User, error) {
	if u.owner.ID == (entity.UserID{}) {
		return entity.User{}, entity.ErrNotFound
	}
	return u.owner, nil
}

func (u *fakeUsers) ListByRoles(_ context.Context, roles []entity.UserRole) ([]entity.User, error) {
	out := make([]entity.User, 0, len(u.byID))
	for _, user := range u.byID {
		if user.Status == entity.UserStatusActive && slices.Contains(roles, user.Role) {
			out = append(out, user)
		}
	}
	return out, nil
}

type fakeChannel struct {
	name      entity.NotificationChannel
	err       error
	delivered []entity.UserID
}

func (c *fakeChannel) Name() entity.NotificationChannel { return c.name }

func (c *fakeChannel) Deliver(_ context.Context, _ entity.NotificationDelivery, _ entity.Notification, u entity.User) error {
	if c.err != nil {
		return c.err
	}
	c.delivered = append(c.delivered, u.ID)
	return nil
}

type deliveryKey struct {
	notification entity.NotificationID
	user         entity.UserID
	channel      entity.NotificationChannel
}

type fakeStore struct {
	notifications      map[entity.NotificationID]entity.Notification
	recipients         map[entity.NotificationID]map[entity.UserID]entity.NotificationRecipient
	deliveries         map[deliveryKey]entity.NotificationDelivery
	preferences        map[preferenceKey]entity.NotificationPreference
	getPreferenceCalls int
	preferenceErr      error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		notifications: make(map[entity.NotificationID]entity.Notification),
		recipients:    make(map[entity.NotificationID]map[entity.UserID]entity.NotificationRecipient),
		deliveries:    make(map[deliveryKey]entity.NotificationDelivery),
		preferences:   make(map[preferenceKey]entity.NotificationPreference),
	}
}

func (s *fakeStore) Create(_ context.Context, n entity.Notification,
	recipients []entity.NotificationRecipient, deliveries []entity.NotificationDelivery,
) error {
	s.notifications[n.ID] = n
	s.recipients[n.ID] = make(map[entity.UserID]entity.NotificationRecipient, len(recipients))
	for _, recipient := range recipients {
		s.recipients[n.ID][recipient.UserID] = recipient
	}
	for _, delivery := range deliveries {
		s.deliveries[keyOf(delivery)] = delivery
	}
	return nil
}

func (s *fakeStore) Get(_ context.Context, id entity.NotificationID) (entity.Notification, error) {
	n, ok := s.notifications[id]
	if !ok {
		return entity.Notification{}, entity.ErrNotFound
	}
	return n, nil
}

func (s *fakeStore) ListForUser(_ context.Context, userID entity.UserID, q ListQuery) ([]InboxItem, *pagination.Key, error) {
	items := make([]InboxItem, 0, len(s.notifications))
	for id, recipients := range s.recipients {
		recipient, ok := recipients[userID]
		if !ok || (q.UnreadOnly && recipient.ReadAt != nil) {
			continue
		}
		items = append(items, InboxItem{Notification: s.notifications[id], ReadAt: recipient.ReadAt})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Notification.CreatedAt.Equal(items[j].Notification.CreatedAt) {
			return items[i].Notification.ID.String() > items[j].Notification.ID.String()
		}
		return items[i].Notification.CreatedAt.After(items[j].Notification.CreatedAt)
	})
	return items, nil, nil
}

func (s *fakeStore) UnreadCount(_ context.Context, userID entity.UserID) (int, error) {
	count := 0
	for _, recipients := range s.recipients {
		if recipient, ok := recipients[userID]; ok && recipient.ReadAt == nil {
			count++
		}
	}
	return count, nil
}

func (s *fakeStore) GetForUser(_ context.Context, userID entity.UserID, id entity.NotificationID) (InboxItem, error) {
	recipient, ok := s.recipients[id][userID]
	if !ok {
		return InboxItem{}, entity.ErrNotFound
	}
	return InboxItem{Notification: s.notifications[id], ReadAt: recipient.ReadAt}, nil
}

func (s *fakeStore) MarkRead(_ context.Context, userID entity.UserID, id entity.NotificationID, at time.Time) error {
	recipient, ok := s.recipients[id][userID]
	if !ok {
		return entity.ErrNotFound
	}
	recipient.ReadAt = &at
	s.recipients[id][userID] = recipient
	return nil
}

func (s *fakeStore) MarkAllRead(_ context.Context, userID entity.UserID, at time.Time) (int, error) {
	updated := 0
	for _, recipients := range s.recipients {
		recipient, ok := recipients[userID]
		if !ok || recipient.ReadAt != nil {
			continue
		}
		recipient.ReadAt = &at
		recipients[userID] = recipient
		updated++
	}
	return updated, nil
}

func (s *fakeStore) ListDueDeliveries(_ context.Context, now time.Time, limit int) ([]entity.NotificationDelivery, error) {
	out := make([]entity.NotificationDelivery, 0, len(s.deliveries))
	for _, delivery := range s.deliveries {
		if delivery.Status == entity.NotificationDeliveryPending && !delivery.NextAttemptAt.After(now) {
			out = append(out, delivery)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NextAttemptAt.Before(out[j].NextAttemptAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *fakeStore) ClaimDelivery(_ context.Context, d entity.NotificationDelivery) (bool, error) {
	current, ok := s.deliveries[keyOf(d)]
	if !ok || current.Status != entity.NotificationDeliveryPending {
		return false, nil
	}
	current.Status = entity.NotificationDeliverySending
	s.deliveries[keyOf(d)] = current
	return true, nil
}

func (s *fakeStore) SetDeliveryStatus(_ context.Context, d entity.NotificationDelivery) error {
	s.deliveries[keyOf(d)] = d
	return nil
}

func (s *fakeStore) ResetSendingDeliveries(context.Context) error {
	for key, delivery := range s.deliveries {
		if delivery.Status == entity.NotificationDeliverySending {
			delivery.Status = entity.NotificationDeliveryPending
			s.deliveries[key] = delivery
		}
	}
	return nil
}

func (s *fakeStore) DeleteBefore(_ context.Context, before time.Time) error {
	for id, n := range s.notifications {
		if n.CreatedAt.Before(before) {
			delete(s.notifications, id)
			delete(s.recipients, id)
			for key := range s.deliveries {
				if key.notification == id {
					delete(s.deliveries, key)
				}
			}
		}
	}
	return nil
}

func (s *fakeStore) ListPreferences(_ context.Context, userID entity.UserID) ([]entity.NotificationPreference, error) {
	out := make([]entity.NotificationPreference, 0, len(s.preferences))
	for _, preference := range s.preferences {
		if preference.UserID == userID {
			out = append(out, preference)
		}
	}
	return out, nil
}

func (s *fakeStore) GetPreference(_ context.Context, userID entity.UserID,
	category entity.NotificationCategory, channel entity.NotificationChannel,
) (entity.NotificationPreference, bool, error) {
	s.getPreferenceCalls++
	if s.preferenceErr != nil {
		return entity.NotificationPreference{}, false, s.preferenceErr
	}
	preference, ok := s.preferences[preferenceKey{category, channel}]
	if !ok || preference.UserID != userID {
		return entity.NotificationPreference{}, false, nil
	}
	return preference, true, nil
}

func (s *fakeStore) SetPreference(_ context.Context, preference entity.NotificationPreference) error {
	s.preferences[preferenceKey{preference.Category, preference.Channel}] = preference
	return nil
}

func (s *fakeStore) DeletePreference(_ context.Context, userID entity.UserID,
	category entity.NotificationCategory, channel entity.NotificationChannel,
) error {
	delete(s.preferences, preferenceKey{category, channel})
	return nil
}

func (s *fakeStore) seed(t *testing.T, n entity.Notification, user entity.User, channel entity.NotificationChannel, at time.Time) {
	t.Helper()
	if err := s.Create(context.Background(), n, []entity.NotificationRecipient{{
		NotificationID: n.ID, UserID: user.ID, CreatedAt: n.CreatedAt,
	}}, []entity.NotificationDelivery{{
		NotificationID: n.ID, UserID: user.ID, Channel: channel,
		Status: entity.NotificationDeliveryPending, NextAttemptAt: at,
	}}); err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func (s *fakeStore) onlyDelivery(t *testing.T) entity.NotificationDelivery {
	t.Helper()
	if len(s.deliveries) != 1 {
		t.Fatalf("deliveries = %+v", s.deliveries)
	}
	for _, delivery := range s.deliveries {
		return delivery
	}
	return entity.NotificationDelivery{}
}

func keyOf(d entity.NotificationDelivery) deliveryKey {
	return deliveryKey{notification: d.NotificationID, user: d.UserID, channel: d.Channel}
}

func newTestService(t *testing.T, store *fakeStore, settingsStore *setting.Store, users *fakeUsers, channel Channel) *Service {
	t.Helper()
	return NewService(store, users, &fakeSettings{snap: settingsStore.Snapshot()}, NewRegistry(channel), nil)
}

func newTestUser(t *testing.T, username, email string) entity.User {
	t.Helper()
	return entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.NewV7()), time.Now().UTC()),
		Username: username,
		Email:    email,
		Role:     entity.UserRoleAdmin,
		Status:   entity.UserStatusActive,
	}
}

func newTestNotification(t *testing.T, at time.Time) entity.Notification {
	t.Helper()
	return entity.Notification{
		Base:           entity.Base[entity.NotificationID]{ID: entity.NewNotificationID(), CreatedAt: at},
		Kind:           KindCommentCreated,
		Category:       entity.NotificationCategoryComment,
		SubjectType:    "comment",
		SubjectID:      "comment-1",
		Payload:        json.RawMessage(`{}`),
		PayloadVersion: entity.NotificationPayloadVersion,
	}
}
