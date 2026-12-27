// Package ui contains the shared MyGo native interface used by both desktop
// platforms. Business actions enter through Service, which the application
// composition layer supplies after wiring the shared use cases.
package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const (
	AppDisplayName = "Studio X"
	Version        = "0.1.0-dev"
)

// Service is the UI-facing use-case boundary. Implementations own networking,
// authentication, authorization, diagnostics, and data projection. Diagnostic
// values must already be redacted before they reach the UI.
type Service interface {
	SignIn(ctx context.Context, username, password string) (Account, error)
	SignOut(ctx context.Context) error
	RefreshAuthorizedCatalog(ctx context.Context) (int, error)
	SearchMaterials(ctx context.Context, query MaterialQuery) (MaterialResult, error)
	LoadMaterialPoster(ctx context.Context, materialID string) ([]byte, error)
	ListMaterialTags(ctx context.Context) ([]MaterialTagGroup, error)
	ListCollections(ctx context.Context) ([]Collection, error)
	LoadDiagnostics(ctx context.Context) (Diagnostics, error)
}

type sessionRestorer interface {
	RestoreSession(ctx context.Context) (Account, error)
}

type FeishuLoginConnection struct {
	ID   int
	Name string
}

type FeishuLoginResult struct {
	ResultCode  string
	Message     string
	PhoneTicket string
	Account     Account
}

type feishuLoginProvider interface {
	ListFeishuLoginConnections(ctx context.Context) ([]FeishuLoginConnection, error)
	FeishuAuthorizeURL(ctx context.Context, connectionID int) (string, error)
	ExchangeFeishuLoginTicket(ctx context.Context, ticket string) (FeishuLoginResult, error)
	CompleteFeishuPhone(ctx context.Context, ticket, phone string) (FeishuLoginResult, error)
}

type runtimeOverviewProvider interface {
	LoadRuntimeOverview(ctx context.Context) (RuntimeOverview, error)
}

type cacheManager interface {
	ClearMediaCache(ctx context.Context) (StorageSummary, error)
}

var (
	ErrMountBusy        = errors.New("workspace files are in use")
	ErrDriveOccupied    = errors.New("workspace drive is occupied")
	ErrMountFailed      = errors.New("authorized media mount operation failed")
	ErrMountUnavailable = errors.New("workspace mount unavailable")
	ErrVideoPlayback    = errors.New("could not play video")
)

type videoFallbackProvider interface {
	LoadCompatibleVideo(context.Context, string) (MaterialPreview, error)
	InvalidateVideoPreview(string)
}

type materialPreviewProvider interface {
	LoadMaterialPreview(ctx context.Context, materialID, kind string) (MaterialPreview, error)
}

type materialDownloader interface {
	DownloadMaterial(ctx context.Context, materialID, destinationPath string) (MaterialDownloadResult, error)
	DownloadMaterialsPackage(ctx context.Context, materialIDs []string, destinationPath string) (MaterialDownloadResult, error)
}

type materialDragPathProvider interface {
	ResolveMaterialDragPaths(context.Context, []string) (MaterialDragResult, error)
}

type MaterialDragResult struct {
	Paths      []string
	MissingIDs []string
}

type videoUploader interface {
	LoadVideoUploadWorkspace(ctx context.Context) (VideoUploadWorkspaceData, error)
	CreateVideoUploadDirectory(ctx context.Context, parentID int64, name string) (VideoUploadDirectory, error)
	UploadVideoBatch(ctx context.Context, req VideoUploadBatchRequest, onProgress func(VideoUploadProgress)) error
}

type VideoUploadDirectory struct {
	ID             int64
	Name           string
	RelativePath   string
	Depth          int
	CanCreateChild bool
	CanUpload      bool
}

type VideoUploadWorkspaceData struct {
	Directories        []VideoUploadDirectory
	DefaultDirectoryID int64
	TagGroups          []MaterialTagGroup
}

type VideoUploadItemSpec struct {
	RegistrationID string
	QueueID        string
	LocalPath      string
	FileName       string
	RelativePath   string
	SizeBytes      int64
	TagIDs         []string
}

type VideoUploadBatchRequest struct {
	ParentID int64
	Items    []VideoUploadItemSpec
}

type VideoUploadProgress struct {
	RegistrationID string
	QueueID        string
	Stage          string
	UploadedBytes  int64
	TotalBytes     int64
	ResourceID     int64
	Error          string
}

type videoUploadQueueItem struct {
	RegistrationID string
	ID             string
	LocalPath      string
	FileName       string
	RelativePath   string
	SizeBytes      int64
	TagIDs         []string
	State          string
	UploadedBytes  int64
	ResourceID     int64
	Message        string
}

type videoUploadWorkspaceSnapshot struct {
	Directories        []VideoUploadDirectory
	DefaultDirectoryID int64
	TagGroups          []MaterialTagGroup
}

type videoUploadQueueSnapshot struct {
	Items []videoUploadQueueItem
}

type MaterialDownloadResult struct {
	FileName     string
	BytesWritten int64
	ItemCount    int
	IsArchive    bool
}

type MaterialPreview struct {
	Kind           string
	ImageBytes     []byte
	Player         *ui.VideoPlayer
	IsProxyPreview bool
	Unsupported    bool
	Note           string
}

type Account struct {
	ID          string
	DisplayName string
	Email       string
}

type MaterialQuery struct {
	Keyword          string
	Filter           string
	TagIDs           []string
	UploadTimeStart  string
	UploadTimeEnd    string
	OrderBy          string
	OrderByDirection string
	Page             int
	PageSize         int
}

type Material struct {
	LoadPoster       func(context.Context) ([]byte, error) `json:"-"`
	ID               string
	Name             string
	Category         string
	Tags             []string
	Status           string
	RelativePath     string
	SizeBytes        int64
	OwnerLabel       string
	UploadTime       string
	DownloadCount    int
	HasDownloadCount bool
}

type MaterialResult struct {
	Items    []Material
	Total    int
	Page     int
	PageSize int
}

type materialListSnapshot struct {
	SearchSequence uint64
	Items          []Material
}

type MaterialTagOption struct {
	ID    string
	Label string
}

type MaterialTagGroup struct {
	ID      string
	Name    string
	AllIDs  []string
	Options []MaterialTagOption
}

type materialTagGroupsSnapshot struct {
	Groups []MaterialTagGroup
}

type Collection struct {
	ID          string
	Name        string
	Description string
	OwnerLabel  string
	ItemCount   int
	ShareCount  int
	UpdatedAt   string
}

type Diagnostics struct {
	Summary string
	Details string
}

type MountSummary struct {
	ActiveHandles     int
	PendingUnmount    bool
	Mounted           bool
	ReadOnly          bool
	MountLabel        string
	StatusDescription string
	CatalogGeneration uint64
	AuthorizedCount   int
	CatalogReady      bool
}

type StorageSummary struct {
	Entries        int
	UsedBytes      int64
	CapacityBytes  int64
	BlockSizeBytes int64
	Encrypted      bool
	Available      bool
	ClearedEntries int
	ClearedBytes   int64
}

type RuntimeOverview struct {
	Platform        string
	GoVersion       string
	CredentialStore string
	Mount           MountSummary
	Storage         StorageSummary
}

type Page int

const (
	PageMaterials Page = iota
	PageUploadVideos
	PageCollections
	PageSettings
)

type settingsSection int

const (
	settingsAccount settingsSection = iota
	settingsGeneral
	settingsAppearance
	settingsPlayback
	settingsShortcuts
	settingsMount
	settingsStorage
	settingsDiagnostics
	settingsAbout
)

type loginOutcome struct {
	Sequence uint64
	Account  Account
	Error    string
}

type restoreOutcome struct {
	Sequence uint64
	Account  Account
	Error    string
}

type signOutOutcome struct {
	Sequence uint64
	Success  bool
	Error    string
}

type catalogOutcome struct {
	Transient bool
	Ready     bool
	Sequence  uint64
	Count     int
	Error     string
}

type SearchRequest struct {
	Sequence         uint64
	Keyword          string
	Filter           string
	TagIDsKey        string
	UploadTimeStart  string
	UploadTimeEnd    string
	OrderBy          string
	OrderByDirection string
	Page             int
	PageSize         int
}

type materialsOutcome struct {
	Sequence uint64
	Items    *materialListSnapshot
	Empty    bool
	Page     int
	Total    int
	PageSize int
	Error    string
}

type materialTagsOutcome struct {
	Sequence uint64
	Groups   *materialTagGroupsSnapshot
	Error    string
}

type materialPreviewRequest struct {
	Source     bool
	Sequence   uint64
	MaterialID string
	Kind       string
}

type materialPreviewOutcome struct {
	PlaybackFailed bool
	Sequence       uint64
	MaterialID     string
	Kind           string
	Bitmap         *ui.Bitmap
	Player         *ui.VideoPlayer
	IsProxyPreview bool
	Unsupported    bool
	Note           string
	Error          string
}

type materialDownloadRequest struct {
	Sequence      uint64
	MaterialIDs   string
	SuggestedName string
	ItemCount     int
	IsArchive     bool
}

type materialDownloadOutcome struct {
	Sequence     uint64
	FileName     string
	BytesWritten int64
	ItemCount    int
	IsArchive    bool
	Canceled     bool
	Error        string
}

type collectionsOutcome struct {
	Sequence uint64
	Items    *collectionListSnapshot
	Text     string
	Empty    bool
	Error    string
}

type diagnosticsOutcome struct {
	Sequence uint64
	Summary  string
	Details  string
	Error    string
}

type runtimeOverviewOutcome struct {
	Sequence uint64
	Overview RuntimeOverview
	Error    string
}

type cacheClearOutcome struct {
	Sequence uint64
	Summary  StorageSummary
	Error    string
}

type videoUploadWorkspaceOutcome struct {
	Sequence uint64
	Data     *videoUploadWorkspaceSnapshot
	Error    string
}

type videoUploadCreateDirRequest struct {
	Sequence uint64
	ParentID int64
	Name     string
}

type videoUploadCreateDirOutcome struct {
	Sequence  uint64
	Directory VideoUploadDirectory
	Error     string
}

type videoUploadPublishOutcome struct {
	final    *videoUploadFinal
	Sequence uint64
	Notice   string
	Error    string
}

type credentials struct {
	username string
	password string
}

type App struct {
	service Service

	preferencesStore PreferencesStore
	applyThemeSource func(mygo.ThemeSource)
	applyVibrancy    func(bool)
	chooseSavePath   func(suggestedName string, isArchive bool) (string, error)
	chooseVideoFiles func() ([]string, error)
	chooseVideoDir   func() (string, error)
	openFeishuOAuth  func(authURL string, onTicket func(string), onCancel func())

	username        *ui.Signal[string]
	password        *ui.Signal[string]
	loginAttempt    *ui.Signal[uint64]
	restoreRequest  *ui.Signal[uint64]
	loginError      *ui.Signal[string]
	loginBusy       *ui.Signal[bool]
	credentialsMu   sync.Mutex
	credentialsByID map[uint64]credentials

	feishuDialogOpen       *ui.Signal[bool]
	feishuConnectionsReq   *ui.Signal[uint64]
	feishuConnections      *ui.Signal[*feishuConnectionsSnapshot]
	feishuConnectionsLoad  *ui.Signal[bool]
	feishuConnectionsError *ui.Signal[string]
	feishuAuthorizeReq     *ui.Signal[feishuAuthorizeRequest]
	feishuPendingConnID    *ui.Signal[int]
	feishuDialogError      *ui.Signal[string]
	feishuExchangeReq      *ui.Signal[feishuExchangeRequest]
	feishuExchanging       *ui.Signal[bool]
	feishuPhoneDialogOpen  *ui.Signal[bool]
	feishuPhoneTicket      *ui.Signal[string]
	feishuPhoneInput       *ui.Signal[string]
	feishuPhoneError       *ui.Signal[string]
	feishuPhoneBusy        *ui.Signal[bool]
	feishuPhoneReq         *ui.Signal[feishuPhoneRequest]
	feishuAuthMu           sync.Mutex
	feishuTicketBySeq      map[uint64]string
	feishuPhoneBySeq       map[uint64]feishuPhonePayload

	signedIn          *ui.Signal[bool]
	account           *ui.Signal[Account]
	accountMenuOpen   *ui.Signal[bool]
	selectedPage      *ui.Signal[Page]
	sidebarExpanded   *ui.Signal[bool]
	canGoBack         *ui.Signal[bool]
	canGoForward      *ui.Signal[bool]
	globalError       *ui.Signal[string]
	serviceStatus     *ui.Signal[string]
	settingsSelection *ui.Signal[settingsSection]
	settingsSearch    *ui.Signal[string]

	searchKeyword         *ui.Signal[string]
	searchFilter          *ui.Signal[string]
	uploadTimeStart       *ui.Signal[string]
	uploadTimeEnd         *ui.Signal[string]
	uploadTimeLabel       *ui.Signal[string]
	uploadTimePopoverOpen *ui.Signal[bool]
	uploadDateRangeDraft  *ui.Signal[ui.DateRange]
	uploadCalendarMonth   *ui.Signal[time.Time]
	uploadRangeAnchor     *ui.Signal[time.Time]
	uploadRangeHover      *ui.Signal[time.Time]
	sortValue             *ui.Signal[string]
	sortPopoverOpen       *ui.Signal[bool]
	searchRequest         *ui.Signal[SearchRequest]
	materialsLoading      *ui.Signal[bool]
	materialsRefreshing   *ui.Signal[bool]
	materialsScroll       *ui.ScrollState
	materialsItems        *ui.Signal[*materialListSnapshot]
	materialsEmpty        *ui.Signal[bool]
	materialsError        *ui.Signal[string]
	materialsPageNumber   *ui.Signal[int]
	materialsTotal        *ui.Signal[int]
	materialTagsRequest   *ui.Signal[uint64]
	materialTags          *ui.Signal[*materialTagGroupsSnapshot]
	materialTagsLoading   *ui.Signal[bool]
	materialTagsError     *ui.Signal[string]
	selectedTagIDs        *ui.Signal[string]
	selectedMaterialIDs   *ui.Signal[string]
	selectionNotice       *ui.Signal[string]
	dragNotice            *ui.Signal[string]
	previewMaterial       *ui.Signal[*Material]
	previewTabs           *ui.Signal[*materialListSnapshot]
	previewWidth          *ui.Signal[float32]
	previewRequest        *ui.Signal[materialPreviewRequest]
	previewLoading        *ui.Signal[bool]
	previewError          *ui.Signal[string]
	previewNote           *ui.Signal[string]
	previewBitmap         *ui.Signal[*ui.Bitmap]
	previewPlayer         *ui.Signal[*ui.VideoPlayer]
	previewIsProxy        *ui.Signal[bool]
	previewUnsupported    *ui.Signal[bool]
	downloadRequest       *ui.Signal[materialDownloadRequest]
	downloadBusy          *ui.Signal[bool]
	downloadIsArchive     *ui.Signal[bool]
	downloadItemCount     *ui.Signal[int]
	downloadStatus        *ui.Signal[string]
	downloadError         *ui.Signal[string]

	videoUploadWorkspaceReq   *ui.Signal[uint64]
	videoUploadWorkspace      *ui.Signal[*videoUploadWorkspaceSnapshot]
	videoUploadLoading        *ui.Signal[bool]
	videoUploadError          *ui.Signal[string]
	videoUploadNotice         *ui.Signal[string]
	videoUploadDirID          *ui.Signal[int64]
	videoUploadDirMenuOpen    *ui.Signal[bool]
	videoUploadCreateOpen     *ui.Signal[bool]
	videoUploadCreateName     *ui.Signal[string]
	videoUploadCreateReq      *ui.Signal[videoUploadCreateDirRequest]
	videoUploadCreateBusy     *ui.Signal[bool]
	videoUploadQueue          *ui.Signal[*videoUploadQueueSnapshot]
	videoUploadSelectedIDs    *ui.Signal[string]
	videoUploadActiveID       *ui.Signal[string]
	videoUploadTagSearch      *ui.Signal[string]
	videoUploadBusy           *ui.Signal[bool]
	videoUploadPublishSeq     *ui.Signal[uint64]
	videoUploadPickerBusy     *ui.Signal[bool]
	videoUploadPickerReq      *ui.Signal[uint64]
	videoUploadMu             sync.Mutex
	videoUploadCancel         context.CancelFunc
	videoUploadRunning        uint64
	videoUploadStarted        time.Time
	videoUploadTotal          int64
	videoUploadTransferred    int64
	videoUploadNextItemID     uint64
	videoUploadPendingBatches map[uint64]VideoUploadBatchRequest
	videoUploadPendingPick    map[uint64]string
	uiPostMu                  sync.RWMutex
	uiPost                    func(func())

	materialsLayout *ui.Signal[string]
	pageSize        *ui.Signal[int]
	catalogRequest  *ui.Signal[uint64]
	catalogBusy     *ui.Signal[bool]
	recovery        networkRecovery
	mediaRevision   *ui.Signal[uint64]
	catalogStatus   *ui.Signal[string]

	collectionForm          *collectionCreateForm
	collectionShare         *collectionShareForm
	collectionsRequest      *ui.Signal[collectionListRequest]
	collectionsItems        *ui.Signal[*collectionListSnapshot]
	collectionsLoading      *ui.Signal[bool]
	collectionsKeyword      *ui.Signal[string]
	collectionsText         *ui.Signal[string]
	collectionsEmpty        *ui.Signal[bool]
	collectionsError        *ui.Signal[string]
	selectedCollectionID    *ui.Signal[string]
	collectionDetailReq     *ui.Signal[collectionDetailRequest]
	collectionDetail        *ui.Signal[*collectionDetailSnapshot]
	collectionDetailLoading *ui.Signal[bool]
	collectionDetailError   *ui.Signal[string]
	collectionDetailKeyword *ui.Signal[string]
	collectionDetailLayout  *ui.Signal[string]

	diagnosticsRequest *ui.Signal[uint64]
	diagnosticsSummary *ui.Signal[string]
	diagnosticsDetails *ui.Signal[string]
	diagnosticsError   *ui.Signal[string]
	diagnosticsCopied  *ui.Signal[bool]

	runtimeRequest   *ui.Signal[uint64]
	runtimeOverview  *ui.Signal[RuntimeOverview]
	runtimeError     *ui.Signal[string]
	cacheClearReq    *ui.Signal[uint64]
	cacheClearBusy   *ui.Signal[bool]
	cacheClearStatus *ui.Signal[string]

	themeMode         *ui.Signal[string]
	themeSelection    *ui.Signal[int]
	separateLightDark *ui.Signal[bool]
	editingDark       *ui.Signal[bool]
	darkPalette       *ui.Signal[AppearancePalette]
	lightPalette      *ui.Signal[AppearancePalette]
	accentHexInput    *ui.Signal[string]
	accentPickerOpen  *ui.Signal[bool]
	bgHexInput        *ui.Signal[string]
	fgHexInput        *ui.Signal[string]
	fontSize          *ui.Signal[int]
	fontSizeInput     *ui.Signal[string]
	fontWeight        *ui.Signal[string]
	reducedMotion     *ui.Signal[string]
	reducedMotionIdx  *ui.Signal[int]
	translucentSide   *ui.Signal[bool]
	contrastValue     *ui.Signal[int]
	contrastSlider    *ui.Signal[float64]
	hoverAutoplay     *ui.Signal[bool]
	previewSound      *ui.Signal[bool]
	hoverLoop         *ui.Signal[bool]
	pointerCursor     *ui.Signal[bool]
	advancedOpen      *ui.Signal[bool]
	appearanceNotice  *ui.Signal[string]
	appearanceRev     *ui.Signal[uint64]
	layoutSelection   *ui.Signal[int]
	pageSizeSelection *ui.Signal[int]
	uiScale           *ui.Signal[float32]
	uiScaleSelection  *ui.Signal[int]
	preferencesStatus *ui.Signal[string]

	signOutRequest *ui.Signal[uint64]
	signOutBusy    *ui.Signal[bool]

	sequence         uint64
	pageHistory      []Page
	pageHistoryIndex int
}

func NewApp(service ...Service) *App {
	var configured Service
	if len(service) > 0 {
		configured = service[0]
	}
	status := "服务已接入"
	if configured == nil {
		status = "服务未接入"
	}
	prefs := DefaultPreferences()
	return &App{
		service:                configured,
		username:               ui.NewSignal(""),
		password:               ui.NewSignal(""),
		loginAttempt:           ui.NewSignal(uint64(0)),
		restoreRequest:         ui.NewSignal(uint64(0)),
		loginError:             ui.NewSignal(""),
		loginBusy:              ui.NewSignal(false),
		credentialsByID:        make(map[uint64]credentials),
		feishuDialogOpen:       ui.NewSignal(false),
		feishuConnectionsReq:   ui.NewSignal(uint64(0)),
		feishuConnections:      ui.NewSignal[*feishuConnectionsSnapshot](nil),
		feishuConnectionsLoad:  ui.NewSignal(false),
		feishuConnectionsError: ui.NewSignal(""),
		feishuAuthorizeReq:     ui.NewSignal(feishuAuthorizeRequest{}),
		feishuPendingConnID:    ui.NewSignal(0),
		feishuDialogError:      ui.NewSignal(""),
		feishuExchangeReq:      ui.NewSignal(feishuExchangeRequest{}),
		feishuExchanging:       ui.NewSignal(false),
		feishuPhoneDialogOpen:  ui.NewSignal(false),
		feishuPhoneTicket:      ui.NewSignal(""),
		feishuPhoneInput:       ui.NewSignal(""),
		feishuPhoneError:       ui.NewSignal(""),
		feishuPhoneBusy:        ui.NewSignal(false),
		feishuPhoneReq:         ui.NewSignal(feishuPhoneRequest{}),
		feishuTicketBySeq:      make(map[uint64]string),
		feishuPhoneBySeq:       make(map[uint64]feishuPhonePayload),
		signedIn:               ui.NewSignal(false),
		account:                ui.NewSignal(Account{}),
		accountMenuOpen:        ui.NewSignal(false),
		selectedPage:           ui.NewSignal(PageMaterials),
		sidebarExpanded:        ui.NewSignal(prefs.SidebarExpanded),
		canGoBack:              ui.NewSignal(false),
		canGoForward:           ui.NewSignal(false),
		globalError:            ui.NewSignal(""),
		serviceStatus:          ui.NewSignal(status),
		settingsSelection:      ui.NewSignal(settingsAccount),
		settingsSearch:         ui.NewSignal(""),
		searchKeyword:          ui.NewSignal(""),
		searchFilter:           ui.NewSignal(""),
		uploadTimeStart:        ui.NewSignal(""),
		uploadTimeEnd:          ui.NewSignal(""),
		uploadTimeLabel:        ui.NewSignal(""),
		uploadTimePopoverOpen:  ui.NewSignal(false),
		uploadDateRangeDraft:   ui.NewSignal(ui.DateRange{}),
		uploadCalendarMonth:    ui.NewSignal(firstOfMonth(time.Now())),
		uploadRangeAnchor:      ui.NewSignal(time.Time{}),
		uploadRangeHover:       ui.NewSignal(time.Time{}),
		sortValue:              ui.NewSignal(""),
		sortPopoverOpen:        ui.NewSignal(false),
		searchRequest:          ui.NewSignal(SearchRequest{}),
		materialsLoading:       ui.NewSignal(false),
		materialsRefreshing:    ui.NewSignal(false),
		materialsScroll:        ui.NewScrollState(),
		materialsItems:         ui.NewSignal[*materialListSnapshot](nil),
		materialsEmpty:         ui.NewSignal(true),
		materialsError:         ui.NewSignal(""),
		materialsPageNumber:    ui.NewSignal(0),
		materialsTotal:         ui.NewSignal(0),
		materialTagsRequest:    ui.NewSignal(uint64(0)),
		materialTags:           ui.NewSignal[*materialTagGroupsSnapshot](nil),
		materialTagsLoading:    ui.NewSignal(false),
		materialTagsError:      ui.NewSignal(""),
		selectedTagIDs:         ui.NewSignal(""),
		selectedMaterialIDs:    ui.NewSignal(""),
		selectionNotice:        ui.NewSignal(""),
		dragNotice:             ui.NewSignal(""),
		previewMaterial:        ui.NewSignal[*Material](nil),
		previewTabs:            ui.NewSignal[*materialListSnapshot](nil),
		previewWidth:           ui.NewSignal[float32](previewDefaultWidth),
		previewRequest:         ui.NewSignal(materialPreviewRequest{}),
		previewLoading:         ui.NewSignal(false),
		previewError:           ui.NewSignal(""),
		previewNote:            ui.NewSignal(""),
		previewBitmap:          ui.NewSignal[*ui.Bitmap](nil),
		previewPlayer:          ui.NewSignal[*ui.VideoPlayer](nil),
		previewIsProxy:         ui.NewSignal(false),
		previewUnsupported:     ui.NewSignal(false),
		downloadRequest:        ui.NewSignal(materialDownloadRequest{}),
		downloadBusy:           ui.NewSignal(false),
		downloadIsArchive:      ui.NewSignal(false),
		downloadItemCount:      ui.NewSignal(0),
		downloadStatus:         ui.NewSignal(""),
		downloadError:          ui.NewSignal(""),

		videoUploadWorkspaceReq:   ui.NewSignal(uint64(0)),
		videoUploadWorkspace:      ui.NewSignal[*videoUploadWorkspaceSnapshot](nil),
		videoUploadLoading:        ui.NewSignal(false),
		videoUploadError:          ui.NewSignal(""),
		videoUploadNotice:         ui.NewSignal(""),
		videoUploadDirID:          ui.NewSignal(int64(0)),
		videoUploadDirMenuOpen:    ui.NewSignal(false),
		videoUploadCreateOpen:     ui.NewSignal(false),
		videoUploadCreateName:     ui.NewSignal(""),
		videoUploadCreateReq:      ui.NewSignal(videoUploadCreateDirRequest{}),
		videoUploadCreateBusy:     ui.NewSignal(false),
		videoUploadQueue:          ui.NewSignal(&videoUploadQueueSnapshot{}),
		videoUploadSelectedIDs:    ui.NewSignal(""),
		videoUploadActiveID:       ui.NewSignal(""),
		videoUploadTagSearch:      ui.NewSignal(""),
		videoUploadBusy:           ui.NewSignal(false),
		videoUploadPublishSeq:     ui.NewSignal(uint64(0)),
		videoUploadPickerBusy:     ui.NewSignal(false),
		videoUploadPickerReq:      ui.NewSignal(uint64(0)),
		videoUploadPendingBatches: make(map[uint64]VideoUploadBatchRequest),
		videoUploadPendingPick:    make(map[uint64]string),

		materialsLayout:         ui.NewSignal(prefs.MaterialsLayout),
		pageSize:                ui.NewSignal(prefs.PageSize),
		catalogRequest:          ui.NewSignal(uint64(0)),
		catalogBusy:             ui.NewSignal(false),
		mediaRevision:           ui.NewSignal[uint64](1),
		catalogStatus:           ui.NewSignal("授权目录尚未刷新"),
		collectionForm:          newCollectionCreateForm(),
		collectionShare:         newCollectionShareForm(),
		collectionsRequest:      ui.NewSignal(collectionListRequest{}),
		collectionsItems:        ui.NewSignal[*collectionListSnapshot](nil),
		collectionsLoading:      ui.NewSignal(false),
		collectionsKeyword:      ui.NewSignal(""),
		collectionsText:         ui.NewSignal(""),
		collectionsEmpty:        ui.NewSignal(true),
		collectionsError:        ui.NewSignal(""),
		selectedCollectionID:    ui.NewSignal(""),
		collectionDetailReq:     ui.NewSignal(collectionDetailRequest{}),
		collectionDetail:        ui.NewSignal[*collectionDetailSnapshot](nil),
		collectionDetailLoading: ui.NewSignal(false),
		collectionDetailError:   ui.NewSignal(""),
		collectionDetailKeyword: ui.NewSignal(""),
		collectionDetailLayout:  ui.NewSignal("grid"),
		diagnosticsRequest:      ui.NewSignal(uint64(0)),
		diagnosticsSummary:      ui.NewSignal("尚未生成诊断信息"),
		diagnosticsDetails:      ui.NewSignal(""),
		diagnosticsError:        ui.NewSignal(""),
		diagnosticsCopied:       ui.NewSignal(false),
		runtimeRequest:          ui.NewSignal(uint64(0)),
		runtimeOverview:         ui.NewSignal(defaultRuntimeOverview()),
		runtimeError:            ui.NewSignal(""),
		cacheClearReq:           ui.NewSignal(uint64(0)),
		cacheClearBusy:          ui.NewSignal(false),
		cacheClearStatus:        ui.NewSignal(""),
		themeMode:               ui.NewSignal(prefs.ThemeMode),
		themeSelection:          ui.NewSignal(themeModeIndex(prefs.ThemeMode)),
		separateLightDark:       ui.NewSignal(prefs.SeparateLightDark),
		editingDark:             ui.NewSignal(prefs.ThemeMode != ThemeModeLight),
		darkPalette:             ui.NewSignal(prefs.DarkPalette),
		lightPalette:            ui.NewSignal(prefs.LightPalette),
		accentHexInput:          ui.NewSignal(accentHexForOption(prefs.DarkPalette.Accent, true)),
		accentPickerOpen:        ui.NewSignal(false),
		bgHexInput:              ui.NewSignal(prefs.DarkPalette.Background),
		fgHexInput:              ui.NewSignal(prefs.DarkPalette.Foreground),
		fontSize:                ui.NewSignal(prefs.FontSize),
		fontSizeInput:           ui.NewSignal(strconv.Itoa(prefs.FontSize)),
		fontWeight:              ui.NewSignal(prefs.FontWeight),
		reducedMotion:           ui.NewSignal(prefs.ReducedMotion),
		reducedMotionIdx:        ui.NewSignal(reducedMotionIndex(prefs.ReducedMotion)),
		translucentSide:         ui.NewSignal(prefs.TranslucentSidebar),
		contrastValue:           ui.NewSignal(prefs.Contrast),
		contrastSlider:          ui.NewSignal(float64(prefs.Contrast)),
		hoverAutoplay:           ui.NewSignal(prefs.HoverAutoplay),
		previewSound:            ui.NewSignal(prefs.PreviewSound),
		hoverLoop:               ui.NewSignal(prefs.HoverLoop),
		pointerCursor:           ui.NewSignal(prefs.PointerCursor),
		advancedOpen:            ui.NewSignal(true),
		appearanceNotice:        ui.NewSignal(""),
		appearanceRev:           ui.NewSignal(uint64(0)),
		layoutSelection:         ui.NewSignal(layoutIndex(prefs.MaterialsLayout)),
		pageSizeSelection:       ui.NewSignal(pageSizeIndex(prefs.PageSize)),
		uiScale:                 ui.NewSignal(prefs.UIScale),
		uiScaleSelection:        ui.NewSignal(uiScaleIndex(prefs.UIScale)),
		preferencesStatus:       ui.NewSignal(""),
		signOutRequest:          ui.NewSignal(uint64(0)),
		signOutBusy:             ui.NewSignal(false),
		pageHistory:             []Page{PageMaterials},
	}
}

func defaultRuntimeOverview() RuntimeOverview {
	credentialStore := "系统安全凭据库"
	mountDescription := "只读挂载就绪后将在此展示状态"
	switch runtime.GOOS {
	case "darwin":
		credentialStore = "macOS 钥匙串 (Keychain)"
		mountDescription = "macOS 只读挂载后端适配中（FSKit / macFUSE 选型阶段）"
	case "windows":
		credentialStore = "Windows 凭据保护 (DPAPI)"
		mountDescription = "授权目录刷新成功后自动挂载 WinFsp 只读虚拟盘"
	}
	return RuntimeOverview{
		Platform:        runtime.GOOS + "/" + runtime.GOARCH,
		GoVersion:       runtime.Version(),
		CredentialStore: credentialStore,
		Mount: MountSummary{
			ReadOnly:          true,
			MountLabel:        "未挂载",
			StatusDescription: mountDescription,
		},
		Storage: StorageSummary{
			BlockSizeBytes: 4 << 20,
			Encrypted:      true,
		},
	}
}

func (a *App) SetPreferencesStore(store PreferencesStore) {
	a.preferencesStore = store
	if store == nil {
		return
	}
	prefs, err := store.Load()
	if err != nil {
		return
	}
	a.applyPreferences(normalizePreferences(prefs), false)
}

func (a *App) currentPreferences() Preferences {
	return normalizePreferences(Preferences{
		ThemeMode:          a.themeMode.Peek(),
		SeparateLightDark:  a.separateLightDark.Peek(),
		DarkPalette:        a.darkPalette.Peek(),
		LightPalette:       a.lightPalette.Peek(),
		FontSize:           a.fontSize.Peek(),
		FontWeight:         a.fontWeight.Peek(),
		ReducedMotion:      a.reducedMotion.Peek(),
		TranslucentSidebar: a.translucentSide.Peek(),
		Contrast:           a.contrastValue.Peek(),
		HoverAutoplay:      a.hoverAutoplay.Peek(),
		PreviewSound:       a.previewSound.Peek(),
		HoverLoop:          a.hoverLoop.Peek(),
		PointerCursor:      a.pointerCursor.Peek(),
		MaterialsLayout:    a.materialsLayout.Peek(),
		PageSize:           a.pageSize.Peek(),
		UIScale:            a.uiScale.Peek(),
		SidebarExpanded:    a.sidebarExpanded.Peek(),
	})
}

func (a *App) persistPreferences() {
	if a.preferencesStore == nil {
		return
	}
	if err := a.preferencesStore.Save(a.currentPreferences()); err != nil {
		a.preferencesStatus.Set("偏好已生效，保存失败，重启后可能恢复原值。")
	}
}

func (a *App) applyPreferences(prefs Preferences, save bool) {
	normalized := normalizePreferences(prefs)
	a.themeMode.Set(normalized.ThemeMode)
	a.themeSelection.Set(themeModeIndex(normalized.ThemeMode))
	a.separateLightDark.Set(normalized.SeparateLightDark)
	a.darkPalette.Set(normalized.DarkPalette)
	a.lightPalette.Set(normalized.LightPalette)
	a.editingDark.Set(normalized.ThemeMode != ThemeModeLight)
	a.syncPaletteInputs()
	a.fontSize.Set(normalized.FontSize)
	a.fontSizeInput.Set(strconv.Itoa(normalized.FontSize))
	a.fontWeight.Set(normalized.FontWeight)
	a.reducedMotion.Set(normalized.ReducedMotion)
	a.reducedMotionIdx.Set(reducedMotionIndex(normalized.ReducedMotion))
	a.translucentSide.Set(normalized.TranslucentSidebar)
	a.contrastValue.Set(normalized.Contrast)
	a.contrastSlider.Set(float64(normalized.Contrast))
	a.hoverAutoplay.Set(normalized.HoverAutoplay)
	a.previewSound.Set(normalized.PreviewSound)
	a.hoverLoop.Set(normalized.HoverLoop)
	a.pointerCursor.Set(normalized.PointerCursor)
	a.materialsLayout.Set(normalized.MaterialsLayout)
	a.layoutSelection.Set(layoutIndex(normalized.MaterialsLayout))
	a.pageSize.Set(normalized.PageSize)
	a.pageSizeSelection.Set(pageSizeIndex(normalized.PageSize))
	a.uiScale.Set(normalized.UIScale)
	a.uiScaleSelection.Set(uiScaleIndex(normalized.UIScale))
	a.sidebarExpanded.Set(normalized.SidebarExpanded)
	a.bumpAppearanceRevision()
	if save {
		a.persistPreferences()
	}
}

func (a *App) bumpAppearanceRevision() {
	a.appearanceRev.Set(a.appearanceRev.Peek() + 1)
}

func (a *App) editingDarkMode() bool {
	switch a.themeMode.Get() {
	case ThemeModeLight:
		return false
	case ThemeModeDark:
		return true
	default:
		return a.editingDark.Get()
	}
}

func (a *App) editingDarkModePeek() bool {
	switch a.themeMode.Peek() {
	case ThemeModeLight:
		return false
	case ThemeModeDark:
		return true
	default:
		return a.editingDark.Peek()
	}
}

func (a *App) activePalette() AppearancePalette {
	if a.editingDarkMode() {
		return a.darkPalette.Get()
	}
	return a.lightPalette.Get()
}

func (a *App) activePalettePeek() AppearancePalette {
	if a.editingDarkModePeek() {
		return a.darkPalette.Peek()
	}
	return a.lightPalette.Peek()
}

func (a *App) syncPaletteInputs() {
	palette := a.activePalettePeek()
	accentHex := accentHexForOption(palette.Accent, a.editingDarkModePeek())
	if a.accentHexInput.Peek() != accentHex {
		a.accentHexInput.Set(accentHex)
	}
	if a.bgHexInput.Peek() != palette.Background {
		a.bgHexInput.Set(palette.Background)
	}
	if a.fgHexInput.Peek() != palette.Foreground {
		a.fgHexInput.Set(palette.Foreground)
	}
}

func (a *App) selectThemeMode(mode string) {
	switch mode {
	case ThemeModeSystem, ThemeModeLight, ThemeModeDark:
	default:
		mode = ThemeModeDark
	}
	a.themeMode.Set(mode)
	a.themeSelection.Set(themeModeIndex(mode))
	if mode == ThemeModeLight {
		a.editingDark.Set(false)
	} else if mode == ThemeModeDark {
		a.editingDark.Set(true)
	}
	a.syncPaletteInputs()
	a.bumpAppearanceRevision()
	a.persistPreferences()
}

func (a *App) selectThemePreset(presetName string) {
	dark := a.editingDarkModePeek()
	if !a.separateLightDark.Peek() {
		a.darkPalette.Set(paletteForPreset(presetName, true))
		a.lightPalette.Set(paletteForPreset(presetName, false))
	} else if dark {
		a.darkPalette.Set(paletteForPreset(presetName, true))
	} else {
		a.lightPalette.Set(paletteForPreset(presetName, false))
	}
	a.syncPaletteInputs()
	a.appearanceNotice.Set("")
	a.bumpAppearanceRevision()
	a.persistPreferences()
}

func (a *App) selectAccentColor(accentName string) {
	name := normalizeAccentSetting(accentName)
	update := func(target *ui.Signal[AppearancePalette]) {
		p := target.Peek()
		p.Accent = name
		target.Set(p)
	}
	if !a.separateLightDark.Peek() {
		update(a.darkPalette)
		update(a.lightPalette)
	} else if a.editingDarkModePeek() {
		update(a.darkPalette)
	} else {
		update(a.lightPalette)
	}
	a.syncPaletteInputs()
	a.appearanceNotice.Set("")
	a.bumpAppearanceRevision()
	a.persistPreferences()
}

func (a *App) applyAccentHex(raw string) {
	normalized, ok := normalizeHexColor(raw)
	if !ok {
		a.syncPaletteInputs()
		a.appearanceNotice.Set("请输入有效的 6 位十六进制强调色，例如 #3B82F6。")
		return
	}
	a.selectAccentColor(normalized)
}

func (a *App) applyBackgroundHex(raw string) {
	normalized, ok := normalizeHexColor(raw)
	if !ok {
		a.syncPaletteInputs()
		a.appearanceNotice.Set("请输入有效的 6 位十六进制背景色，例如 #181818。")
		return
	}
	if a.editingDarkModePeek() {
		p := a.darkPalette.Peek()
		p.Background = normalized
		a.darkPalette.Set(p)
	} else {
		p := a.lightPalette.Peek()
		p.Background = normalized
		a.lightPalette.Set(p)
	}
	a.bgHexInput.Set(normalized)
	a.appearanceNotice.Set("")
	a.bumpAppearanceRevision()
	a.persistPreferences()
}

func (a *App) applyForegroundHex(raw string) {
	normalized, ok := normalizeHexColor(raw)
	if !ok {
		a.syncPaletteInputs()
		a.appearanceNotice.Set("请输入有效的 6 位十六进制前景色，例如 #FFFFFF。")
		return
	}
	if a.editingDarkModePeek() {
		p := a.darkPalette.Peek()
		p.Foreground = normalized
		a.darkPalette.Set(p)
	} else {
		p := a.lightPalette.Peek()
		p.Foreground = normalized
		a.lightPalette.Set(p)
	}
	a.fgHexInput.Set(normalized)
	a.appearanceNotice.Set("")
	a.bumpAppearanceRevision()
	a.persistPreferences()
}

func (a *App) selectFontFamily(font string) {
	valid := "系统"
	for _, candidate := range supportedFonts {
		if candidate == font {
			valid = candidate
			break
		}
	}
	update := func(target *ui.Signal[AppearancePalette]) {
		p := target.Peek()
		p.Font = valid
		target.Set(p)
	}
	if !a.separateLightDark.Peek() {
		update(a.darkPalette)
		update(a.lightPalette)
	} else if a.editingDarkModePeek() {
		update(a.darkPalette)
	} else {
		update(a.lightPalette)
	}
	a.bumpAppearanceRevision()
	a.persistPreferences()
}

func (a *App) applyFontSizeInput(raw string) {
	parsed, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		a.fontSizeInput.Set(strconv.Itoa(a.fontSize.Peek()))
		return
	}
	if parsed < minFontSize {
		parsed = minFontSize
	}
	if parsed > maxFontSize {
		parsed = maxFontSize
	}
	a.fontSize.Set(parsed)
	a.fontSizeInput.Set(strconv.Itoa(parsed))
	a.bumpAppearanceRevision()
	a.persistPreferences()
}

func (a *App) selectFontWeight(weight string) {
	valid := "常规"
	for _, candidate := range supportedWeights {
		if candidate == weight {
			valid = candidate
			break
		}
	}
	a.fontWeight.Set(valid)
	a.bumpAppearanceRevision()
	a.persistPreferences()
}

type exportedThemeConfig struct {
	Preset     string `json:"preset"`
	Accent     string `json:"accent"`
	Background string `json:"background"`
	Foreground string `json:"foreground"`
	Font       string `json:"font"`
	FontSize   int    `json:"font_size,omitempty"`
	Contrast   int    `json:"contrast,omitempty"`
}

func (a *App) exportCurrentThemeJSON() string {
	palette := a.activePalettePeek()
	payload := exportedThemeConfig{
		Preset:     palette.Preset,
		Accent:     palette.Accent,
		Background: palette.Background,
		Foreground: palette.Foreground,
		Font:       palette.Font,
		FontSize:   a.fontSize.Peek(),
		Contrast:   a.contrastValue.Peek(),
	}
	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return ""
	}
	return string(encoded)
}

func (a *App) importThemeJSON(raw string) bool {
	var decoded exportedThemeConfig
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &decoded); err != nil {
		a.appearanceNotice.Set("剪贴板中未检测到有效的主题 JSON 配置。")
		return false
	}
	if decoded.Preset == "" && decoded.Accent == "" && decoded.Background == "" && decoded.Foreground == "" && decoded.Font == "" {
		a.appearanceNotice.Set("剪贴板中的主题配置缺少有效字段。")
		return false
	}
	dark := a.editingDarkModePeek()
	current := a.activePalettePeek()
	if decoded.Preset != "" {
		current = paletteForPreset(decoded.Preset, dark)
	}
	if decoded.Accent != "" {
		current.Accent = normalizeAccentSetting(decoded.Accent)
	}
	if bg, ok := normalizeHexColor(decoded.Background); ok {
		current.Background = bg
	}
	if fg, ok := normalizeHexColor(decoded.Foreground); ok {
		current.Foreground = fg
	}
	if decoded.Font != "" {
		for _, candidate := range supportedFonts {
			if decoded.Font == candidate {
				current.Font = candidate
				break
			}
		}
	}
	if dark {
		a.darkPalette.Set(current)
	} else {
		a.lightPalette.Set(current)
	}
	if decoded.FontSize >= minFontSize && decoded.FontSize <= maxFontSize {
		a.fontSize.Set(decoded.FontSize)
		a.fontSizeInput.Set(strconv.Itoa(decoded.FontSize))
	}
	if decoded.Contrast > 0 && decoded.Contrast <= 100 {
		a.contrastValue.Set(decoded.Contrast)
		a.contrastSlider.Set(float64(decoded.Contrast))
	}
	a.syncPaletteInputs()
	a.appearanceNotice.Set("已导入主题配置。")
	a.bumpAppearanceRevision()
	a.persistPreferences()
	return true
}

func (a *App) interactiveCursorAttr() s.Attr {
	if a.pointerCursor.Get() {
		return s.Cursor(s.CursorPointer)
	}
	return s.Cursor(s.CursorDefault)
}

func (a *App) setMaterialsLayout(layout string) {
	if layout != "list" {
		layout = "grid"
	}
	if a.materialsLayout.Peek() != layout {
		a.materialsLayout.Set(layout)
	}
	if index := layoutIndex(layout); a.layoutSelection.Peek() != index {
		a.layoutSelection.Set(index)
	}
	a.persistPreferences()
}

func (a *App) setPageSize(size int) {
	normalized := normalizePreferences(Preferences{PageSize: size}).PageSize
	changed := a.pageSize.Peek() != normalized
	if changed {
		a.pageSize.Set(normalized)
	}
	if index := pageSizeIndex(normalized); a.pageSizeSelection.Peek() != index {
		a.pageSizeSelection.Set(index)
	}
	a.persistPreferences()
	if changed && a.signedIn.Peek() && a.ServiceAvailable() {
		a.startMaterialSearch()
	}
}

func (a *App) setSidebarExpanded(expanded bool) {
	if a.sidebarExpanded.Peek() != expanded {
		a.sidebarExpanded.Set(expanded)
	}
	a.persistPreferences()
}

func (a *App) resetPreferences() {
	a.preferencesStatus.Set("已恢复默认显示、浏览与播放设置")
	a.applyPreferences(DefaultPreferences(), true)
	if a.signedIn.Peek() && a.ServiceAvailable() {
		a.startMaterialSearch()
	}
}

func (a *App) applyWindowTheme(light, dark *ui.Theme, mode string) {
	ctx := ui.Current()
	ctx.SetThemes(light, dark)
	switch mode {
	case ThemeModeLight:
		ctx.SetTheme(light)
	case ThemeModeDark:
		ctx.SetTheme(dark)
	default:
		ctx.SetTheme(nil)
	}
	zoom := a.uiScale.Peek() * (float32(a.fontSize.Peek()) / float32(defaultFontSize))
	ctx.SetZoom(zoom)
	if a.reducedMotion.Peek() == ReducedMotionOn {
		ctx.DisableAnimations()
	}
	if a.applyThemeSource != nil {
		a.applyThemeSource(themeSourceForMode(mode))
	}
	if a.applyVibrancy != nil {
		a.applyVibrancy(a.translucentSide.Peek())
	}
}

func (a *App) syncAppearanceToWindow() {
	prefs := a.currentPreferences()
	light, dark := buildStudioThemes(prefs)
	a.applyWindowTheme(light, dark, prefs.ThemeMode)
}

func (a *App) ServiceAvailable() bool { return a != nil && a.service != nil }

func (a *App) View() {
	a.setUIPost(ui.Current().Post)
	a.syncAppearanceToWindow()

	login := ui.NewAsync(a.loginAttempt.Get, a.fetchLogin)
	feishuConnections := ui.NewAsync(a.feishuConnectionsReq.Get, a.fetchFeishuConnections)
	feishuAuthorize := ui.NewAsync(a.feishuAuthorizeReq.Get, a.fetchFeishuAuthorizeURL)
	feishuExchange := ui.NewAsync(a.feishuExchangeReq.Get, a.performFeishuTicketExchange)
	feishuPhone := ui.NewAsync(a.feishuPhoneReq.Get, a.performFeishuPhoneComplete)
	restore := ui.NewAsync(a.restoreRequest.Get, a.fetchRestore)
	signOut := ui.NewAsync(a.signOutRequest.Get, a.fetchSignOut)
	materials := ui.NewAsync(a.searchRequest.Get, a.fetchMaterials)
	materialTags := ui.NewAsync(a.materialTagsRequest.Get, a.fetchMaterialTags)
	a.watchFullPreview()
	ui.Watch(a.selectedPage.Get, func(page, _ Page) {
		a.dragNotice.Set("")
		if page != PageMaterials && page != PageCollections && a.previewMaterial.Peek() != nil {
			a.closeMaterialPreview()
		}
	})
	materialDownload := ui.NewAsync(a.downloadRequest.Get, a.performMaterialDownload)
	videoUploadWorkspace := ui.NewAsync(a.videoUploadWorkspaceReq.Get, a.fetchVideoUploadWorkspace)
	videoUploadCreateDir := ui.NewAsync(a.videoUploadCreateReq.Get, a.performCreateVideoUploadDir)
	videoUploadPublish := ui.NewAsync(a.videoUploadPublishSeq.Get, a.performVideoUploadPublish)
	videoUploadPick := ui.NewAsync(a.videoUploadPickerReq.Get, a.performVideoUploadPick)
	catalog := ui.NewAsync(a.catalogRequest.Get, a.fetchAuthorizedCatalog)
	a.bindCollectionCreation()
	a.bindCollectionSharing()
	collections := ui.NewAsync(a.collectionsRequest.Get, a.fetchCollections)
	collectionDetail := ui.NewAsync(a.collectionDetailReq.Get, a.fetchCollectionDetail)
	diagnostics := ui.NewAsync(a.diagnosticsRequest.Get, a.fetchDiagnostics)
	runtimeInfo := ui.NewAsync(a.runtimeRequest.Get, a.fetchRuntimeOverview)
	cacheClear := ui.NewAsync(a.cacheClearReq.Get, a.fetchClearMediaCache)

	ui.Watch(a.themeSelection.Get, func(index, _ int) {
		mode := themeModeFromIndex(index)
		if a.themeMode.Peek() != mode {
			a.selectThemeMode(mode)
		}
	})
	ui.Watch(a.appearanceRev.Get, func(_, _ uint64) {
		a.syncAppearanceToWindow()
	})
	ui.Watch(a.separateLightDark.Get, func(_, _ bool) {
		a.syncPaletteInputs()
		a.persistPreferences()
	})
	ui.Watch(a.reducedMotionIdx.Get, func(index, _ int) {
		mode := reducedMotionFromIndex(index)
		if a.reducedMotion.Peek() != mode {
			a.reducedMotion.Set(mode)
			a.bumpAppearanceRevision()
			a.persistPreferences()
		}
	})
	ui.Watch(a.translucentSide.Get, func(_, _ bool) {
		a.bumpAppearanceRevision()
		a.persistPreferences()
	})
	ui.Watch(a.contrastSlider.Get, func(value, _ float64) {
		rounded := int(math.Round(value))
		if rounded < 0 {
			rounded = 0
		}
		if rounded > 100 {
			rounded = 100
		}
		if a.contrastValue.Peek() != rounded {
			a.contrastValue.Set(rounded)
			a.bumpAppearanceRevision()
			a.persistPreferences()
		}
	})
	ui.Watch(a.hoverAutoplay.Get, func(_, _ bool) { a.persistPreferences() })
	ui.Watch(a.hoverLoop.Get, func(_, _ bool) { a.persistPreferences() })
	ui.Watch(a.previewSound.Get, func(_, _ bool) { a.persistPreferences() })
	ui.Watch(a.pointerCursor.Get, func(_, _ bool) {
		a.persistPreferences()
	})
	ui.Watch(a.accentHexInput.Get, func(raw, _ string) {
		if !isCustomAccent(a.activePalettePeek().Accent) {
			return
		}
		if normalized, ok := normalizeHexColor(raw); ok && normalized != a.activePalettePeek().Accent {
			a.applyAccentHex(normalized)
		}
	})
	ui.Watch(a.bgHexInput.Get, func(raw, _ string) {
		if normalized, ok := normalizeHexColor(raw); ok && normalized != a.activePalettePeek().Background {
			a.applyBackgroundHex(normalized)
		}
	})
	ui.Watch(a.fgHexInput.Get, func(raw, _ string) {
		if normalized, ok := normalizeHexColor(raw); ok && normalized != a.activePalettePeek().Foreground {
			a.applyForegroundHex(normalized)
		}
	})
	ui.Watch(a.fontSizeInput.Get, func(raw, _ string) {
		if parsed, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && parsed >= minFontSize && parsed <= maxFontSize && parsed != a.fontSize.Peek() {
			a.fontSize.Set(parsed)
			a.bumpAppearanceRevision()
			a.persistPreferences()
		}
	})
	ui.Watch(a.layoutSelection.Get, func(index, _ int) {
		layout := layoutFromIndex(index)
		if a.materialsLayout.Peek() != layout {
			a.setMaterialsLayout(layout)
		}
	})
	ui.Watch(a.pageSizeSelection.Get, func(index, _ int) {
		size := pageSizeFromIndex(index)
		if a.pageSize.Peek() != size {
			a.setPageSize(size)
		}
	})
	ui.Watch(a.uiScaleSelection.Get, func(index, _ int) {
		scale := uiScaleFromIndex(index)
		if a.uiScale.Peek() != scale {
			a.uiScale.Set(scale)
			a.bumpAppearanceRevision()
			a.persistPreferences()
		}
	})
	ui.Watch(a.sidebarExpanded.Get, func(_, _ bool) {
		a.persistPreferences()
	})

	ui.Shortcut(ui.Cmd, ui.KeyComma, func() {
		if a.signedIn.Peek() {
			a.openSettings()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyBackslash, func() {
		if a.signedIn.Peek() && a.selectedPage.Peek() != PageSettings {
			a.setSidebarExpanded(!a.sidebarExpanded.Peek())
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		if a.signedIn.Peek() {
			a.startNewMaterialSearch()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyA, func() {
		if a.signedIn.Peek() && a.selectedPage.Peek() == PageMaterials {
			a.selectAllVisibleMaterials()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyR, func() {
		if a.signedIn.Peek() {
			a.refreshAuthorizedCatalog()
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key1, func() {
		if a.signedIn.Peek() {
			a.openMaterialsPage()
		}
	})
	ui.Shortcut(ui.Cmd, ui.Key2, func() {
		if a.signedIn.Peek() {
			a.openCollectionsPage()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, func() {
		if a.signedIn.Peek() {
			a.goBack()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyBracketRight, func() {
		if a.signedIn.Peek() {
			a.goForward()
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if !a.signedIn.Peek() {
			if a.feishuPhoneDialogOpen.Peek() && !a.feishuPhoneBusy.Peek() {
				a.closeFeishuPhoneDialog()
				return
			}
			if a.feishuDialogOpen.Peek() && a.feishuPendingConnID.Peek() == 0 && !a.feishuExchanging.Peek() {
				a.closeFeishuDialog()
			}
			return
		}
		if a.selectedPage.Peek() == PageSettings {
			a.navigateToPage(PageMaterials)
			return
		}
		if a.selectedPage.Peek() == PageMaterials {
			if a.previewMaterial.Peek() != nil {
				a.closeMaterialPreview()
				return
			}
			if a.selectedMaterialIDs.Peek() != "" {
				a.clearMaterialSelection()
			}
		}
	})

	ui.Watch(func() loginOutcome { return login.Get() }, func(result, _ loginOutcome) {
		if result.Sequence == 0 {
			return
		}
		a.loginBusy.Set(false)
		if result.Error != "" {
			a.loginError.Set(result.Error)
			return
		}
		a.loginError.Set("")
		a.password.Set("")
		a.beginSession(result.Account)
	})
	ui.Watch(func() feishuConnectionsOutcome { return feishuConnections.Get() }, func(result, _ feishuConnectionsOutcome) {
		a.applyFeishuConnectionsOutcome(result)
	})
	ui.Watch(func() feishuAuthorizeOutcome { return feishuAuthorize.Get() }, func(result, _ feishuAuthorizeOutcome) {
		a.applyFeishuAuthorizeOutcome(result)
	})
	ui.Watch(func() feishuLoginOutcome { return feishuExchange.Get() }, func(result, _ feishuLoginOutcome) {
		a.applyFeishuExchangeOutcome(result)
	})
	ui.Watch(func() feishuLoginOutcome { return feishuPhone.Get() }, func(result, _ feishuLoginOutcome) {
		a.applyFeishuPhoneOutcome(result)
	})
	ui.Watch(func() restoreOutcome { return restore.Get() }, func(result, _ restoreOutcome) {
		if result.Sequence == 0 {
			return
		}
		a.loginBusy.Set(false)
		if result.Error != "" {
			a.loginError.Set(result.Error)
			return
		}
		if strings.TrimSpace(result.Account.ID) == "" {
			return
		}
		a.loginError.Set("")
		a.beginSession(result.Account)
	})
	ui.Watch(func() signOutOutcome { return signOut.Get() }, func(result, _ signOutOutcome) {
		if result.Sequence == 0 {
			return
		}
		a.signOutBusy.Set(false)
		if result.Success {
			a.signedIn.Set(false)
			a.account.Set(Account{})
			a.password.Set("")
			a.loginError.Set(result.Error)
			a.globalError.Set("")
			a.searchKeyword.Set("")
			a.searchFilter.Set("")
			a.clearUploadTimeSignals()
			a.sortValue.Set("")
			a.sortPopoverOpen.Set(false)
			a.selectedTagIDs.Set("")
			a.materialsItems.Set(nil)
			a.materialsPageNumber.Set(0)
			a.materialsLoading.Set(false)
			a.materialsRefreshing.Set(false)
			a.materialsError.Set("")
			a.materialsScroll.ScrollTo(0, 0)
			a.materialsTotal.Set(0)
			a.materialsEmpty.Set(true)
			a.searchRequest.Set(SearchRequest{})
			a.recovery.cancel()
			a.recovery.retryAllowed = false
			if !a.recovery.offline {
				a.serviceStatus.Set("服务已接入")
			}
			a.mediaRevision.Set(1)
			a.catalogRequest.Set(0)
			a.catalogBusy.Set(false)
			a.catalogStatus.Set("授权目录尚未刷新")
			a.materialTags.Set(nil)
			a.materialTagsLoading.Set(false)
			a.materialTagsError.Set("")
			a.closeMaterialPreview()
			a.clearMaterialSelection()
			a.resetVideoUploadState()
			a.resetCollectionsState()
			return
		}
		if result.Error != "" {
			a.globalError.Set(result.Error)
		}
	})
	ui.Watch(materials.Get, func(result, _ materialsOutcome) {
		a.applyMaterialsOutcome(result)
	})
	ui.Watch(func() materialDownloadOutcome { return materialDownload.Get() }, func(result, _ materialDownloadOutcome) {
		if result.Sequence == 0 || result.Sequence != a.downloadRequest.Peek().Sequence {
			return
		}
		a.downloadBusy.Set(false)
		if result.Canceled {
			return
		}
		if result.Error != "" {
			a.downloadError.Set(result.Error)
			a.downloadStatus.Set("")
			return
		}
		a.downloadError.Set("")
		sizeSuffix := ""
		if size := formatMaterialSize(result.BytesWritten); size != "" {
			sizeSuffix = " · " + size
		}
		if result.IsArchive {
			a.downloadStatus.Set(fmt.Sprintf("已打包保存 %d 个素材（%s%s）", max(result.ItemCount, 1), result.FileName, sizeSuffix))
			return
		}
		a.downloadStatus.Set(fmt.Sprintf("已下载 %s%s", result.FileName, sizeSuffix))
	})
	ui.Watch(func() videoUploadWorkspaceOutcome { return videoUploadWorkspace.Get() }, func(result, _ videoUploadWorkspaceOutcome) {
		if result.Sequence == 0 || result.Sequence != a.videoUploadWorkspaceReq.Peek() {
			return
		}
		a.videoUploadLoading.Set(false)
		if result.Error != "" {
			a.videoUploadError.Set(result.Error)
			return
		}
		a.videoUploadError.Set("")
		a.videoUploadWorkspace.Set(result.Data)
		if result.Data != nil {
			currentDir := a.videoUploadDirID.Peek()
			found := false
			for _, dir := range result.Data.Directories {
				if dir.ID == currentDir {
					found = true
					break
				}
			}
			if !found {
				if result.Data.DefaultDirectoryID < 0 {
					a.videoUploadDirID.Set(result.Data.DefaultDirectoryID)
				} else if len(result.Data.Directories) > 0 {
					a.videoUploadDirID.Set(result.Data.Directories[0].ID)
				} else {
					a.videoUploadDirID.Set(0)
				}
			}
		}
	})
	ui.Watch(func() videoUploadCreateDirOutcome { return videoUploadCreateDir.Get() }, func(result, _ videoUploadCreateDirOutcome) {
		if result.Sequence == 0 || result.Sequence != a.videoUploadCreateReq.Peek().Sequence {
			return
		}
		a.videoUploadCreateBusy.Set(false)
		if result.Error != "" {
			a.videoUploadError.Set(result.Error)
			return
		}
		a.videoUploadError.Set("")
		a.videoUploadCreateName.Set("")
		a.videoUploadCreateOpen.Set(false)
		if result.Directory.ID < 0 {
			a.videoUploadDirID.Set(result.Directory.ID)
		}
		a.videoUploadNotice.Set("子目录已创建：" + result.Directory.Name)
		a.refreshVideoUploadWorkspace()
	})
	ui.Watch(func() videoUploadPublishOutcome { return videoUploadPublish.Get() }, func(result, _ videoUploadPublishOutcome) {
		if result.Sequence == 0 || result.Sequence != a.videoUploadPublishSeq.Peek() {
			return
		}
		a.finishVideoUpload(result)
		a.videoUploadBusy.Set(false)
		if result.Notice != "" {
			a.videoUploadNotice.Set(result.Notice)
		}
		if result.Error != "" {
			a.videoUploadError.Set(result.Error)
			return
		}
		a.videoUploadError.Set("")
	})
	ui.Watch(func() videoUploadPickOutcome { return videoUploadPick.Get() }, func(result, _ videoUploadPickOutcome) {
		if result.Sequence == 0 || result.Sequence != a.videoUploadPickerReq.Peek() {
			return
		}
		a.videoUploadPickerBusy.Set(false)
		if result.Error != "" {
			a.videoUploadError.Set(result.Error)
			return
		}
		if result.Files == nil || len(result.Files.Files) == 0 {
			return
		}
		a.appendVideoUploadFiles(result.Files.Files)
	})
	ui.Watch(func() materialTagsOutcome { return materialTags.Get() }, func(result, _ materialTagsOutcome) {
		if result.Sequence == 0 {
			return
		}
		a.materialTagsLoading.Set(false)
		if result.Error != "" {
			a.materialTagsError.Set(result.Error)
			return
		}
		a.materialTagsError.Set("")
		a.materialTags.Set(result.Groups)
		if result.Groups != nil {
			current := a.selectedTagIDs.Peek()
			pruned := pruneSelectedTagIDs(current, result.Groups.Groups)
			if pruned != current {
				a.selectedTagIDs.Set(pruned)
				a.startMaterialSearch()
			}
		}
	})
	ui.Watch(catalog.Get, func(result, _ catalogOutcome) { a.applyCatalogOutcome(result) })
	ui.Watch(func() collectionsOutcome { return collections.Get() }, func(result, _ collectionsOutcome) {
		a.applyCollectionsOutcome(result)
	})
	ui.Watch(func() collectionDetailOutcome { return collectionDetail.Get() }, func(result, _ collectionDetailOutcome) {
		a.applyCollectionDetailOutcome(result)
	})
	ui.Watch(func() diagnosticsOutcome { return diagnostics.Get() }, func(result, _ diagnosticsOutcome) {
		if result.Sequence == 0 {
			return
		}
		a.diagnosticsSummary.Set(result.Summary)
		a.diagnosticsDetails.Set(result.Details)
		a.diagnosticsError.Set(result.Error)
		a.diagnosticsCopied.Set(false)
	})
	ui.Watch(func() runtimeOverviewOutcome { return runtimeInfo.Get() }, func(result, _ runtimeOverviewOutcome) {
		if result.Sequence == 0 {
			return
		}
		if result.Error != "" {
			a.runtimeError.Set(result.Error)
			return
		}
		a.runtimeError.Set("")
		a.runtimeOverview.Set(result.Overview)
	})
	ui.Watch(func() cacheClearOutcome { return cacheClear.Get() }, func(result, _ cacheClearOutcome) {
		if result.Sequence == 0 {
			return
		}
		a.cacheClearBusy.Set(false)
		if result.Error != "" {
			a.cacheClearStatus.Set(result.Error)
			return
		}
		overview := a.runtimeOverview.Peek()
		overview.Storage = result.Summary
		a.runtimeOverview.Set(overview)
		if result.Summary.ClearedEntries == 0 {
			a.cacheClearStatus.Set("本地缓存已为空，无需清理。")
			return
		}
		a.cacheClearStatus.Set(fmt.Sprintf("已清理 %d 个加密缓存块，释放 %s。", result.Summary.ClearedEntries, formatStorageBytes(result.Summary.ClearedBytes)))
	})

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.Dynamic(func() {
			if a.signedIn.Get() {
				a.shell()
				return
			}
			a.loginPage()
		})
	})
}

func (a *App) navigateToPage(page Page) {
	if a.selectedPage.Peek() == page {
		return
	}
	a.pageHistory = append(a.pageHistory[:a.pageHistoryIndex+1], page)
	a.pageHistoryIndex = len(a.pageHistory) - 1
	a.syncPageHistoryState()
	a.selectedPage.Set(page)
}

func (a *App) resetPageHistory(page Page) {
	a.pageHistory = []Page{page}
	a.pageHistoryIndex = 0
	a.syncPageHistoryState()
	a.selectedPage.Set(page)
}

func (a *App) goBack() {
	if a.pageHistoryIndex == 0 {
		return
	}
	a.pageHistoryIndex--
	a.syncPageHistoryState()
	a.selectedPage.Set(a.pageHistory[a.pageHistoryIndex])
}

func (a *App) goForward() {
	if a.pageHistoryIndex >= len(a.pageHistory)-1 {
		return
	}
	a.pageHistoryIndex++
	a.syncPageHistoryState()
	a.selectedPage.Set(a.pageHistory[a.pageHistoryIndex])
}

func (a *App) syncPageHistoryState() {
	a.canGoBack.Set(a.pageHistoryIndex > 0)
	a.canGoForward.Set(a.pageHistoryIndex < len(a.pageHistory)-1)
}

func (a *App) startNewMaterialSearch() {
	a.searchKeyword.Set("")
	a.searchFilter.Set("")
	a.clearUploadTimeSignals()
	a.sortValue.Set("")
	a.sortPopoverOpen.Set(false)
	a.selectedTagIDs.Set("")
	a.navigateToPage(PageMaterials)
	a.globalError.Set("")
	a.startMaterialSearch()
}

func (a *App) resetMaterialFilters() {
	a.searchKeyword.Set("")
	a.searchFilter.Set("")
	a.clearUploadTimeSignals()
	a.sortValue.Set("")
	a.sortPopoverOpen.Set(false)
	a.selectedTagIDs.Set("")
	a.globalError.Set("")
	if a.materialTagsError.Peek() != "" || a.materialTags.Peek() == nil {
		a.refreshMaterialTags()
	}
	a.startMaterialSearch()
}

type materialSortOption struct {
	Value string
	Label string
}

var materialSortOptions = []materialSortOption{
	{Value: "", Label: "默认排序"},
	{Value: "upload_time:desc", Label: "最新上传"},
	{Value: "upload_time:asc", Label: "最早上传"},
	{Value: "download_count:desc", Label: "下载最多"},
	{Value: "download_count:asc", Label: "下载最少"},
}

var uploadTimePresets = []string{"今天", "昨天", "近7天", "近30天", "本周", "本月", "上个月", "近3个月", "近1年"}

func (a *App) clearUploadTimeSignals() {
	a.uploadTimeStart.Set("")
	a.uploadTimeEnd.Set("")
	a.uploadTimeLabel.Set("")
	a.uploadDateRangeDraft.Set(ui.DateRange{})
	a.uploadRangeAnchor.Set(time.Time{})
	a.uploadRangeHover.Set(time.Time{})
	a.uploadTimePopoverOpen.Set(false)
}

func (a *App) toggleUploadTimePopover() {
	next := !a.uploadTimePopoverOpen.Peek()
	a.sortPopoverOpen.Set(false)
	if next {
		start := a.uploadTimeStart.Peek()
		end := a.uploadTimeEnd.Peek()
		draft := parseUploadDateRange(start, end)
		a.uploadDateRangeDraft.Set(draft)
		a.uploadRangeAnchor.Set(time.Time{})
		a.uploadRangeHover.Set(time.Time{})
		a.uploadCalendarMonth.Set(initialUploadCalendarMonth(draft, time.Now()))
	}
	a.uploadTimePopoverOpen.Set(next)
}

func (a *App) stepUploadCalendarMonth(delta int) {
	base := a.uploadCalendarMonth.Peek()
	if base.IsZero() {
		base = firstOfMonth(time.Now())
	}
	a.uploadCalendarMonth.Set(firstOfMonth(base.AddDate(0, delta, 0)))
}

func (a *App) pickUploadCalendarDay(day time.Time) {
	picked := startOfLocalDay(day)
	anchor := a.uploadRangeAnchor.Peek()
	if anchor.IsZero() {
		a.uploadRangeAnchor.Set(picked)
		a.uploadRangeHover.Set(picked)
		return
	}
	a.uploadRangeAnchor.Set(time.Time{})
	a.uploadRangeHover.Set(time.Time{})
	a.applyUploadDateRange(ui.DateRange{Start: anchor, End: picked})
}

func (a *App) toggleSortPopover() {
	next := !a.sortPopoverOpen.Peek()
	a.uploadTimePopoverOpen.Set(false)
	a.sortPopoverOpen.Set(next)
}

func (a *App) applyUploadTimePreset(preset string) {
	start, end, dateRange := computeUploadTimePresetRange(preset, time.Now())
	a.uploadTimeStart.Set(start)
	a.uploadTimeEnd.Set(end)
	a.uploadTimeLabel.Set(preset)
	a.uploadDateRangeDraft.Set(dateRange)
	a.uploadRangeAnchor.Set(time.Time{})
	a.uploadRangeHover.Set(time.Time{})
	a.uploadTimePopoverOpen.Set(false)
	a.startMaterialSearch()
}

func (a *App) applyUploadDateRange(dateRange ui.DateRange) {
	if dateRange.IsZero() {
		return
	}
	startTime := dateRange.Start
	endTime := dateRange.End
	if startTime.IsZero() {
		startTime = endTime
	}
	if endTime.IsZero() {
		endTime = startTime
	}
	if endTime.Before(startTime) {
		startTime, endTime = endTime, startTime
	}
	startDay := time.Date(startTime.Year(), startTime.Month(), startTime.Day(), 0, 0, 0, 0, time.Local)
	endDay := time.Date(endTime.Year(), endTime.Month(), endTime.Day(), 23, 59, 59, 0, time.Local)
	start := startDay.Format("2006-01-02 15:04:05")
	end := endDay.Format("2006-01-02 15:04:05")
	a.uploadTimeStart.Set(start)
	a.uploadTimeEnd.Set(end)
	a.uploadTimeLabel.Set("")
	a.uploadDateRangeDraft.Set(ui.DateRange{Start: startDay, End: endDay})
	a.uploadRangeAnchor.Set(time.Time{})
	a.uploadRangeHover.Set(time.Time{})
	a.uploadTimePopoverOpen.Set(false)
	a.startMaterialSearch()
}

func (a *App) clearUploadTimeFilter() {
	a.clearUploadTimeSignals()
	a.startMaterialSearch()
}

func (a *App) selectMaterialSort(value string) {
	a.sortPopoverOpen.Set(false)
	if a.sortValue.Peek() == value {
		return
	}
	a.sortValue.Set(value)
	a.startMaterialSearch()
}

func (a *App) uploadTimeSummary() string {
	start := strings.TrimSpace(a.uploadTimeStart.Get())
	end := strings.TrimSpace(a.uploadTimeEnd.Get())
	if start == "" || end == "" {
		return "上传时间"
	}
	if label := strings.TrimSpace(a.uploadTimeLabel.Get()); label != "" {
		return label
	}
	startDate := start
	if len(startDate) >= 10 {
		startDate = startDate[:10]
	}
	endDate := end
	if len(endDate) >= 10 {
		endDate = endDate[:10]
	}
	if startDate == endDate {
		return startDate
	}
	return startDate + " 至 " + endDate
}

func (a *App) materialSortSummary() string {
	return materialSortLabel(a.sortValue.Get())
}

func materialSortLabel(value string) string {
	for _, option := range materialSortOptions {
		if option.Value == value {
			return option.Label
		}
	}
	return "默认排序"
}

func parseMaterialSort(value string) (orderBy, direction string) {
	left, right, ok := strings.Cut(strings.TrimSpace(value), ":")
	if !ok {
		return "", ""
	}
	if left != "upload_time" && left != "download_count" {
		return "", ""
	}
	if right != "asc" && right != "desc" {
		return "", ""
	}
	return left, right
}

func computeUploadTimePresetRange(preset string, now time.Time) (string, string, ui.DateRange) {
	loc := now.Location()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	end := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, loc)
	switch preset {
	case "昨天":
		start = start.AddDate(0, 0, -1)
		end = end.AddDate(0, 0, -1)
	case "近7天":
		start = start.AddDate(0, 0, -6)
	case "近30天":
		start = start.AddDate(0, 0, -29)
	case "本周":
		mondayOffset := (int(now.Weekday()) + 6) % 7
		start = start.AddDate(0, 0, -mondayOffset)
	case "本月":
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	case "上个月":
		firstOfThisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		start = firstOfThisMonth.AddDate(0, -1, 0)
		lastOfPrevMonth := firstOfThisMonth.AddDate(0, 0, -1)
		end = time.Date(lastOfPrevMonth.Year(), lastOfPrevMonth.Month(), lastOfPrevMonth.Day(), 23, 59, 59, 0, loc)
	case "近3个月":
		start = start.AddDate(0, -3, 0)
	case "近1年":
		start = start.AddDate(-1, 0, 0)
	}
	return start.Format("2006-01-02 15:04:05"), end.Format("2006-01-02 15:04:05"), ui.DateRange{Start: start, End: end}
}

func firstOfMonth(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), 1, 0, 0, 0, 0, time.Local)
}

func startOfLocalDay(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.Local)
}

func initialUploadCalendarMonth(draft ui.DateRange, now time.Time) time.Time {
	if draft.IsZero() {
		return firstOfMonth(now)
	}
	startMonth := firstOfMonth(draft.Start)
	endMonth := firstOfMonth(draft.End)
	if startMonth.Equal(endMonth) || startMonth.AddDate(0, 1, 0).Equal(endMonth) {
		return startMonth
	}
	return endMonth.AddDate(0, -1, 0)
}

func normalizeUploadTimeBound(raw string, isEnd bool) (string, time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", time.Time{}, false
	}
	normalized := strings.ReplaceAll(trimmed, "T", " ")
	if parsed, err := time.ParseInLocation("2006-01-02 15:04:05", normalized, time.Local); err == nil {
		return parsed.Format("2006-01-02 15:04:05"), parsed, true
	}
	if parsed, err := time.ParseInLocation("2006-01-02 15:04", normalized, time.Local); err == nil {
		if isEnd {
			parsed = parsed.Add(59 * time.Second)
		}
		return parsed.Format("2006-01-02 15:04:05"), parsed, true
	}
	if parsed, err := time.ParseInLocation("2006-01-02", normalized, time.Local); err == nil {
		if isEnd {
			parsed = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 23, 59, 59, 0, time.Local)
		}
		return parsed.Format("2006-01-02 15:04:05"), parsed, true
	}
	return "", time.Time{}, false
}

func parseUploadDateRange(start, end string) ui.DateRange {
	_, startTime, okStart := normalizeUploadTimeBound(start, false)
	_, endTime, okEnd := normalizeUploadTimeBound(end, true)
	if !okStart || !okEnd {
		return ui.DateRange{}
	}
	return ui.DateRange{Start: startTime, End: endTime}
}

func (a *App) openMaterialsPage() {
	a.navigateToPage(PageMaterials)
	a.globalError.Set("")
	if a.materialTags.Peek() == nil && !a.materialTagsLoading.Peek() {
		a.refreshMaterialTags()
	}
	a.startMaterialSearch()
}

func (a *App) openCollectionsPage() {
	a.navigateToPage(PageCollections)
	a.globalError.Set("")
	a.refreshCollections()
}

func (a *App) openUploadVideosPage() {
	a.navigateToPage(PageUploadVideos)
	a.globalError.Set("")
	if a.videoUploadWorkspace.Peek() == nil && !a.videoUploadLoading.Peek() {
		a.refreshVideoUploadWorkspace()
	}
}

func (a *App) openSettings() {
	a.openSettingsSection(settingsAccount)
}

func (a *App) openSettingsSection(section settingsSection) {
	a.settingsSelection.Set(section)
	a.settingsSearch.Set("")
	a.preferencesStatus.Set("")
	a.cacheClearStatus.Set("")
	a.diagnosticsCopied.Set(false)
	a.navigateToPage(PageSettings)
	a.refreshRuntimeOverview()
	if section == settingsDiagnostics {
		a.refreshDiagnostics()
	}
}

func (a *App) openDiagnostics() {
	a.openSettingsSection(settingsDiagnostics)
}

func (a *App) submitLogin() {
	if !a.ServiceAvailable() || a.loginBusy.Peek() {
		return
	}
	username := strings.TrimSpace(a.username.Peek())
	password := a.password.Peek()
	if username == "" || password == "" {
		a.loginError.Set("请输入账号和密码。")
		return
	}
	a.sequence++
	id := a.sequence
	a.credentialsMu.Lock()
	a.credentialsByID[id] = credentials{username: username, password: password}
	a.credentialsMu.Unlock()
	a.loginBusy.Set(true)
	a.loginError.Set("")
	a.loginAttempt.Set(id)
}

func (a *App) beginSession(account Account) {
	a.account.Set(account)
	// Wait for the complete list, including after a previous account's
	// deny-all catalog. Card visibility alone must not start a preview.
	a.mediaRevision.Set(0)
	a.signedIn.Set(true)
	a.resetPageHistory(PageMaterials)
	a.refreshAuthorizedCatalog()
	a.refreshMaterialTags()
	a.startMaterialSearch()
}

func (a *App) submitSignOut() {
	if !a.ServiceAvailable() || a.signOutBusy.Peek() {
		return
	}
	a.sequence++
	a.closeMaterialPreview()
	a.signOutBusy.Set(true)
	a.globalError.Set("")
	a.signOutRequest.Set(a.sequence)
}

func (a *App) startMaterialSearch() {
	if !a.ServiceAvailable() || !a.signedIn.Peek() {
		return
	}
	orderBy, direction := parseMaterialSort(a.sortValue.Peek())
	a.materialsScroll.ScrollTo(0, 0)
	a.materialsPageNumber.Set(0)
	a.materialsRefreshing.Set(false)
	a.requestMaterials(SearchRequest{
		Keyword:          strings.TrimSpace(a.searchKeyword.Peek()),
		Filter:           strings.TrimSpace(a.searchFilter.Peek()),
		TagIDsKey:        a.selectedTagIDs.Peek(),
		UploadTimeStart:  strings.TrimSpace(a.uploadTimeStart.Peek()),
		UploadTimeEnd:    strings.TrimSpace(a.uploadTimeEnd.Peek()),
		OrderBy:          orderBy,
		OrderByDirection: direction,
		Page:             1,
		PageSize:         a.pageSize.Peek(),
	})
}

func (a *App) requestMaterials(request SearchRequest) {
	a.sequence++
	request.Sequence = a.sequence
	a.materialsError.Set("")
	a.materialsLoading.Set(true)
	a.searchRequest.Set(request)
}

func (a *App) refreshMaterials() {
	request := a.searchRequest.Peek()
	if !a.ServiceAvailable() || !a.signedIn.Peek() || (request.Page == 1 && a.materialsLoading.Peek()) {
		return
	}
	a.refreshMaterialTags()
	if request.Sequence == 0 {
		a.startMaterialSearch()
	} else {
		request.Page = 1
		a.requestMaterials(request)
	}
	a.materialsRefreshing.Set(true)
}

func (a *App) loadMoreMaterials() {
	if !a.ServiceAvailable() || !a.signedIn.Peek() || a.materialsLoading.Peek() {
		return
	}
	if !a.hasMoreMaterials() {
		return
	}
	// Use the submitted query even if the search field has an unsubmitted edit.
	request := a.searchRequest.Peek()
	request.Page = a.materialsPageNumber.Peek() + 1
	a.requestMaterials(request)
}

func (a *App) applyMaterialsOutcome(result materialsOutcome) {
	request := a.searchRequest.Peek()
	if result.Sequence == 0 || !a.signedIn.Peek() || result.Sequence != request.Sequence {
		return
	}
	a.materialsLoading.Set(false)
	a.materialsRefreshing.Set(false)
	a.materialsError.Set(result.Error)
	if result.Error != "" {
		if a.materialsPageNumber.Peek() == 0 {
			a.materialsItems.Set(nil)
			a.materialsEmpty.Set(true)
			a.materialsTotal.Set(0)
			a.clearMaterialSelection()
		}
		return
	}

	if request.Page == 1 {
		a.materialsScroll.ScrollTo(0, 0)
	}
	next := &materialListSnapshot{SearchSequence: result.Sequence}
	if current := a.materialsItems.Peek(); request.Page > 1 && current != nil {
		next.SearchSequence = current.SearchSequence
		next.Items = append(next.Items, current.Items...)
	}
	if result.Items != nil {
		seen := make(map[string]bool, len(next.Items)+len(result.Items.Items))
		for _, item := range next.Items {
			seen[item.ID] = true
		}
		for _, item := range result.Items.Items {
			if !seen[item.ID] {
				next.Items = append(next.Items, item)
				seen[item.ID] = true
			}
		}
	}
	a.materialsItems.Set(next)
	a.materialsEmpty.Set(len(next.Items) == 0)
	a.materialsPageNumber.Set(request.Page)
	a.materialsTotal.Set(result.Total)
	if selected := a.selectedMaterialIDs.Peek(); selected != "" {
		a.selectedMaterialIDs.Set(pruneSelectedMaterialIDs(selected, next))
	}
}

func (a *App) refreshMaterialTags() {
	if !a.ServiceAvailable() || !a.signedIn.Peek() {
		return
	}
	a.sequence++
	a.materialTagsLoading.Set(true)
	a.materialTagsError.Set("")
	a.materialTagsRequest.Set(a.sequence)
}

func (a *App) toggleMaterialTag(tagID string) {
	next := toggleSelectedTagID(a.selectedTagIDs.Peek(), tagID)
	if next == a.selectedTagIDs.Peek() {
		return
	}
	a.selectedTagIDs.Set(next)
	a.startMaterialSearch()
}

func (a *App) clearMaterialTagGroup(group MaterialTagGroup) {
	next := clearGroupTagIDs(a.selectedTagIDs.Peek(), group.AllIDs)
	if next == a.selectedTagIDs.Peek() {
		return
	}
	a.selectedTagIDs.Set(next)
	a.startMaterialSearch()
}

func (a *App) clearAllMaterialTags() {
	if a.selectedTagIDs.Peek() == "" {
		return
	}
	a.selectedTagIDs.Set("")
	a.startMaterialSearch()
}

func (a *App) openMaterialPreview(item Material) {
	itemCopy := item
	a.upsertPreviewTab(itemCopy)
	current := a.previewMaterial.Peek()
	if current != nil && current.ID == itemCopy.ID {
		a.previewMaterial.Set(&itemCopy)
		if a.previewError.Peek() != "" {
			a.reloadMaterialPreview()
		}
		return
	}
	a.previewMaterial.Set(&itemCopy)
	a.startMaterialPreview()
}

const maxPreviewTabs = 6

func (a *App) upsertPreviewTab(item Material) {
	var next []Material
	if snap := a.previewTabs.Peek(); snap != nil {
		next = make([]Material, 0, len(snap.Items)+1)
		replaced := false
		for _, existing := range snap.Items {
			if existing.ID == item.ID {
				next = append(next, item)
				replaced = true
				continue
			}
			next = append(next, existing)
		}
		if !replaced {
			if len(next) >= maxPreviewTabs {
				next = next[len(next)-maxPreviewTabs+1:]
			}
			next = append(next, item)
		}
	} else {
		next = []Material{item}
	}
	a.previewTabs.Set(&materialListSnapshot{Items: next})
}

func (a *App) closeMaterialPreviewTab(materialID string) {
	snap := a.previewTabs.Peek()
	if snap == nil || len(snap.Items) == 0 {
		a.closeMaterialPreview()
		return
	}
	next := make([]Material, 0, len(snap.Items))
	removedIndex := -1
	for idx, existing := range snap.Items {
		if existing.ID == materialID {
			removedIndex = idx
			continue
		}
		next = append(next, existing)
	}
	if len(next) == 0 {
		a.closeMaterialPreview()
		return
	}
	a.previewTabs.Set(&materialListSnapshot{Items: next})
	current := a.previewMaterial.Peek()
	if current != nil && current.ID == materialID {
		target := removedIndex
		if target >= len(next) {
			target = len(next) - 1
		}
		if target < 0 {
			target = 0
		}
		a.openMaterialPreview(next[target])
	}
}

func (a *App) togglePreviewExpandedWidth() {
	if a.previewWidth.Peek() >= previewExpandedWidth-20 {
		a.previewWidth.Set(previewDefaultWidth)
		return
	}
	a.previewWidth.Set(previewExpandedWidth)
}

func (a *App) reloadMaterialPreview() {
	if current := a.previewMaterial.Peek(); current != nil {
		if provider, ok := a.service.(videoFallbackProvider); ok {
			provider.InvalidateVideoPreview(current.ID)
		}
	}
	a.startMaterialPreview()
}

func (a *App) startMaterialPreview() {
	current := a.previewMaterial.Peek()
	if current == nil {
		return
	}
	a.previewPlayer.Set(nil)
	a.previewBitmap.Set(nil)
	a.previewError.Set("")
	a.previewNote.Set("")
	a.previewIsProxy.Set(false)
	a.previewUnsupported.Set(false)
	if !a.ServiceAvailable() || !a.signedIn.Peek() {
		a.previewLoading.Set(false)
		return
	}
	a.sequence++
	if a.mediaRevision.Peek() == 0 {
		a.refreshAuthorizedCatalog()
		a.previewLoading.Set(a.catalogBusy.Peek())
		if !a.catalogBusy.Peek() {
			a.previewError.Set(a.catalogStatus.Peek())
		}
		return
	}
	a.previewLoading.Set(true)
	a.previewRequest.Set(materialPreviewRequest{
		Sequence:   a.sequence,
		MaterialID: current.ID,
		Kind:       materialKind(*current),
	})
}

func (a *App) closeMaterialPreview() {
	a.previewPlayer.Set(nil)
	a.previewMaterial.Set(nil)
	a.previewTabs.Set(nil)
	a.previewBitmap.Set(nil)
	a.previewLoading.Set(false)
	a.previewError.Set("")
	a.previewNote.Set("")
	a.previewIsProxy.Set(false)
	a.previewUnsupported.Set(false)
	a.sequence++
	a.previewRequest.Set(materialPreviewRequest{})
}

func (a *App) stepMaterialPreview(offset int) {
	current := a.previewMaterial.Peek()
	if current == nil {
		return
	}
	var items []Material
	if a.selectedPage.Peek() == PageCollections {
		for _, entry := range a.filteredCollectionItems() {
			if !entry.Missing {
				items = append(items, entry.ToMaterial())
			}
		}
	} else if snapshot := a.materialsItems.Peek(); snapshot != nil {
		items = snapshot.Items
	}
	for idx, item := range items {
		if item.ID == current.ID {
			target := idx + offset
			if target < 0 || target >= len(items) {
				return
			}
			a.openMaterialPreview(items[target])
			return
		}
	}
}

func (a *App) toggleMaterialSelection(materialID string) {
	next := toggleSelectedTagID(a.selectedMaterialIDs.Peek(), materialID)
	a.selectedMaterialIDs.Set(next)
	a.selectionNotice.Set("")
}

func (a *App) clearMaterialSelection() {
	a.selectedMaterialIDs.Set("")
	a.selectionNotice.Set("")
}

func (a *App) selectAllVisibleMaterials() {
	snapshot := a.materialsItems.Peek()
	if snapshot == nil || len(snapshot.Items) == 0 {
		return
	}
	ids := make([]string, 0, len(snapshot.Items))
	for _, item := range snapshot.Items {
		if id := strings.TrimSpace(item.ID); id != "" {
			ids = append(ids, id)
		}
	}
	a.selectedMaterialIDs.Set(strings.Join(ids, ","))
	a.selectionNotice.Set("")
}

func (a *App) invertVisibleMaterialSelection() {
	snapshot := a.materialsItems.Peek()
	if snapshot == nil || len(snapshot.Items) == 0 {
		return
	}
	current := a.selectedMaterialIDs.Peek()
	next := make([]string, 0, len(snapshot.Items))
	for _, item := range snapshot.Items {
		id := strings.TrimSpace(item.ID)
		if id == "" || hasSelectedTagID(current, id) {
			continue
		}
		next = append(next, id)
	}
	a.selectedMaterialIDs.Set(strings.Join(next, ","))
	a.selectionNotice.Set("")
}

func (a *App) selectedMaterials() []Material {
	selectedKey := a.selectedMaterialIDs.Peek()
	snapshot := a.materialsItems.Peek()
	if selectedKey == "" || snapshot == nil {
		return nil
	}
	selectedIDs := parseSelectedTagIDs(selectedKey)
	byID := make(map[string]Material, len(snapshot.Items))
	for _, item := range snapshot.Items {
		byID[item.ID] = item
	}
	items := make([]Material, 0, len(selectedIDs))
	for _, id := range selectedIDs {
		if item, ok := byID[id]; ok {
			items = append(items, item)
		}
	}
	return items
}

func (a *App) materialDragData(entry mediaCardItem) transfer.Data {
	id := strings.TrimSpace(entry.Material.ID)
	if entry.Missing || id == "" {
		return transfer.Data{}
	}
	if !hasSelectedTagID(a.selectedMaterialIDs.Peek(), id) {
		return a.dragFiles([]string{id}, 0)
	}
	return a.dragFiles(a.selectedResourceIDs(), 0)
}

func (a *App) selectedResourceIDs() []string {
	selected := a.selectedMaterials()
	ids := make([]string, 0, len(selected))
	for _, item := range selected {
		ids = append(ids, item.ID)
	}
	return ids
}

func (a *App) dragFiles(ids []string, skipped int) transfer.Data {
	a.dragNotice.Set("")
	provider, ok := a.service.(materialDragPathProvider)
	if !ok || !a.signedIn.Peek() || a.catalogBusy.Peek() {
		a.dragNotice.Set("只读工作区尚未就绪，请检查挂载状态。")
		return transfer.Data{}
	}
	if len(ids) == 0 {
		a.dragNotice.Set("没有可拖出的素材。")
		return transfer.Data{}
	}
	result, err := provider.ResolveMaterialDragPaths(context.Background(), ids)
	if err != nil {
		a.dragNotice.Set("请先在设置中检查只读工作区并刷新授权目录。")
		return transfer.Data{}
	}
	if len(result.Paths) == 0 {
		a.dragNotice.Set("所选素材当前不可用，请刷新授权目录。")
		return transfer.Data{}
	}
	data, err := transfer.FileData(result.Paths...)
	if err != nil {
		a.dragNotice.Set("挂载路径无效，无法拖出素材。")
		return transfer.Data{}
	}
	skipped += len(result.MissingIDs)
	if skipped > 0 {
		a.dragNotice.Set(fmt.Sprintf("可拖出 %d 项，已跳过 %d 项不可用素材", len(result.Paths), skipped))
	}
	return data
}

func (a *App) previewFirstSelectedMaterial() {
	items := a.selectedMaterials()
	if len(items) == 0 {
		return
	}
	a.openMaterialPreview(items[0])
}

func (a *App) downloadSingleMaterial(item Material) {
	if !a.ServiceAvailable() || !a.signedIn.Peek() || a.downloadBusy.Peek() {
		return
	}
	id := strings.TrimSpace(item.ID)
	if id == "" {
		return
	}
	a.startMaterialDownload([]string{id}, sanitizeSuggestedDownloadName(materialName(item), false), false)
}

func (a *App) downloadSelectedMaterials() {
	if !a.ServiceAvailable() || !a.signedIn.Peek() || a.downloadBusy.Peek() {
		return
	}
	items := a.selectedMaterials()
	if len(items) == 0 {
		return
	}
	if len(items) == 1 {
		a.downloadSingleMaterial(items[0])
		return
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(item.ID); trimmed != "" {
			ids = append(ids, trimmed)
		}
	}
	if len(ids) == 0 {
		return
	}
	suggested := fmt.Sprintf("StudioX素材-%d项-%s.zip", len(ids), time.Now().Format("20060102-150405"))
	a.startMaterialDownload(ids, suggested, true)
}

func (a *App) startMaterialDownload(ids []string, suggestedName string, isArchive bool) {
	a.sequence++
	a.downloadBusy.Set(true)
	a.downloadIsArchive.Set(isArchive)
	a.downloadItemCount.Set(len(ids))
	a.downloadStatus.Set("")
	a.downloadError.Set("")
	a.downloadRequest.Set(materialDownloadRequest{
		Sequence:      a.sequence,
		MaterialIDs:   strings.Join(ids, ","),
		SuggestedName: suggestedName,
		ItemCount:     len(ids),
		IsArchive:     isArchive,
	})
}

func (a *App) clearDownloadNotice() {
	a.downloadStatus.Set("")
	a.downloadError.Set("")
}

func sanitizeSuggestedDownloadName(name string, isArchive bool) string {
	cleaned := strings.TrimSpace(name)
	cleaned = strings.NewReplacer("/", "_", "\\", "_", ":", "_", "\n", "", "\r", "").Replace(cleaned)
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		if isArchive {
			return "StudioX素材.zip"
		}
		return "material"
	}
	if isArchive && !strings.HasSuffix(strings.ToLower(cleaned), ".zip") {
		cleaned += ".zip"
	}
	return cleaned
}

func (a *App) hasMoreMaterials() bool {
	page := a.materialsPageNumber.Get()
	size := a.searchRequest.Get().PageSize
	return page > 0 && size > 0 && page*size < a.materialsTotal.Get()
}

func (a *App) StartSessionRestore() {
	if !a.ServiceAvailable() {
		return
	}
	if _, ok := a.service.(sessionRestorer); !ok {
		return
	}
	a.sequence++
	a.loginBusy.Set(true)
	a.loginError.Set("")
	a.restoreRequest.Set(a.sequence)
}

func (a *App) refreshAuthorizedCatalog() {
	if !a.ServiceAvailable() || !a.signedIn.Peek() || a.signOutBusy.Peek() || a.catalogBusy.Peek() || a.recovery.quitting || a.recovery.offline {
		return
	}
	a.recovery.cancel()
	a.sequence++
	a.serviceStatus.Set("正在核对授权")
	a.catalogBusy.Set(true)
	if a.mediaRevision.Peek() != 0 {
		a.suspendPreviews("正在核对素材授权…")
	}
	if a.previewMaterial.Peek() != nil {
		a.previewLoading.Set(true)
	}
	a.catalogRequest.Set(a.sequence)
}

func (a *App) refreshDiagnostics() {
	if !a.ServiceAvailable() {
		return
	}
	a.sequence++
	a.diagnosticsRequest.Set(a.sequence)
}

func (a *App) refreshRuntimeOverview() {
	if !a.ServiceAvailable() {
		return
	}
	if _, ok := a.service.(runtimeOverviewProvider); !ok {
		return
	}
	a.sequence++
	a.runtimeRequest.Set(a.sequence)
}

func (a *App) clearMediaCache() {
	if !a.ServiceAvailable() || a.cacheClearBusy.Peek() {
		return
	}
	if _, ok := a.service.(cacheManager); !ok {
		a.cacheClearStatus.Set("当前运行模式未接入本地缓存管理。")
		return
	}
	a.sequence++
	a.cacheClearBusy.Set(true)
	a.cacheClearStatus.Set("")
	a.cacheClearReq.Set(a.sequence)
}

func (a *App) fetchLogin(ctx context.Context, sequence uint64) (loginOutcome, error) {
	if sequence == 0 || !a.ServiceAvailable() {
		return loginOutcome{Sequence: sequence}, nil
	}
	a.credentialsMu.Lock()
	credentials, ok := a.credentialsByID[sequence]
	delete(a.credentialsByID, sequence)
	a.credentialsMu.Unlock()
	if !ok {
		return loginOutcome{Sequence: sequence, Error: "登录请求已失效，请重试。"}, nil
	}
	account, err := a.service.SignIn(ctx, credentials.username, credentials.password)
	if err != nil {
		return loginOutcome{Sequence: sequence, Error: loginFailureMessage(err)}, nil
	}
	if strings.TrimSpace(account.ID) == "" {
		return loginOutcome{Sequence: sequence, Error: "登录响应缺少账号身份，请联系管理员。"}, nil
	}
	return loginOutcome{Sequence: sequence, Account: account}, nil
}

type publicCodeError interface {
	PublicCode() string
}

func loginFailureMessage(err error) string {
	var codedError publicCodeError
	if !errors.As(err, &codedError) {
		return "登录失败，请检查账号密码或连接状态。"
	}

	switch codedError.PublicCode() {
	case "invalid_request":
		return "账号或密码不正确，或该账号未开通员工端登录。"
	case "unauthorized":
		return "当前登录凭据未被接受，请重新登录。"
	case "forbidden":
		return "账号已停用或没有登录权限。"
	case "not_found":
		return "该账号未开通员工端登录，或登录接口不可用。"
	case "transport", "timeout":
		return "连接本地 Cloud 服务失败，请确认服务正在运行。"
	case "rate_limited":
		return "登录尝试过于频繁，请稍后重试。"
	case "invalid_config":
		return "安全凭据存储失败，请检查 macOS 钥匙串访问权限。"
	case "invalid_response":
		return "Cloud 登录接口返回了无法识别的数据格式。"
	case "server":
		return "Cloud 服务暂时无法完成登录，请稍后重试。"
	default:
		return "登录失败，请检查账号密码或连接状态。"
	}
}

func materialFailureMessage(err error) string {
	var codedError publicCodeError
	if !errors.As(err, &codedError) {
		return "素材加载失败，请检查连接后重试。"
	}
	switch codedError.PublicCode() {
	case "unauthorized":
		return "登录状态已失效，请重新登录后重试。"
	case "forbidden":
		return "当前账号没有访问这些素材的权限。"
	case "transport", "timeout":
		return "连接本地 Cloud 服务失败，请检查服务连接后重试。"
	case "invalid_response":
		return "Cloud 素材列表返回了无法识别的数据格式。"
	case "not_found":
		return "Cloud 素材列表接口不可用，请检查客户端配置。"
	case "rate_limited":
		return "素材请求过于频繁，请稍后重试。"
	case "invalid_config":
		return "Cloud 连接配置无效，请检查客户端配置。"
	default:
		return "素材加载失败，请检查连接后重试。"
	}
}

func (a *App) fetchRestore(ctx context.Context, sequence uint64) (restoreOutcome, error) {
	if sequence == 0 || !a.ServiceAvailable() {
		return restoreOutcome{Sequence: sequence}, nil
	}
	restorer, ok := a.service.(sessionRestorer)
	if !ok {
		return restoreOutcome{Sequence: sequence}, nil
	}
	account, err := restorer.RestoreSession(ctx)
	if err != nil {
		return restoreOutcome{Sequence: sequence, Error: "无法恢复已有会话，请检查网络后手动登录。"}, nil
	}
	return restoreOutcome{Sequence: sequence, Account: account}, nil
}

func (a *App) fetchSignOut(ctx context.Context, sequence uint64) (signOutOutcome, error) {
	if sequence == 0 || !a.ServiceAvailable() {
		return signOutOutcome{Sequence: sequence}, nil
	}
	if err := a.service.SignOut(ctx); err != nil {
		return signOutOutcome{Sequence: sequence, Success: true, Error: "会话已清除，但挂载或云端清理未完成，请关闭剪辑软件后重试。"}, nil
	}
	return signOutOutcome{Sequence: sequence, Success: true}, nil
}

func (a *App) fetchMaterials(ctx context.Context, request SearchRequest) (materialsOutcome, error) {
	if request.Sequence == 0 || !a.ServiceAvailable() {
		return materialsOutcome{Sequence: request.Sequence, Empty: true}, nil
	}
	pageNumber := request.Page
	if pageNumber < 1 {
		pageNumber = 1
	}
	pageSize := request.PageSize
	if pageSize < 1 {
		pageSize = a.pageSize.Peek()
	}
	result, err := a.service.SearchMaterials(ctx, MaterialQuery{
		Keyword:          request.Keyword,
		Filter:           request.Filter,
		TagIDs:           parseSelectedTagIDs(request.TagIDsKey),
		UploadTimeStart:  request.UploadTimeStart,
		UploadTimeEnd:    request.UploadTimeEnd,
		OrderBy:          request.OrderBy,
		OrderByDirection: request.OrderByDirection,
		Page:             pageNumber,
		PageSize:         pageSize,
	})
	if err != nil {
		return materialsOutcome{Sequence: request.Sequence, Empty: true, Page: pageNumber, Error: materialFailureMessage(err)}, nil
	}
	if len(result.Items) == 0 {
		return materialsOutcome{Sequence: request.Sequence, Empty: true, Page: result.Page, Total: result.Total, PageSize: result.PageSize}, nil
	}
	return materialsOutcome{
		Sequence: request.Sequence,
		Items:    &materialListSnapshot{Items: append([]Material(nil), result.Items...)}, Empty: false,
		Page: result.Page, Total: result.Total, PageSize: result.PageSize,
	}, nil
}

func (a *App) fetchMaterialTags(ctx context.Context, sequence uint64) (materialTagsOutcome, error) {
	if sequence == 0 || !a.ServiceAvailable() {
		return materialTagsOutcome{Sequence: sequence}, nil
	}
	groups, err := a.service.ListMaterialTags(ctx)
	if err != nil {
		return materialTagsOutcome{Sequence: sequence, Error: materialTagsFailureMessage(err)}, nil
	}
	copied := make([]MaterialTagGroup, len(groups))
	for idx, group := range groups {
		copied[idx] = MaterialTagGroup{
			ID:      group.ID,
			Name:    group.Name,
			AllIDs:  append([]string(nil), group.AllIDs...),
			Options: append([]MaterialTagOption(nil), group.Options...),
		}
	}
	return materialTagsOutcome{
		Sequence: sequence,
		Groups:   &materialTagGroupsSnapshot{Groups: copied},
	}, nil
}

func (a *App) fetchMaterialPreview(ctx context.Context, request materialPreviewRequest) (materialPreviewOutcome, error) {
	if request.Sequence == 0 || strings.TrimSpace(request.MaterialID) == "" || !a.ServiceAvailable() {
		return materialPreviewOutcome{Sequence: request.Sequence, MaterialID: request.MaterialID, Kind: request.Kind}, nil
	}
	provider, ok := a.service.(materialPreviewProvider)
	if !ok {
		if request.Kind == "image" || request.Kind == "video" {
			data, err := a.service.LoadMaterialPoster(ctx, request.MaterialID)
			if err == nil && len(data) > 0 {
				bitmap, decodeErr := ui.DecodeBitmapScaled(data, 1280)
				clear(data)
				if decodeErr == nil {
					return materialPreviewOutcome{
						Sequence:   request.Sequence,
						MaterialID: request.MaterialID,
						Kind:       request.Kind,
						Bitmap:     bitmap,
					}, nil
				}
			}
			clear(data)
		}
		return materialPreviewOutcome{
			Sequence:    request.Sequence,
			MaterialID:  request.MaterialID,
			Kind:        request.Kind,
			Unsupported: true,
			Note:        "当前运行模式暂未接入媒体预览服务。",
		}, nil
	}

	var preview MaterialPreview
	var err error
	if fallback, ok := a.service.(videoFallbackProvider); ok && request.Source {
		preview, err = fallback.LoadCompatibleVideo(ctx, request.MaterialID)
	} else {
		preview, err = provider.LoadMaterialPreview(ctx, request.MaterialID, request.Kind)
	}
	if err != nil {
		clear(preview.ImageBytes)
		if preview.Player != nil {
			a.postUI(preview.Player.Close)
		}
		return materialPreviewOutcome{
			Sequence:       request.Sequence,
			MaterialID:     request.MaterialID,
			Kind:           request.Kind,
			Error:          materialPreviewFailureMessage(err),
			PlaybackFailed: errors.Is(err, ErrVideoPlayback),
		}, nil
	}

	var bitmap *ui.Bitmap
	if len(preview.ImageBytes) > 0 {
		decoded, decodeErr := ui.DecodeBitmapScaled(preview.ImageBytes, 1280)
		clear(preview.ImageBytes)
		if decodeErr == nil {
			bitmap = decoded
		} else if preview.Player == nil {
			return materialPreviewOutcome{
				Sequence:   request.Sequence,
				MaterialID: request.MaterialID,
				Kind:       request.Kind,
				Error:      "预览图片解码失败，请重试。",
			}, nil
		}
	}
	return materialPreviewOutcome{
		Sequence:       request.Sequence,
		MaterialID:     request.MaterialID,
		Kind:           request.Kind,
		Bitmap:         bitmap,
		Player:         preview.Player,
		IsProxyPreview: preview.IsProxyPreview,
		Unsupported:    preview.Unsupported,
		Note:           preview.Note,
	}, nil
}

func materialPreviewFailureMessage(err error) string {
	var codedError publicCodeError
	if !errors.As(err, &codedError) {
		return "素材预览加载失败，请检查连接后重试。"
	}
	switch codedError.PublicCode() {
	case "unauthorized":
		return "登录状态已失效，请重新登录后重试。"
	case "forbidden":
		return "当前账号没有预览该素材的权限。"
	case "preview_preparing":
		return "预览文件正在生成中，请稍后重试。"
	case "preview_unavailable":
		return "当前素材暂无可用的在线预览流。"
	case "transport", "timeout":
		return "预览流连接超时，请检查网络后重试。"
	case "invalid_response":
		return "预览服务返回了无法识别的响应。"
	default:
		return "素材预览加载失败，请检查连接后重试。"
	}
}

func (a *App) performMaterialDownload(ctx context.Context, request materialDownloadRequest) (materialDownloadOutcome, error) {
	if request.Sequence == 0 || strings.TrimSpace(request.MaterialIDs) == "" {
		return materialDownloadOutcome{Sequence: request.Sequence}, nil
	}
	downloader, ok := a.service.(materialDownloader)
	if !ok {
		return materialDownloadOutcome{
			Sequence:  request.Sequence,
			IsArchive: request.IsArchive,
			ItemCount: request.ItemCount,
			Error:     "当前客户端未启用素材下载服务。",
		}, nil
	}
	if a.chooseSavePath == nil {
		return materialDownloadOutcome{
			Sequence:  request.Sequence,
			IsArchive: request.IsArchive,
			ItemCount: request.ItemCount,
			Error:     "当前环境无法打开保存文件窗口。",
		}, nil
	}
	destinationPath, err := a.chooseSavePath(request.SuggestedName, request.IsArchive)
	if err != nil {
		return materialDownloadOutcome{
			Sequence:  request.Sequence,
			IsArchive: request.IsArchive,
			ItemCount: request.ItemCount,
			Error:     "无法选择保存位置，请重试。",
		}, nil
	}
	destinationPath = strings.TrimSpace(destinationPath)
	if destinationPath == "" {
		return materialDownloadOutcome{
			Sequence:  request.Sequence,
			IsArchive: request.IsArchive,
			ItemCount: request.ItemCount,
			Canceled:  true,
		}, nil
	}
	ids := parseSelectedTagIDs(request.MaterialIDs)
	if len(ids) == 0 {
		return materialDownloadOutcome{
			Sequence:  request.Sequence,
			IsArchive: request.IsArchive,
			ItemCount: request.ItemCount,
			Error:     "未选择可下载的素材。",
		}, nil
	}
	var result MaterialDownloadResult
	if request.IsArchive || len(ids) > 1 {
		result, err = downloader.DownloadMaterialsPackage(ctx, ids, destinationPath)
	} else {
		result, err = downloader.DownloadMaterial(ctx, ids[0], destinationPath)
	}
	if err != nil {
		return materialDownloadOutcome{
			Sequence:  request.Sequence,
			IsArchive: request.IsArchive,
			ItemCount: len(ids),
			Error:     materialDownloadFailureMessage(err, request.IsArchive || len(ids) > 1),
		}, nil
	}
	fileName := strings.TrimSpace(result.FileName)
	if fileName == "" {
		fileName = filepath.Base(destinationPath)
	}
	itemCount := result.ItemCount
	if itemCount <= 0 {
		itemCount = len(ids)
	}
	return materialDownloadOutcome{
		Sequence:     request.Sequence,
		FileName:     fileName,
		BytesWritten: result.BytesWritten,
		ItemCount:    itemCount,
		IsArchive:    result.IsArchive || request.IsArchive || len(ids) > 1,
	}, nil
}

func materialDownloadFailureMessage(err error, isArchive bool) string {
	var codedError publicCodeError
	if errors.As(err, &codedError) {
		switch codedError.PublicCode() {
		case "unauthorized":
			return "登录状态已失效，请重新登录后再下载。"
		case "forbidden":
			return "当前账号无权下载所选素材。"
		case "not_found":
			return "所选素材不存在或已失效，请刷新素材库后重试。"
		case "transport", "timeout":
			return "下载连接中断，请检查网络后重试。"
		case "invalid_response":
			return "下载服务返回了无法识别的响应。"
		}
	}
	if errors.Is(err, context.Canceled) {
		return "下载已取消。"
	}
	if isArchive {
		return "打包下载失败，请检查所选素材状态后重试。"
	}
	return "文件下载失败，请稍后重试。"
}

func materialTagsFailureMessage(err error) string {
	var codedError publicCodeError
	if !errors.As(err, &codedError) {
		return "素材分类加载失败，请检查连接后重试。"
	}
	switch codedError.PublicCode() {
	case "unauthorized":
		return "登录状态已失效，请重新登录后重试。"
	case "forbidden":
		return "当前账号没有查看素材分类的权限。"
	case "transport", "timeout":
		return "加载素材分类失败，请检查服务连接后重试。"
	case "invalid_response":
		return "素材分类接口返回了无法识别的数据格式。"
	case "not_found":
		return "素材分类接口不可用，请检查客户端配置。"
	case "rate_limited":
		return "素材分类请求过于频繁，请稍后重试。"
	default:
		return "素材分类加载失败，请检查连接后重试。"
	}
}

func parseSelectedTagIDs(key string) []string {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	parts := strings.Split(key, ",")
	ids := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		id := strings.TrimSpace(part)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

func hasSelectedTagID(key, targetID string) bool {
	targetID = strings.TrimSpace(targetID)
	if targetID == "" || key == "" {
		return false
	}
	for _, id := range parseSelectedTagIDs(key) {
		if id == targetID {
			return true
		}
	}
	return false
}

func hasAnySelectedTagID(key string, groupIDs []string) bool {
	if key == "" || len(groupIDs) == 0 {
		return false
	}
	selected := make(map[string]struct{})
	for _, id := range parseSelectedTagIDs(key) {
		selected[id] = struct{}{}
	}
	for _, id := range groupIDs {
		if _, ok := selected[id]; ok {
			return true
		}
	}
	return false
}

func toggleSelectedTagID(key, targetID string) string {
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return key
	}
	ids := parseSelectedTagIDs(key)
	next := make([]string, 0, len(ids)+1)
	removed := false
	for _, id := range ids {
		if id == targetID {
			removed = true
			continue
		}
		next = append(next, id)
	}
	if !removed {
		next = append(next, targetID)
	}
	return strings.Join(next, ",")
}

func clearGroupTagIDs(key string, groupIDs []string) string {
	if key == "" || len(groupIDs) == 0 {
		return key
	}
	excluded := make(map[string]struct{}, len(groupIDs))
	for _, id := range groupIDs {
		excluded[id] = struct{}{}
	}
	ids := parseSelectedTagIDs(key)
	next := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, drop := excluded[id]; drop {
			continue
		}
		next = append(next, id)
	}
	return strings.Join(next, ",")
}

func pruneSelectedTagIDs(key string, groups []MaterialTagGroup) string {
	if key == "" {
		return ""
	}
	valid := make(map[string]struct{})
	for _, group := range groups {
		for _, id := range group.AllIDs {
			valid[id] = struct{}{}
		}
		for _, option := range group.Options {
			valid[option.ID] = struct{}{}
		}
	}
	ids := parseSelectedTagIDs(key)
	next := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := valid[id]; ok {
			next = append(next, id)
		}
	}
	return strings.Join(next, ",")
}

func pruneSelectedMaterialIDs(key string, snapshot *materialListSnapshot) string {
	if key == "" || snapshot == nil || len(snapshot.Items) == 0 {
		return ""
	}
	valid := make(map[string]struct{}, len(snapshot.Items))
	for _, item := range snapshot.Items {
		valid[item.ID] = struct{}{}
	}
	ids := parseSelectedTagIDs(key)
	next := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := valid[id]; ok {
			next = append(next, id)
		}
	}
	return strings.Join(next, ",")
}

const mountUnavailableText = "目录已同步 · 暂不支持只读挂载"

func (a *App) fetchAuthorizedCatalog(ctx context.Context, sequence uint64) (catalogOutcome, error) {
	if sequence == 0 || !a.ServiceAvailable() {
		return catalogOutcome{Sequence: sequence}, nil
	}
	count, err := a.service.RefreshAuthorizedCatalog(ctx)
	if err != nil {
		message := "授权目录同步失败，请重试。"
		switch {
		case errors.Is(err, ErrMountBusy):
			message = "旧挂载待卸载，请关闭占用素材后刷新。"
		case errors.Is(err, ErrDriveOccupied):
			message = "工作区盘符被占用，请释放后刷新。"
		case errors.Is(err, ErrMountUnavailable):
			message = mountUnavailableText
		case errors.Is(err, ErrMountFailed):
			message = "只读工作区挂载失败，请重试。"
		}
		ready := errors.Is(err, ErrDriveOccupied) || errors.Is(err, ErrMountUnavailable) || (errors.Is(err, ErrMountBusy) && count > 0)
		var coded publicCodeError
		transient := errors.As(err, &coded) && (coded.PublicCode() == "transport" || coded.PublicCode() == "timeout")
		return catalogOutcome{Sequence: sequence, Error: message, Ready: ready, Transient: transient}, nil
	}
	return catalogOutcome{Sequence: sequence, Count: count, Ready: true}, nil
}

func (a *App) fetchCollections(ctx context.Context, request collectionListRequest) (collectionsOutcome, error) {
	sequence := request.Sequence
	if sequence == 0 || !a.ServiceAvailable() {
		return collectionsOutcome{Sequence: sequence, Empty: true}, nil
	}
	load := a.service.ListCollections
	if request.Shared {
		provider, ok := a.service.(sharedCollectionProvider)
		if !ok {
			return collectionsOutcome{Sequence: sequence, Empty: true, Error: "当前客户端暂不支持共享合集。"}, nil
		}
		load = provider.ListSharedCollections
	}
	items, err := load(ctx)
	if err != nil {
		return collectionsOutcome{Sequence: sequence, Empty: true, Error: "合集加载失败，请检查连接后重试。"}, nil
	}
	if len(items) == 0 {
		return collectionsOutcome{
			Sequence: sequence,
			Items:    &collectionListSnapshot{},
			Empty:    true,
		}, nil
	}
	lines := make([]string, 0, len(items))
	for _, item := range items {
		label := item.Name
		if label == "" {
			label = item.ID
		}
		lines = append(lines, fmt.Sprintf("•  %s    %d 项", label, item.ItemCount))
	}
	return collectionsOutcome{
		Sequence: sequence,
		Items:    &collectionListSnapshot{Items: items},
		Text:     strings.Join(lines, "\n"),
		Empty:    false,
	}, nil
}

func (a *App) fetchDiagnostics(ctx context.Context, sequence uint64) (diagnosticsOutcome, error) {
	if sequence == 0 || !a.ServiceAvailable() {
		return diagnosticsOutcome{Sequence: sequence, Summary: "尚未生成诊断信息"}, nil
	}
	diagnostics, err := a.service.LoadDiagnostics(ctx)
	if err != nil {
		return diagnosticsOutcome{Sequence: sequence, Summary: "诊断读取失败", Error: "诊断信息暂时不可用，请稍后重试。"}, nil
	}
	return diagnosticsOutcome{Sequence: sequence, Summary: diagnostics.Summary, Details: diagnostics.Details}, nil
}

func (a *App) fetchRuntimeOverview(ctx context.Context, sequence uint64) (runtimeOverviewOutcome, error) {
	if sequence == 0 || !a.ServiceAvailable() {
		return runtimeOverviewOutcome{Sequence: sequence, Overview: defaultRuntimeOverview()}, nil
	}
	provider, ok := a.service.(runtimeOverviewProvider)
	if !ok {
		return runtimeOverviewOutcome{Sequence: sequence, Overview: defaultRuntimeOverview()}, nil
	}
	overview, err := provider.LoadRuntimeOverview(ctx)
	if err != nil {
		return runtimeOverviewOutcome{Sequence: sequence, Error: "运行状态暂时不可用，请稍后重试。"}, nil
	}
	if overview.Platform == "" {
		overview.Platform = runtime.GOOS + "/" + runtime.GOARCH
	}
	if overview.GoVersion == "" {
		overview.GoVersion = runtime.Version()
	}
	if overview.CredentialStore == "" {
		overview.CredentialStore = defaultRuntimeOverview().CredentialStore
	}
	return runtimeOverviewOutcome{Sequence: sequence, Overview: overview}, nil
}

func (a *App) fetchClearMediaCache(ctx context.Context, sequence uint64) (cacheClearOutcome, error) {
	if sequence == 0 || !a.ServiceAvailable() {
		return cacheClearOutcome{Sequence: sequence}, nil
	}
	manager, ok := a.service.(cacheManager)
	if !ok {
		return cacheClearOutcome{Sequence: sequence, Error: "当前运行模式未接入本地缓存管理。"}, nil
	}
	summary, err := manager.ClearMediaCache(ctx)
	if errors.Is(err, ErrMountBusy) {
		return cacheClearOutcome{Sequence: sequence, Error: "工作区仍在使用，请先关闭剪辑软件中的素材再清理。"}, nil
	}
	if err != nil {
		return cacheClearOutcome{Sequence: sequence, Error: "清理缓存失败，请稍后重试。"}, nil
	}
	return cacheClearOutcome{Sequence: sequence, Summary: summary}, nil
}

func pageTitle(page Page) string {
	switch page {
	case PageMaterials:
		return "素材库"
	case PageUploadVideos:
		return "上传成片"
	case PageCollections:
		return "我的合集"
	case PageSettings:
		return "设置"
	default:
		return AppDisplayName
	}
}

func displayValue(value string) string {
	if strings.TrimSpace(value) == "" {
		return "未提供"
	}
	return value
}

func accountDisplayName(account Account) string {
	if strings.TrimSpace(account.DisplayName) != "" {
		return account.DisplayName
	}
	if strings.TrimSpace(account.ID) != "" {
		return account.ID
	}
	return AppDisplayName + " 用户"
}

func accountAvatarMark(account Account) string {
	name := strings.TrimSpace(accountDisplayName(account))
	parts := strings.Fields(name)
	if len(parts) > 1 {
		return strings.ToUpper(string([]rune(parts[0])[0]) + string([]rune(parts[1])[0]))
	}
	if name != "" {
		return string([]rune(name)[0])
	}
	return "S"
}

func (a *App) showAbout() {
	if a.signedIn.Peek() {
		a.openSettingsSection(settingsAbout)
		return
	}
	mygo.App.ShowAboutPanel(mygo.AboutPanelOptions{
		ApplicationName:    AppDisplayName,
		ApplicationVersion: Version,
	})
}

func (a *App) macOSApplicationMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: AppDisplayName,
			Role:  mygo.RoleAppMenu,
			Submenu: []*mygo.MenuItem{
				{
					Label: "关于 " + AppDisplayName,
					Click: func(*mygo.MenuItem, *mygo.Window) {
						a.showAbout()
					},
				},
				mygo.Separator(),
				{
					Label:       "设置…",
					Accelerator: "Cmd+,",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						if a.signedIn.Peek() {
							a.openSettings()
						}
					},
				},
				mygo.Separator(),
				{Role: mygo.RoleServices},
				mygo.Separator(),
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			},
		},
		{
			Label: "文件",
			Role:  mygo.RoleFileMenu,
			Submenu: []*mygo.MenuItem{
				{
					Label: "上传成片",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						if a.signedIn.Peek() {
							a.openUploadVideosPage()
						}
					},
				},
				{
					Label:       "刷新授权目录",
					Accelerator: "Cmd+R",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						if a.signedIn.Peek() {
							a.refreshAuthorizedCatalog()
						}
					},
				},
				mygo.Separator(),
				{Role: mygo.RoleClose},
			},
		},
		{
			Label: "编辑",
			Role:  mygo.RoleEditMenu,
		},
		{
			Label: "视图",
			Role:  mygo.RoleViewMenu,
			Submenu: []*mygo.MenuItem{
				{
					Label:       "切换侧边栏",
					Accelerator: "Cmd+\\",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						if a.signedIn.Peek() && a.selectedPage.Peek() != PageSettings {
							a.setSidebarExpanded(!a.sidebarExpanded.Peek())
						}
					},
				},
				mygo.Separator(),
				{
					Label:       "后退",
					Accelerator: "Cmd+[",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						if a.signedIn.Peek() {
							a.goBack()
						}
					},
				},
				{
					Label:       "前进",
					Accelerator: "Cmd+]",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						if a.signedIn.Peek() {
							a.goForward()
						}
					},
				},
				mygo.Separator(),
				{Role: mygo.RoleToggleFullScreen},
			},
		},
		{
			Label: "窗口",
			Role:  mygo.RoleWindowMenu,
		},
		{
			Label: "帮助",
			Role:  mygo.RoleHelp,
			Submenu: []*mygo.MenuItem{
				{
					Label: "连接诊断",
					Click: func(*mygo.MenuItem, *mygo.Window) {
						if a.signedIn.Peek() {
							a.openDiagnostics()
						}
					},
				},
				{
					Label: "关于 " + AppDisplayName,
					Click: func(*mygo.MenuItem, *mygo.Window) {
						a.showAbout()
					},
				},
			},
		},
	})
}

func Run(service ...Service) error {
	app := NewApp(service...)
	app.SetPreferencesStore(defaultPreferencesStore())
	app.applyThemeSource = mygo.Theme.SetSource
	app.StartSessionRestore()
	mygo.App.SetName(AppDisplayName)
	mygo.App.SetVersion(Version)
	mygo.App.SetLanguages("zh-Hans")
	mygo.Theme.SetSource(themeSourceForMode(app.themeMode.Peek()))
	mygo.App.WhenReady(func() {
		if runtime.GOOS == "darwin" {
			mygo.App.SetMenu(app.macOSApplicationMenu())
		}
		window := mygo.NewWindow(mygo.WindowOptions{
			Title:          AppDisplayName,
			Width:          1120,
			Height:         760,
			MinWidth:       900,
			MinHeight:      620,
			StateKey:       "studiox-main",
			TitleBarStyle:  mygo.TitleBarHiddenInset,
			TitleBarHeight: windowBandMinHeight,
			Content:        ui.View(app.View),
		})
		showMainWindow := func() {
			if window.IsMinimized() {
				window.Restore()
			}
			window.Show()
			window.Focus()
		}
		mygo.App.OnSecondInstance(func([]string, string) { showMainWindow() })
		mygo.App.OnActivate(func(visible bool) {
			if !visible {
				showMainWindow()
			}
		})
		app.attachLifecycle(window, showMainWindow)
		app.applyVibrancy = func(enabled bool) {
			if enabled {
				window.SetVibrancy(mygo.VibrancyMenu)
				return
			}
			window.SetVibrancy(mygo.VibrancyNone)
		}
		app.chooseSavePath = func(suggestedName string, isArchive bool) (string, error) {
			defaultPath := suggestedName
			if downloadsDir, err := mygo.App.Path(mygo.PathDownloads); err == nil && strings.TrimSpace(downloadsDir) != "" {
				defaultPath = filepath.Join(downloadsDir, suggestedName)
			}
			opts := mygo.SaveDialogOptions{
				Parent:            window,
				Title:             "保存素材文件",
				DefaultPath:       defaultPath,
				ButtonLabel:       "保存",
				CreateDirectories: true,
			}
			if isArchive {
				opts.Title = "保存打包素材"
				opts.Filters = []mygo.FileFilter{{Name: "ZIP 压缩包", Extensions: []string{"zip"}}}
			}
			return mygo.Dialog.Save(opts)
		}
		app.chooseVideoFiles = func() ([]string, error) {
			defaultDir := ""
			if dir, err := mygo.App.Path(mygo.PathDownloads); err == nil {
				defaultDir = strings.TrimSpace(dir)
			}
			return mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:      window,
				Title:       "选择成片 MP4 文件",
				DefaultPath: defaultDir,
				ButtonLabel: "添加到队列",
				Multiple:    true,
				Filters:     []mygo.FileFilter{{Name: "MP4 视频", Extensions: []string{"mp4"}}},
			})
		}
		app.chooseVideoDir = func() (string, error) {
			defaultDir := ""
			if dir, err := mygo.App.Path(mygo.PathDownloads); err == nil {
				defaultDir = strings.TrimSpace(dir)
			}
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
				Parent:      window,
				Title:       "选择成片文件夹",
				DefaultPath: defaultDir,
				ButtonLabel: "扫描文件夹",
				Directory:   true,
			})
			if err != nil || len(paths) == 0 {
				return "", err
			}
			return paths[0], nil
		}
		app.openFeishuOAuth = func(authURL string, onTicket func(string), onCancel func()) {
			var settled atomic.Bool
			popup := mygo.NewWindow(mygo.WindowOptions{
				Title:  "飞书快捷登录",
				URL:    authURL,
				Width:  560,
				Height: 680,
				Parent: window,
			})
			handleURL := func(rawURL string) bool {
				ticket := extractFeishuTicket(rawURL)
				if ticket == "" {
					return false
				}
				if settled.CompareAndSwap(false, true) {
					popup.Close()
					if onTicket != nil {
						onTicket(ticket)
					}
				}
				return true
			}
			if page := popup.Page(); page != nil {
				page.OnWillNavigate(func(event *mygo.NavigateEvent) {
					if handleURL(event.URL) {
						event.PreventDefault()
					}
				})
				page.OnDidNavigate(func(rawURL string) {
					handleURL(rawURL)
				})
			}
			popup.OnClosed(func() {
				if settled.CompareAndSwap(false, true) && onCancel != nil {
					onCancel()
				}
			})
		}
		app.applyVibrancy(app.translucentSide.Peek())
	})
	return mygo.App.Run()
}

func extractFeishuTicket(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	if ticket := strings.TrimSpace(parsed.Query().Get("feishu_ticket")); isValidFeishuTicket(ticket) {
		return ticket
	}
	if idx := strings.Index(parsed.Fragment, "?"); idx >= 0 {
		if values, err := url.ParseQuery(parsed.Fragment[idx+1:]); err == nil {
			if ticket := strings.TrimSpace(values.Get("feishu_ticket")); isValidFeishuTicket(ticket) {
				return ticket
			}
		}
	}
	return ""
}

func isValidFeishuTicket(ticket string) bool {
	if len(ticket) != 64 {
		return false
	}
	for i := 0; i < len(ticket); i++ {
		ch := ticket[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return false
		}
	}
	return true
}
