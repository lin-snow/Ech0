// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package repository

import (
	"fmt"
	"testing"

	commonModel "github.com/lin-snow/ech0/internal/model/common"
	echoModel "github.com/lin-snow/ech0/internal/model/echo"
	"github.com/lin-snow/ech0/internal/test/helpers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func newEchoRepo(t *testing.T) (*EchoRepository, *gorm.DB) {
	t.Helper()
	db := helpers.NewTestDB(t)
	return NewEchoRepository(func() *gorm.DB { return db }, helpers.NewTestCache()), db
}

func seedEcho(
	t *testing.T,
	db *gorm.DB,
	id, content string,
	private bool,
	createdAt int64,
) echoModel.Echo {
	t.Helper()
	e := echoModel.Echo{
		ID:        id,
		Content:   content,
		UserID:    "u1",
		Private:   private,
		CreatedAt: createdAt,
	}
	require.NoError(t, db.Create(&e).Error)
	return e
}

// seedReactions inserts n distinct actors reacting with the same emoji, which
// is how reaction totals are derived now.
func seedReactions(t *testing.T, db *gorm.DB, echoID string, n int) {
	t.Helper()
	for i := range n {
		reaction := echoModel.Reaction{
			ID:     fmt.Sprintf("%s-r%d", echoID, i),
			EchoID: echoID,
			Emoji:  "like",
			Actor:  fmt.Sprintf("v:actor-%d", i),
		}
		require.NoError(t, db.Create(&reaction).Error)
	}
}

func seedTag(t *testing.T, db *gorm.DB, id, name string) {
	t.Helper()
	require.NoError(t, db.Create(&echoModel.Tag{ID: id, Name: name}).Error)
}

func linkTag(t *testing.T, db *gorm.DB, echoID, tagID string) {
	t.Helper()
	require.NoError(t, db.Create(&echoModel.EchoTag{EchoID: echoID, TagID: tagID}).Error)
}

func echoIDs(echos []echoModel.Echo) []string {
	ids := make([]string, len(echos))
	for i, e := range echos {
		ids[i] = e.ID
	}
	return ids
}

func TestEchoRepository_QueryEchos_PrivateFilter(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e-pub", "public one", false, 100)
	seedEcho(t, db, "e-prv", "private one", true, 200)

	t.Run("public scope excludes private", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(commonModel.EchoQueryDto{Page: 1, PageSize: 10}, echoModel.PrivateScope{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		require.Len(t, echos, 1)
		assert.Equal(t, "e-pub", echos[0].ID)
	})

	t.Run("All scope includes private", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(commonModel.EchoQueryDto{Page: 1, PageSize: 10}, echoModel.PrivateScope{All: true})
		require.NoError(t, err)
		assert.Equal(t, int64(2), total)
		assert.Len(t, echos, 2)
	})

	ptr := func(b bool) *bool { return &b }

	t.Run("All scope + Private=true narrows to private only", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(
			commonModel.EchoQueryDto{Page: 1, PageSize: 10, Private: ptr(true)},
			echoModel.PrivateScope{All: true})
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		require.Len(t, echos, 1)
		assert.Equal(t, "e-prv", echos[0].ID)
	})

	t.Run("All scope + Private=false narrows to public only", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(
			commonModel.EchoQueryDto{Page: 1, PageSize: 10, Private: ptr(false)},
			echoModel.PrivateScope{All: true})
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		require.Len(t, echos, 1)
		assert.Equal(t, "e-pub", echos[0].ID)
	})

	t.Run("public scope ignores Private=true (anti-leak)", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(
			commonModel.EchoQueryDto{Page: 1, PageSize: 10, Private: ptr(true)},
			echoModel.PrivateScope{})
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		require.Len(t, echos, 1)
		assert.Equal(t, "e-pub", echos[0].ID)
	})
}

func TestEchoRepository_QueryEchos_TagJoinDistinctCount(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e1", "tagged twice", false, 100)
	seedEcho(t, db, "e2", "untagged", false, 200)
	seedTag(t, db, "t1", "alpha")
	seedTag(t, db, "t2", "beta")
	linkTag(t, db, "e1", "t1")
	linkTag(t, db, "e1", "t2")

	echos, total, err := repo.QueryEchos(
		commonModel.EchoQueryDto{Page: 1, PageSize: 10, TagIDs: []string{"t1", "t2"}},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total, "DISTINCT 应把同一 echo 的多标签命中收敛为 1")
	require.Len(t, echos, 1)
	assert.Equal(t, "e1", echos[0].ID)
	assert.Len(t, echos[0].Tags, 2)
}

func TestEchoRepository_QueryEchos_MatchAllTags(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e-both", "both tags", false, 100)
	seedEcho(t, db, "e-t1", "first tag only", false, 200)
	seedEcho(t, db, "e-t2", "second tag only", false, 300)
	seedTag(t, db, "t1", "alpha")
	seedTag(t, db, "t2", "beta")
	linkTag(t, db, "e-both", "t1")
	linkTag(t, db, "e-both", "t2")
	linkTag(t, db, "e-t1", "t1")
	linkTag(t, db, "e-t2", "t2")

	cases := []struct {
		name     string
		tagIDs   []string
		matchAll bool
		want     []string
	}{
		{"any tag by default", []string{"t1", "t2"}, false, []string{"e-t2", "e-t1", "e-both"}},
		{"every tag", []string{"t1", "t2"}, true, []string{"e-both"}},
		{"a repeated tag counts once", []string{"t1", "t1"}, true, []string{"e-t1", "e-both"}},
		{"an unknown tag matches nothing", []string{"t1", "t-unknown"}, true, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			echos, total, err := repo.QueryEchos(
				commonModel.EchoQueryDto{Page: 1, PageSize: 10, TagIDs: tc.tagIDs, MatchAllTags: tc.matchAll},
				echoModel.PrivateScope{All: true})
			require.NoError(t, err)
			assert.Equal(t, int64(len(tc.want)), total)
			assert.Equal(t, tc.want, echoIDs(echos))
		})
	}
}

func TestEchoRepository_QueryEchos_SearchLike(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e1", "golang is great", false, 100)
	seedEcho(t, db, "e2", "vue is nice", false, 200)

	echos, total, err := repo.QueryEchos(
		commonModel.EchoQueryDto{Page: 1, PageSize: 10, Search: "golang"},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, echos, 1)
	assert.Equal(t, "e1", echos[0].ID)
}

func TestEchoRepository_QueryEchos_DateRange(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e-old", "old", false, 1000)
	seedEcho(t, db, "e-mid", "mid", false, 2000)
	seedEcho(t, db, "e-new", "new", false, 3000)

	t.Run("DateFrom inclusive lower bound", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(
			commonModel.EchoQueryDto{Page: 1, PageSize: 10, DateFrom: 2000},
			echoModel.PrivateScope{All: true})
		require.NoError(t, err)
		assert.Equal(t, int64(2), total)
		assert.ElementsMatch(t, []string{"e-mid", "e-new"}, echoIDs(echos))
	})

	t.Run("DateTo inclusive upper bound", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(
			commonModel.EchoQueryDto{Page: 1, PageSize: 10, DateTo: 2000},
			echoModel.PrivateScope{All: true})
		require.NoError(t, err)
		assert.Equal(t, int64(2), total)
		assert.ElementsMatch(t, []string{"e-old", "e-mid"}, echoIDs(echos))
	})

	t.Run("DateFrom and DateTo bound a closed window", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(
			commonModel.EchoQueryDto{Page: 1, PageSize: 10, DateFrom: 2000, DateTo: 2000},
			echoModel.PrivateScope{All: true})
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		require.Len(t, echos, 1)
		assert.Equal(t, "e-mid", echos[0].ID)
	})
}

func TestEchoRepository_QueryEchos_Pagination(t *testing.T) {
	repo, db := newEchoRepo(t)
	for i := 1; i <= 5; i++ {
		seedEcho(t, db, "e"+string(rune('0'+i)), "c", false, int64(i*100))
	}

	t.Run("page 1 size 2", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(commonModel.EchoQueryDto{Page: 1, PageSize: 2}, echoModel.PrivateScope{All: true})
		require.NoError(t, err)
		assert.Equal(t, int64(5), total)
		require.Len(t, echos, 2)
		assert.Equal(t, []string{"e5", "e4"}, echoIDs(echos))
	})

	t.Run("page 2 size 2 applies offset", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(commonModel.EchoQueryDto{Page: 2, PageSize: 2}, echoModel.PrivateScope{All: true})
		require.NoError(t, err)
		assert.Equal(t, int64(5), total)
		require.Len(t, echos, 2)
		assert.Equal(t, []string{"e3", "e2"}, echoIDs(echos))
	})

	t.Run("page past the end returns empty but real total", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(commonModel.EchoQueryDto{Page: 4, PageSize: 2}, echoModel.PrivateScope{All: true})
		require.NoError(t, err)
		assert.Equal(t, int64(5), total)
		assert.Empty(t, echos)
	})
}

func TestEchoRepository_QueryEchos_SortWhitelist(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e-low-fav-new", "a", false, 300)
	seedEcho(t, db, "e-mid-fav-mid", "b", false, 200)
	seedEcho(t, db, "e-high-fav-old", "c", false, 100)
	seedReactions(t, db, "e-low-fav-new", 1)
	seedReactions(t, db, "e-mid-fav-mid", 5)
	seedReactions(t, db, "e-high-fav-old", 9)

	cases := []struct {
		name      string
		sortBy    string
		sortOrder string
		want      []string
	}{
		{"created_at desc (default)", "", "", []string{"e-low-fav-new", "e-mid-fav-mid", "e-high-fav-old"}},
		{"created_at asc", "created_at", "asc", []string{"e-high-fav-old", "e-mid-fav-mid", "e-low-fav-new"}},
		{"reactions desc", "reactions", "desc", []string{"e-high-fav-old", "e-mid-fav-mid", "e-low-fav-new"}},
		{"reactions asc", "reactions", "asc", []string{"e-low-fav-new", "e-mid-fav-mid", "e-high-fav-old"}},
		{"unknown sortBy falls back to created_at", "bogus_column", "desc", []string{"e-low-fav-new", "e-mid-fav-mid", "e-high-fav-old"}},
		{"unknown sortOrder falls back to desc", "reactions", "sideways", []string{"e-high-fav-old", "e-mid-fav-mid", "e-low-fav-new"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			echos, _, err := repo.QueryEchos(
				commonModel.EchoQueryDto{Page: 1, PageSize: 10, SortBy: tc.sortBy, SortOrder: tc.sortOrder},
				echoModel.PrivateScope{All: true})
			require.NoError(t, err)
			assert.Equal(t, tc.want, echoIDs(echos))
		})
	}
}

func TestEchoRepository_QueryEchos_EmptyTagShortCircuit(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e1", "no tags here", false, 100)
	seedTag(t, db, "t-real", "real")

	t.Run("tag filter with zero matches returns empty non-nil slice", func(t *testing.T) {
		echos, total, err := repo.QueryEchos(
			commonModel.EchoQueryDto{Page: 1, PageSize: 10, TagIDs: []string{"t-real"}},
			echoModel.PrivateScope{All: true})
		require.NoError(t, err)
		assert.Equal(t, int64(0), total)
		require.NotNil(t, echos)
		assert.Empty(t, echos)
	})

	t.Run("tag filter with offset past results short-circuits to empty with real total", func(t *testing.T) {
		seedEcho(t, db, "e2", "tagged", false, 200)
		linkTag(t, db, "e2", "t-real")

		echos, total, err := repo.QueryEchos(
			commonModel.EchoQueryDto{Page: 2, PageSize: 10, TagIDs: []string{"t-real"}},
			echoModel.PrivateScope{All: true})
		require.NoError(t, err)
		assert.Equal(t, int64(1), total)
		assert.Empty(t, echos)
	})
}

func TestEchoRepository_QueryEchos_UserIDFilter(t *testing.T) {
	repo, db := newEchoRepo(t)
	require.NoError(t, db.Create(&echoModel.Echo{ID: "e-alice", Content: "a", UserID: "alice", CreatedAt: 100}).Error)
	require.NoError(t, db.Create(&echoModel.Echo{ID: "e-bob", Content: "b", UserID: "bob", CreatedAt: 200}).Error)

	echos, total, err := repo.QueryEchos(
		commonModel.EchoQueryDto{Page: 1, PageSize: 10, UserID: "alice"},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, echos, 1)
	assert.Equal(t, "e-alice", echos[0].ID)
}

func TestEchoRepository_QueryEchos_CursorPagination(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e1", "one", false, 100)
	seedEcho(t, db, "e2", "two", false, 200)
	seedEcho(t, db, "e3", "three", false, 300)
	seedEcho(t, db, "e4", "four", false, 400)
	seedEcho(t, db, "e5", "five", false, 500)

	empty := ""
	first, total, err := repo.QueryEchos(
		commonModel.EchoQueryDto{PageSize: 2, Cursor: &empty, SortBy: "created_at", SortOrder: "desc"},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, int64(5), total)
	assert.Equal(t, []string{"e5", "e4"}, echoIDs(first))

	// A newer Echo arriving between pages must not disturb the continuation.
	seedEcho(t, db, "e6", "six", false, 600)

	next := echoModel.EncodeCursor(echoModel.Cursor{
		CreatedAt: first[len(first)-1].CreatedAt,
		ID:        first[len(first)-1].ID,
	})
	second, _, err := repo.QueryEchos(
		commonModel.EchoQueryDto{PageSize: 2, Cursor: &next, SortBy: "created_at", SortOrder: "desc"},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"e3", "e2"}, echoIDs(second))

	next = echoModel.EncodeCursor(echoModel.Cursor{
		CreatedAt: second[len(second)-1].CreatedAt,
		ID:        second[len(second)-1].ID,
	})
	third, _, err := repo.QueryEchos(
		commonModel.EchoQueryDto{PageSize: 2, Cursor: &next, SortBy: "created_at", SortOrder: "desc"},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"e1"}, echoIDs(third))
}

func TestEchoRepository_QueryEchos_CursorBreaksSameSecondTies(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e-a", "a", false, 200)
	seedEcho(t, db, "e-b", "b", false, 200)

	desc, _, err := repo.QueryEchos(
		commonModel.EchoQueryDto{PageSize: 10, SortBy: "created_at", SortOrder: "desc"},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"e-b", "e-a"}, echoIDs(desc))

	asc, _, err := repo.QueryEchos(
		commonModel.EchoQueryDto{PageSize: 10, SortBy: "created_at", SortOrder: "asc"},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"e-a", "e-b"}, echoIDs(asc))
}

func TestEchoRepository_QueryEchos_CursorSplitsSameSecondTie(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e-a", "a", false, 200)
	seedEcho(t, db, "e-b", "b", false, 200)
	seedEcho(t, db, "e-c", "c", false, 200)

	empty := ""
	first, total, err := repo.QueryEchos(
		commonModel.EchoQueryDto{PageSize: 2, Cursor: &empty, SortBy: "created_at", SortOrder: "desc"},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	assert.Equal(t, []string{"e-c", "e-b"}, echoIDs(first))

	// The page boundary lands inside the same-second group; the id tiebreaker
	// must resume at exactly the row after the cursor without skipping e-a.
	next := echoModel.EncodeCursor(echoModel.Cursor{
		CreatedAt: first[len(first)-1].CreatedAt,
		ID:        first[len(first)-1].ID,
	})
	second, _, err := repo.QueryEchos(
		commonModel.EchoQueryDto{PageSize: 2, Cursor: &next, SortBy: "created_at", SortOrder: "desc"},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"e-a"}, echoIDs(second))
}

func TestEchoRepository_QueryEchos_CursorPaginationAsc(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e1", "one", false, 100)
	seedEcho(t, db, "e2", "two", false, 200)
	seedEcho(t, db, "e3", "three", false, 300)

	empty := ""
	first, _, err := repo.QueryEchos(
		commonModel.EchoQueryDto{PageSize: 2, Cursor: &empty, SortBy: "created_at", SortOrder: "asc"},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"e1", "e2"}, echoIDs(first))

	next := echoModel.EncodeCursor(echoModel.Cursor{
		CreatedAt: first[len(first)-1].CreatedAt,
		ID:        first[len(first)-1].ID,
	})
	second, _, err := repo.QueryEchos(
		commonModel.EchoQueryDto{PageSize: 2, Cursor: &next, SortBy: "created_at", SortOrder: "asc"},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"e3"}, echoIDs(second))
}

func TestEchoRepository_QueryEchos_CursorWithTagFilter(t *testing.T) {
	repo, db := newEchoRepo(t)
	seedEcho(t, db, "e1", "one", false, 100)
	seedEcho(t, db, "e2", "two", false, 200)
	seedEcho(t, db, "e3", "three", false, 300)
	seedTag(t, db, "t1", "go")
	linkTag(t, db, "e1", "t1")
	linkTag(t, db, "e2", "t1")

	empty := ""
	first, total, err := repo.QueryEchos(
		commonModel.EchoQueryDto{
			PageSize:  1,
			TagIDs:    []string{"t1"},
			Cursor:    &empty,
			SortBy:    "created_at",
			SortOrder: "desc",
		},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
	assert.Equal(t, []string{"e2"}, echoIDs(first))

	next := echoModel.EncodeCursor(echoModel.Cursor{
		CreatedAt: first[0].CreatedAt,
		ID:        first[0].ID,
	})
	second, _, err := repo.QueryEchos(
		commonModel.EchoQueryDto{
			PageSize:  1,
			TagIDs:    []string{"t1"},
			Cursor:    &next,
			SortBy:    "created_at",
			SortOrder: "desc",
		},
		echoModel.PrivateScope{All: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"e1"}, echoIDs(second))
}

func TestEchoRepository_QueryEchos_RejectsInvalidCursor(t *testing.T) {
	repo, _ := newEchoRepo(t)
	invalid := "not-a-cursor"

	_, _, err := repo.QueryEchos(
		commonModel.EchoQueryDto{PageSize: 10, Cursor: &invalid},
		echoModel.PrivateScope{All: true})
	require.ErrorIs(t, err, echoModel.ErrInvalidCursor)
}
