package handler

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/service"
	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

func (h *APIHandler) ListUsers(ctx context.Context, req *apipb.ListUsersRequest) (*apipb.ListUsersResponse, error) {
	page, err := h.svc.User().List(ctx, actorFrom(ctx), service.UserListInput{
		PageSize:  req.GetPageSize(),
		PageToken: req.GetPageToken(),
	})
	if err != nil {
		return nil, err
	}
	items := make([]*apipb.User, 0, len(page.Items))
	for _, user := range page.Items {
		items = append(items, userView(user))
	}
	return &apipb.ListUsersResponse{Items: items, NextPageToken: page.NextPageToken}, nil
}

func (h *APIHandler) UpdateCurrentUser(ctx context.Context, req *apipb.UpdateCurrentUserRequest) (*apipb.UpdateCurrentUserResponse, error) {
	user, err := h.svc.User().UpdateCurrentUser(ctx, actorFrom(ctx), service.UpdateCurrentUserInput{
		Username:        req.GetUsername(),
		Email:           req.GetEmail(),
		AvatarFileID:    req.GetAvatarFileId(),
		Locale:          req.GetLocale(),
		Timezone:        req.GetTimezone(),
		ExpectedVersion: req.ExpectedVersion,
	})
	if err != nil {
		return nil, err
	}
	return &apipb.UpdateCurrentUserResponse{User: userView(user)}, nil
}

func (h *APIHandler) UpdateUserStatus(ctx context.Context, req *apipb.UpdateUserStatusRequest) (*emptypb.Empty, error) {
	id, err := parseUserID(req.GetId())
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.User().UpdateStatus(ctx, actorFrom(ctx), id, req.GetStatus(), req.ExpectedVersion); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (h *APIHandler) UpdateUserRole(ctx context.Context, req *apipb.UpdateUserRoleRequest) (*emptypb.Empty, error) {
	id, err := parseUserID(req.GetId())
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.User().UpdateRole(ctx, actorFrom(ctx), id, req.GetRole(), req.ExpectedVersion); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (h *APIHandler) TransferOwnership(ctx context.Context, req *apipb.TransferOwnershipRequest) (*emptypb.Empty, error) {
	id, err := parseUserID(req.GetId())
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.User().TransferOwnership(ctx, actorFrom(ctx), id, req.ExpectedVersion); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func parseUserID(raw string) (entity.UserID, error) {
	id, ok := entity.ParseUserID(raw)
	if !ok {
		return entity.UserID{}, apierror.InvalidField("id", "must be a user id")
	}
	return id, nil
}

func userView(user entity.User) *apipb.User {
	view := &apipb.User{
		Id:           user.ID.Format(),
		Username:     user.Username,
		Email:        user.Email,
		Role:         string(user.Role),
		Status:       string(user.Status),
		AvatarFileId: "",
		Locale:       user.Locale,
		Timezone:     user.Timezone,
		Version:      user.Version,
		CreatedAt:    timestamppb.New(user.CreatedAt),
		UpdatedAt:    timestamppb.New(user.UpdatedAt),
	}
	if user.AvatarFileID != nil {
		view.AvatarFileId = user.AvatarFileID.Format()
	}
	return view
}

func actorFrom(ctx context.Context) authz.Actor {
	actor, _ := authz.From(ctx)
	return actor
}
