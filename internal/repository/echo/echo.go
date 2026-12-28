// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package repository

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/lin-snow/ech0/internal/cache"
	commonModel "github.com/lin-snow/ech0/internal/model/common"
	model "github.com/lin-snow/ech0/internal/model/echo"
	fileModel "github.com/lin-snow/ech0/internal/model/file"
	echoService "github.com/lin-snow/ech0/internal/service/echo"
	"github.com/lin-snow/ech0/internal/transaction"
	timezoneUtil "github.com/lin-snow/ech0/internal/util/timezone"
	"gorm.io/gorm"
)

type EchoRepository struct {
	db    func() *gorm.DB
	cache *cache.Cache
}

var _ echoService.Repository = (*EchoRepository)(nil)

func NewEchoRepository(
	dbProvider func() *gorm.DB,
	cache *cache.Cache,
) *EchoRepository {
	return &EchoRepository{db: dbProvider, cache: cache}
}

func (echoRepository *EchoRepository) getDB(ctx context.Context) *gorm.DB {
	if tx, ok := transaction.TxFromContext(ctx); ok {
		return tx
	}
	return echoRepository.db()
}

func (echoRepository *EchoRepository) CreateEcho(ctx context.Context, echo *model.Echo) error {
	echo.Content = strings.TrimSpace(echo.Content)

	result := echoRepository.getDB(ctx).Create(echo)
	if result.Error != nil {
		return result.Error
	}

	return nil
}

func (echoRepository *EchoRepository) InvalidateEchoCaches(echoIDs ...string) {
	ClearEchoPageCache(echoRepository.cache)
	ClearTodayEchosCache(echoRepository.cache)
	ClearRSSCache(echoRepository.cache)
	for _, id := range echoIDs {
		echoRepository.cache.Delete(GetEchoByIDCacheKey(id))
	}
}

func (echoRepository *EchoRepository) GetEchosByPage(
	page, pageSize int,
	search string,
	scope model.PrivateScope,
) ([]model.Echo, int64) {
	cacheKey := GetEchoPageCacheKey(page, pageSize, search, scope)
	pageResult, err := echoRepository.cache.ReadThrough(
		cacheKey,
		1,
		func() (commonModel.PageQueryResult[[]model.Echo], error) {
			offset := (page - 1) * pageSize
			var echos []model.Echo
			var total int64

			query := applyPrivateScope(echoRepository.db().Model(&model.Echo{}), scope, "private")
			if search != "" {
				query = query.Where("content LIKE ?", "%"+search+"%")
			}

			if dbErr := query.Count(&total).
				Preload("EchoFiles", func(db *gorm.DB) *gorm.DB {
					return db.Order("echo_files.sort_order ASC")
				}).
				Preload("EchoFiles.File").
				Preload("Extension").
				Preload("Tags").
				Limit(pageSize).
				Offset(offset).
				Order("created_at DESC, id DESC").
				Find(&echos).Error; dbErr != nil {
				return commonModel.PageQueryResult[[]model.Echo]{}, dbErr
			}

			TrackEchoPageCacheKey(cacheKey)
			return commonModel.PageQueryResult[[]model.Echo]{
				Items: echos,
				Total: total,
			}, nil
		},
	)
	if err != nil {
		return []model.Echo{}, 0
	}
	return pageResult.Items, pageResult.Total
}

func (echoRepository *EchoRepository) GetEchosById(ctx context.Context, id string) (*model.Echo, error) {
	cacheKey := GetEchoByIDCacheKey(id)
	echo, err := echoRepository.cache.ReadThroughUnlessTx(
		ctx,
		cacheKey,
		1,
		func(ctx context.Context) (*model.Echo, error) {
			var row model.Echo
			result := echoRepository.getDB(ctx).
				Preload("EchoFiles", func(db *gorm.DB) *gorm.DB {
					return db.Order("echo_files.sort_order ASC")
				}).
				Preload("EchoFiles.File").
				Preload("Extension").
				Preload("Tags").
				Where("id = ?", id).
				First(&row)
			if result.Error != nil {
				return nil, result.Error
			}
			return &row, nil
		},
		func() (*model.Echo, error) {
			var row model.Echo
			result := echoRepository.db().
				Preload("EchoFiles", func(db *gorm.DB) *gorm.DB {
					return db.Order("echo_files.sort_order ASC")
				}).
				Preload("EchoFiles.File").
				Preload("Extension").
				Preload("Tags").
				Where("id = ?", id).
				First(&row)
			if result.Error != nil {
				return nil, result.Error
			}
			return &row, nil
		})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return echo, nil
}

func (echoRepository *EchoRepository) DeleteEchoById(ctx context.Context, id string) error {
	var echo model.Echo
	if err := echoRepository.getDB(ctx).Where("echo_id = ?", id).Delete(&fileModel.EchoFile{}).Error; err != nil {
		return err
	}

	if err := echoRepository.getDB(ctx).Where("echo_id = ?", id).Delete(&model.EchoExtension{}).Error; err != nil {
		return err
	}

	// Reactions reference the echo by id only; without this they would linger
	// as unreachable rows forever.
	if err := echoRepository.getDB(ctx).Where("echo_id = ?", id).Delete(&model.Reaction{}).Error; err != nil {
		return err
	}

	// The many2many join table has no foreign key to the echo, so remove its
	// rows explicitly or they would keep the tag looking used.
	if err := echoRepository.getDB(ctx).Where("echo_id = ?", id).Delete(&model.EchoTag{}).Error; err != nil {
		return err
	}

	result := echoRepository.getDB(ctx).Where("id = ?", id).Delete(&echo)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (echoRepository *EchoRepository) GetTodayEchos(scope model.PrivateScope, timezone string) []model.Echo {
	normalizedTimezone := timezoneUtil.NormalizeTimezone(timezone)

	cacheKey := GetTodayEchosCacheKey(scope, normalizedTimezone)
	todayEchos, err := echoRepository.cache.ReadThroughWithStore(
		cacheKey,
		func(echos []model.Echo) {
			loc := timezoneUtil.LoadLocationOrUTC(normalizedTimezone)
			nowUser := time.Now().UTC().In(loc)
			startOfDayUser := time.Date(nowUser.Year(), nowUser.Month(), nowUser.Day(), 0, 0, 0, 0, loc)
			endOfDayUser := startOfDayUser.Add(24 * time.Hour)
			ttl := time.Until(endOfDayUser)
			if ttl <= 0 {
				ttl = time.Minute
			}
			TrackTodayEchosCacheKey(cacheKey)
			echoRepository.cache.SetWithTTL(cacheKey, echos, 1, ttl)
		},
		func() ([]model.Echo, error) {
			var echos []model.Echo

			loc := timezoneUtil.LoadLocationOrUTC(normalizedTimezone)
			nowUser := time.Now().UTC().In(loc)
			startOfDayUser := time.Date(nowUser.Year(), nowUser.Month(), nowUser.Day(), 0, 0, 0, 0, loc)
			endOfDayUser := startOfDayUser.Add(24 * time.Hour)
			startOfDayUTC := startOfDayUser.UTC().Unix()
			endOfDayUTC := endOfDayUser.UTC().Unix()

			query := applyPrivateScope(echoRepository.db().Model(&model.Echo{}), scope, "private")
			query = query.Where("created_at >= ? AND created_at < ?", startOfDayUTC, endOfDayUTC)
			if err := query.
				Preload("EchoFiles", func(db *gorm.DB) *gorm.DB {
					return db.Order("echo_files.sort_order ASC")
				}).
				Preload("EchoFiles.File").
				Preload("Extension").
				Preload("Tags").
				Order("created_at DESC").
				Find(&echos).Error; err != nil {
				return nil, err
			}

			return echos, nil
		})
	if err != nil {
		return []model.Echo{}
	}
	return todayEchos
}

func (echoRepository *EchoRepository) UpdateEcho(ctx context.Context, echo *model.Echo) error {
	if err := echoRepository.getDB(ctx).Where("echo_id = ?", echo.ID).Delete(&fileModel.EchoFile{}).Error; err != nil {
		return err
	}

	updates := map[string]any{
		"content": echo.Content,
		"private": echo.Private,
		"layout":  echo.Layout,
	}
	if echo.CreatedAt != 0 {
		updates["created_at"] = echo.CreatedAt
	}
	if err := echoRepository.getDB(ctx).Model(&model.Echo{}).
		Where("id = ?", echo.ID).
		Updates(updates).Error; err != nil {
		return err
	}

	if err := echoRepository.getDB(ctx).Where("echo_id = ?", echo.ID).Delete(&model.EchoExtension{}).Error; err != nil {
		return err
	}
	if echo.Extension != nil {
		echo.Extension.EchoID = echo.ID
		if err := echoRepository.getDB(ctx).Create(echo.Extension).Error; err != nil {
			return err
		}
	}

	if len(echo.EchoFiles) > 0 {
		var echoFiles []fileModel.EchoFile
		for _, ef := range echo.EchoFiles {
			ef.EchoID = echo.ID
			echoFiles = append(echoFiles, ef)
		}
		if err := echoRepository.getDB(ctx).Create(&echoFiles).Error; err != nil {
			return err
		}
	}

	if err := echoRepository.getDB(ctx).Model(echo).Association("Tags").Replace(echo.Tags); err != nil {
		return err
	}

	return nil
}

func (echoRepository *EchoRepository) GetAllTags() ([]model.Tag, error) {
	var tags []model.Tag
	result := echoRepository.db().Order("usage_count DESC, created_at DESC").Find(&tags)
	if result.Error != nil {
		return nil, result.Error
	}
	return tags, nil
}

func (echoRepository *EchoRepository) DeleteTagById(ctx context.Context, id string) error {
	var tag model.Tag

	if err := echoRepository.getDB(ctx).Where("tag_id = ?", id).Delete(&model.EchoTag{}).Error; err != nil {
		return err
	}

	result := echoRepository.getDB(ctx).Where("id = ?", id).Delete(&tag)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (echoRepository *EchoRepository) GetTagByName(name string) (*model.Tag, error) {
	var tag model.Tag
	result := echoRepository.db().Where("name = ?", name).First(&tag)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, result.Error
	}
	return &tag, nil
}

func (echoRepository *EchoRepository) GetTagsByNames(ctx context.Context, names []string) ([]*model.Tag, error) {
	var tags []*model.Tag
	result := echoRepository.getDB(ctx).Where("name IN ?", names).Find(&tags)
	if result.Error != nil {
		return nil, result.Error
	}
	return tags, nil
}

func (echoRepository *EchoRepository) CreateTag(ctx context.Context, tag *model.Tag) error {
	tag.Name = strings.TrimSpace(tag.Name)
	if tag.Name == "" {
		return errors.New("标签名称不能为空")
	}

	result := echoRepository.getDB(ctx).Create(tag)
	if result.Error != nil {
		return result.Error
	}

	return nil
}

func (echoRepository *EchoRepository) IncrementTagUsageCount(
	ctx context.Context,
	tagID string,
) error {
	return echoRepository.getDB(ctx).Model(&model.Tag{}).
		Where("id = ?", tagID).
		UpdateColumn("usage_count", gorm.Expr("usage_count + ?", 1)).Error
}

// RecountTagUsage makes usage_count match the number of echoes linked to each
// tag. An edit replaces the join rows, so an increment alone cannot keep the
// count correct.
func (echoRepository *EchoRepository) RecountTagUsage(ctx context.Context, tagIDs []string) error {
	if len(tagIDs) == 0 {
		return nil
	}
	return echoRepository.getDB(ctx).Exec(
		"UPDATE tags SET usage_count = (SELECT COUNT(*) FROM echo_tags WHERE echo_tags.tag_id = tags.id) WHERE id IN ?",
		tagIDs,
	).Error
}

func (echoRepository *EchoRepository) QueryEchos(
	queryDto commonModel.EchoQueryDto,
	scope model.PrivateScope,
) ([]model.Echo, int64, error) {
	var (
		echos []model.Echo
		total int64
	)

	hasTagFilter := len(queryDto.TagIDs) > 0

	sortColumn := "echos.created_at"
	if queryDto.SortBy == "reactions" {
		sortColumn = "COALESCE(reaction_stats.total, 0)"
	}
	sortDir := "DESC"
	if queryDto.SortOrder == "asc" {
		sortDir = "ASC"
	}
	// The id tiebreaker makes the order total: several Echoes can share the
	// same created_at second, and keyset pagination needs a stable boundary.
	orderClause := sortColumn + " " + sortDir + ", echos.id " + sortDir

	applyCursor := func(db *gorm.DB) *gorm.DB { return db }
	if queryDto.Cursor != nil && *queryDto.Cursor != "" {
		cursor, err := model.DecodeCursor(*queryDto.Cursor)
		if err != nil {
			return nil, 0, err
		}
		if sortDir == "ASC" {
			applyCursor = func(db *gorm.DB) *gorm.DB {
				return db.Where(
					"(echos.created_at > ? OR (echos.created_at = ? AND echos.id > ?))",
					cursor.CreatedAt, cursor.CreatedAt, cursor.ID,
				)
			}
		} else {
			applyCursor = func(db *gorm.DB) *gorm.DB {
				return db.Where(
					"(echos.created_at < ? OR (echos.created_at = ? AND echos.id < ?))",
					cursor.CreatedAt, cursor.CreatedAt, cursor.ID,
				)
			}
		}
	}

	// Reaction totals are derived, so ordering by them needs the aggregate
	// joined in. The join is added only when it is actually used.
	withReactionStats := func(db *gorm.DB) *gorm.DB {
		if queryDto.SortBy != "reactions" {
			return db
		}
		return db.Joins("LEFT JOIN (SELECT echo_id, COUNT(*) AS total FROM echo_reactions GROUP BY echo_id) reaction_stats ON reaction_stats.echo_id = echos.id")
	}

	applyFilters := func(db *gorm.DB) *gorm.DB {
		if hasTagFilter {
			db = db.Joins("JOIN echo_tags ON echo_tags.echo_id = echos.id").
				Where("echo_tags.tag_id IN ?", queryDto.TagIDs)
			if queryDto.MatchAllTags {
				tagIDs := slices.Compact(slices.Sorted(slices.Values(queryDto.TagIDs)))
				db = db.Where(
					"(SELECT COUNT(DISTINCT all_tags.tag_id) FROM echo_tags all_tags WHERE all_tags.echo_id = echos.id AND all_tags.tag_id IN ?) = ?",
					tagIDs, len(tagIDs),
				)
			}
		}
		if scope.All {
			if queryDto.Private != nil {
				db = db.Where("echos.private = ?", *queryDto.Private)
			}
		} else if !scope.Authenticated {
			db = db.Where("echos.private = ?", false)
		} else if queryDto.Private != nil {
			db = db.Where("echos.private = ?", *queryDto.Private)
		}
		if queryDto.UserID != "" {
			db = db.Where("echos.user_id = ?", queryDto.UserID)
		}
		if queryDto.Search != "" {
			db = db.Where("echos.content LIKE ?", "%"+queryDto.Search+"%")
		}
		if queryDto.DateFrom > 0 {
			db = db.Where("echos.created_at >= ?", queryDto.DateFrom)
		}
		if queryDto.DateTo > 0 {
			db = db.Where("echos.created_at <= ?", queryDto.DateTo)
		}
		return db
	}

	countQuery := applyFilters(echoRepository.db().Model(&model.Echo{}))
	if hasTagFilter {
		if err := countQuery.Distinct("echos.id").Count(&total).Error; err != nil {
			return nil, 0, err
		}
	} else {
		if err := countQuery.Count(&total).Error; err != nil {
			return nil, 0, err
		}
	}

	offset := (queryDto.Page - 1) * queryDto.PageSize
	if queryDto.Cursor != nil {
		offset = 0
	}

	if hasTagFilter {
		var echoIDs []string
		idsQuery := applyCursor(withReactionStats(applyFilters(echoRepository.db().Model(&model.Echo{}))))
		if err := idsQuery.
			Distinct("echos.id").
			Order(orderClause).
			Limit(queryDto.PageSize).
			Offset(offset).
			Pluck("echos.id", &echoIDs).Error; err != nil {
			return nil, 0, err
		}
		if len(echoIDs) == 0 {
			return []model.Echo{}, total, nil
		}
		if err := withReactionStats(echoRepository.db().Model(&model.Echo{})).
			Where("echos.id IN ?", echoIDs).
			Preload("EchoFiles", func(db *gorm.DB) *gorm.DB {
				return db.Order("echo_files.sort_order ASC")
			}).
			Preload("EchoFiles.File").
			Preload("Extension").
			Preload("Tags").
			Order(orderClause).
			Find(&echos).Error; err != nil {
			return nil, 0, err
		}
	} else {
		query := applyCursor(withReactionStats(applyFilters(echoRepository.db().Model(&model.Echo{}))))
		if err := query.
			Preload("EchoFiles", func(db *gorm.DB) *gorm.DB {
				return db.Order("echo_files.sort_order ASC")
			}).
			Preload("EchoFiles.File").
			Preload("Extension").
			Preload("Tags").
			Limit(queryDto.PageSize).
			Offset(offset).
			Order(orderClause).
			Find(&echos).Error; err != nil {
			return nil, 0, err
		}
	}

	return echos, total, nil
}

func (echoRepository *EchoRepository) GetEchosByTagId(
	tagId string,
	page, pageSize int,
	search string,
	scope model.PrivateScope,
) ([]model.Echo, int64, error) {
	var (
		echos []model.Echo
		total int64
	)

	applyFilters := func(db *gorm.DB) *gorm.DB {
		db = db.Joins("JOIN echo_tags ON echo_tags.echo_id = echos.id").
			Where("echo_tags.tag_id = ?", tagId)

		db = applyPrivateScope(db, scope, "echos.private")

		if search != "" {
			db = db.Where("echos.content LIKE ?", "%"+search+"%")
		}

		return db
	}

	countQuery := applyFilters(echoRepository.db().Model(&model.Echo{}))

	if err := countQuery.Distinct("echos.id").Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize

	var echoIDs []string
	idsQuery := applyFilters(echoRepository.db().Model(&model.Echo{}))
	if err := idsQuery.
		Distinct("echos.id").
		Order("echos.created_at DESC").
		Limit(pageSize).
		Offset(offset).
		Pluck("echos.id", &echoIDs).Error; err != nil {
		return nil, 0, err
	}

	if len(echoIDs) == 0 {
		return []model.Echo{}, total, nil
	}

	if err := echoRepository.db().
		Where("id IN ?", echoIDs).
		Preload("EchoFiles", func(db *gorm.DB) *gorm.DB {
			return db.Order("echo_files.sort_order ASC")
		}).
		Preload("EchoFiles.File").
		Preload("Extension").
		Preload("Tags").
		Order("created_at DESC").
		Find(&echos).Error; err != nil {
		return nil, 0, err
	}

	return echos, total, nil
}

func (echoRepository *EchoRepository) GetHotEchos(limit int, scope model.PrivateScope) ([]model.Echo, error) {
	if limit <= 0 {
		limit = 5
	}
	if limit > 20 {
		limit = 20
	}

	const recentPool = 10

	recentQuery := applyPrivateScope(
		echoRepository.db().Model(&model.Echo{}).Select("id").Order("created_at DESC").Limit(recentPool),
		scope, "private",
	)

	type hotRow struct {
		ID string
	}

	hotQuery := echoRepository.db().Table("(?) AS recent", recentQuery).
		Select("recent.id, COALESCE(reaction_stats.total, 0) + COUNT(comments.id) * 2 AS hot_score").
		Joins("JOIN echos ON echos.id = recent.id").
		Joins("LEFT JOIN (SELECT echo_id, COUNT(*) AS total FROM echo_reactions GROUP BY echo_id) reaction_stats ON reaction_stats.echo_id = recent.id").
		Joins("LEFT JOIN comments ON comments.echo_id = recent.id AND comments.status = 'approved'").
		Group("recent.id").
		Order("hot_score DESC").
		Limit(limit)

	var rows []hotRow
	if err := hotQuery.Find(&rows).Error; err != nil {
		return nil, err
	}

	if len(rows) == 0 {
		return []model.Echo{}, nil
	}

	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}

	var echos []model.Echo
	if err := echoRepository.db().
		Where("id IN ?", ids).
		Preload("EchoFiles", func(db *gorm.DB) *gorm.DB {
			return db.Order("echo_files.sort_order ASC")
		}).
		Preload("EchoFiles.File").
		Preload("Extension").
		Preload("Tags").
		Find(&echos).Error; err != nil {
		return nil, err
	}

	idOrder := make(map[string]int, len(ids))
	for i, id := range ids {
		idOrder[id] = i
	}
	sorted := make([]model.Echo, len(echos))
	for _, e := range echos {
		sorted[idOrder[e.ID]] = e
	}

	return sorted, nil
}

func (echoRepository *EchoRepository) GetRandomEcho(scope model.PrivateScope) (*model.Echo, error) {
	randomExpr := "RANDOM()"
	if echoRepository.db().Name() == "mysql" {
		randomExpr = "RAND()"
	}

	query := applyPrivateScope(echoRepository.db().Model(&model.Echo{}), scope, "private")

	var echos []model.Echo
	if err := query.
		Preload("EchoFiles", func(db *gorm.DB) *gorm.DB {
			return db.Order("echo_files.sort_order ASC")
		}).
		Preload("EchoFiles.File").
		Preload("Extension").
		Preload("Tags").
		Order(randomExpr).
		Limit(1).
		Find(&echos).Error; err != nil {
		return nil, err
	}

	if len(echos) == 0 {
		return nil, nil
	}
	return &echos[0], nil
}

func (echoRepository *EchoRepository) GetOnThisDayEchos(scope model.PrivateScope, timezone string) []model.Echo {
	loc := timezoneUtil.LoadLocationOrUTC(timezoneUtil.NormalizeTimezone(timezone))
	now := time.Now().In(loc)
	month, day, currentYear := now.Month(), now.Day(), now.Year()

	minQuery := applyPrivateScope(echoRepository.db().Model(&model.Echo{}), scope, "private")
	var minTs int64
	if err := minQuery.Select("MIN(created_at)").Scan(&minTs).Error; err != nil || minTs == 0 {
		return []model.Echo{}
	}
	earliestYear := time.Unix(minTs, 0).In(loc).Year()

	unixRanges := onThisDayUnixRanges(earliestYear, currentYear, month, day, loc)
	if len(unixRanges) == 0 {
		return []model.Echo{}
	}

	conds := make([]string, 0, len(unixRanges))
	args := make([]any, 0, len(unixRanges)*2+1)
	for _, r := range unixRanges {
		conds = append(conds, "(created_at >= ? AND created_at < ?)")
		args = append(args, r[0], r[1])
	}

	where := "(" + strings.Join(conds, " OR ") + ")"
	switch {
	case scope.All:
	case !scope.Authenticated:
		where += " AND private = ?"
		args = append(args, false)
	}

	var echos []model.Echo
	if err := echoRepository.db().
		Where(where, args...).
		Preload("EchoFiles", func(db *gorm.DB) *gorm.DB {
			return db.Order("echo_files.sort_order ASC")
		}).
		Preload("EchoFiles.File").
		Preload("Extension").
		Preload("Tags").
		Order("created_at DESC").
		Find(&echos).Error; err != nil {
		return []model.Echo{}
	}
	return echos
}

func onThisDayUnixRanges(earliestYear, currentYear int, month time.Month, day int, loc *time.Location) [][2]int64 {
	var ranges [][2]int64
	for y := earliestYear; y < currentYear; y++ {
		start := time.Date(y, month, day, 0, 0, 0, 0, loc)
		if start.Month() != month || start.Day() != day {
			continue
		}
		end := start.AddDate(0, 0, 1)
		ranges = append(ranges, [2]int64{start.Unix(), end.Unix()})
	}
	return ranges
}

// applyPrivateScope narrows a listing to rows the caller may read. Trusted
// internal aggregates see everything; anonymous callers see only public rows;
// signed-in members see the full timeline, private rows included. The column
// is spelled out because callers mix bare and qualified queries.
func applyPrivateScope(db *gorm.DB, scope model.PrivateScope, privateColumn string) *gorm.DB {
	switch {
	case scope.All:
		return db
	case !scope.Authenticated:
		return db.Where(privateColumn+" = ?", false)
	default:
		return db
	}
}
