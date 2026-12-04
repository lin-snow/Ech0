package service_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/lin-snow/ech0/internal/authn"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/db"
	"github.com/lin-snow/ech0/internal/entity"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/internal/repository"
	"github.com/lin-snow/ech0/internal/service"
)

func TestDeviceFlow(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, db.Config{Path: filepath.Join(t.TempDir(), "device.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	users := repository.NewUsers(database.DB())
	creds := repository.NewCredentials(database.DB())
	auth := service.NewAuthService(nil, users, repository.NewPasswords(database.DB()), creds, eventbus.New(eventbus.Options{}), service.AuthOptions{})
	registered, err := auth.Register(ctx, service.RegisterInput{Username: "alice", Password: "correct horse"})
	if err != nil {
		t.Fatal(err)
	}
	device := service.NewDeviceService(nil, repository.NewDeviceCodes(database.DB()), auth)
	start, err := device.Start(ctx, []string{string(authz.ScopeEchoRead)}, "cli")
	if err != nil {
		t.Fatal(err)
	}
	if start.DeviceCode == "" || start.UserCode == "" {
		t.Fatalf("start = %+v", start)
	}
	pending, err := device.Poll(ctx, start.DeviceCode)
	if err != nil || pending.Status != "authorization_pending" {
		t.Fatalf("pending = %+v err=%v", pending, err)
	}
	principal := authz.NewActor(authn.NewIdentity(registered.Session.User.ID, authn.KindSession, registered.Session.User.Role, entity.UserStatusActive, "web", registered.Session.CredentialID, nil))
	if err := device.Approve(ctx, principal, start.UserCode); err != nil {
		t.Fatal(err)
	}
	approved, err := device.Poll(ctx, start.DeviceCode)
	if err != nil || approved.Status != "approved" || approved.Token == "" {
		t.Fatalf("approved = %+v err=%v", approved, err)
	}
	record, err := creds.Resolve(ctx, authn.HashSecret(approved.Token), entity.CredentialKindToken)
	if err != nil || record.Audience != "cli" {
		t.Fatalf("record = %+v err=%v", record, err)
	}
}
