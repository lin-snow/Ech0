package comment

import (
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func toProtoComment(comment entity.Comment) *apipb.Comment {
	view := &apipb.Comment{
		Id:            comment.ID.Format(),
		EchoId:        comment.EchoID.Format(),
		AuthorName:    comment.AuthorName,
		AuthorWebsite: comment.AuthorWebsite,
		Content:       comment.Content,
		Source:        string(comment.Source),
		Pinned:        comment.Pinned,
		Deleted:       comment.Deleted(),
		CreateTime:    timestamppb.New(comment.CreatedAt),
		UpdateTime:    timestamppb.New(comment.UpdatedAt),
		Version:       int64(comment.Version),
	}
	if comment.ParentID != nil {
		view.ParentId = comment.ParentID.Format()
	}
	return view
}

// toProtoModerationComment attaches the moderator-only projection. The public
// converter never sets it, so a public read cannot leak a moderation field.
func toProtoModerationComment(comment entity.Comment) *apipb.Comment {
	view := toProtoComment(comment)
	moderation := &apipb.Moderation{
		Status:      string(comment.Status),
		AuthorEmail: comment.AuthorEmail,
		IpHash:      comment.IPHash,
		UserAgent:   comment.UserAgent,
	}
	if comment.AuthorID != nil {
		moderation.AuthorId = comment.AuthorID.Format()
	}
	view.Moderation = moderation
	return view
}
