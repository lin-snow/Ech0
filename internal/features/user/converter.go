package user

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// toProtoUser renders one account profile. It never includes credentials: the
// secret travels only in a cookie header or a token response.
func toProtoUser(user entity.User) *apipb.User {
	view := &apipb.User{
		Id:         user.ID.Format(),
		Username:   user.Username,
		Nickname:   user.Nickname,
		Email:      user.Email,
		Role:       string(user.Role),
		Status:     string(user.Status),
		Locale:     user.Locale,
		TimeZone:   user.Timezone,
		Version:    int64(user.Version),
		CreateTime: timestamppb.New(user.CreatedAt),
		UpdateTime: timestamppb.New(user.UpdatedAt),
	}
	if user.AvatarFileID != nil {
		view.AvatarFileId = user.AvatarFileID.Format()
	}
	return view
}

// expectedVersion converts the resource's version into the repository's
// optimistic-concurrency token; zero or negative means no check.
func expectedVersion(version int64) *uint64 {
	if version <= 0 {
		return nil
	}
	value := uint64(version)
	return &value
}

func parseUserID(raw string) (entity.UserID, error) {
	id, ok := entity.ParseUserID(raw)
	if !ok {
		return entity.UserID{}, apierror.InvalidField("id", "must be a user id")
	}
	return id, nil
}
