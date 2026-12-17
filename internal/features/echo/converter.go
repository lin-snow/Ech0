package echo

import (
	"encoding/json"
	"math"
	"time"

	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func fromProtoEcho(in *apipb.Echo) EchoInput {
	if in == nil {
		return EchoInput{}
	}
	out := EchoInput{
		Kind:       in.GetKind(),
		Title:      in.GetTitle(),
		Content:    in.GetContent(),
		Layout:     in.GetLayout(),
		Visibility: in.GetVisibility(),
	}
	for _, tag := range in.GetTags() {
		out.TagIDs = append(out.TagIDs, tagIDString(tag.GetId()))
	}
	for _, item := range in.GetAttachments() {
		out.Attachments = append(out.Attachments, EchoAttachmentInput{
			FileID:   fileIDString(item.GetFile().GetId()),
			Position: item.GetPosition(),
			IsCover:  item.GetIsCover(),
		})
	}
	if in.GetCreateTime() != nil {
		t := in.GetCreateTime().AsTime()
		out.CreatedAt = &t
	}
	if ext := in.GetExtension(); ext != nil {
		out.Extension = &EchoExtensionInput{
			Type:          ext.GetType(),
			SchemaVersion: ext.GetSchemaVersion(),
		}
		if ext.GetPayload() != nil {
			out.Extension.Payload = ext.GetPayload().AsMap()
		}
	}
	return out
}

func toProtoEcho(v EchoView) (*apipb.Echo, error) {
	e := v.Echo
	out := &apipb.Echo{
		Id:             e.ID.Format(),
		Content:        e.Content,
		AuthorUsername: v.Username,
		AuthorNickname: v.Nickname,
		Layout:         string(e.Layout),
		Visibility:     string(e.Visibility),
		AuthorId:       e.AuthorID.Format(),
		Kind:           string(e.Kind),
		Title:          e.Title,
		Status:         string(e.Status),
		PublishedTime:  timestampOrNil(e.PublishedAt),
		CreateTime:     timestamppb.New(e.CreatedAt),
		UpdateTime:     timestamppb.New(e.UpdatedAt),
		Version:        int64(e.Version),
	}
	if v.AvatarFileID != nil {
		out.AuthorAvatarFileId = v.AvatarFileID.Format()
	}
	for _, attachment := range v.Attachments {
		out.Attachments = append(out.Attachments, &apipb.Attachment{
			Position: int32(attachment.Position),
			File:     toProtoEchoFile(attachment.File),
			IsCover:  attachment.IsCover,
		})
	}
	for _, tag := range v.Tags {
		out.Tags = append(out.Tags, &apipb.TagRef{
			Id:    tag.Tag.ID.Format(),
			Label: tag.Tag.Name,
		})
	}
	if e.Extension != nil {
		payload := map[string]any{}
		if len(e.Extension.Payload) > 0 {
			if err := json.Unmarshal(e.Extension.Payload, &payload); err != nil {
				return nil, apierror.Internal(err)
			}
		}
		value, err := structpb.NewStruct(payload)
		if err != nil {
			return nil, apierror.Internal(err)
		}
		out.Extension = &apipb.EchoExtension{
			Type:          string(e.Extension.Type),
			SchemaVersion: int32(e.Extension.SchemaVersion),
			Payload:       value,
		}
	}
	for _, reaction := range v.Reactions {
		out.Reactions = append(out.Reactions, &apipb.ReactionCount{
			Reaction: string(reaction.Type),
			Emoji:    reaction.Emoji,
			Count:    int32(reaction.Count),
			Reacted:  reaction.Reacted,
		})
	}
	out.LikeCount = int32(v.Likes.Count)
	out.Liked = v.Likes.Liked
	out.CommentCount = int32(v.CommentCount)
	return out, nil
}

// toProtoLikeActor renders one member in a like list. It is a deliberately
// narrow profile: email, status, and account timestamps never cross into a
// public social surface.
func toProtoLikeActor(v LikeActorView) *apipb.LikeActor {
	user := &apipb.User{
		Id:       v.User.ID.Format(),
		Username: v.User.Username,
		Nickname: v.User.Nickname,
	}
	if v.User.AvatarFileID != nil {
		user.AvatarFileId = v.User.AvatarFileID.Format()
	}
	return &apipb.LikeActor{User: user, LikedTime: timestamppb.New(v.LikedAt)}
}

// toProtoEchoFile renders a file for the shared timeline. The projection is
// intentionally its own: storage handles never cross into it, so the file's
// bytes are reached through the Echo rather than an internal storage key.
func toProtoEchoFile(file entity.File) *apipb.File {
	out := &apipb.File{
		Status:      string(file.Status()),
		Id:          file.ID.Format(),
		ExternalUrl: file.URL,
		Label:       file.Name,
		Alt:         file.Alt,
		MimeType:    file.MIMEType,
		SizeBytes:   file.Size,
		Checksum:    file.Checksum,
		Version:     int64(file.Version),
		CreateTime:  timestamppb.New(file.CreatedAt),
		UpdateTime:  timestamppb.New(file.UpdatedAt),
	}
	if file.UploaderID != (entity.UserID{}) {
		out.UploaderId = file.UploaderID.Format()
	}
	if file.DeletingAt != nil {
		out.DeletingTime = timestamppb.New(*file.DeletingAt)
	}
	out.Meta = toProtoEchoFileMeta(file.Meta)
	return out
}

// toProtoEchoFileMeta decodes the payload once at the timeline edge and renders the
// shape its kind names.
func toProtoEchoFileMeta(meta *entity.FileMeta) *apipb.FileMeta {
	if meta == nil {
		return nil
	}
	payload, err := meta.DecodePayload()
	if err != nil || payload == nil {
		return nil
	}
	out := &apipb.FileMeta{}
	switch v := payload.(type) {
	case *entity.ImageMeta:
		if v.Width > math.MaxInt32 || v.Height > math.MaxInt32 {
			return nil
		}
		out.Payload = &apipb.FileMeta_Image{Image: &apipb.ImageMeta{
			Width:      int32(v.Width),
			Height:     int32(v.Height),
			Format:     v.Format,
			HasAlpha:   v.HasAlpha,
			ColorSpace: v.ColorSpace,
			Exif:       toProtoEchoExif(v.Exif),
			Motion:     toProtoEchoMotion(v.Motion),
		}}
	case *entity.VideoMeta:
		video := &apipb.VideoMeta{
			Width:    int32(min(v.Width, math.MaxInt32)),
			Height:   int32(min(v.Height, math.MaxInt32)),
			Duration: durationpb.New(time.Duration(v.DurationMS) * time.Millisecond),
			Codec:    v.Codec,
			Motion:   toProtoEchoMotion(v.Motion),
		}
		if v.FrameRate != nil {
			video.FrameRate = &apipb.FrameRate{
				Numerator:   v.FrameRate.Numerator,
				Denominator: v.FrameRate.Denominator,
			}
		}
		out.Payload = &apipb.FileMeta_Video{Video: video}
	case *entity.AudioMeta:
		out.Payload = &apipb.FileMeta_Audio{Audio: &apipb.AudioMeta{
			Duration:   durationpb.New(time.Duration(v.DurationMS) * time.Millisecond),
			Codec:      v.Codec,
			SampleRate: int32(min(v.SampleRate, math.MaxInt32)),
			Channels:   int32(min(v.Channels, math.MaxInt32)),
		}}
	case *entity.DocumentMeta:
		out.Payload = &apipb.FileMeta_Document{Document: &apipb.DocumentMeta{
			Format:      v.Format,
			PageCount:   int32(min(v.PageCount, math.MaxInt32)),
			Title:       v.Title,
			Author:      v.Author,
			WordCount:   v.WordCount,
			IsEncrypted: v.IsEncrypted,
		}}
	default:
		return nil
	}
	return out
}

// toProtoEchoMotion renders the still/video pairing metadata of a live photo.
func toProtoEchoMotion(motion *entity.MotionMeta) *apipb.MotionMeta {
	if motion == nil {
		return nil
	}
	return &apipb.MotionMeta{
		Family:           string(motion.Family),
		Role:             string(motion.Role),
		GroupId:          motion.GroupID,
		StillDelay:       durationpb.New(time.Duration(motion.PresentationTimestampUS) * time.Microsecond),
		VideoOffsetBytes: motion.VideoOffset,
		VideoLengthBytes: motion.VideoLength,
		VideoFormat:      motion.VideoFormat,
	}
}

// toProtoEchoExif renders the capture metadata of an image.
func toProtoEchoExif(meta *entity.ExifMeta) *apipb.ExifMeta {
	if meta == nil {
		return nil
	}
	return &apipb.ExifMeta{
		Orientation:    int32(meta.Orientation),
		CapturedLocal:  meta.CapturedAt,
		CapturedOffset: meta.CapturedAtOffset,
		CameraMake:     meta.CameraMake,
		CameraModel:    meta.CameraModel,
		LensModel:      meta.LensModel,
		FNumber:        meta.FNumber,
		ExposureTimeS:  meta.ExposureTimeS,
		Iso:            int32(meta.ISO),
		FocalLengthMm:  meta.FocalLengthMM,
	}
}

func toProtoTag(tag TagView) *apipb.Tag {
	out := &apipb.Tag{
		Id:         tag.Tag.ID.Format(),
		Label:      tag.Tag.Name,
		Slug:       tag.Tag.Slug,
		UsageCount: int32(tag.UsageCount),
		Version:    int64(tag.Tag.Version),
		CreateTime: timestamppb.New(tag.Tag.CreatedAt),
		UpdateTime: timestamppb.New(tag.Tag.UpdatedAt),
	}
	return out
}

// versionPtr adapts an explicit proto version to the optional one the service
// takes; zero means "no expectation".
func versionPtr(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

func timePtr(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}

func timestampOrNil(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}
