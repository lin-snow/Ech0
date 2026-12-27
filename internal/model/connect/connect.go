// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package model

import (
	uuidUtil "github.com/lin-snow/ech0/internal/util/uuid"
	"gorm.io/gorm"
)

const (
	// ProtocolV1 is the ech0-connect/1 peer identity & feed wire contract.
	ProtocolV1 = "ech0-connect/1"
	// ProtocolLegacy represents older open-source instances speaking GET /api/connect.
	ProtocolLegacy = "legacy"

	StatusOK              = "ok"
	StatusError           = "error"
	StatusIdentityChanged = "identity_changed"
	StatusUnknown         = "unknown"
)

type Connect struct {
	ServerName  string `json:"server_name"`
	ServerURL   string `json:"server_url"`
	Logo        string `json:"logo"`
	TotalEchos  int    `json:"total_echos"`
	TodayEchos  int    `json:"today_echos"`
	SysUsername string `json:"sys_username"`
	Version     string `json:"version"`
	Protocol    string `json:"protocol,omitempty"`
	EndpointID  string `json:"endpoint_id,omitempty"`
	Description string `json:"description,omitempty"`
	Locale      string `json:"locale,omitempty"`
}

type Connected struct {
	ID          string `gorm:"type:char(36);primaryKey"                 json:"id"`
	ConnectURL  string `                                                 json:"connect_url"`
	Protocol    string `gorm:"type:varchar(32);default:''"              json:"protocol,omitempty"`
	EndpointID  string `gorm:"type:varchar(128);index;default:''"       json:"endpoint_id,omitempty"`
	Status      string `gorm:"type:varchar(32);default:'unknown'"       json:"status,omitempty"`
	LastError   string `gorm:"type:varchar(255);default:''"             json:"last_error,omitempty"`
	LastProbeAt *int64 `                                                 json:"last_probe_at,omitempty"`
}

type ConnectedHealth struct {
	ID         string `json:"id"`
	ConnectURL string `json:"connect_url"`
	Status     string `json:"status"`
	Version    string `json:"version"`
	Protocol   string `json:"protocol,omitempty"`
	EndpointID string `json:"endpoint_id,omitempty"`
}

// PeerProfileV1 is the bare camelCase JSON contract served at
// GET /api/v1/connect/profile for ech0-connect/1 interoperability.
type PeerProfileV1 struct {
	Protocol    string `json:"protocol"`
	EndpointID  string `json:"endpointId"`
	URL         string `json:"url"`
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	LogoURL     string `json:"logoUrl"`
	Version     string `json:"version"`
	Locale      string `json:"locale"`
}

// V1TagRef matches protojson serialization of ech0.api.v1.TagRef.
type V1TagRef struct {
	ID    string `json:"id,omitempty"`
	Label string `json:"label"`
}

// V1ImageMeta matches the subset of ech0.api.v1.ImageMeta used by peers.
type V1ImageMeta struct {
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}

// V1VideoMeta matches the subset of ech0.api.v1.VideoMeta used by peers.
type V1VideoMeta struct {
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}

// V1AudioMeta matches ech0.api.v1.AudioMeta.
type V1AudioMeta struct{}

// V1DocumentMeta matches ech0.api.v1.DocumentMeta.
type V1DocumentMeta struct{}

// V1FileMeta matches the oneof payload of ech0.api.v1.FileMeta.
type V1FileMeta struct {
	Image    *V1ImageMeta    `json:"image,omitempty"`
	Video    *V1VideoMeta    `json:"video,omitempty"`
	Audio    *V1AudioMeta    `json:"audio,omitempty"`
	Document *V1DocumentMeta `json:"document,omitempty"`
}

// V1File matches the public subset of protojson serialization of ech0.api.v1.File.
type V1File struct {
	ID          string      `json:"id"`
	Status      string      `json:"status"`
	Label       string      `json:"label,omitempty"`
	MimeType    string      `json:"mimeType,omitempty"`
	SizeBytes   string      `json:"sizeBytes,omitempty"`
	ExternalURL string      `json:"externalUrl,omitempty"`
	Meta        *V1FileMeta `json:"meta,omitempty"`
	CreateTime  string      `json:"createTime,omitempty"`
	UpdateTime  string      `json:"updateTime,omitempty"`
}

// V1Attachment matches protojson serialization of ech0.api.v1.Attachment.
type V1Attachment struct {
	Position int    `json:"position"`
	File     V1File `json:"file"`
}

// V1Echo matches the public subset of protojson serialization of ech0.api.v1.Echo.
type V1Echo struct {
	ID             string         `json:"id"`
	AuthorUsername string         `json:"authorUsername,omitempty"`
	Content        string         `json:"content"`
	Layout         string         `json:"layout,omitempty"`
	Visibility     string         `json:"visibility"`
	Attachments    []V1Attachment `json:"attachments,omitempty"`
	Tags           []V1TagRef     `json:"tags,omitempty"`
	CreateTime     string         `json:"createTime"`
	UpdateTime     string         `json:"updateTime"`
}

// V1ListEchoesResponse matches protojson serialization of ech0.api.v1.ListEchoesResponse.
type V1ListEchoesResponse struct {
	Echoes        []V1Echo `json:"echoes"`
	NextPageToken string   `json:"nextPageToken,omitempty"`
}

func (c *Connected) BeforeCreate(_ *gorm.DB) error {
	if c.ID == "" {
		c.ID = uuidUtil.NewV7()
	}
	return nil
}
