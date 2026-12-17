package user

import (
	"context"
	"strings"

	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func (h *Handler) ListUsers(ctx context.Context, req *apipb.ListUsersRequest) (*apipb.ListUsersResponse, error) {
	page, err := h.svc.List(ctx, authz.ActorFrom(ctx), UserListInput{
		PageSize:  req.GetPageSize(),
		PageToken: req.GetPageToken(),
	})
	if err != nil {
		return nil, err
	}
	users := make([]*apipb.User, 0, len(page.Items))
	for _, user := range page.Items {
		users = append(users, toProtoUser(user))
	}
	return &apipb.ListUsersResponse{Users: users, NextPageToken: page.NextPageToken}, nil
}

func (h *Handler) GetUser(ctx context.Context, req *apipb.GetUserRequest) (*apipb.User, error) {
	actor := authz.ActorFrom(ctx)
	id, err := userID(actor, req.GetId())
	if err != nil {
		return nil, err
	}
	user, err := h.svc.Get(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	return toProtoUser(user), nil
}

// UpdateUser applies the masked fields. Profile paths are self-service; role
// and status require an administrator. The resource's version is the
// optimistic-concurrency token, so a stale client gets 409 instead of a lost
// write.
func (h *Handler) UpdateUser(ctx context.Context, req *apipb.UpdateUserRequest) (*apipb.User, error) {
	actor := authz.ActorFrom(ctx)
	in := req.GetUser()
	id, err := userID(actor, req.GetId())
	if err != nil {
		return nil, err
	}
	expected := expectedVersion(in.GetVersion())

	paths, hadMask := maskPaths(req.GetUpdateMask(), "id", "version", "create_time", "update_time", "name")
	if !hadMask {
		paths = profilePaths
	}
	if len(paths) == 0 {
		return nil, apierror.InvalidField("update_mask", "no writable fields")
	}
	role, status, profile, err := updateTargets(paths, in)
	if err != nil {
		return nil, err
	}

	var updated entity.User
	switch {
	case role != "":
		updated, err = h.svc.UpdateRole(ctx, actor, id, role, expected)
	case status != "":
		updated, err = h.svc.UpdateStatus(ctx, actor, id, status, expected)
	}
	if err != nil {
		return nil, err
	}
	if len(profile) > 0 {
		if id != actor.UserID() {
			return nil, &authz.DenialError{
				Action:   authz.UserUpdate.Name(),
				Resource: authz.ResourceUser,
				Reason:   authz.ReasonNotOwner,
			}
		}
		current, err := h.svc.Get(ctx, actor, id)
		if err != nil {
			return nil, err
		}
		next := UpdateCurrentUserInput{
			Username:        current.Username,
			Nickname:        current.Nickname,
			Email:           current.Email,
			Locale:          current.Locale,
			Timezone:        current.Timezone,
			ExpectedVersion: expected,
		}
		if current.AvatarFileID != nil {
			next.AvatarFileID = current.AvatarFileID.Format()
		}
		if profile["username"] {
			next.Username = in.GetUsername()
		}
		if profile["nickname"] {
			next.Nickname = in.GetNickname()
		}
		if profile["email"] {
			next.Email = in.GetEmail()
		}
		if profile["avatar_file_id"] {
			raw := strings.TrimSpace(in.GetAvatarFileId())
			if raw == "" {
				next.AvatarFileID = ""
			} else {
				fileID, ok := entity.ParseFileID(raw)
				if !ok {
					return nil, apierror.InvalidField("avatarFileId", "must be a file id such as \"file_<uuid>\"")
				}
				next.AvatarFileID = fileID.String()
			}
		}
		if profile["locale"] {
			next.Locale = in.GetLocale()
		}
		if profile["time_zone"] {
			next.Timezone = in.GetTimeZone()
		}
		updated, err = h.svc.UpdateCurrentUser(ctx, actor, next)
		if err != nil {
			return nil, err
		}
	}
	if updated.ID == (entity.UserID{}) {
		updated, err = h.svc.Get(ctx, actor, id)
		if err != nil {
			return nil, err
		}
	}
	return toProtoUser(updated), nil
}

func (h *Handler) TransferOwnership(ctx context.Context, req *apipb.TransferOwnershipRequest) (*apipb.User, error) {
	actor := authz.ActorFrom(ctx)
	id, err := userID(actor, req.GetId())
	if err != nil {
		return nil, err
	}
	user, err := h.svc.TransferOwnership(ctx, actor, id, expectedVersionPtr(expectedVersionOpt(req.GetExpectedVersion())))
	if err != nil {
		return nil, err
	}
	return toProtoUser(user), nil
}

func (h *Handler) PurgeUser(ctx context.Context, req *apipb.PurgeUserRequest) (*emptypb.Empty, error) {
	id, err := userID(authz.ActorFrom(ctx), req.GetId())
	if err != nil {
		return nil, err
	}
	if err := h.svc.Purge(ctx, authz.ActorFrom(ctx), id, req.GetConfirmUsername()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

// userID validates a user id, mapping "me" to the calling principal.
func userID(actor authz.Actor, id string) (entity.UserID, error) {
	if id == "me" {
		return actor.UserID(), nil
	}
	return parseUserID(strings.TrimSpace(id))
}
