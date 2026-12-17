package file

import (
	"math"
	"time"

	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/entity"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func fromProtoExifMeta(in *apipb.ExifMeta) *entity.ExifMeta {
	if in == nil {
		return nil
	}
	return &entity.ExifMeta{
		Orientation:      int(in.GetOrientation()),
		CapturedAt:       in.GetCapturedLocal(),
		CapturedAtOffset: in.GetCapturedOffset(),
		CameraMake:       in.GetCameraMake(),
		CameraModel:      in.GetCameraModel(),
		LensModel:        in.GetLensModel(),
		FNumber:          in.GetFNumber(),
		ExposureTimeS:    in.GetExposureTimeS(),
		ISO:              int(in.GetIso()),
		FocalLengthMM:    in.GetFocalLengthMm(),
	}
}

// fromProtoFileMeta maps a request body to the typed payload the service clamps. The
// oneof decides the kind; the service owns every bound.
func fromProtoFileMeta(source *apipb.FileMeta) (entity.MetaKind, any) {
	if source == nil {
		return "", nil
	}
	switch {
	case source.GetImage() != nil:
		in := source.GetImage()
		return entity.MetaKindImage, &entity.ImageMeta{
			Width:      int(in.GetWidth()),
			Height:     int(in.GetHeight()),
			Format:     in.GetFormat(),
			HasAlpha:   in.GetHasAlpha(),
			ColorSpace: in.GetColorSpace(),
			Exif:       fromProtoExifMeta(in.GetExif()),
		}
	case source.GetVideo() != nil:
		in := source.GetVideo()
		out := &entity.VideoMeta{
			Width:      int(in.GetWidth()),
			Height:     int(in.GetHeight()),
			DurationMS: in.GetDuration().AsDuration().Milliseconds(),
			Codec:      in.GetCodec(),
		}
		if in.GetFrameRate() != nil {
			out.FrameRate = &entity.FrameRate{
				Numerator:   in.GetFrameRate().GetNumerator(),
				Denominator: in.GetFrameRate().GetDenominator(),
			}
		}
		return entity.MetaKindVideo, out
	case source.GetAudio() != nil:
		in := source.GetAudio()
		return entity.MetaKindAudio, &entity.AudioMeta{
			DurationMS: in.GetDuration().AsDuration().Milliseconds(),
			Codec:      in.GetCodec(),
			SampleRate: int(in.GetSampleRate()),
			Channels:   int(in.GetChannels()),
		}
	case source.GetDocument() != nil:
		in := source.GetDocument()
		return entity.MetaKindDocument, &entity.DocumentMeta{
			Format:      in.GetFormat(),
			PageCount:   int(in.GetPageCount()),
			Title:       in.GetTitle(),
			Author:      in.GetAuthor(),
			WordCount:   in.GetWordCount(),
			IsEncrypted: in.GetIsEncrypted(),
		}
	default:
		return "", nil
	}
}

func parseFileID(value string) (entity.FileID, *apierror.Error) {
	id, ok := entity.ParseFileID(value)
	if !ok {
		return entity.FileID{}, apierror.InvalidField("id", "invalid file id")
	}
	return id, nil
}

// toProtoFile renders one file row. Storage handles and sweep scheduling stay
// private: a client reaches bytes through the file id, never a mount key.
func toProtoFile(file entity.File) *apipb.File {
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
	out.Meta = toProtoFileMeta(file.Meta)
	return out
}

// toProtoFileMeta renders display metadata: kind names the payload shape, and the
// bytes are decoded once, here, at the transport edge.
func toProtoFileMeta(meta *entity.FileMeta) *apipb.FileMeta {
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
			Exif:       toProtoExif(v.Exif),
			Motion:     toProtoMotion(v.Motion),
		}}
	case *entity.VideoMeta:
		video := &apipb.VideoMeta{
			Width:    int32(min(v.Width, math.MaxInt32)),
			Height:   int32(min(v.Height, math.MaxInt32)),
			Duration: durationpb.New(time.Duration(v.DurationMS) * time.Millisecond),
			Codec:    v.Codec,
			Motion:   toProtoMotion(v.Motion),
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

// toProtoMotion renders the still/video pairing metadata of a live photo.
func toProtoMotion(motion *entity.MotionMeta) *apipb.MotionMeta {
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

// toProtoExif renders the capture metadata of an image.
func toProtoExif(meta *entity.ExifMeta) *apipb.ExifMeta {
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
