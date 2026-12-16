package user

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/event"
	eventbus "github.com/lin-snow/ech0/internal/event/bus"
	"github.com/lin-snow/ech0/internal/pagination"
	"github.com/lin-snow/ech0/internal/pagination/cursor"
	"github.com/lin-snow/ech0/internal/setting"
)

// FileReader is the slice of the file service a profile needs: resolve an
// avatar reference without pulling storage or upload policy into this entity.
type FileReader interface {
	Get(ctx context.Context, actor authz.Actor, id entity.FileID) (entity.File, error)
}

// purgeFileRetention is the grace period before the storage sweep removes a
// purged account's files. It matches the ordinary file-delete retention, so a
// purge never shortens the window in which a mistake can be caught.
const purgeFileRetention = 24 * time.Hour

type UserListInput struct {
	PageSize  int32
	PageToken string
}

type UserPage struct {
	Items         []entity.User
	NextPageToken string
}

type UpdateCurrentUserInput struct {
	Username        string
	Nickname        string
	Email           string
	AvatarFileID    string
	Locale          string
	Timezone        string
	ExpectedVersion *uint64
}

// UserService owns profile policy, account state transitions, and the
// single-owner invariant. Authentication and credentials stay in AuthService.
type UserService struct {
	users UserStore
	files FileReader
	creds CredentialStore
	bus   *eventbus.Bus
	now   func() time.Time
}

func NewUserService(
	users UserStore,
	files FileReader,
	creds CredentialStore,
	bus *eventbus.Bus,
) *UserService {
	if users == nil {
		panic("service: nil users repository")
	}
	return &UserService{users: users, files: files, creds: creds, bus: bus, now: time.Now}
}

func (s *UserService) notifyUpdated(ctx context.Context, user entity.User) {
	if s.bus != nil {
		s.bus.Notify(ctx, event.UserUpdated{User: user})
	}
}

func (s *UserService) nowOr() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// List returns one keyset page ordered by (created_at DESC, id DESC). The
// token is bound to the caller so an admin cannot replay another admin's
// cursor against a different authorization scope.
func (s *UserService) List(ctx context.Context, actor authz.Actor, in UserListInput) (UserPage, error) {
	if err := authz.Authorize(actor, authz.UserList, authz.Resource{}); err != nil {
		return UserPage{}, err
	}
	limit, err := pagination.Limit(in.PageSize)
	if err != nil {
		return UserPage{}, apierror.InvalidField("page_size", "must not be negative")
	}
	order := pagination.NormalizedSort{By: "created_at", Order: pagination.OrderDesc}
	hash := pagination.Hash(pagination.KindUser, order.TokenOrder(), actor.CursorKey())
	token, err := cursor.Decode(in.PageToken, pagination.KindUser, order.TokenOrder(), hash)
	if err != nil {
		return UserPage{}, apierror.InvalidField("page_token", "page_token does not match the request")
	}

	page, err := s.users.ListPage(ctx, token.After(), limit)
	if err != nil {
		return UserPage{}, apierror.Internal(err)
	}
	next := ""
	if page.Next != nil {
		next, err = cursor.Encode(pagination.Token{
			Version:    pagination.Version,
			Kind:       pagination.KindUser,
			Order:      order.TokenOrder(),
			Key:        *page.Next,
			FilterHash: hash,
		})
		if err != nil {
			return UserPage{}, apierror.Internal(err)
		}
	}
	return UserPage{Items: page.Items, NextPageToken: next}, nil
}

// Get returns one account. Callers may always read themselves; reading anyone
// else requires the user-list scope.
func (s *UserService) Get(ctx context.Context, actor authz.Actor, id entity.UserID) (entity.User, error) {
	if actor.UserID() != id {
		if err := authz.Authorize(actor, authz.UserList, authz.Resource{}); err != nil {
			return entity.User{}, err
		}
	}
	user, err := s.users.Get(ctx, id)
	if err != nil {
		return entity.User{}, userError(err, id)
	}
	return user, nil
}

// UpdateCurrentUser replaces the caller's editable profile. PUT semantics:
// an empty optional field clears it; username is required.
func (s *UserService) UpdateCurrentUser(ctx context.Context, actor authz.Actor, in UpdateCurrentUserInput) (entity.User, error) {
	if err := authz.Authorize(actor, authz.UserUpdate, authz.Resource{}); err != nil {
		return entity.User{}, err
	}

	username := strings.TrimSpace(in.Username)
	if !entity.ValidUsername(username) {
		return entity.User{}, apierror.InvalidField("username", "must be 1-32 ASCII letters, digits, '_', '.', or '-'")
	}
	nickname := strings.TrimSpace(in.Nickname)
	if !entity.ValidNickname(nickname) {
		return entity.User{}, apierror.InvalidField("nickname", "must be at most 64 characters without control characters")
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !entity.ValidEmail(email) {
		return entity.User{}, apierror.InvalidField("email", "must be a bare address")
	}
	timezone := strings.TrimSpace(in.Timezone)
	if !entity.ValidTimezone(timezone) {
		return entity.User{}, apierror.InvalidField("timezone", "must be an IANA name")
	}
	locale := strings.TrimSpace(in.Locale)
	if locale != "" && !setting.IsSupportedLocale(locale) {
		return entity.User{}, apierror.InvalidField("locale", "must be a supported locale")
	}

	current, err := s.users.Get(ctx, actor.UserID())
	if err != nil {
		return entity.User{}, userError(err, actor.UserID())
	}
	if !strings.EqualFold(username, current.Username) {
		other, found, err := s.users.LookupByUsername(ctx, username)
		switch {
		case err != nil:
			return entity.User{}, apierror.Internal(err)
		case found && other.ID != current.ID:
			return entity.User{}, apierror.AlreadyExists("user", username)
		}
	}
	if email != "" && !strings.EqualFold(email, current.Email) {
		other, found, err := s.users.LookupByEmail(ctx, email)
		switch {
		case err != nil:
			return entity.User{}, apierror.Internal(err)
		case found && other.ID != current.ID:
			return entity.User{}, apierror.AlreadyExists("email", email)
		}
	}

	avatar, err := s.avatar(ctx, actor, current, strings.TrimSpace(in.AvatarFileID))
	if err != nil {
		return entity.User{}, err
	}
	next := current
	next.Username = username
	next.Nickname = nickname
	next.Email = email
	next.AvatarFileID = avatar
	next.Locale = locale
	next.Timezone = timezone
	if sameProfile(current, next) {
		return current, nil
	}

	expected := current.Version
	if in.ExpectedVersion != nil {
		expected = *in.ExpectedVersion
	}
	updated, err := s.users.UpdateProfile(ctx, next, expected, s.nowOr())
	if err != nil {
		return entity.User{}, userError(err, current.ID)
	}
	s.notifyUpdated(ctx, updated)
	return updated, nil
}

// UpdateStatus enables or disables an account. Disabling revokes every
// credential, including when the account is already disabled, so re-enabling
// can never resurrect an old session.
func (s *UserService) UpdateStatus(ctx context.Context, actor authz.Actor, id entity.UserID, status string, expected *uint64) (entity.User, error) {
	if err := authz.Admit(actor, authz.UserStatus); err != nil {
		return entity.User{}, err
	}
	next := entity.UserStatus(strings.ToLower(strings.TrimSpace(status)))
	if !next.Valid() {
		return entity.User{}, apierror.InvalidField("status", "must be active or disabled")
	}
	target, err := s.users.Get(ctx, id)
	if err != nil {
		return entity.User{}, userError(err, id)
	}
	if err := authz.Authorize(actor, authz.UserStatus, authz.UserStatusResource(target)); err != nil {
		return entity.User{}, err
	}
	if target.Status == next {
		// An already-disabled account may still carry credentials from a
		// failed earlier revoke; clearing them makes the invariant true.
		if next == entity.UserStatusDisabled {
			if err := s.revokeAll(ctx, target.ID); err != nil {
				return entity.User{}, err
			}
		}
		return target, nil
	}
	// Enabling revokes before the state change: once active, any surviving
	// credential would be live again, so a failure must keep the account
	// disabled. Disabling revokes after the state change; the disabled row
	// already makes old credentials inert.
	if target.Status == entity.UserStatusDisabled {
		if err := s.revokeAll(ctx, target.ID); err != nil {
			return entity.User{}, err
		}
	}

	expectedVersion := target.Version
	if expected != nil {
		expectedVersion = *expected
	}
	updated, err := s.users.UpdateStatus(ctx, target.ID, next, expectedVersion, s.nowOr())
	if err != nil {
		return entity.User{}, userError(err, target.ID)
	}
	if next == entity.UserStatusDisabled {
		if err := s.revokeAll(ctx, target.ID); err != nil {
			return entity.User{}, err
		}
	}
	s.notifyUpdated(ctx, updated)
	return updated, nil
}

// UpdateRole moves an account between member and admin. Owner changes only
// through TransferOwnership.
func (s *UserService) UpdateRole(ctx context.Context, actor authz.Actor, id entity.UserID, role string, expected *uint64) (entity.User, error) {
	if err := authz.Admit(actor, authz.UserRole); err != nil {
		return entity.User{}, err
	}
	next := entity.UserRole(strings.ToLower(strings.TrimSpace(role)))
	if next != entity.UserRoleMember && next != entity.UserRoleAdmin {
		return entity.User{}, apierror.InvalidField("role", "must be member or admin")
	}
	target, err := s.users.Get(ctx, id)
	if err != nil {
		return entity.User{}, userError(err, id)
	}
	if err := authz.Authorize(actor, authz.UserRole, authz.UserRoleResource(target, next)); err != nil {
		return entity.User{}, err
	}
	if target.Role == next {
		return target, nil
	}

	expectedVersion := target.Version
	if expected != nil {
		expectedVersion = *expected
	}
	updated, err := s.users.UpdateRole(ctx, target.ID, next, expectedVersion, s.nowOr())
	if err != nil {
		return entity.User{}, userError(err, target.ID)
	}
	s.notifyUpdated(ctx, updated)
	return updated, nil
}

// TransferOwnership demotes the caller and promotes an active admin in one
// transaction. The request version is the target's version; the caller's
// version comes from the row just loaded.
func (s *UserService) TransferOwnership(ctx context.Context, actor authz.Actor, id entity.UserID, expected *uint64) (entity.User, error) {
	if err := authz.Admit(actor, authz.UserTransfer); err != nil {
		return entity.User{}, err
	}
	operator, err := s.users.Get(ctx, actor.UserID())
	if err != nil {
		return entity.User{}, userError(err, actor.UserID())
	}
	target, err := s.users.Get(ctx, id)
	if err != nil {
		return entity.User{}, userError(err, id)
	}
	if err := authz.Authorize(actor, authz.UserTransfer, authz.UserTransferResource(target)); err != nil {
		return entity.User{}, err
	}

	expectedTo := target.Version
	if expected != nil {
		expectedTo = *expected
	}
	from, to, err := s.users.TransferOwner(ctx, operator.ID, target.ID, operator.Version, expectedTo, s.nowOr())
	if err != nil {
		return entity.User{}, userError(err, target.ID)
	}
	s.notifyUpdated(ctx, to)
	s.notifyUpdated(ctx, from)
	return to, nil
}

// Purge hard-deletes one non-owner account. It is deliberately separate from
// status: disabling is reversible, purging is not, so it requires a fresh
// owner session and the target's exact username as confirmation.
func (s *UserService) Purge(ctx context.Context, actor authz.Actor, id entity.UserID, confirmUsername string) error {
	target, err := s.users.Get(ctx, id)
	if err != nil {
		return userError(err, id)
	}
	if err := authz.Authorize(actor, authz.UserPurge, authz.UserPurgeResource(target)); err != nil {
		return err
	}
	if strings.TrimSpace(confirmUsername) != target.Username {
		return apierror.InvalidField("confirm_username", "must match the account username")
	}
	now := s.nowOr()
	if err := s.users.Purge(ctx, target.ID, now, now.Add(purgeFileRetention)); err != nil {
		return userError(err, target.ID)
	}
	if s.bus != nil {
		s.bus.Notify(ctx, event.UserPurged{User: target})
	}
	return nil
}

func (s *UserService) avatar(ctx context.Context, actor authz.Actor, owner entity.User, raw string) (*entity.FileID, error) {
	if raw == "" {
		return nil, nil
	}
	id, ok := entity.ParseFileID(raw)
	if !ok {
		return nil, apierror.InvalidField("avatar_file_id", "must be a file id")
	}
	if s.files == nil {
		return nil, apierror.Internal(errors.New("file service is not configured"))
	}
	file, err := s.files.Get(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if file.UploaderID != owner.ID {
		return nil, apierror.InvalidField("avatar_file_id", "must be a public file uploaded by you")
	}
	return &id, nil
}

func (s *UserService) revokeAll(ctx context.Context, id entity.UserID) error {
	if s.creds == nil {
		return apierror.Internal(errors.New("credential repository is not configured"))
	}
	if err := s.creds.RevokeAll(ctx, id, entity.CredentialID{}, s.nowOr()); err != nil {
		return apierror.Internal(err)
	}
	return nil
}

func userError(err error, id entity.UserID) error {
	switch {
	case errors.Is(err, entity.ErrNotFound):
		return apierror.NotFound("user", id.Format())
	case errors.Is(err, entity.ErrDuplicate):
		return apierror.AlreadyExists("user", id.String())
	case errors.Is(err, entity.ErrConflict):
		return apierror.Aborted(apierror.ReasonConflict, "user was modified; reload and retry")
	default:
		return apierror.Internal(err)
	}
}

func sameProfile(a, b entity.User) bool {
	if a.Username != b.Username || a.Nickname != b.Nickname || a.Email != b.Email || a.Locale != b.Locale || a.Timezone != b.Timezone {
		return false
	}
	switch {
	case a.AvatarFileID == nil && b.AvatarFileID == nil:
		return true
	case a.AvatarFileID == nil || b.AvatarFileID == nil:
		return false
	default:
		return *a.AvatarFileID == *b.AvatarFileID
	}
}
