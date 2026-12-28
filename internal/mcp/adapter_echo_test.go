// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package mcp

import (
	"context"
	"testing"

	commonModel "github.com/lin-snow/ech0/internal/model/common"
	echoModel "github.com/lin-snow/ech0/internal/model/echo"
	"github.com/lin-snow/ech0/internal/test/mocks/echomock"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// The tool documents tag_ids as AND, unlike the REST query, which matches any tag.
func TestSearchPosts_MatchesEveryTag(t *testing.T) {
	echoSvc := echomock.NewMockService(t)
	echoSvc.EXPECT().
		QueryEchos(mock.Anything, mock.MatchedBy(func(dto commonModel.EchoQueryDto) bool {
			return dto.MatchAllTags && len(dto.TagIDs) == 2 && dto.TagIDs[0] == "t1" && dto.TagIDs[1] == "t2"
		})).
		Return(commonModel.PageQueryResult[[]echoModel.Echo]{}, nil)

	adapter := NewAdapter(echoSvc, nil, nil, nil, nil, nil, nil, nil, nil)
	_, err := adapter.searchPosts(context.Background(), map[string]any{"tag_ids": []any{"t1", "t2"}})
	require.NoError(t, err)
}
