// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2025-2026 lin-snow

package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lin-snow/ech0/internal/kvstore"
	commonModel "github.com/lin-snow/ech0/internal/model/common"
	model "github.com/lin-snow/ech0/internal/model/connect"
	echoModel "github.com/lin-snow/ech0/internal/model/echo"
	fileModel "github.com/lin-snow/ech0/internal/model/file"
	coreSetting "github.com/lin-snow/ech0/internal/setting"
	"github.com/lin-snow/ech0/internal/transaction"
	urlUtil "github.com/lin-snow/ech0/internal/util/url"
	versionPkg "github.com/lin-snow/ech0/internal/version"
	"github.com/lin-snow/ech0/pkg/egress"
	logUtil "github.com/lin-snow/ech0/pkg/log"
	"github.com/lin-snow/ech0/pkg/viewer"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

const (
	connectsInfoCacheTTL        = 30 * time.Minute
	connectFanoutMaxConcurrency = 8
	connectsInfoSingleflightKey = "connects_info"
	siteMetricsTimezone         = "UTC"
	healthProbeTimeout          = 5 * time.Second
	healthOverallTimeout        = 30 * time.Second
	connectRetryBaseDelay       = 1 * time.Second
	v1FeedDefaultPageSize       = 20
	v1FeedMaxPageSize           = 50
)

type ConnectService struct {
	transactor        transaction.Transactor
	connectRepository Repository
	echoRepository    EchoRepository
	commonService     CommonService
	durableKV         kvstore.Store

	connectsInfoCacheMu      sync.RWMutex
	connectsInfoCache        []model.Connect
	connectsInfoCacheExpires time.Time
	connectsInfoCacheValid   bool
	connectsInfoFetcher      singleflight.Group

	peerFetcher       func(peerConnectURL string, requestTimeout time.Duration) (model.Connect, error)
	customPeerFetcher bool

	retryBaseDelay time.Duration
}

func NewConnectService(
	tx transaction.Transactor,
	connectRepository Repository,
	echoRepository EchoRepository,
	commonService CommonService,
	durableKV kvstore.Store,
) *ConnectService {
	return &ConnectService{
		transactor:        tx,
		connectRepository: connectRepository,
		echoRepository:    echoRepository,
		commonService:     commonService,
		durableKV:         durableKV,
		peerFetcher:       fetchPeerConnectInfo,
		retryBaseDelay:    connectRetryBaseDelay,
	}
}

func (connectService *ConnectService) WithPeerFetcher(
	f func(peerConnectURL string, requestTimeout time.Duration) (model.Connect, error),
) *ConnectService {
	connectService.peerFetcher = f
	connectService.customPeerFetcher = true
	return connectService
}

func (connectService *ConnectService) WithRetryBaseDelay(d time.Duration) *ConnectService {
	connectService.retryBaseDelay = d
	return connectService
}

func (connectService *ConnectService) AddConnect(ctx context.Context, connected model.Connected) error {
	userid := viewer.MustFromContext(ctx).UserID()

	// Validate authorization and target URL before any network call or DB write tx.
	user, err := connectService.commonService.CommonGetUserByUserId(ctx, userid)
	if err != nil {
		return err
	}
	if !user.IsAdmin {
		return errors.New(commonModel.NO_PERMISSION_DENIED)
	}
	if connected.ConnectURL == "" {
		return errors.New(commonModel.INVALID_CONNECTION_URL)
	}
	connected.ConnectURL = urlUtil.TrimURL(connected.ConnectURL)
	if err := egress.Validate(connected.ConnectURL + connectLegacyPath); err != nil {
		return errors.New(commonModel.INVALID_CONNECTION_URL)
	}

	// Probe outside the DB write transaction so SQLite locks are never held
	// across outbound HTTP I/O.
	now := time.Now().Unix()
	connected.LastProbeAt = &now
	if info, probeErr := connectService.peerFetcher(connected.ConnectURL, healthProbeTimeout); probeErr == nil {
		connected.Protocol = info.Protocol
		connected.EndpointID = strings.TrimSpace(info.EndpointID)
		connected.Status = model.StatusOK
		connected.LastError = ""
	} else {
		connected.Status = model.StatusUnknown
		connected.LastError = shortConnectError(probeErr.Error())
	}

	if err := connectService.transactor.Run(ctx, func(txCtx context.Context) error {
		// v1 identity rules: endpoint_id is the stable identity; url is only a locator.
		if connected.EndpointID != "" {
			if existing, err := connectService.connectRepository.GetConnectByEndpointID(txCtx, connected.EndpointID); err == nil && existing != nil {
				if existing.ConnectURL != connected.ConnectURL {
					if other, urlErr := connectService.connectRepository.GetConnectByURL(txCtx, connected.ConnectURL); urlErr == nil && other != nil && other.ID != existing.ID {
						return errors.New(commonModel.CONNECT_HAS_EXISTS)
					} else if urlErr != nil && !errors.Is(urlErr, gorm.ErrRecordNotFound) {
						return urlErr
					}
				}
				existing.ConnectURL = connected.ConnectURL
				existing.Protocol = connected.Protocol
				existing.Status = connected.Status
				existing.LastError = connected.LastError
				existing.LastProbeAt = connected.LastProbeAt
				return connectService.connectRepository.UpdateConnect(txCtx, existing)
			} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}

			if existing, err := connectService.connectRepository.GetConnectByURL(txCtx, connected.ConnectURL); err == nil && existing != nil {
				if existing.EndpointID != "" && existing.EndpointID != connected.EndpointID {
					existing.Status = model.StatusIdentityChanged
					existing.LastError = "a different endpoint_id now answers at this url"
					existing.LastProbeAt = connected.LastProbeAt
					_ = connectService.connectRepository.UpdateConnect(txCtx, existing)
					return ErrIdentityChanged
				}
				existing.EndpointID = connected.EndpointID
				existing.Protocol = connected.Protocol
				existing.Status = connected.Status
				existing.LastError = connected.LastError
				existing.LastProbeAt = connected.LastProbeAt
				return connectService.connectRepository.UpdateConnect(txCtx, existing)
			} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}

			return connectService.connectRepository.CreateConnect(txCtx, &connected)
		}

		connectedList, err := connectService.connectRepository.GetAllConnects(txCtx)
		if err != nil {
			return err
		}

		for _, conn := range connectedList {
			if conn.ConnectURL == connected.ConnectURL {
				return errors.New(commonModel.CONNECT_HAS_EXISTS)
			}
		}

		if err := connectService.connectRepository.CreateConnect(txCtx, &connected); err != nil {
			return err
		}

		return nil
	}); err != nil {
		return err
	}

	connectService.invalidateConnectsInfoCache()
	return nil
}

func (connectService *ConnectService) DeleteConnect(ctx context.Context, id string) error {
	userid := viewer.MustFromContext(ctx).UserID()
	if err := connectService.transactor.Run(ctx, func(txCtx context.Context) error {
		user, err := connectService.commonService.CommonGetUserByUserId(txCtx, userid)
		if err != nil {
			return err
		}

		if !user.IsAdmin {
			return errors.New(commonModel.NO_PERMISSION_DENIED)
		}

		if err := connectService.connectRepository.DeleteConnect(txCtx, id); err != nil {
			return err
		}

		return nil
	}); err != nil {
		return err
	}

	connectService.invalidateConnectsInfoCache()
	return nil
}

func (connectService *ConnectService) GetConnect() (model.Connect, error) {
	var connect model.Connect

	setting, err := coreSetting.System.Get(context.Background(), connectService.durableKV)
	if err != nil {
		return connect, err
	}

	admin, err := connectService.commonService.GetPrimaryAdmin()
	if err != nil {
		return connect, err
	}

	todayEchos := connectService.echoRepository.GetTodayEchos(echoModel.PrivateScope{}, siteMetricsTimezone)
	_, totalEchos := connectService.echoRepository.GetEchosByPage(1, 1, "", echoModel.PrivateScope{})

	connect.ServerName = setting.ServerName
	connect.ServerURL = setting.ServerURL
	connect.TotalEchos = int(totalEchos)
	connect.TodayEchos = len(todayEchos)
	connect.SysUsername = admin.Username
	connect.Version = versionPkg.Version
	connect.Protocol = model.ProtocolV1
	if ep, err := connectService.durableKV.Get(context.Background(), commonModel.InstanceEndpointIDKey); err == nil {
		connect.EndpointID = strings.TrimSpace(ep)
	}
	connect.Locale = setting.DefaultLocale

	connect.Logo = resolveServerLogoURL(setting.ServerURL, setting.ServerLogo)

	return connect, nil
}

// GetConnectProfile returns the bare ech0-connect/1 identity payload consumed
// by commercial Ech0 and v1-aware open-source peers.
func (connectService *ConnectService) GetConnectProfile(ctx context.Context) (model.PeerProfileV1, error) {
	endpointID, err := connectService.durableKV.Get(ctx, commonModel.InstanceEndpointIDKey)
	if errors.Is(err, kvstore.ErrNotFound) || strings.TrimSpace(endpointID) == "" {
		return model.PeerProfileV1{}, ErrConnectProfileNotReady
	}
	if err != nil {
		return model.PeerProfileV1{}, err
	}

	setting, err := coreSetting.System.Get(ctx, connectService.durableKV)
	if err != nil {
		return model.PeerProfileV1{}, err
	}

	base := urlUtil.TrimURL(setting.ServerURL)
	if base == "" {
		return model.PeerProfileV1{}, ErrConnectServerURLMissing
	}

	return model.PeerProfileV1{
		Protocol:    model.ProtocolV1,
		EndpointID:  strings.TrimSpace(endpointID),
		URL:         base,
		Name:        setting.ServerName,
		Title:       setting.SiteTitle,
		Description: "",
		LogoURL:     resolveServerLogoURL(base, setting.ServerLogo),
		Version:     versionPkg.Version,
		Locale:      setting.DefaultLocale,
	}, nil
}

// ListPublicEchoesV1 serves the anonymous public timeline in protojson-compatible
// ech0.api.v1.ListEchoesResponse shape so commercial Ech0 can aggregate it.
func (connectService *ConnectService) ListPublicEchoesV1(
	ctx context.Context,
	pageSize int,
	pageToken string,
) (model.V1ListEchoesResponse, error) {
	_ = ctx
	if pageSize < 0 {
		return model.V1ListEchoesResponse{}, ErrInvalidFeedParam
	}
	if pageSize == 0 {
		pageSize = v1FeedDefaultPageSize
	}
	if pageSize > v1FeedMaxPageSize {
		pageSize = v1FeedMaxPageSize
	}

	isPrivate := false
	cursor := pageToken
	query := commonModel.EchoQueryDto{
		PageSize:  pageSize + 1,
		SortBy:    "created_at",
		SortOrder: "desc",
		Private:   &isPrivate,
		Cursor:    &cursor,
	}

	echos, _, err := connectService.echoRepository.QueryEchos(query, echoModel.PrivateScope{})
	if err != nil {
		if errors.Is(err, echoModel.ErrInvalidCursor) {
			return model.V1ListEchoesResponse{}, ErrInvalidFeedParam
		}
		return model.V1ListEchoesResponse{}, err
	}

	hasMore := len(echos) > pageSize
	if hasMore {
		echos = echos[:pageSize]
	}

	out := model.V1ListEchoesResponse{
		Echoes: make([]model.V1Echo, 0, len(echos)),
	}
	for _, e := range echos {
		if e.Private {
			continue
		}
		ts := time.Unix(e.CreatedAt, 0).UTC().Format(time.RFC3339)
		tags := make([]model.V1TagRef, 0, len(e.Tags))
		for _, t := range e.Tags {
			tags = append(tags, model.V1TagRef{
				ID:    t.ID,
				Label: t.Name,
			})
		}
		attachments := mapEchoFilesToV1Attachments(e.EchoFiles)
		out.Echoes = append(out.Echoes, model.V1Echo{
			ID:             e.ID,
			AuthorUsername: e.Username,
			Content:        e.Content,
			Layout:         e.Layout,
			Visibility:     "public",
			Attachments:    attachments,
			Tags:           tags,
			CreateTime:     ts,
			UpdateTime:     ts,
		})
	}

	if hasMore && len(echos) > 0 {
		last := echos[len(echos)-1]
		out.NextPageToken = echoModel.EncodeCursor(echoModel.Cursor{
			CreatedAt: last.CreatedAt,
			ID:        last.ID,
		})
	}

	return out, nil
}

// ResolvePublicFileRedirectURL returns a validated redirect target for
// GET /files/:id/content only when the file is a managed (non-external) asset
// attached to at least one public Echo.
func (connectService *ConnectService) ResolvePublicFileRedirectURL(ctx context.Context, fileID string) (string, error) {
	fileID = strings.TrimSpace(fileID)
	if !isSafeFileID(fileID) {
		return "", ErrPublicFileNotFound
	}
	f, err := connectService.connectRepository.GetPublicEchoFileByID(ctx, fileID)
	if errors.Is(err, gorm.ErrRecordNotFound) || f == nil {
		return "", ErrPublicFileNotFound
	}
	if err != nil {
		return "", err
	}
	if f.StorageType == "external" {
		return "", ErrPublicFileNotFound
	}
	target := validatePublicFileRedirectTarget(f.URL)
	if target == "" {
		return "", ErrPublicFileNotFound
	}
	return target, nil
}

func isSafeFileID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for i := range len(id) {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func hasControlOrBackslash(s string) bool {
	for i := range len(s) {
		c := s[i]
		if c < 0x20 || c == 0x7f || c == '\\' {
			return true
		}
	}
	return false
}

func validatePublicFileRedirectTarget(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > maxLogoURLLen || hasControlOrBackslash(trimmed) {
		return ""
	}
	if strings.HasPrefix(trimmed, "/") {
		if strings.HasPrefix(trimmed, "//") {
			return ""
		}
		u, err := url.Parse(trimmed)
		if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil {
			return ""
		}
		cleaned := path.Clean(u.Path)
		if !strings.HasPrefix(cleaned, "/api/files/") {
			return ""
		}
		return u.String()
	}
	if err := egress.Validate(trimmed); err != nil {
		return ""
	}
	return trimmed
}

func mapEchoFilesToV1Attachments(echoFiles []fileModel.EchoFile) []model.V1Attachment {
	if len(echoFiles) == 0 {
		return nil
	}
	out := make([]model.V1Attachment, 0, len(echoFiles))
	for i, ef := range echoFiles {
		f := ef.File
		if f.ID == "" {
			continue
		}
		externalURL := ""
		if f.StorageType == "external" {
			externalURL = strings.TrimSpace(f.URL)
		}
		var meta *model.V1FileMeta
		switch strings.ToLower(strings.TrimSpace(f.Category)) {
		case "image":
			meta = &model.V1FileMeta{Image: &model.V1ImageMeta{Width: f.Width, Height: f.Height}}
		case "video":
			meta = &model.V1FileMeta{Video: &model.V1VideoMeta{Width: f.Width, Height: f.Height}}
		case "audio":
			meta = &model.V1FileMeta{Audio: &model.V1AudioMeta{}}
		default:
			meta = &model.V1FileMeta{Document: &model.V1DocumentMeta{}}
		}
		ts := ""
		if f.CreatedAt > 0 {
			ts = time.Unix(f.CreatedAt, 0).UTC().Format(time.RFC3339)
		}
		sizeBytes := ""
		if f.Size > 0 {
			sizeBytes = strconv.FormatInt(f.Size, 10)
		}
		pos := ef.SortOrder
		if pos == 0 {
			pos = i
		}
		out = append(out, model.V1Attachment{
			Position: pos,
			File: model.V1File{
				ID:          f.ID,
				Status:      "active",
				Label:       f.Name,
				MimeType:    f.ContentType,
				SizeBytes:   sizeBytes,
				ExternalURL: externalURL,
				Meta:        meta,
				CreateTime:  ts,
				UpdateTime:  ts,
			},
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func resolveServerLogoURL(serverURL, serverLogo string) string {
	trimmedServerURL := strings.TrimRight(strings.TrimSpace(serverURL), "/")
	logoPath := strings.TrimSpace(serverLogo)

	if logoPath == "" || logoPath == "Ech0.svg" || logoPath == "/Ech0.svg" {
		if trimmedServerURL == "" {
			return ""
		}
		return fmt.Sprintf("%s/Ech0.svg", trimmedServerURL)
	}
	if strings.HasPrefix(logoPath, "http://") || strings.HasPrefix(logoPath, "https://") {
		return logoPath
	}
	if trimmedServerURL == "" {
		return ""
	}
	if strings.HasPrefix(logoPath, "/") {
		return fmt.Sprintf("%s%s", trimmedServerURL, logoPath)
	}
	return fmt.Sprintf("%s/%s", trimmedServerURL, logoPath)
}

func shortConnectError(msg string) string {
	msg = strings.TrimSpace(msg)
	runes := []rune(msg)
	if len(runes) > 200 {
		return string(runes[:200])
	}
	return msg
}

func (connectService *ConnectService) GetConnectsInfo() ([]model.Connect, error) {
	if cached, ok := connectService.getCachedConnectsInfo(); ok {
		return cached, nil
	}

	result, err, _ := connectService.connectsInfoFetcher.Do(connectsInfoSingleflightKey, func() (any, error) {
		if cached, ok := connectService.getCachedConnectsInfo(); ok {
			return cached, nil
		}

		connectList, fetchErr := connectService.fetchConnectsInfo()
		if fetchErr != nil {
			return nil, fetchErr
		}

		connectService.setCachedConnectsInfo(connectList)
		return cloneConnects(connectList), nil
	})
	if err != nil {
		return nil, err
	}

	connects, ok := result.([]model.Connect)
	if !ok {
		return nil, fmt.Errorf("invalid cache result type")
	}

	return cloneConnects(connects), nil
}

func (connectService *ConnectService) fetchPeerForRecord(conn model.Connected, timeout time.Duration) (model.Connect, error) {
	if connectService.customPeerFetcher {
		return connectService.peerFetcher(conn.ConnectURL, timeout)
	}
	return fetchPeerByProtocol(conn.Protocol, conn.ConnectURL, timeout)
}

func (connectService *ConnectService) fetchConnectsInfo() ([]model.Connect, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	connects, err := connectService.connectRepository.GetAllConnects(context.Background())
	if err != nil {
		return nil, err
	}

	if len(connects) == 0 {
		return []model.Connect{}, nil
	}

	var connectList []model.Connect
	connectList = make([]model.Connect, 0, len(connects))

	var wg sync.WaitGroup
	connectChan := make(chan model.Connect, len(connects))
	semaphore := make(chan struct{}, connectFanoutMaxConcurrency)

	seenURLs := make(map[string]struct{})
	var seenMutex sync.Mutex

	const maxRetries = 3
	baseDelay := connectService.retryBaseDelay
	const requestTimeout = 3 * time.Second

	for _, conn := range connects {
		wg.Add(1)
		go func(conn model.Connected) {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-semaphore }()

			var lastErr error
			for attempt := range maxRetries {
				select {
				case <-ctx.Done():
					logUtil.GetLogger().
						Info(
							"fetch connection info cancelled",
							slog.String("module", "connect"),
							slog.String("connect_url", conn.ConnectURL),
							logUtil.Err(ctx.Err()),
						)
					return
				default:
				}

				if attempt > 0 {
					delay := baseDelay * time.Duration(1<<(attempt-1))
					if delay > 0 {
						select {
						case <-time.After(delay):
						case <-ctx.Done():
							return
						}
					}
				}

				data, err := connectService.fetchPeerForRecord(conn, requestTimeout)
				if err != nil {
					lastErr = err
					logUtil.GetLogger().Error("fetch connection info failed",
						slog.String("module", "connect"),
						slog.String("connect_url", conn.ConnectURL),
						slog.Int("attempt", attempt+1),
						logUtil.Err(lastErr),
					)
					if attempt == maxRetries-1 {
						logUtil.GetLogger().Error("fetch connection info exhausted retries",
							slog.String("module", "connect"),
							slog.String("connect_url", conn.ConnectURL),
							slog.Int("retries", maxRetries),
							logUtil.Err(lastErr),
						)
					}
					continue
				}

				seenMutex.Lock()
				if _, exists := seenURLs[data.ServerURL]; exists {
					seenMutex.Unlock()
					logUtil.GetLogger().Info("connection info duplicated",
						slog.String("module", "connect"),
						slog.String("connect_url", conn.ConnectURL),
						slog.String("server_url", data.ServerURL),
					)
					return
				}
				seenURLs[data.ServerURL] = struct{}{}
				seenMutex.Unlock()

				logUtil.GetLogger().Info("fetch connection info succeeded",
					slog.String("module", "connect"),
					slog.String("connect_url", conn.ConnectURL),
					slog.String("server_name", data.ServerName),
				)
				connectChan <- data
				return
			}
		}(conn)
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(connectChan)
		close(done)
	}()

	var mu sync.Mutex
	collectDone := make(chan struct{})
	go func() {
		for connect := range connectChan {
			if connect.ServerURL != "" {
				mu.Lock()
				connectList = append(connectList, connect)
				mu.Unlock()
			}
		}
		close(collectDone)
	}()

	select {
	case <-done:
		<-collectDone
		mu.Lock()
		count := len(connectList)
		mu.Unlock()
		logUtil.GetLogger().Info("collect connection info completed", slog.String("module", "connect"), slog.Int("valid_count", count))
	case <-ctx.Done():
		logUtil.GetLogger().Info("collect connection info timeout, waiting collector", slog.String("module", "connect"))
		select {
		case <-collectDone:
			logUtil.GetLogger().Info("collector completed", slog.String("module", "connect"))
		case <-time.After(200 * time.Millisecond):
			logUtil.GetLogger().Info("collector timeout", slog.String("module", "connect"))
		}
		mu.Lock()
		count := len(connectList)
		mu.Unlock()
		logUtil.GetLogger().Info("collect connection info timeout completed", slog.String("module", "connect"), slog.Int("valid_count", count))
	}

	mu.Lock()
	defer mu.Unlock()
	return connectList, nil
}

func (connectService *ConnectService) invalidateConnectsInfoCache() {
	connectService.connectsInfoCacheMu.Lock()
	defer connectService.connectsInfoCacheMu.Unlock()
	connectService.connectsInfoCache = nil
	connectService.connectsInfoCacheExpires = time.Time{}
	connectService.connectsInfoCacheValid = false
}

func (connectService *ConnectService) getCachedConnectsInfo() ([]model.Connect, bool) {
	connectService.connectsInfoCacheMu.RLock()
	defer connectService.connectsInfoCacheMu.RUnlock()

	if !connectService.connectsInfoCacheValid {
		return nil, false
	}
	if time.Now().After(connectService.connectsInfoCacheExpires) {
		return nil, false
	}
	return cloneConnects(connectService.connectsInfoCache), true
}

func (connectService *ConnectService) setCachedConnectsInfo(connects []model.Connect) {
	connectService.connectsInfoCacheMu.Lock()
	defer connectService.connectsInfoCacheMu.Unlock()
	connectService.connectsInfoCache = cloneConnects(connects)
	connectService.connectsInfoCacheExpires = time.Now().Add(connectsInfoCacheTTL)
	connectService.connectsInfoCacheValid = true
}

func cloneConnects(connects []model.Connect) []model.Connect {
	if len(connects) == 0 {
		return []model.Connect{}
	}
	cloned := make([]model.Connect, len(connects))
	copy(cloned, connects)
	return cloned
}

func (connectService *ConnectService) GetConnects() ([]model.Connected, error) {
	connects, err := connectService.connectRepository.GetAllConnects(context.Background())
	if err != nil {
		return nil, err
	}

	if len(connects) == 0 {
		return []model.Connected{}, nil
	}

	return connects, nil
}

func (connectService *ConnectService) GetConnectsHealth() ([]model.ConnectedHealth, error) {
	connects, err := connectService.connectRepository.GetAllConnects(context.Background())
	if err != nil {
		return nil, err
	}
	if len(connects) == 0 {
		return []model.ConnectedHealth{}, nil
	}

	out := make([]model.ConnectedHealth, len(connects))
	probeCtx, cancelProbe := context.WithTimeout(context.Background(), healthOverallTimeout)
	defer cancelProbe()

	var wg sync.WaitGroup
	semaphore := make(chan struct{}, connectFanoutMaxConcurrency)

	for i := range connects {
		wg.Add(1)
		go func(i int, conn model.Connected) {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
			case <-probeCtx.Done():
				out[i] = model.ConnectedHealth{
					ID: conn.ID, ConnectURL: conn.ConnectURL,
					Status: "offline", Version: "",
				}
				return
			}
			defer func() { <-semaphore }()

			h := model.ConnectedHealth{
				ID: conn.ID, ConnectURL: conn.ConnectURL,
				Status: "offline", Version: "",
				Protocol: conn.Protocol, EndpointID: conn.EndpointID,
			}

			data, err := connectService.fetchPeerForRecord(conn, healthProbeTimeout)
			if err != nil {
				out[i] = h
				return
			}
			h.Status = "online"
			h.Version = data.Version
			if data.Protocol != "" {
				h.Protocol = data.Protocol
			}
			if data.EndpointID != "" {
				h.EndpointID = data.EndpointID
			}
			out[i] = h
		}(i, connects[i])
	}

	wg.Wait()
	return out, nil
}
