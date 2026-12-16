package entity

import "testing"

func TestNotificationVocabulary(t *testing.T) {
	for _, category := range []NotificationCategory{
		NotificationCategoryComment, NotificationCategoryAccount,
		NotificationCategorySecurity, NotificationCategorySystem,
	} {
		if !category.Valid() {
			t.Fatalf("%q should be valid", category)
		}
	}
	if NotificationCategory("unknown").Valid() {
		t.Fatal("unknown category accepted")
	}

	for _, channel := range []NotificationChannel{
		NotificationChannelEmail, NotificationChannelPush, NotificationChannelSMS,
	} {
		if !channel.Valid() {
			t.Fatalf("%q should be valid", channel)
		}
	}
	if NotificationChannel("in_app").Valid() {
		t.Fatal("in-app must not be an outbound channel")
	}

	for _, status := range []NotificationDeliveryStatus{
		NotificationDeliveryPending, NotificationDeliverySending,
		NotificationDeliverySent, NotificationDeliveryFailed,
	} {
		if !status.Valid() {
			t.Fatalf("%q should be valid", status)
		}
	}
	if NotificationDeliveryStatus("unknown").Valid() {
		t.Fatal("unknown delivery status accepted")
	}
}
