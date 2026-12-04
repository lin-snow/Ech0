package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"google.golang.org/protobuf/types/known/structpb"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/authz"
	"github.com/lin-snow/ech0/internal/service"
	"github.com/lin-snow/ech0/internal/setting"
	apipb "github.com/lin-snow/ech0/proto/gen/api"
)

var settingGroups = map[string]string{
	"system":             setting.KeySystem,
	"storage":            setting.KeyStorage,
	"oauth2":             setting.KeyOAuth2,
	"passkey":            setting.KeyPasskey,
	"captcha":            setting.KeyCaptcha,
	"comment":            setting.KeyComment,
	"agent":              setting.KeyAgent,
	"embedding":          setting.KeyEmbedding,
	"snapshot":           setting.KeySnapshot,
	setting.KeySystem:    setting.KeySystem,
	setting.KeyStorage:   setting.KeyStorage,
	setting.KeyOAuth2:    setting.KeyOAuth2,
	setting.KeyPasskey:   setting.KeyPasskey,
	setting.KeyCaptcha:   setting.KeyCaptcha,
	setting.KeyComment:   setting.KeyComment,
	setting.KeyAgent:     setting.KeyAgent,
	setting.KeyEmbedding: setting.KeyEmbedding,
	setting.KeySnapshot:  setting.KeySnapshot,
}

func settingKey(name string) string {
	if key, ok := settingGroups[name]; ok {
		return key
	}
	return name
}

func (h *APIHandler) GetPublicSettings(context.Context, *apipb.GetPublicSettingsRequest) (*apipb.PublicSettings, error) {
	settings := h.svc.Setting()
	if settings == nil {
		return nil, apierror.Unimplemented("settings are not configured")
	}
	value, err := settings.Public()
	if err != nil {
		return nil, settingError(err, setting.KeySystem)
	}
	system, ok := value.(setting.System)
	if !ok {
		return nil, apierror.Internal(fmt.Errorf("settings: public value has type %T", value))
	}
	return &apipb.PublicSettings{
		SiteTitle:            system.SiteTitle,
		ServerName:           system.ServerName,
		ServerUrl:            system.ServerURL,
		LogoFileId:           system.LogoFileID,
		AllowRegister:        system.AllowRegister,
		Locale:               system.Locale,
		Icp:                  system.ICP,
		Footer:               system.Footer,
		MetingApi:            system.MetingAPI,
		CustomCss:            system.CustomCSS,
		CustomJs:             system.CustomJS,
		PrivacyPolicy:        system.PrivacyPolicy,
		ShowPrivacyFooter:    system.ShowPrivacyFooter,
		EnableAgentDiscovery: system.EnableAgentDiscovery,
	}, nil
}

func (h *APIHandler) GetSettings(ctx context.Context, req *apipb.GetSettingsRequest) (*apipb.SettingGroup, error) {
	key := settingKey(req.GetGroup())
	if _, ok := settingGroups[req.GetGroup()]; ok {
		if _, err := authz.Require(ctx, authz.SettingRead(key)); err != nil {
			return nil, err
		}
	}
	settings := h.svc.Setting()
	if settings == nil {
		return nil, apierror.Unimplemented("settings are not configured")
	}
	view, err := settings.Get(ctx, key)
	if err != nil {
		return nil, settingError(err, key)
	}
	return settingsView(view)
}

func (h *APIHandler) UpdateSettings(ctx context.Context, req *apipb.UpdateSettingsRequest) (*apipb.SettingGroup, error) {
	key := settingKey(req.GetGroup())
	if _, ok := settingGroups[req.GetGroup()]; ok {
		if _, err := authz.Require(ctx, authz.SettingUpdate(key)); err != nil {
			return nil, err
		}
	}
	settings := h.svc.Setting()
	if settings == nil {
		return nil, apierror.Unimplemented("settings are not configured")
	}
	patch, err := rawValues(req.GetValues())
	if err != nil {
		return nil, apierror.InvalidField("values", "must be a JSON object")
	}
	clearSecrets := slices.Clone(req.GetClearSecrets())
	if req.GetClearSecret() {
		fields, ok := settings.SecretFields(key)
		if !ok {
			return nil, apierror.NotFound("setting", key)
		}
		switch len(fields) {
		case 0:
			return nil, apierror.InvalidField("clear_secret", "this group has no secret field")
		case 1:
			clearSecrets = append(clearSecrets, fields[0])
		default:
			return nil, apierror.InvalidField("clear_secret", "this group has multiple secrets; use clear_secrets")
		}
	}
	if len(patch) == 0 && len(clearSecrets) == 0 {
		return nil, apierror.InvalidField("values", "must contain at least one field")
	}
	if key == setting.KeySystem {
		if raw, ok := patch["logo_file_id"]; ok {
			var fileID string
			if err := json.Unmarshal(raw, &fileID); err != nil {
				return nil, apierror.InvalidField("logo_file_id", "must be a file id")
			}
			if fileID != "" {
				files := h.svc.Files()
				if files == nil {
					return nil, apierror.Unimplemented("file service is not configured")
				}
				if err := files.ClaimSystem(ctx, fileID); err != nil {
					return nil, err
				}
			}
		}
	}
	view, err := settings.Update(ctx, key, service.SettingUpdateParams{
		Patch:        patch,
		ClearSecrets: clearSecrets,
	})
	if err != nil {
		return nil, settingError(err, key)
	}
	return settingsView(view)
}

func (h *APIHandler) ReconcileSettings(ctx context.Context, req *apipb.ReconcileSettingsRequest) (*apipb.SettingGroup, error) {
	key := settingKey(req.GetGroup())
	if _, ok := settingGroups[req.GetGroup()]; ok {
		if _, err := authz.Require(ctx, authz.SettingUpdate(key)); err != nil {
			return nil, err
		}
	}
	settings := h.svc.Setting()
	if settings == nil {
		return nil, apierror.Unimplemented("settings are not configured")
	}
	if err := settings.Reconcile(ctx, key); err != nil {
		return nil, settingError(err, key)
	}
	view, err := settings.Get(ctx, key)
	if err != nil {
		return nil, settingError(err, key)
	}
	return settingsView(view)
}

func settingsView(view service.SettingGroup) (*apipb.SettingGroup, error) {
	value, err := structValue(view.Value)
	if err != nil {
		return nil, apierror.Internal(err)
	}
	secretSet := make(map[string]bool, len(view.SecretSet))
	maps.Copy(secretSet, view.SecretSet)
	out := &apipb.SettingGroup{
		Key:             view.Key,
		Value:           value,
		Revision:        int64(view.Revision),
		AppliedRevision: int64(view.AppliedRevision),
		ApplyError:      view.ApplyError,
		Status:          string(view.Status),
		HasSecret:       view.HasSecret,
		SecretSet:       secretSet,
		UpdatedAt:       view.UpdatedAt,
		UpdatedBy:       view.UpdatedBy,
	}
	if view.AppliedAt != nil {
		appliedAt := *view.AppliedAt
		out.AppliedAt = &appliedAt
	}
	return out, nil
}

func structValue(value any) (*structpb.Struct, error) {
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

func rawValues(values *structpb.Struct) (map[string]json.RawMessage, error) {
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

func settingError(err error, key string) error {
	switch {
	case errors.Is(err, setting.ErrGroupNotFound):
		return apierror.NotFound("setting", key)
	case errors.Is(err, setting.ErrRevisionConflict):
		return apierror.Aborted(apierror.ReasonConflict, "settings revision conflict")
	default:
		if validation, ok := errors.AsType[*setting.ValidationError](err); ok {
			return apierror.InvalidField(validation.Field, validation.Message)
		}
		return apierror.Internal(err)
	}
}
