package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"uuid"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authn"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
	"github.com/lin-snow/ech0/internal/setting"
)

// SetupInput is the first-run claim. Timezone deliberately stays server-side.
type SetupInput struct {
	Username      string
	Password      string
	Email         string
	SiteTitle     string
	ServerURL     string
	Locale        string
	AllowRegister bool
}

type SetupResult struct {
	User            entity.User
	SettingsApplied bool
}

func setupRequired() *apierror.Error {
	return apierror.FailedPrecondition(apierror.ReasonSetupRequired, "instance setup is not complete").
		WithHTTPStatus(http.StatusPreconditionFailed)
}

func setupCompleted() *apierror.Error {
	return apierror.FailedPrecondition(apierror.ReasonSetupCompleted, "instance setup is already complete").
		WithHTTPStatus(http.StatusPreconditionFailed)
}

// SetupStatus reads the lifecycle flag only. Owner existence is an invariant
// for startup logging, never a second state source.
func (s *AuthService) SetupStatus(ctx context.Context) (bool, error) {
	initialized, err := s.setup.Initialized(ctx)
	if err != nil {
		return false, apierror.Internal(err)
	}
	return initialized, nil
}

// Setup claims the instance: owner, password, and flag commit together, then
// the site settings are patched best-effort.
func (s *AuthService) Setup(ctx context.Context, in SetupInput) (SetupResult, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.SiteTitle = strings.TrimSpace(in.SiteTitle)

	if !entity.ValidUsername(in.Username) {
		return SetupResult{}, apierror.InvalidField("username", "must be 1-32 ASCII letters, digits, '_', '.', or '-'")
	}
	if err := validatePassword(in.Password); err != nil {
		return SetupResult{}, err
	}
	if !entity.ValidEmail(in.Email) {
		return SetupResult{}, apierror.InvalidField("email", "must be a bare address")
	}
	if !setting.IsSupportedLocale(in.Locale) {
		return SetupResult{}, apierror.InvalidField("locale", "must be a supported locale")
	}
	if in.SiteTitle == "" {
		return SetupResult{}, apierror.InvalidField("siteTitle", "must not be empty")
	}
	serverURL, err := setting.NormalizeServerURL(in.ServerURL)
	if err != nil {
		return SetupResult{}, apierror.InvalidField("serverUrl", err.Error())
	}
	in.ServerURL = serverURL

	initialized, err := s.SetupStatus(ctx)
	if err != nil {
		return SetupResult{}, err
	}
	if initialized {
		return SetupResult{}, setupCompleted()
	}

	now := s.nowOr()
	user := entity.User{
		Mutable:  entity.NewMutable(entity.UserID(uuid.New()), now),
		Username: in.Username,
		Email:    in.Email,
		Role:     entity.UserRoleOwner,
		Status:   entity.UserStatusActive,
		Locale:   in.Locale,
	}
	hash, err := authn.HashPassword(in.Password)
	if err != nil {
		return SetupResult{}, apierror.Internal(err)
	}
	if err := s.setup.Claim(ctx, user, hash, entity.NewInstanceID(), now); err != nil {
		switch {
		case errors.Is(err, entity.ErrAlreadyInitialized):
			return SetupResult{}, setupCompleted()
		case errors.Is(err, entity.ErrConflict):
			return SetupResult{}, apierror.AlreadyExists("user", in.Username)
		default:
			return SetupResult{}, apierror.Internal(err)
		}
	}

	s.bus.Notify(ctx, event.UserCreated{User: user})
	result := SetupResult{User: user}

	if s.settings == nil {
		return result, nil
	}
	patch := map[string]json.RawMessage{}
	patch["siteTitle"], _ = json.Marshal(in.SiteTitle)
	patch["serverUrl"], _ = json.Marshal(in.ServerURL)
	patch["locale"], _ = json.Marshal(in.Locale)
	patch["allowRegister"], _ = json.Marshal(in.AllowRegister)
	if _, updateErr := s.settings.Update(ctx, setting.KeySystem, setting.Patch{
		Patch:     patch,
		UpdatedBy: user.ID.String(),
	}); updateErr != nil {
		slog.Warn("setup: apply settings", "error", updateErr)
		return result, nil
	}
	result.SettingsApplied = true
	return result, nil
}
