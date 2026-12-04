package service

import (
	"strings"
	"testing"
)

func TestValidateEvents(t *testing.T) {
	events, err := validateEvents([]string{"echo.created", "echo.created", "echo.deleted"})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0] != "echo.created" || events[1] != "echo.deleted" {
		t.Fatalf("events = %v", events)
	}
	if _, err := validateEvents(nil); err == nil {
		t.Fatal("empty events accepted")
	}
	if _, err := validateEvents([]string{"echo.unknown"}); err == nil {
		t.Fatal("unknown event accepted")
	}
}

func TestValidateWebhookName(t *testing.T) {
	name, err := validateWebhookName("  alerts  ")
	if err != nil {
		t.Fatal(err)
	}
	if name != "alerts" {
		t.Fatalf("name = %q", name)
	}
	if _, err := validateWebhookName("  "); err == nil {
		t.Fatal("empty name accepted")
	}
	if _, err := validateWebhookName(strings.Repeat("x", webhookNameMax+1)); err == nil {
		t.Fatal("oversized name accepted")
	}
}
