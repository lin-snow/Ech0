package auth

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// toProtoUser renders the owner reported by the claim. The profile belongs to the
// user feature; the claim response only needs the same identity fields, and no
// credential ever enters it.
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
