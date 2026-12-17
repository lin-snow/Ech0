package settings

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/setting"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

// settingKey validates a group id against the stable key set. The id is exactly
// what settingIndex lists, such as "setting.storage".
func settingKey(id string) (string, error) {
	key := strings.TrimSpace(id)
	if slices.Contains(settingIndex(), key) {
		return key, nil
	}
	return "", apierror.InvalidField("id", "must be a settings group id such as \"setting.system\"")
}

// settingIndex lists the stable keys once each, in a fixed order.
func settingIndex() []string {
	return []string{
		setting.KeySystem,
		setting.KeyStorage,
		setting.KeyS3,
		setting.KeyOAuth2,
		setting.KeyPasskey,
		setting.KeyCaptcha,
		setting.KeyComment,
		setting.KeyNotification,
		setting.KeyMail,
		setting.KeyEgress,
		setting.KeyBackup,
	}
}

func toProtoSetting(view setting.GroupView) (*apipb.Setting, error) {
	value, err := toProtoStruct(view.Value)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	secretSet := make(map[string]bool, len(view.SecretSet))
	maps.Copy(secretSet, view.SecretSet)
	out := &apipb.Setting{
		Id:              view.Key,
		Payload:         value,
		Revision:        int64(view.Revision),
		AppliedRevision: int64(view.AppliedRevision),
		ApplyError:      view.ApplyError,
		Status:          string(view.Status),
		HasSecret:       view.HasSecret,
		SecretSet:       secretSet,
		UpdateTime:      timestamppb.New(view.UpdatedAt),
		UpdaterId:       view.UpdatedBy,
	}
	if view.AppliedAt != nil {
		out.AppliedTime = timestamppb.New(*view.AppliedAt)
	}
	return out, nil
}

func toProtoStruct(value any) (*structpb.Struct, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("settings: encode value: %w", err)
	}
	var object map[string]any
	if err := json.Unmarshal(body, &object); err != nil {
		return nil, fmt.Errorf("settings: decode value: %w", err)
	}
	out, err := structpb.NewStruct(object)
	if err != nil {
		return nil, fmt.Errorf("settings: struct value: %w", err)
	}
	return out, nil
}

func fromProtoStruct(values *structpb.Struct) (map[string]json.RawMessage, error) {
	if values == nil {
		return map[string]json.RawMessage{}, nil
	}
	body, err := json.Marshal(values.AsMap())
	if err != nil {
		return nil, err
	}
	out := make(map[string]json.RawMessage)
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out, nil
}
