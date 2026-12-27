// Package service assembles shared Cloud use cases behind the MyGo UI boundary.
// It deliberately exposes only redacted, presentation-safe values.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	mygoui "github.com/egoist/mygo/ui"
	mygovideo "github.com/egoist/mygo/ui/video"
	"github.com/westng/StudioX-Desktop/internal/cache"
	"github.com/westng/StudioX-Desktop/internal/catalog"
	"github.com/westng/StudioX-Desktop/internal/cloud"
	"github.com/westng/StudioX-Desktop/internal/diagnostics"
	"github.com/westng/StudioX-Desktop/internal/domain"
	"github.com/westng/StudioX-Desktop/internal/media"
	"github.com/westng/StudioX-Desktop/internal/syncer"
	"github.com/westng/StudioX-Desktop/platform/ports"
	"github.com/westng/StudioX-Desktop/ui"
)

var (
	ErrUnavailable = errors.New("desktop service capability is unavailable")
	ErrInvalid     = errors.New("desktop service configuration is invalid")
	ErrMount       = ui.ErrMountFailed
)

const unmountTimeout = 15 * time.Second
const handleDrainTimeout = 4 * time.Second
const defaultMediaBlockSize int64 = 4 << 20
const maxConcurrentPosterFetches = 6

type cacheInspector interface {
	Snapshot() cache.Snapshot
	Clear() cache.Snapshot
}

// Service adapts the shared application core to the UI contract.
type Service struct {
	auth              *cloud.AuthService
	client            *cloud.Client
	synchronizer      *syncer.Synchronizer
	catalog           *catalog.Store
	recorder          *diagnostics.Recorder
	fileSystem        ports.ReadOnlyFileSystem
	reader            *media.Reader
	mountPoint        string
	mounted           ports.Mount
	mountedGeneration uint64
	draining          <-chan struct{}
	cacheCloser       io.Closer
	openVideoURL      func(string) (*mygoui.VideoPlayer, error)
	posterSem         chan struct{}
	mountMu           sync.Mutex
	shutdown          bool
}

var _ ui.Service = (*Service)(nil)

func New(auth *cloud.AuthService, client *cloud.Client, synchronizer *syncer.Synchronizer, store *catalog.Store, recorder *diagnostics.Recorder, fileSystem ports.ReadOnlyFileSystem, reader *media.Reader, mountPoint string, cacheCloser io.Closer) (*Service, error) {
	if auth == nil || client == nil || synchronizer == nil || store == nil || recorder == nil || fileSystem == nil || reader == nil {
		return nil, ErrInvalid
	}
	return &Service{
		auth: auth, client: client, synchronizer: synchronizer, catalog: store,
		recorder: recorder, fileSystem: fileSystem, reader: reader,
		mountPoint: mountPoint, cacheCloser: cacheCloser,
		openVideoURL: mygovideo.OpenURL,
		posterSem:    make(chan struct{}, maxConcurrentPosterFetches),
	}, nil
}

func (s *Service) SignIn(ctx context.Context, username, secret string) (ui.Account, error) {
	session, err := s.auth.Login(ctx, cloud.LoginRequest{Username: username, Secret: secret})
	if err != nil {
		s.recorder.Count("auth.login.failure")
		return ui.Account{}, err
	}
	s.recorder.Count("auth.login.success")
	return accountFromSession(session), nil
}

func (s *Service) ListFeishuLoginConnections(ctx context.Context) ([]ui.FeishuLoginConnection, error) {
	connections, err := s.client.ListFeishuLoginConnections(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ui.FeishuLoginConnection, 0, len(connections))
	for _, item := range connections {
		out = append(out, ui.FeishuLoginConnection{ID: item.ID, Name: item.Name})
	}
	return out, nil
}

func (s *Service) FeishuAuthorizeURL(ctx context.Context, connectionID int) (string, error) {
	res, err := s.client.FeishuAuthorizeURL(ctx, connectionID)
	if err != nil {
		return "", err
	}
	return res.URL, nil
}

func (s *Service) ExchangeFeishuLoginTicket(ctx context.Context, ticket string) (ui.FeishuLoginResult, error) {
	res, err := s.client.ExchangeFeishuLoginTicket(ctx, ticket)
	if err != nil {
		s.recorder.Count("auth.feishu.failure")
		return ui.FeishuLoginResult{}, err
	}
	return s.finishFeishuLogin(ctx, res)
}

func (s *Service) CompleteFeishuPhone(ctx context.Context, ticket, phone string) (ui.FeishuLoginResult, error) {
	res, err := s.client.CompleteFeishuPhone(ctx, ticket, phone)
	if err != nil {
		s.recorder.Count("auth.feishu.failure")
		return ui.FeishuLoginResult{}, err
	}
	return s.finishFeishuLogin(ctx, res)
}

func (s *Service) finishFeishuLogin(ctx context.Context, res cloud.FeishuLoginResult) (ui.FeishuLoginResult, error) {
	if res.ResultCode == "FEISHU_LOGIN_PHONE_REQUIRED" && strings.TrimSpace(res.PhoneTicket) != "" {
		return ui.FeishuLoginResult{
			ResultCode:  res.ResultCode,
			Message:     feishuLoginResultMessage(res.ResultCode),
			PhoneTicket: res.PhoneTicket,
		}, nil
	}
	if res.ResultCode == "FEISHU_LOGIN_SUCCESS" && strings.TrimSpace(res.Credentials.AccessToken) != "" {
		session, err := s.auth.LoginWithCredentials(ctx, res.Credentials)
		if err != nil {
			s.recorder.Count("auth.feishu.failure")
			return ui.FeishuLoginResult{}, err
		}
		s.recorder.Count("auth.feishu.success")
		return ui.FeishuLoginResult{
			ResultCode: res.ResultCode,
			Account:    accountFromSession(session),
		}, nil
	}
	s.recorder.Count("auth.feishu.failure")
	return ui.FeishuLoginResult{
		ResultCode: res.ResultCode,
		Message:    feishuLoginResultMessage(res.ResultCode),
	}, nil
}

func feishuLoginResultMessage(code string) string {
	switch strings.TrimSpace(code) {
	case "FEISHU_LOGIN_PHONE_REQUIRED":
		return "请补全手机号后继续"
	case "FEISHU_LOGIN_PENDING":
		return "账号尚未启用，请等待管理员审核后再登录"
	case "FEISHU_LOGIN_NO_PERMISSION":
		return "请联系管理员分配系统权限"
	case "FEISHU_LOGIN_IDENTITY_CONFLICT":
		return "飞书身份与系统账号存在冲突，请联系管理员处理"
	case "FEISHU_LOGIN_IDENTITY_REVOKED":
		return "飞书身份已停用或解绑，请使用系统账号登录后处理"
	case "FEISHU_LOGIN_CANCELLED":
		return "已取消飞书授权"
	case "FEISHU_LOGIN_STATE_INVALID":
		return "授权链接已失效，请重新发起"
	case "FEISHU_LOGIN_CONNECTION_DISABLED":
		return "当前飞书主体暂不可用"
	case "FEISHU_LOGIN_INTERNAL_ERROR":
		return "系统处理飞书账号失败，请联系管理员查看登录日志"
	case "FEISHU_LOGIN_PROVIDER_UNAVAILABLE":
		return "读取飞书授权信息失败，请重新发起授权"
	default:
		return "飞书授权返回了未识别的结果，请联系管理员"
	}
}

func (s *Service) RestoreSession(ctx context.Context) (ui.Account, error) {
	session, err := s.auth.Restore(ctx)
	if errors.Is(err, cloud.ErrNoSavedSession) {
		return ui.Account{}, nil
	}
	if err != nil {
		s.recorder.Count("auth.restore.failure")
		return ui.Account{}, err
	}
	s.recorder.Count("auth.restore.success")
	return accountFromSession(session), nil
}

func (s *Service) SignOut(ctx context.Context) error {
	s.mountMu.Lock()
	s.synchronizer.Revoke()
	err := s.auth.SignOut(ctx)
	closeErr := s.closeMount(context.Background())
	s.mountMu.Unlock()
	if err != nil || closeErr != nil {
		s.recorder.Count("auth.logout.failure")
		if closeErr != nil {
			closeErr = ErrMount
		}
		return errors.Join(err, closeErr)
	}
	s.recorder.Count("auth.logout.success")
	return nil
}

func (s *Service) RefreshAuthorizedCatalog(ctx context.Context) (int, error) {
	s.mountMu.Lock()
	defer s.mountMu.Unlock()

	if s.shutdown {
		return 0, ErrUnavailable
	}
	snapshot, err := s.synchronizer.SyncForMount(ctx, func(generation uint64) bool {
		if s.mounted == nil || generation != s.mountedGeneration {
			return false
		}
		// Decide at publication time, including files opened during pagination.
		activity := s.mounted.Activity()
		if activity.BeginDrain() == nil {
			return false
		}
		activity.Resume()
		return true
	})
	if err != nil {
		s.client.CloseVideoPreviews()
		s.recorder.Count("catalog.sync.failure")
		if closeErr := s.closeMount(context.Background()); closeErr != nil {
			s.recorder.Count("mount.close.failure")
			return 0, errors.Join(err, closeErr)
		}
		return 0, err
	}
	// Tickets are indexed by material ID. A new listing can replace the
	// version under that ID even when the workspace cannot be mounted.
	if snapshot.Generation == s.mountedGeneration {
		s.recorder.Count("catalog.sync.success")
		return len(snapshot.Files), nil
	}
	s.client.CloseVideoPreviews()
	if err := s.closeMount(context.Background()); err != nil {
		s.recorder.Count("mount.close.failure")
		return len(snapshot.Files), err
	}
	files := make([]ports.File, 0, len(snapshot.Files))
	for index := range snapshot.Files {
		authorizedFile := snapshot.Files[index]
		files = append(files, ports.File{
			Path:      authorizedFile.RelativePath,
			SizeBytes: authorizedFile.SizeBytes,
			ReadAt: func(readContext context.Context, offset int64, buffer []byte) (int, error) {
				return s.reader.ReadAt(readContext, authorizedFile, offset, buffer)
			},
		})
	}
	mounted, err := s.fileSystem.Mount(ctx, s.mountPoint, files)
	// A platform without a mount adapter created no volume to revoke. Keep
	// the complete Cloud listing for in-app previews. Drag still needs a mount.
	if mounted == nil && errors.Is(err, ports.ErrDriveOccupied) {
		s.recorder.Count("catalog.sync.success")
		s.recorder.Count("mount.conflict")
		return len(snapshot.Files), ui.ErrDriveOccupied
	}
	if mounted == nil && errors.Is(err, ports.ErrUnavailable) {
		s.recorder.Count("catalog.sync.success")
		s.recorder.Count("mount.unavailable")
		return len(snapshot.Files), ui.ErrMountUnavailable
	}
	if err != nil || mounted == nil {
		s.synchronizer.Revoke()
		if mounted != nil {
			s.mounted = mounted
			if closeErr := s.closeMount(context.Background()); closeErr != nil {
				s.recorder.Count("mount.close.failure")
			}
		}
		s.recorder.Count("mount.failure")
		return 0, ErrMount
	}
	s.mounted = mounted
	s.mounted.Activity().Resume()
	s.mountedGeneration = snapshot.Generation
	s.recorder.Count("catalog.sync.success")
	s.recorder.Count("mount.success")
	return len(snapshot.Files), nil
}

// Shutdown revokes the in-memory directory before releasing the mounted volume.
// It preserves saved credentials so the next app launch can restore the session.
func (s *Service) Shutdown(ctx context.Context) error {
	s.mountMu.Lock()
	defer s.mountMu.Unlock()
	if s.mounted != nil && s.mountedGeneration != 0 {
		if ctx == nil {
			ctx = context.Background()
		}
		wait, cancel := context.WithTimeout(ctx, handleDrainTimeout)
		drained := s.mounted.Activity().Drain(wait)
		cancel()
		if !drained {
			s.mounted.Activity().Resume()
			return ui.ErrMountBusy
		}
	}
	s.client.CloseVideoPreviews()
	s.synchronizer.Revoke()
	if err := s.closeMount(ctx); err != nil {
		s.recorder.Count("mount.close.failure")
		return err
	}
	if s.cacheCloser != nil {
		if err := s.cacheCloser.Close(); err != nil {
			return ErrUnavailable
		}
		s.cacheCloser = nil
	}
	s.shutdown = true
	return nil
}

func (s *Service) closeMount(ctx context.Context) error {
	s.mountedGeneration = 0
	if s.mounted == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	// The previous generation has already been revoked. Leave this volume
	// closed to new opens while the editor releases its stale handles.
	if idle := s.mounted.Activity().BeginDrain(); idle != nil {
		if s.draining != idle {
			s.draining = idle
			go s.unmountWhenIdle(idle)
		}
		return ui.ErrMountBusy
	}
	s.draining = nil
	closeContext, cancel := context.WithTimeout(ctx, unmountTimeout)
	defer cancel()
	if err := s.mounted.Close(closeContext); err != nil {
		return ErrMount
	}
	s.mounted = nil
	return nil
}

// The channel identifies this drain, even if a refresh or explicit quit
// removes the volume before the last handle's notification is processed.
func (s *Service) unmountWhenIdle(idle <-chan struct{}) {
	<-idle
	s.mountMu.Lock()
	defer s.mountMu.Unlock()
	if s.draining != idle || s.mountedGeneration != 0 {
		return
	}
	if err := s.closeMount(context.Background()); err != nil {
		s.recorder.Count("mount.close.failure")
	}
}

func (s *Service) SearchMaterials(ctx context.Context, query ui.MaterialQuery) (ui.MaterialResult, error) {
	pageNumber := query.Page
	if pageNumber < 1 {
		pageNumber = 1
	}
	pageSize := query.PageSize
	if pageSize < 1 || pageSize > 100 {
		pageSize = 50
	}
	page, err := s.client.ListMaterialsPage(ctx, cloud.ListQuery{
		Page:             pageNumber,
		PageSize:         pageSize,
		Keyword:          strings.TrimSpace(query.Keyword),
		TagIDs:           query.TagIDs,
		UploadTimeStart:  strings.TrimSpace(query.UploadTimeStart),
		UploadTimeEnd:    strings.TrimSpace(query.UploadTimeEnd),
		OrderBy:          strings.TrimSpace(query.OrderBy),
		OrderByDirection: strings.TrimSpace(query.OrderByDirection),
	})
	if err != nil {
		s.recorder.Count("materials.search.failure")
		return ui.MaterialResult{}, err
	}
	items := make([]ui.Material, 0, len(page.Items))
	filter := strings.TrimSpace(query.Filter)
	for _, material := range page.Items {
		item := ui.Material{
			LoadPoster:       s.cardPoster(material.ID, material.PosterURL, material.RelativePath),
			ID:               material.ID,
			Name:             material.Name,
			Category:         strings.Join(material.Tags, " / "),
			Tags:             append([]string(nil), material.Tags...),
			Status:           material.Status,
			RelativePath:     material.RelativePath,
			SizeBytes:        material.SizeBytes,
			OwnerLabel:       material.OwnerLabel,
			UploadTime:       material.UploadTime,
			DownloadCount:    material.DownloadCount,
			HasDownloadCount: material.HasDownloadCount,
		}
		if !matchesMaterialFilter(material, item, filter) {
			continue
		}
		items = append(items, item)
	}
	s.recorder.Count("materials.search.success")
	return ui.MaterialResult{Items: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize}, nil
}

func matchesMaterialFilter(source cloud.Material, material ui.Material, filter string) bool {
	if filter == "" {
		return true
	}
	extension := strings.ToLower(path.Ext(strings.ReplaceAll(source.RelativePath, "\\", "/")))
	if extension == "" {
		extension = strings.ToLower(path.Ext(strings.ReplaceAll(material.Name, "\\", "/")))
	}
	switch filter {
	case "图片":
		switch extension {
		case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic", ".bmp":
			return true
		default:
			return false
		}
	case "视频":
		switch extension {
		case ".mp4", ".mov", ".m4v", ".avi", ".mkv", ".webm":
			return true
		default:
			return false
		}
	case "音频":
		switch extension {
		case ".mp3", ".wav", ".aac", ".flac", ".m4a", ".aiff", ".ogg":
			return true
		default:
			return false
		}
	default:
		return strings.Contains(material.Category, filter) || strings.Contains(material.Status, filter)
	}
}

// Bind the public thumbnail to this list entry without exposing media URLs to the UI.
func (s *Service) cardPoster(id, posterURL, relativePath string) func(context.Context) ([]byte, error) {
	purpose := "poster"
	switch strings.ToLower(path.Ext(relativePath)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".heic":
		purpose = "preview"
	}
	return func(ctx context.Context) ([]byte, error) {
		return s.loadMaterialPoster(ctx, id, posterURL, purpose)
	}
}

func (s *Service) LoadMaterialPoster(ctx context.Context, materialID string) ([]byte, error) {
	return s.loadMaterialPoster(ctx, materialID, "", "")
}

func (s *Service) loadMaterialPoster(ctx context.Context, materialID, posterURL, purpose string) ([]byte, error) {
	materialID = strings.TrimSpace(materialID)
	if materialID == "" {
		return nil, ErrInvalid
	}
	if s.posterSem != nil {
		select {
		case s.posterSem <- struct{}{}:
			defer func() { <-s.posterSem }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	file, err := s.previewFile(materialID)
	if err != nil {
		return nil, err
	}
	if purpose == "" && file != nil {
		switch strings.ToLower(path.Ext(file.RelativePath)) {
		case ".jpg", ".jpeg", ".png", ".gif", ".webp":
			purpose = "preview"
		case ".mp4", ".mov", ".m4v", ".avi", ".mkv", ".webm":
			purpose = "poster"
		default:
			return nil, ErrUnavailable
		}
	}
	var data []byte
	if posterURL != "" && purpose == "poster" && s.auth.CurrentCredentials().AccessToken != "" {
		data, err = s.client.FetchPublicPoster(ctx, posterURL)
	}
	if len(data) == 0 && ctx.Err() == nil {
		if file != nil {
			request := cloud.TicketRequest{
				SubjectID: file.SubjectID, MaterialID: materialID, VersionID: file.VersionID,
				SizeBytes: file.SizeBytes, ContentDigest: file.ContentDigest,
				ReadBinding: file.ReadBinding.ValueForExchange(),
			}
			data, err = s.client.FetchMaterialPoster(ctx, request, purpose)
		} else {
			// Only older callers without a known media type need image discovery.
			unknownType := purpose == ""
			if unknownType {
				purpose = "poster"
			}
			data, err = s.client.FetchPreviewImage(ctx, materialID, purpose)
			var cloudErr *cloud.Error
			denied := errors.As(err, &cloudErr) && (cloudErr.Code == cloud.ErrorUnauthorized || cloudErr.Code == cloud.ErrorForbidden)
			if unknownType && err != nil && ctx.Err() == nil && !denied {
				data, err = s.client.FetchPreviewImage(ctx, materialID, "preview")
			}
		}
	}
	if ctx.Err() != nil {
		clear(data)
		return nil, ctx.Err()
	}
	if err != nil {
		s.recorder.Count("materials.poster.failure")
		return nil, err
	}
	if file != nil && s.catalog.Authorize(*file) != nil {
		clear(data)
		return nil, domain.ErrCatalogAuthorization
	}
	s.recorder.Count("materials.poster.success")
	return data, nil
}

func (s *Service) previewFile(id string) (*domain.AuthorizedFile, error) {
	snapshot := s.catalog.Current()
	if !snapshot.IsReady() {
		return nil, nil
	}
	for _, file := range snapshot.Files {
		if file.MaterialID == id {
			return &file, s.catalog.Authorize(file)
		}
	}
	return nil, domain.ErrCatalogAuthorization
}

func (s *Service) LoadMaterialPreview(ctx context.Context, materialID, kind string) (ui.MaterialPreview, error) {
	return s.loadPreview(ctx, materialID, kind, false)
}

func (s *Service) LoadCompatibleVideo(ctx context.Context, materialID string) (ui.MaterialPreview, error) {
	return s.loadPreview(ctx, materialID, "video", true)
}

func (s *Service) ResetNetwork() { s.client.ResetNetwork() }

func (s *Service) InvalidateVideoPreview(id string) { s.client.InvalidateVideoPreview(id) }

func (s *Service) loadPreview(ctx context.Context, materialID, kind string, source bool) (ui.MaterialPreview, error) {
	materialID = strings.TrimSpace(materialID)
	if materialID == "" {
		return ui.MaterialPreview{}, ErrInvalid
	}
	file, err := s.previewFile(materialID)
	if err != nil {
		return ui.MaterialPreview{}, err
	}
	switch kind {
	case "image":
		data, err := s.client.FetchPreviewImage(ctx, materialID, "preview")
		if err != nil {
			s.recorder.Count("materials.preview.failure")
			return ui.MaterialPreview{}, err
		}
		s.recorder.Count("materials.preview.success")
		return ui.MaterialPreview{Kind: "image", ImageBytes: data}, nil
	case "video":
		ticket, err := s.client.VideoPreviewTicket(ctx, materialID, source)
		if err != nil {
			s.recorder.Count("materials.preview.failure")
			return ui.MaterialPreview{}, err
		}
		if ticket.ReadURI == nil {
			s.recorder.Count("materials.preview.failure")
			return ui.MaterialPreview{}, &cloud.Error{Code: cloud.ErrorInvalidResponse, Message: "material preview URL is invalid"}
		}
		if file != nil && s.catalog.Authorize(*file) != nil {
			return ui.MaterialPreview{}, domain.ErrCatalogAuthorization
		}
		opener := s.openVideoURL
		if opener == nil {
			opener = mygovideo.OpenURL
		}
		stream, stop, err := s.client.VideoStream(ctx, ticket)
		if err != nil {
			s.recorder.Count("materials.preview.failure")
			return ui.MaterialPreview{}, err
		}
		player, err := ui.OpenPreviewPlayer(ctx, func() (*mygoui.VideoPlayer, error) { return opener(stream) })
		if err != nil {
			stop()
			if errors.Is(err, mygovideo.ErrUnsupported) {
				posterData, posterErr := s.client.FetchPreviewImage(ctx, materialID, "poster")
				if posterErr == nil && len(posterData) > 0 {
					s.recorder.Count("materials.preview.success")
					return ui.MaterialPreview{
						Kind:           "video",
						ImageBytes:     posterData,
						IsProxyPreview: ticket.IsProxyPreview,
						Note:           "当前系统暂不支持原生视频播放，已展示视频封面。",
					}, nil
				}
				s.recorder.Count("materials.preview.failure")
				return ui.MaterialPreview{
					Kind:        "video",
					Unsupported: true,
					Note:        "当前系统暂不支持原生视频播放。",
				}, nil
			}
			s.recorder.Count("materials.preview.failure")
			return ui.MaterialPreview{}, ui.ErrVideoPlayback
		}
		s.recorder.Count("materials.preview.success")
		return ui.MaterialPreview{
			Kind:           "video",
			Player:         player,
			IsProxyPreview: ticket.IsProxyPreview,
		}, nil
	case "audio":
		ticket, err := s.client.IssuePreviewTicket(ctx, materialID, "audio")
		if err != nil {
			ticket, err = s.client.IssuePreviewTicket(ctx, materialID, "preview")
		}
		if err != nil {
			s.recorder.Count("materials.preview.failure")
			return ui.MaterialPreview{}, err
		}
		if ticket.ReadURI == nil {
			s.recorder.Count("materials.preview.failure")
			return ui.MaterialPreview{}, &cloud.Error{Code: cloud.ErrorInvalidResponse, Message: "audio preview URL is invalid"}
		}
		opener := s.openVideoURL
		if opener == nil {
			opener = mygovideo.OpenURL
		}
		player, err := ui.OpenPreviewPlayer(ctx, func() (*mygoui.VideoPlayer, error) { return opener(ticket.ReadURI.String()) })
		if err != nil {
			s.recorder.Count("materials.preview.failure")
			return ui.MaterialPreview{}, &cloud.Error{Code: cloud.ErrorPreviewUnavailable, Message: "audio preview player could not open stream"}
		}
		s.recorder.Count("materials.preview.success")
		return ui.MaterialPreview{Kind: "audio", Player: player}, nil
	default:
		return ui.MaterialPreview{
			Kind:        kind,
			Unsupported: true,
			Note:        "该文件类型暂不支持内嵌预览。",
		}, nil
	}
}

func (s *Service) CreateCollection(ctx context.Context, name string, ids []string) (ui.Collection, error) {
	collection, err := s.client.CreateCollection(ctx, name, ids)
	if err != nil {
		return ui.Collection{}, err
	}
	return ui.Collection{ID: collection.ID, Name: collection.Name, ItemCount: collection.ItemCount}, nil
}

func (s *Service) ListCollections(ctx context.Context) ([]ui.Collection, error) {
	return s.listCollections(ctx, s.client.ListOwnCollections)
}

func (s *Service) ListSharedCollections(ctx context.Context) ([]ui.Collection, error) {
	return s.listCollections(ctx, s.client.ListSharedCollections)
}

func (s *Service) listCollections(ctx context.Context, load func(context.Context) ([]cloud.Collection, error)) ([]ui.Collection, error) {
	collections, err := load(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]ui.Collection, 0, len(collections))
	for _, collection := range collections {
		items = append(items, ui.Collection{
			ID:          collection.ID,
			Name:        collection.Name,
			Description: collection.Description,
			OwnerLabel:  collection.OwnerLabel,
			ItemCount:   collection.ItemCount,
			ShareCount:  collection.ShareCount,
			UpdatedAt:   collection.UpdatedAt,
		})
	}
	return items, nil
}

func collectionUsers(users []cloud.CollectionUser) []ui.CollectionUser {
	out := make([]ui.CollectionUser, 0, len(users))
	for _, user := range users {
		out = append(out, ui.CollectionUser(user))
	}
	return out
}

func (s *Service) CollectionShareableUsers(ctx context.Context, keyword string) ([]ui.CollectionUser, error) {
	users, err := s.client.CollectionShareableUsers(ctx, keyword)
	return collectionUsers(users), err
}

func (s *Service) ShareCollection(ctx context.Context, id string, original, selected []int64) error {
	return s.client.ShareCollection(ctx, id, original, selected)
}

func (s *Service) LoadCollectionDetail(ctx context.Context, collectionID string) (ui.CollectionDetail, error) {
	detail, err := s.client.GetCollectionDetail(ctx, collectionID)
	if err != nil {
		s.recorder.Count("collections.detail.failure")
		return ui.CollectionDetail{}, err
	}
	items := make([]ui.CollectionItem, 0, len(detail.Items))
	for _, item := range detail.Items {
		items = append(items, ui.CollectionItem{
			LoadPoster:       s.cardPoster(item.ResourceID, item.PosterURL, item.RelativePath),
			ID:               item.ID,
			ResourceID:       item.ResourceID,
			Name:             item.Name,
			RelativePath:     item.RelativePath,
			Status:           item.Status,
			SizeBytes:        item.SizeBytes,
			Category:         item.Category,
			Tags:             append([]string(nil), item.Tags...),
			OwnerLabel:       item.OwnerLabel,
			UploadTime:       item.UploadTime,
			DownloadCount:    item.DownloadCount,
			HasDownloadCount: item.HasDownloadCount,
			Missing:          item.Missing,
		})
	}
	s.recorder.Count("collections.detail.success")
	return ui.CollectionDetail{
		CanShare:    detail.CanShare,
		SharedUsers: collectionUsers(detail.SharedUsers),
		Collection: ui.Collection{
			ID:          detail.Collection.ID,
			Name:        detail.Collection.Name,
			Description: detail.Collection.Description,
			OwnerLabel:  detail.Collection.OwnerLabel,
			ItemCount:   detail.Collection.ItemCount,
			ShareCount:  detail.Collection.ShareCount,
			UpdatedAt:   detail.Collection.UpdatedAt,
		},
		Items: items,
	}, nil
}

func (s *Service) ListMaterialTags(ctx context.Context) ([]ui.MaterialTagGroup, error) {
	tree, err := s.client.ListMaterialTags(ctx)
	if err != nil {
		s.recorder.Count("materials.tags.failure")
		return nil, err
	}
	groups := mapTagTreeToGroups(tree)
	s.recorder.Count("materials.tags.success")
	return groups, nil
}

func mapTagTreeToGroups(tree []cloud.TagNode) []ui.MaterialTagGroup {
	groups := make([]ui.MaterialTagGroup, 0, len(tree))
	for _, root := range tree {
		options := flattenTagOptions(root.Children, nil)
		if len(options) == 0 {
			options = []ui.MaterialTagOption{{ID: root.ID, Label: root.Name}}
		}
		groups = append(groups, ui.MaterialTagGroup{
			ID:      root.ID,
			Name:    root.Name,
			AllIDs:  collectTagIDs(root),
			Options: options,
		})
	}
	return groups
}

// LoadVideoUploadWorkspace loads the finished-video upload directory tree and tag groups.
func (s *Service) LoadVideoUploadWorkspace(ctx context.Context) (ui.VideoUploadWorkspaceData, error) {
	dirsTree, err := s.client.ListVideoUploadDirectories(ctx)
	if err != nil {
		s.recorder.Count("video.upload.workspace.failure")
		return ui.VideoUploadWorkspaceData{}, err
	}
	tagTree, err := s.client.ListVideoTags(ctx)
	if err != nil {
		s.recorder.Count("video.upload.workspace.failure")
		return ui.VideoUploadWorkspaceData{}, err
	}
	flatDirs := flattenUploadDirectories(dirsTree, 0)
	s.recorder.Count("video.upload.workspace.success")
	return ui.VideoUploadWorkspaceData{
		Directories:        flatDirs,
		DefaultDirectoryID: findDefaultVideoDirectoryID(flatDirs),
		TagGroups:          mapTagTreeToGroups(tagTree),
	}, nil
}

// CreateVideoUploadDirectory creates a subdirectory under parentID in the finished-video tree.
func (s *Service) CreateVideoUploadDirectory(ctx context.Context, parentID int64, name string) (ui.VideoUploadDirectory, error) {
	created, err := s.client.CreateVideoUploadDirectory(ctx, parentID, name)
	if err != nil {
		s.recorder.Count("video.upload.dir.failure")
		return ui.VideoUploadDirectory{}, err
	}
	s.recorder.Count("video.upload.dir.success")
	return ui.VideoUploadDirectory{
		ID:             created.ID,
		Name:           created.Name,
		RelativePath:   created.RelativePath,
		CanCreateChild: created.CanCreateChild,
		CanUpload:      created.CanUpload,
	}, nil
}

// UploadVideoBatch uploads finished MP4 files through Cloud + MediaHub Upload V3.
func (s *Service) UploadVideoBatch(ctx context.Context, req ui.VideoUploadBatchRequest, onProgress func(ui.VideoUploadProgress)) error {
	if len(req.Items) == 0 {
		return ErrInvalid
	}
	emit := func(p ui.VideoUploadProgress) {
		if onProgress != nil {
			onProgress(p)
		}
	}

	// Registration retries are read-only. They need neither an upload route
	// nor a fresh reservation, even when the original file has moved.
	var newCount int
	seen := make(map[string]bool, len(req.Items))
	for _, item := range req.Items {
		if item.QueueID == "" || seen[item.QueueID] {
			return ErrInvalid
		}
		seen[item.QueueID] = true
		if item.RegistrationID == "" {
			newCount++
		}
	}
	var route cloud.UploadRoute
	var batchID string
	var setupErr error
	if newCount > 0 {
		if req.ParentID >= 0 {
			return ErrInvalid
		}
		route, setupErr = s.client.GetUploadRoute(ctx)
		if setupErr == nil {
			batchID, setupErr = s.client.CreateUploadBatch(ctx, "videos", newCount)
		}
	}
	var itemNo int
	var firstErr error
	var succeeded int
	for _, item := range req.Items {
		itemErr := ctx.Err()
		if item.RegistrationID != "" {
			itemErr = s.confirmVideoRegistration(ctx, item, emit)
		} else if itemErr == nil {
			itemNo++
			itemErr = setupErr
			if itemErr == nil {
				itemErr = s.uploadSingleVideoItem(ctx, route, batchID, itemNo, req.ParentID, item, emit)
			}
		}
		if itemErr != nil {
			s.recorder.Count("video.upload.file.failure")
			if firstErr == nil {
				firstErr = itemErr
			}
			if errors.Is(itemErr, errRegistrationPending) {
				// confirmVideoRegistration already reported the recoverable state.
				continue
			}
			if errors.Is(itemErr, context.Canceled) {
				emit(ui.VideoUploadProgress{
					QueueID: item.QueueID,
					Stage:   "aborted",
					Error:   "已取消上传",
				})
			} else {
				emit(ui.VideoUploadProgress{
					QueueID: item.QueueID,
					Stage:   "failed",
					Error:   safeVideoUploadError(itemErr),
				})
			}
			continue
		}
		succeeded++
		s.recorder.Count("video.upload.file.success")
	}
	if firstErr != nil {
		if succeeded > 0 {
			s.recorder.Count("video.upload.batch.partial")
		} else {
			s.recorder.Count("video.upload.batch.failure")
		}
		return firstErr
	}
	s.recorder.Count("video.upload.batch.success")
	return nil
}

func (s *Service) uploadSingleVideoItem(
	ctx context.Context,
	route cloud.UploadRoute,
	batchID string,
	itemNo int,
	parentID int64,
	item ui.VideoUploadItemSpec,
	emit func(ui.VideoUploadProgress),
) error {
	if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(item.FileName)), ".mp4") {
		return ErrInvalid
	}
	tagIDs, err := parseNumericTagIDs(item.TagIDs)
	if err != nil || len(tagIDs) == 0 {
		return ErrInvalid
	}
	file, err := os.Open(item.LocalPath)
	if err != nil {
		return ErrInvalid
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() < 1 || (item.SizeBytes > 0 && stat.Size() != item.SizeBytes) {
		return ErrInvalid
	}
	fileSize := stat.Size()
	relPath := strings.TrimSpace(item.RelativePath)
	if relPath == "" {
		relPath = strings.TrimSpace(item.FileName)
	}

	emit(ui.VideoUploadProgress{
		QueueID:    item.QueueID,
		Stage:      "waiting_admission",
		TotalBytes: fileSize,
	})

	ticketReq := cloud.UploadTicketRequest{
		Route:        route,
		BusinessType: "videos",
		ParentID:     parentID,
		FileName:     strings.TrimSpace(item.FileName),
		FileSize:     fileSize,
		RelativePath: relPath,
		TagIDs:       tagIDs,
		BatchID:      batchID,
		ItemNo:       itemNo,
	}
	ticketRes, err := s.client.ReserveUploadTicket(ctx, ticketReq)
	if err != nil {
		return err
	}
	if ticketRes.DigestRequired {
		digest, hashErr := cloud.ComputeFileSHA256(file)
		if hashErr != nil {
			return hashErr
		}
		ticketReq.ExpectedSHA256 = digest
		ticketRes, err = s.client.ReserveUploadTicket(ctx, ticketReq)
		if err != nil {
			return err
		}
	}
	if ticketRes.DuplicateExisting {
		emit(ui.VideoUploadProgress{
			QueueID:       item.QueueID,
			Stage:         "registered",
			UploadedBytes: fileSize,
			TotalBytes:    fileSize,
			ResourceID:    ticketRes.DuplicateResourceID,
		})
		return nil
	}
	if ticketRes.Ticket == nil {
		return ErrInvalid
	}

	err = s.client.ExecuteUploadV3(ctx, file, fileSize, ticketRes.Ticket, func(p cloud.UploadProgress) {
		emit(ui.VideoUploadProgress{
			QueueID:       item.QueueID,
			Stage:         p.Stage,
			UploadedBytes: p.UploadedBytes,
			TotalBytes:    p.TotalBytes,
		})
	})
	if err != nil {
		return err
	}
	item.RegistrationID = ticketRes.Ticket.OperationID
	item.SizeBytes = fileSize
	return s.confirmVideoRegistration(ctx, item, emit)
}

var errRegistrationPending = errors.New("upload registration not confirmed")

func (s *Service) confirmVideoRegistration(ctx context.Context, item ui.VideoUploadItemSpec, emit func(ui.VideoUploadProgress)) error {
	progress := ui.VideoUploadProgress{QueueID: item.QueueID, RegistrationID: item.RegistrationID, Stage: "validating", UploadedBytes: item.SizeBytes, TotalBytes: item.SizeBytes}
	emit(progress)
	var projection cloud.UploadProjection
	err := ctx.Err()
	if err == nil {
		projection, err = s.client.WaitUploadRegistration(ctx, item.RegistrationID, "videos")
	}
	if err != nil {
		if projection.ReservationReleased {
			return err
		}
		progress.Stage = "unconfirmed"
		emit(progress)
		return errors.Join(errRegistrationPending, err)
	}
	progress.Stage = "registered"
	progress.ResourceID = projection.ItemID
	progress.RegistrationID = ""
	emit(progress)
	return nil
}

func flattenUploadDirectories(nodes []cloud.UploadDirectory, depth int) []ui.VideoUploadDirectory {
	var out []ui.VideoUploadDirectory
	for _, node := range nodes {
		out = append(out, ui.VideoUploadDirectory{
			ID:             node.ID,
			Name:           node.Name,
			RelativePath:   node.RelativePath,
			Depth:          depth,
			CanCreateChild: node.CanCreateChild,
			CanUpload:      node.CanUpload,
		})
		if len(node.Children) > 0 {
			out = append(out, flattenUploadDirectories(node.Children, depth+1)...)
		}
	}
	return out
}

func findDefaultVideoDirectoryID(dirs []ui.VideoUploadDirectory) int64 {
	for _, dir := range dirs {
		if strings.TrimSpace(dir.RelativePath) == "资源库/成片库" {
			return dir.ID
		}
	}
	for _, dir := range dirs {
		if dir.Name == "成片库" && dir.CanUpload {
			return dir.ID
		}
	}
	for _, dir := range dirs {
		if dir.CanUpload {
			return dir.ID
		}
	}
	if len(dirs) > 0 {
		return dirs[0].ID
	}
	return 0
}

func parseNumericTagIDs(raw []string) ([]int64, error) {
	out := make([]int64, 0, len(raw))
	seen := make(map[int64]struct{}, len(raw))
	for _, item := range raw {
		id, err := strconv.ParseInt(strings.TrimSpace(item), 10, 64)
		if err != nil || id < 1 {
			return nil, ErrInvalid
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

func safeVideoUploadError(err error) string {
	var cloudErr *cloud.Error
	if errors.As(err, &cloudErr) {
		switch cloudErr.Code {
		case cloud.ErrorUnauthorized:
			return "登录状态已失效，请重新登录后再上传"
		case cloud.ErrorForbidden:
			return "当前账号无权向此目录上传成片"
		case cloud.ErrorInvalidRequest:
			return "上传参数或目录校验未通过"
		case cloud.ErrorRateLimited:
			return "上传节点繁忙，请稍后重试"
		case cloud.ErrorConflict:
			return "文件与原上传记录不一致，请重新发起上传"
		case cloud.ErrorTransport, cloud.ErrorTimeout:
			return "上传连接中断，请检查网络后重试"
		default:
			return "成片上传失败，请稍后重试"
		}
	}
	if errors.Is(err, ErrInvalid) {
		return "请确认文件为有效 MP4 且已选择成片标签"
	}
	return "成片上传失败，请稍后重试"
}

func collectTagIDs(node cloud.TagNode) []string {
	ids := []string{node.ID}
	for _, child := range node.Children {
		ids = append(ids, collectTagIDs(child)...)
	}
	return ids
}

func flattenTagOptions(nodes []cloud.TagNode, parents []string) []ui.MaterialTagOption {
	if len(nodes) == 0 {
		return nil
	}
	options := make([]ui.MaterialTagOption, 0, len(nodes))
	for _, node := range nodes {
		pathParts := make([]string, len(parents)+1)
		copy(pathParts, parents)
		pathParts[len(parents)] = node.Name
		options = append(options, ui.MaterialTagOption{
			ID:    node.ID,
			Label: strings.Join(pathParts, " / "),
		})
		if len(node.Children) > 0 {
			options = append(options, flattenTagOptions(node.Children, pathParts)...)
		}
	}
	return options
}

func (s *Service) LoadDiagnostics(context.Context) (ui.Diagnostics, error) {
	snapshot := s.recorder.Snapshot()
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return ui.Diagnostics{}, fmt.Errorf("encode diagnostics: %w", err)
	}
	return ui.Diagnostics{Summary: fmt.Sprintf("事件 %d · 计数 %d", len(snapshot.Events), len(snapshot.Counters)), Details: string(encoded)}, nil
}

func (s *Service) LoadRuntimeOverview(context.Context) (ui.RuntimeOverview, error) {
	s.mountMu.Lock()
	catalogSnapshot := s.catalog.Current()
	mounted := s.mounted != nil
	mountPoint := s.mountPoint
	handles := 0
	pending := mounted && (s.mountedGeneration == 0 || s.mountedGeneration != catalogSnapshot.Generation)
	if s.mounted != nil {
		handles = s.mounted.Activity().Count()
		mountPoint = s.mounted.MountPoint()
	}
	storage := s.storageSummaryLocked()
	s.mountMu.Unlock()

	return ui.RuntimeOverview{
		Platform:        runtime.GOOS + "/" + runtime.GOARCH,
		GoVersion:       runtime.Version(),
		CredentialStore: credentialStoreLabel(runtime.GOOS),
		Mount: ui.MountSummary{
			Mounted:           mounted,
			ActiveHandles:     handles,
			PendingUnmount:    pending,
			ReadOnly:          true,
			MountLabel:        safeMountLabel(mounted, mountPoint),
			StatusDescription: mountStatusDescription(runtime.GOOS, mounted, catalogSnapshot.IsReady()),
			CatalogGeneration: catalogSnapshot.Generation,
			AuthorizedCount:   len(catalogSnapshot.Files),
			CatalogReady:      catalogSnapshot.IsReady(),
		},
		Storage: storage,
	}, nil
}

// ResolveMaterialDragPaths returns only paths from the active authorized
// catalog and mounted generation. It never exposes preview URLs or cache
// files to native drag and drop.
func (s *Service) ResolveMaterialDragPaths(ctx context.Context, ids []string) (ui.MaterialDragResult, error) {
	if err := ctx.Err(); err != nil {
		return ui.MaterialDragResult{}, err
	}
	// A synchronous drag gesture must not wait on network pagination or unmount.
	if !s.mountMu.TryLock() {
		return ui.MaterialDragResult{}, ports.ErrUnavailable
	}
	defer s.mountMu.Unlock()
	if s.mounted == nil {
		return ui.MaterialDragResult{}, ports.ErrUnavailable
	}
	mountPoint := strings.TrimSpace(s.mounted.MountPoint())
	if runtime.GOOS == "windows" && len(mountPoint) == 2 && mountPoint[1] == ':' {
		mountPoint += string(filepath.Separator)
	}
	if !filepath.IsAbs(mountPoint) || strings.HasPrefix(filepath.ToSlash(mountPoint), "//") || mountPoint == "/" {
		return ui.MaterialDragResult{}, ports.ErrUnavailable
	}
	snapshot := s.catalog.Current()
	if !snapshot.IsReady() || snapshot.Generation != s.mountedGeneration || snapshot.SubjectID != s.auth.SubjectID() {
		return ui.MaterialDragResult{}, ports.ErrUnavailable
	}
	byID := make(map[string]domain.AuthorizedFile, len(snapshot.Files))
	for _, file := range snapshot.Files {
		byID[file.MaterialID] = file
	}
	result := ui.MaterialDragResult{}
	seen := make(map[string]struct{}, len(ids))
	for _, rawID := range ids {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		file, ok := byID[id]
		if !ok || file.SubjectID != snapshot.SubjectID || file.CatalogGeneration != snapshot.Generation || file.Validate() != nil {
			result.MissingIDs = append(result.MissingIDs, id)
			continue
		}
		result.Paths = append(result.Paths, filepath.Join(mountPoint, filepath.FromSlash(strings.ReplaceAll(file.RelativePath, "\\", "/"))))
	}
	return result, nil
}

func (s *Service) ClearMediaCache(context.Context) (ui.StorageSummary, error) {
	s.mountMu.Lock()
	defer s.mountMu.Unlock()

	inspector, ok := s.cacheCloser.(cacheInspector)
	if !ok {
		return ui.StorageSummary{BlockSizeBytes: defaultMediaBlockSize, Encrypted: true}, ErrUnavailable
	}
	var cleared cache.Snapshot
	clearCache := func() { cleared = inspector.Clear() }
	if s.mounted == nil {
		clearCache()
	} else if !s.mounted.Activity().WhileIdle(clearCache) {
		return ui.StorageSummary{}, ui.ErrMountBusy
	}
	after := inspector.Snapshot()
	s.recorder.Count("cache.clear")
	return ui.StorageSummary{
		Entries:        after.Entries,
		UsedBytes:      after.Bytes,
		CapacityBytes:  after.Capacity,
		BlockSizeBytes: defaultMediaBlockSize,
		Encrypted:      true,
		Available:      true,
		ClearedEntries: cleared.Entries,
		ClearedBytes:   cleared.Bytes,
	}, nil
}

func (s *Service) DownloadMaterial(ctx context.Context, materialID, destinationPath string) (ui.MaterialDownloadResult, error) {
	dest := strings.TrimSpace(destinationPath)
	if dest == "" {
		return ui.MaterialDownloadResult{}, ErrInvalid
	}
	ticket, err := s.client.IssueDownloadTicket(ctx, materialID)
	if err != nil {
		s.recorder.Count("material.download.single.failure")
		return ui.MaterialDownloadResult{}, err
	}
	written, err := writeAtomicDownload(dest, func(dst io.Writer) (int64, error) {
		return s.client.DownloadToWriter(ctx, ticket, dst, nil)
	})
	if err != nil {
		s.recorder.Count("material.download.single.failure")
		return ui.MaterialDownloadResult{}, err
	}
	s.recorder.Count("material.download.single.success")
	return ui.MaterialDownloadResult{
		FileName:     filepath.Base(dest),
		BytesWritten: written,
		ItemCount:    1,
		IsArchive:    false,
	}, nil
}

func (s *Service) DownloadMaterialsPackage(ctx context.Context, materialIDs []string, destinationPath string) (ui.MaterialDownloadResult, error) {
	dest := strings.TrimSpace(destinationPath)
	if dest == "" || len(materialIDs) == 0 {
		return ui.MaterialDownloadResult{}, ErrInvalid
	}
	pkg, err := s.client.CreateResourcesDownloadPackage(ctx, materialIDs)
	if err != nil {
		s.recorder.Count("material.download.package.failure")
		return ui.MaterialDownloadResult{}, err
	}
	written, err := writeAtomicDownload(dest, func(dst io.Writer) (int64, error) {
		return s.client.DownloadPackageToWriter(ctx, pkg, dst, nil)
	})
	if err != nil {
		s.recorder.Count("material.download.package.failure")
		return ui.MaterialDownloadResult{}, err
	}
	s.recorder.Count("material.download.package.success")
	return ui.MaterialDownloadResult{
		FileName:     filepath.Base(dest),
		BytesWritten: written,
		ItemCount:    len(materialIDs),
		IsArchive:    true,
	}, nil
}

func writeAtomicDownload(destinationPath string, stream func(io.Writer) (int64, error)) (int64, error) {
	dir := filepath.Dir(destinationPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	tmpFile, err := os.CreateTemp(dir, ".studiox-download-*.part")
	if err != nil {
		return 0, err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	written, err := stream(tmpFile)
	if err != nil {
		_ = tmpFile.Close()
		return 0, err
	}
	if err := tmpFile.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmpPath, destinationPath); err != nil {
		return 0, err
	}
	cleanup = false
	return written, nil
}

func (s *Service) storageSummaryLocked() ui.StorageSummary {
	summary := ui.StorageSummary{
		BlockSizeBytes: defaultMediaBlockSize,
		Encrypted:      true,
	}
	inspector, ok := s.cacheCloser.(cacheInspector)
	if !ok {
		return summary
	}
	snapshot := inspector.Snapshot()
	summary.Entries = snapshot.Entries
	summary.UsedBytes = snapshot.Bytes
	summary.CapacityBytes = snapshot.Capacity
	summary.Available = true
	return summary
}

func credentialStoreLabel(goos string) string {
	switch goos {
	case "darwin":
		return "macOS 钥匙串 (Keychain)"
	case "windows":
		return "Windows 凭据保护 (DPAPI)"
	default:
		return "系统安全凭据库"
	}
}

func safeMountLabel(mounted bool, rawPoint string) string {
	if !mounted {
		return "未挂载"
	}
	trimmed := strings.TrimSpace(rawPoint)
	if len(trimmed) == 2 && trimmed[1] == ':' && ((trimmed[0] >= 'A' && trimmed[0] <= 'Z') || (trimmed[0] >= 'a' && trimmed[0] <= 'z')) {
		return strings.ToUpper(trimmed)
	}
	return "已挂载（只读虚拟卷）"
}

func mountStatusDescription(goos string, mounted, catalogReady bool) string {
	if mounted {
		return "只读虚拟卷运行中，所有读取均受当前授权目录与读取租约约束"
	}
	if goos == "darwin" {
		return "macOS 只读挂载后端适配中（FSKit / macFUSE 选型阶段）"
	}
	if catalogReady {
		return "授权目录已同步，但当前尚未挂载只读卷"
	}
	return "刷新完整授权目录后将自动建立只读挂载"
}

func accountFromSession(session cloud.Session) ui.Account {
	return ui.Account{ID: session.SubjectID, DisplayName: session.Name, Email: session.Email}
}
