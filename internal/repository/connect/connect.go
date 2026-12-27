// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package repository

import (
	"context"

	model "github.com/lin-snow/ech0/internal/model/connect"
	fileModel "github.com/lin-snow/ech0/internal/model/file"
	connectService "github.com/lin-snow/ech0/internal/service/connect"
	"github.com/lin-snow/ech0/internal/transaction"
	"gorm.io/gorm"
)

type ConnectRepository struct {
	db func() *gorm.DB
}

var _ connectService.Repository = (*ConnectRepository)(nil)

func NewConnectRepository(dbProvider func() *gorm.DB) *ConnectRepository {
	return &ConnectRepository{
		db: dbProvider,
	}
}

func (connectRepository *ConnectRepository) getDB(ctx context.Context) *gorm.DB {
	if tx, ok := transaction.TxFromContext(ctx); ok {
		return tx
	}
	return connectRepository.db()
}

func (connectRepository *ConnectRepository) GetAllConnects(ctx context.Context) ([]model.Connected, error) {
	var connects []model.Connected
	if err := connectRepository.getDB(ctx).Find(&connects).Error; err != nil {
		return nil, err
	}
	if len(connects) == 0 {
		return []model.Connected{}, nil
	}
	return connects, nil
}

func (connectRepository *ConnectRepository) GetConnectByEndpointID(
	ctx context.Context,
	endpointID string,
) (*model.Connected, error) {
	if endpointID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var connect model.Connected
	if err := connectRepository.getDB(ctx).Where("endpoint_id = ?", endpointID).First(&connect).Error; err != nil {
		return nil, err
	}
	return &connect, nil
}

func (connectRepository *ConnectRepository) GetConnectByURL(
	ctx context.Context,
	connectURL string,
) (*model.Connected, error) {
	var connect model.Connected
	if err := connectRepository.getDB(ctx).Where("connect_url = ?", connectURL).First(&connect).Error; err != nil {
		return nil, err
	}
	return &connect, nil
}

// GetPublicEchoFileByID returns a file only when it is attached to at least
// one public (non-private) Echo, so private uploads can never be exposed via
// the unauthenticated /files/:id/content redirect.
func (connectRepository *ConnectRepository) GetPublicEchoFileByID(
	ctx context.Context,
	fileID string,
) (*fileModel.File, error) {
	if fileID == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var f fileModel.File
	err := connectRepository.getDB(ctx).
		Model(&fileModel.File{}).
		Joins("JOIN echo_files ON echo_files.file_id = files.id").
		Joins("JOIN echos ON echos.id = echo_files.echo_id").
		Where("files.id = ? AND echos.private = ? AND files.storage_type != ?", fileID, false, "external").
		First(&f).Error
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func (connectRepository *ConnectRepository) CreateConnect(
	ctx context.Context,
	connect *model.Connected,
) error {
	if err := connectRepository.getDB(ctx).Create(connect).Error; err != nil {
		return err
	}
	return nil
}

func (connectRepository *ConnectRepository) UpdateConnect(
	ctx context.Context,
	connect *model.Connected,
) error {
	return connectRepository.getDB(ctx).Save(connect).Error
}

func (connectRepository *ConnectRepository) DeleteConnect(ctx context.Context, id string) error {
	if err := connectRepository.getDB(ctx).Where("id = ?", id).Delete(&model.Connected{}).Error; err != nil {
		return err
	}

	return nil
}
