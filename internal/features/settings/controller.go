package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/lin-snow/ech0/internal/apierror"
	"github.com/lin-snow/ech0/internal/auth/authz"
	"github.com/lin-snow/ech0/internal/entity"
	"github.com/lin-snow/ech0/internal/setting"
	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func (h *Handler) GetPublicSettings(context.Context, *apipb.GetPublicSettingsRequest) (*apipb.PublicSettings, error) {
	settings := h.svc
	value, err := settings.Public()
	if err != nil {
		return nil, settingError(err, setting.KeySystem)
	}
	system, ok := value.(setting.System)
	if !ok {
		return nil, apierror.Internal(fmt.Errorf("settings: public value has type %T", value))
	}
	return &apipb.PublicSettings{
		SiteTitle:         system.SiteTitle,
		InstanceLabel:     system.ServerName,
		ServerUrl:         system.ServerURL,
		LogoFileId:        system.LogoFile,
		AllowRegister:     system.AllowRegister,
		Locale:            system.Locale,
		Icp:               system.ICP,
		Footer:            system.Footer,
		MetingApi:         system.MetingAPI,
		CustomCss:         system.CustomCSS,
		CustomJs:          system.CustomJS,
		PrivacyPolicy:     system.PrivacyPolicy,
		ShowPrivacyFooter: system.ShowPrivacyFooter,
	}, nil
}

func (h *Handler) GetSetting(ctx context.Context, req *apipb.GetSettingRequest) (*apipb.Setting, error) {
	key, err := settingKey(req.GetId())
	if err != nil {
		return nil, err
	}
	if _, err := authz.Require(ctx, authz.SettingRead(key)); err != nil {
		return nil, err
	}
	settings := h.svc
	view, err := settings.Get(ctx, key)
	if err != nil {
		return nil, settingError(err, key)
	}
	return toProtoSetting(view)
}

func (h *Handler) ListSettings(ctx context.Context, _ *apipb.ListSettingsRequest) (*apipb.ListSettingsResponse, error) {
	keys := settingIndex()
	out := make([]*apipb.Setting, 0, len(keys))
	for _, key := range keys {
		view, err := h.svc.Get(ctx, key)
		if err != nil {
			return nil, settingError(err, key)
		}
		group, err := toProtoSetting(view)
		if err != nil {
			return nil, err
		}
		out = append(out, group)
	}
	return &apipb.ListSettingsResponse{Settings: out}, nil
}

func (h *Handler) MergeSettings(ctx context.Context, req *apipb.MergeSettingsRequest) (*apipb.Setting, error) {
	key, err := settingKey(req.GetId())
	if err != nil {
		return nil, err
	}
	if _, err := authz.Require(ctx, authz.SettingUpdate(key)); err != nil {
		return nil, err
	}
	settings := h.svc
	patch, err := fromProtoStruct(req.GetPayload())
	if err != nil {
		return nil, apierror.InvalidField("payload", "must be a JSON object")
	}
	clearSecrets := slices.Clone(req.GetClearSecrets())
	if len(patch) == 0 && len(clearSecrets) == 0 {
		return nil, apierror.InvalidField("payload", "must contain at least one field")
	}
	if key == setting.KeySystem {
		if raw, ok := patch["logoFile"]; ok {
			var rawID string
			if err := json.Unmarshal(raw, &rawID); err != nil {
				return nil, apierror.InvalidField("logoFile", "must be a file id such as \"file_<uuid>\"")
			}
			if rawID != "" {
				fileID, ok := entity.ParseFileID(rawID)
				if !ok {
					return nil, apierror.InvalidField("logoFile", "must be a file id such as \"file_<uuid>\"")
				}
				files := h.files
				if files == nil {
					return nil, apierror.Unimplemented("file service is not configured")
				}
				if err := files.ClaimSystem(ctx, fileID.String()); err != nil {
					return nil, err
				}
			}
		}
	}
	view, err := settings.Update(ctx, key, setting.Patch{
		Patch:        patch,
		ClearSecrets: clearSecrets,
	})
	if err != nil {
		return nil, settingError(err, key)
	}
	return toProtoSetting(view)
}

func (h *Handler) ReconcileSettings(ctx context.Context, req *apipb.ReconcileSettingsRequest) (*apipb.Setting, error) {
	key, err := settingKey(req.GetId())
	if err != nil {
		return nil, err
	}
	if _, err := authz.Require(ctx, authz.SettingUpdate(key)); err != nil {
		return nil, err
	}
	settings := h.svc
	if err := settings.Reconcile(ctx, key); err != nil {
		return nil, settingError(err, key)
	}
	view, err := settings.Get(ctx, key)
	if err != nil {
		return nil, settingError(err, key)
	}
	return toProtoSetting(view)
}
