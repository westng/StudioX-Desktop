package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	mygoui "github.com/egoist/mygo/ui"
)

type fakeService struct {
	signIn      func(context.Context, string, string) (Account, error)
	restore     func(context.Context) (Account, error)
	signOut     func(context.Context) error
	refresh     func(context.Context) (int, error)
	search      func(context.Context, MaterialQuery) (MaterialResult, error)
	poster      func(context.Context, string) ([]byte, error)
	tags        func(context.Context) ([]MaterialTagGroup, error)
	preview     func(context.Context, string, string) (MaterialPreview, error)
	downloadOne func(context.Context, string, string) (MaterialDownloadResult, error)
	downloadZip func(context.Context, []string, string) (MaterialDownloadResult, error)
	videoWS     func(context.Context) (VideoUploadWorkspaceData, error)
	createVDir  func(context.Context, int64, string) (VideoUploadDirectory, error)
	uploadVids  func(context.Context, VideoUploadBatchRequest, func(VideoUploadProgress)) error
	collections func(context.Context) ([]Collection, error)
	diagnostics func(context.Context) (Diagnostics, error)
	overview    func(context.Context) (RuntimeOverview, error)
	clearCache  func(context.Context) (StorageSummary, error)
}

type dragPathFakeService struct {
	fakeService
	result MaterialDragResult
	err    error
	ids    []string
}

func (f *dragPathFakeService) ResolveMaterialDragPaths(_ context.Context, ids []string) (MaterialDragResult, error) {
	f.ids = append([]string(nil), ids...)
	return f.result, f.err
}

type classifiedTestError struct {
	code string
}

func (e classifiedTestError) Error() string      { return "private response details" }
func (e classifiedTestError) PublicCode() string { return e.code }

func (f fakeService) RestoreSession(ctx context.Context) (Account, error) {
	if f.restore != nil {
		return f.restore(ctx)
	}
	return Account{}, nil
}

func (f fakeService) SignIn(ctx context.Context, username, passphrase string) (Account, error) {
	if f.signIn != nil {
		return f.signIn(ctx, username, passphrase)
	}
	return Account{}, nil
}

func (f fakeService) SignOut(ctx context.Context) error {
	if f.signOut != nil {
		return f.signOut(ctx)
	}
	return nil
}

func (f fakeService) RefreshAuthorizedCatalog(ctx context.Context) (int, error) {
	if f.refresh != nil {
		return f.refresh(ctx)
	}
	return 0, nil
}

func (f fakeService) SearchMaterials(ctx context.Context, query MaterialQuery) (MaterialResult, error) {
	if f.search != nil {
		return f.search(ctx, query)
	}
	return MaterialResult{}, nil
}

func (f fakeService) LoadMaterialPoster(ctx context.Context, materialID string) ([]byte, error) {
	if f.poster != nil {
		return f.poster(ctx, materialID)
	}
	return nil, nil
}

func (f fakeService) ListMaterialTags(ctx context.Context) ([]MaterialTagGroup, error) {
	if f.tags != nil {
		return f.tags(ctx)
	}
	return nil, nil
}

func (f fakeService) LoadMaterialPreview(ctx context.Context, materialID, kind string) (MaterialPreview, error) {
	if f.preview != nil {
		return f.preview(ctx, materialID, kind)
	}
	return MaterialPreview{Kind: kind, Unsupported: true}, nil
}

func (f fakeService) DownloadMaterial(ctx context.Context, materialID, destinationPath string) (MaterialDownloadResult, error) {
	if f.downloadOne != nil {
		return f.downloadOne(ctx, materialID, destinationPath)
	}
	return MaterialDownloadResult{FileName: filepath.Base(destinationPath), BytesWritten: 1024, ItemCount: 1}, nil
}

func (f fakeService) DownloadMaterialsPackage(ctx context.Context, materialIDs []string, destinationPath string) (MaterialDownloadResult, error) {
	if f.downloadZip != nil {
		return f.downloadZip(ctx, materialIDs, destinationPath)
	}
	return MaterialDownloadResult{FileName: filepath.Base(destinationPath), BytesWritten: 4096, ItemCount: len(materialIDs), IsArchive: true}, nil
}

func (f fakeService) LoadVideoUploadWorkspace(ctx context.Context) (VideoUploadWorkspaceData, error) {
	if f.videoWS != nil {
		return f.videoWS(ctx)
	}
	return VideoUploadWorkspaceData{}, nil
}

func (f fakeService) CreateVideoUploadDirectory(ctx context.Context, parentID int64, name string) (VideoUploadDirectory, error) {
	if f.createVDir != nil {
		return f.createVDir(ctx, parentID, name)
	}
	return VideoUploadDirectory{}, nil
}

func (f fakeService) UploadVideoBatch(ctx context.Context, req VideoUploadBatchRequest, onProgress func(VideoUploadProgress)) error {
	if f.uploadVids != nil {
		return f.uploadVids(ctx, req, onProgress)
	}
	return nil
}

func (f fakeService) ListCollections(ctx context.Context) ([]Collection, error) {
	if f.collections != nil {
		return f.collections(ctx)
	}
	return nil, nil
}

func (f fakeService) LoadDiagnostics(ctx context.Context) (Diagnostics, error) {
	if f.diagnostics != nil {
		return f.diagnostics(ctx)
	}
	return Diagnostics{}, nil
}

func (f fakeService) LoadRuntimeOverview(ctx context.Context) (RuntimeOverview, error) {
	if f.overview != nil {
		return f.overview(ctx)
	}
	return defaultRuntimeOverview(), nil
}

func (f fakeService) ClearMediaCache(ctx context.Context) (StorageSummary, error) {
	if f.clearCache != nil {
		return f.clearCache(ctx)
	}
	return StorageSummary{Available: true, CapacityBytes: 2 << 30, BlockSizeBytes: 4 << 20, Encrypted: true}, nil
}

func TestUnconfiguredAppKeepsBusinessActionsUnavailable(t *testing.T) {
	app := NewApp()
	if app.ServiceAvailable() {
		t.Fatal("service unexpectedly available")
	}
	login, err := app.fetchLogin(context.Background(), 1)
	if err != nil || login.Error != "" || login.Account.ID != "" {
		t.Fatalf("unconfigured login returned a success-like result: %+v, %v", login, err)
	}
	materials, err := app.fetchMaterials(context.Background(), SearchRequest{Sequence: 1})
	if err != nil || !materials.Empty || materials.Items != nil {
		t.Fatalf("unconfigured materials returned content: %+v, %v", materials, err)
	}
	collections, err := app.fetchCollections(context.Background(), collectionListRequest{Sequence: 1})
	if err != nil || !collections.Empty || collections.Text != "" {
		t.Fatalf("unconfigured collections returned content: %+v, %v", collections, err)
	}
}

func TestLoginFailureIsShownWithoutExposingServiceError(t *testing.T) {
	app := NewApp(fakeService{
		signIn: func(_ context.Context, username, passphrase string) (Account, error) {
			if username != "editor" || passphrase != "secret" {
				t.Fatalf("unexpected credentials passed to service")
			}
			return Account{}, errors.New("request failed: https://example.invalid?token=secret")
		},
	})
	app.credentialsByID[9] = credentials{username: "editor", password: "secret"}

	result, err := app.fetchLogin(context.Background(), 9)
	if err != nil {
		t.Fatalf("fetchLogin returned an infrastructure error: %v", err)
	}
	if result.Error == "" || result.Account.ID != "" {
		t.Fatalf("login failure was not represented as an error result: %+v", result)
	}
	if result.Error == "request failed: https://example.invalid?token=secret" {
		t.Fatal("raw service error was exposed")
	}
	if _, exists := app.credentialsByID[9]; exists {
		t.Fatal("login credentials were retained after the request")
	}
}

func TestLoginFailureShowsSafeCloudClassification(t *testing.T) {
	app := NewApp(fakeService{
		signIn: func(context.Context, string, string) (Account, error) {
			return Account{}, classifiedTestError{code: "invalid_request"}
		},
	})
	app.credentialsByID[10] = credentials{username: "editor", password: "secret"}

	result, err := app.fetchLogin(context.Background(), 10)
	if err != nil {
		t.Fatalf("fetchLogin returned an infrastructure error: %v", err)
	}
	if result.Error != "账号或密码不正确，或该账号未开通员工端登录。" {
		t.Fatalf("unexpected safe login error: %q", result.Error)
	}
	if strings.Contains(result.Error, "private response details") {
		t.Fatal("login failure exposed private service details")
	}
}

func TestMaterialSearchPassesQueryAndMapsResults(t *testing.T) {
	app := NewApp(fakeService{
		search: func(_ context.Context, query MaterialQuery) (MaterialResult, error) {
			if query.Keyword != "海边" || query.Filter != "可用" || len(query.TagIDs) != 0 || query.Page != 1 || query.PageSize != 50 {
				t.Fatalf("unexpected query: %+v", query)
			}
			return MaterialResult{Items: []Material{{ID: "m-1", Name: "海边素材", Category: "风景", Status: "可用"}}, Total: 1, Page: 1, PageSize: 50}, nil
		},
	})

	result, err := app.fetchMaterials(context.Background(), SearchRequest{
		Sequence: 3,
		Keyword:  "海边",
		Filter:   "可用",
	})
	if err != nil || result.Error != "" || result.Empty {
		t.Fatalf("material search did not return the service result: %+v, %v", result, err)
	}
	if result.Items == nil || len(result.Items.Items) != 1 || result.Items.Items[0].ID != "m-1" {
		t.Fatalf("unexpected material result: %+v", result)
	}
}

func TestMaterialSearchShowsSafeCloudFailureClassification(t *testing.T) {
	app := NewApp(fakeService{
		search: func(context.Context, MaterialQuery) (MaterialResult, error) {
			return MaterialResult{}, classifiedTestError{code: "invalid_response"}
		},
	})
	result, err := app.fetchMaterials(context.Background(), SearchRequest{Sequence: 5, Page: 1})
	if err != nil || result.Error != "Cloud 素材列表返回了无法识别的数据格式。" {
		t.Fatalf("material failure was not safely classified: %+v, %v", result, err)
	}
	if strings.Contains(result.Error, "private response details") {
		t.Fatal("material failure exposed the raw service response")
	}
}

func TestSessionRestoreDoesNotExposeServiceError(t *testing.T) {
	app := NewApp(fakeService{
		restore: func(context.Context) (Account, error) {
			return Account{}, errors.New("credential vault failed at /private/token.json")
		},
	})
	app.StartSessionRestore()
	result, err := app.fetchRestore(context.Background(), 1)
	if err != nil || result.Error == "" || result.Account.ID != "" {
		t.Fatalf("restore failure was not represented as a safe result: %+v, %v", result, err)
	}
	if strings.Contains(result.Error, "token.json") {
		t.Fatal("restore failure exposed service details")
	}
}

func TestMaterialSearchUsesRequestedPage(t *testing.T) {
	app := NewApp(fakeService{
		search: func(_ context.Context, query MaterialQuery) (MaterialResult, error) {
			if query.Page != 2 || query.PageSize != 50 {
				t.Fatalf("unexpected material page request: %+v", query)
			}
			return MaterialResult{Items: []Material{{ID: "m-51", Name: "素材 51"}}, Total: 51, Page: 2, PageSize: 50}, nil
		},
	})
	result, err := app.fetchMaterials(context.Background(), SearchRequest{Sequence: 4, Page: 2})
	if err != nil || result.Error != "" || result.Empty || result.Page != 2 || result.Total != 51 || result.PageSize != 50 {
		t.Fatalf("requested page was not preserved in the result: %+v, %v", result, err)
	}
}

func newSignedInTestApp() *App {
	app := NewApp(fakeService{
		search: func(context.Context, MaterialQuery) (MaterialResult, error) {
			return MaterialResult{
				Items: []Material{
					{ID: "m-1", Name: "开场镜头.mp4", Category: "视频", Status: "可用", RelativePath: "项目A/开场镜头.mp4", SizeBytes: 12 * 1024 * 1024},
					{ID: "m-2", Name: "分镜说明.txt", Category: "文档", Status: "可用", RelativePath: "项目A/分镜说明.txt", SizeBytes: 4096},
					{ID: "m-3", Name: "数据表.xlsx", Category: "表格", Status: "可用", RelativePath: "项目A/数据表.xlsx", SizeBytes: 24576},
				},
				Total:    3,
				Page:     1,
				PageSize: 50,
			}, nil
		},
	})
	app.account.Set(Account{ID: "emp-01", DisplayName: "West NG", Email: "west@example.invalid"})
	app.signedIn.Set(true)
	app.materialsItems.Set(&materialListSnapshot{
		Items: []Material{
			{ID: "m-1", Name: "开场镜头.mp4", Category: "视频", Status: "可用", RelativePath: "项目A/开场镜头.mp4", SizeBytes: 12 * 1024 * 1024},
			{ID: "m-2", Name: "分镜说明.txt", Category: "文档", Status: "可用", RelativePath: "项目A/分镜说明.txt", SizeBytes: 4096},
			{ID: "m-3", Name: "数据表.xlsx", Category: "表格", Status: "可用", RelativePath: "项目A/数据表.xlsx", SizeBytes: 24576},
		},
	})
	app.materialsEmpty.Set(false)
	app.materialsTotal.Set(3)
	return app
}

func TestMaterialDragDataUsesOnlyResolvedMountedPaths(t *testing.T) {
	root := t.TempDir()
	service := &dragPathFakeService{result: MaterialDragResult{
		Paths:      []string{filepath.Join(root, "clip-one.mp4"), filepath.Join(root, "clip-two.mov")},
		MissingIDs: []string{"m-3"},
	}}
	app := NewApp(service)
	app.signedIn.Set(true)
	app.materialsItems.Set(&materialListSnapshot{Items: []Material{
		{ID: "m-1", Name: "one.mp4"},
		{ID: "m-2", Name: "two.mov"},
		{ID: "m-3", Name: "three.mov"},
	}})
	app.selectedMaterialIDs.Set("m-1,m-2,m-3")
	data := app.materialDragData(mediaCardItem{Material: Material{ID: "m-1"}})
	paths, err := data.Files()
	if err != nil || !slices.Equal(paths, service.result.Paths) {
		t.Fatalf("drag data paths = %v, error %v", paths, err)
	}
	if !slices.Equal(service.ids, []string{"m-1", "m-2", "m-3"}) {
		t.Fatalf("resolver received IDs %v", service.ids)
	}
	if app.dragNotice.Peek() != "可拖出 2 项，已跳过 1 项不可用素材" {
		t.Fatalf("partial drag notice = %q", app.dragNotice.Peek())
	}
	if _, ok := data.Preferred(transfer.FileList); !ok {
		t.Fatal("native file-list representation is missing")
	}
}

func TestShellSidebarExpandedAndCollapsedLayout(t *testing.T) {
	app := newSignedInTestApp()
	tester := mygoui.NewTesterWith(app.View, 1280, 800, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	macTitleBar := mygoui.TitleBar{Height: 58, Left: 74, Bottom: 29}
	tester.SetTitleBar(macTitleBar)
	tester.Frame()

	toggleRect, ok := tester.Find("收起侧栏")
	if !ok {
		t.Fatal("expected sidebar collapse toggle in expanded state")
	}
	backRect, ok := tester.Find("后退")
	if !ok {
		t.Fatal("expected back button in expanded sidebar top bar")
	}
	forwardRect, ok := tester.Find("前进")
	if !ok {
		t.Fatal("expected forward button in expanded sidebar top bar")
	}
	if toggleRect.X < 76 || backRect.X <= toggleRect.X || forwardRect.X+forwardRect.W > sidebarWidth+1 {
		t.Fatalf("expected top window controls inside 248px sidebar band: toggle=%+v back=%+v forward=%+v", toggleRect, backRect, forwardRect)
	}
	wantCenterY := macTitleBar.Bottom - trafficLightHeight/2
	for name, rect := range map[string]mygoui.Rect{
		"toggle":  toggleRect,
		"back":    backRect,
		"forward": forwardRect,
	} {
		centerY := rect.Y + rect.H/2
		if centerY < wantCenterY-0.5 || centerY > wantCenterY+0.5 {
			t.Fatalf("expected %s center Y %.1f to align with traffic lights %.1f: rect=%+v", name, centerY, wantCenterY, rect)
		}
	}

	if _, ok := tester.Find("上传成片"); !ok {
		t.Fatal("expected sidebar navigation items when expanded")
	}

	if err := tester.Click("收起侧栏"); err != nil {
		t.Fatalf("failed to collapse sidebar: %v", err)
	}
	tester.Frame()

	if _, ok := tester.Find("上传成片"); ok {
		t.Fatal("sidebar should hide completely when collapsed")
	}
	expandRect, ok := tester.Find("展开侧栏")
	if !ok {
		t.Fatal("expected expand sidebar button in collapsed canvas top bar")
	}
	collapsedBack, ok := tester.Find("后退")
	if !ok {
		t.Fatal("expected back button in collapsed canvas top bar")
	}
	if expandRect.X < 76 || collapsedBack.X <= expandRect.X || collapsedBack.X > 180 {
		t.Fatalf("expected collapsed controls grouped on top-left of canvas: expand=%+v back=%+v", expandRect, collapsedBack)
	}
	if centerY := expandRect.Y + expandRect.H/2; centerY < wantCenterY-0.5 || centerY > wantCenterY+0.5 {
		t.Fatalf("expected collapsed expand button center Y %.1f to align with traffic lights %.1f: rect=%+v", centerY, wantCenterY, expandRect)
	}
	if centerY := collapsedBack.Y + collapsedBack.H/2; centerY < wantCenterY-0.5 || centerY > wantCenterY+0.5 {
		t.Fatalf("expected collapsed back button center Y %.1f to align with traffic lights %.1f: rect=%+v", centerY, wantCenterY, collapsedBack)
	}

	if err := tester.Click("展开侧栏"); err != nil {
		t.Fatalf("failed to re-expand sidebar: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("上传成片"); !ok {
		t.Fatal("expected sidebar navigation items after re-expanding")
	}
}

func TestShellAccountPopoverAndSettingsNavigation(t *testing.T) {
	app := newSignedInTestApp()
	tester := mygoui.NewTesterWith(app.View, 1280, 800, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.SetTitleBar(mygoui.TitleBar{Height: 38, Left: 76})
	tester.Frame()

	footerRect, ok := tester.Find("账户与设置")
	if !ok {
		t.Fatal("expected bottom account footer button")
	}
	if err := tester.Click("账户与设置"); err != nil {
		t.Fatalf("failed to open account popover: %v", err)
	}
	tester.Frame()

	settingsRect, ok := tester.Find("设置")
	if !ok {
		t.Fatal("expected settings item in account popover")
	}
	if settingsRect.Y >= footerRect.Y {
		t.Fatalf("expected account popover to open above footer trigger: settings=%+v footer=%+v", settingsRect, footerRect)
	}

	if err := tester.Click("设置"); err != nil {
		t.Fatalf("failed to navigate to settings: %v", err)
	}
	tester.Frame()

	backAppRect, ok := tester.Find("返回应用")
	if !ok {
		t.Fatal("expected back-to-app button in settings sidebar")
	}
	if backAppRect.Y < 38 || backAppRect.X+backAppRect.W > sidebarWidth+1 {
		t.Fatalf("expected back-to-app button below traffic lights inside settings sidebar: %+v", backAppRect)
	}
	if _, ok := tester.Find("收起侧栏"); ok {
		t.Fatal("settings shell should not display workspace sidebar toggle")
	}
	if _, ok := tester.Find("详细信息"); !ok {
		t.Fatal("expected account details section in settings canvas")
	}

	if err := tester.Click("返回应用"); err != nil {
		t.Fatalf("failed to return to workspace from settings: %v", err)
	}
	tester.Frame()
	if !app.canGoBack.Peek() {
		t.Fatal("expected history back state to update reactively after returning from settings")
	}
	if _, ok := tester.Find("上传成片"); !ok {
		t.Fatal("expected workspace sidebar after returning from settings")
	}
}

func TestSettingsSidebarCoversAllSectionsAndSearchFilters(t *testing.T) {
	app := newSignedInTestApp()
	app.openSettings()
	tester := mygoui.NewTesterWith(app.View, 1280, 800, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.SetTitleBar(mygoui.TitleBar{Height: 38, Left: 76})
	tester.Frame()

	sections := []struct {
		navLabel      string
		expectedTitle string
	}{
		{navLabel: "常规", expectedTitle: "素材浏览"},
		{navLabel: "外观", expectedTitle: "颜色模式"},
		{navLabel: "播放设置", expectedTitle: "悬停自动播放"},
		{navLabel: "键盘快捷键", expectedTitle: "打开系统设置"},
		{navLabel: "挂载与授权", expectedTitle: "授权目录"},
		{navLabel: "设备存储", expectedTitle: "加密媒体块缓存"},
		{navLabel: "诊断", expectedTitle: "脱敏诊断快照"},
		{navLabel: "关于", expectedTitle: "关于 Studio X"},
		{navLabel: "账户", expectedTitle: "详细信息"},
	}
	for _, section := range sections {
		if err := tester.Click(section.navLabel); err != nil {
			t.Fatalf("failed to click settings nav %q: %v", section.navLabel, err)
		}
		tester.Frame()
		if _, ok := tester.Find(section.expectedTitle); !ok {
			t.Fatalf("expected %q content when selecting %q", section.expectedTitle, section.navLabel)
		}
	}

	app.settingsSearch.Set("缓存")
	tester.Frame()
	if _, ok := tester.Find("设备存储"); !ok {
		t.Fatal("expected search for 缓存 to keep 设备存储 visible")
	}
	if _, ok := tester.Find("键盘快捷键"); ok {
		t.Fatal("expected search for 缓存 to filter out 键盘快捷键")
	}

	app.settingsSearch.Set("不存在的设置项")
	tester.Frame()
	if _, ok := tester.Find("没有匹配的设置"); !ok {
		t.Fatal("expected empty state when no settings match query")
	}
}

func TestSettingsPreferencesPersistAndApplyThemeAndZoom(t *testing.T) {
	store := NewFilePreferencesStore(filepath.Join(t.TempDir(), "preferences.json"))
	var appliedSource mygo.ThemeSource
	var appliedVibrancy bool
	app := newSignedInTestApp()
	app.SetPreferencesStore(store)
	app.applyThemeSource = func(source mygo.ThemeSource) {
		appliedSource = source
	}
	app.applyVibrancy = func(enabled bool) {
		appliedVibrancy = enabled
	}
	app.openSettingsSection(settingsAppearance)

	tester := mygoui.NewTesterWith(app.View, 1280, 960, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.Frame()

	if _, ok := tester.Find("视觉风格"); !ok {
		t.Fatal("expected 视觉风格 section in appearance settings")
	}
	if err := tester.Click("浅色"); err != nil {
		t.Fatalf("failed to switch theme to light: %v", err)
	}
	tester.Frame()
	if app.themeMode.Peek() != ThemeModeLight || appliedSource != mygo.ThemeLight {
		t.Fatalf("expected light theme to apply: mode=%q source=%q", app.themeMode.Peek(), appliedSource)
	}

	if err := tester.Click("深色"); err != nil {
		t.Fatalf("failed to switch theme back to dark: %v", err)
	}
	tester.Frame()
	if app.themeMode.Peek() != ThemeModeDark || appliedSource != mygo.ThemeDark {
		t.Fatalf("expected dark theme to apply: mode=%q source=%q", app.themeMode.Peek(), appliedSource)
	}

	app.selectThemePreset("午夜蓝")
	app.selectAccentColor("翠绿")
	app.applyBackgroundHex("#181818")
	app.applyForegroundHex("#FFFFFF")
	app.selectFontFamily("等宽")
	app.applyFontSizeInput("16")
	app.selectFontWeight("半粗")
	app.contrastSlider.Set(75)
	app.translucentSide.Set(false)
	app.pointerCursor.Set(true)
	tester.Frame()

	if appliedVibrancy {
		t.Fatal("expected vibrancy callback to disable translucency")
	}
	if app.fontSize.Peek() != 16 || app.contrastValue.Peek() != 75 {
		t.Fatalf("expected fontSize=16 and contrast=75, got %d / %d", app.fontSize.Peek(), app.contrastValue.Peek())
	}

	exported := app.exportCurrentThemeJSON()
	if !strings.Contains(exported, `"#181818"`) || !strings.Contains(exported, `"翠绿"`) {
		t.Fatalf("unexpected exported theme JSON: %s", exported)
	}
	if app.importThemeJSON("not-json") {
		t.Fatal("expected invalid theme JSON import to fail")
	}
	if !app.importThemeJSON(`{"preset":"石板灰","accent":"琥珀","background":"#1A1B1E","foreground":"#F0F2F5","font":"无衬线","font_size":15,"contrast":80}`) {
		t.Fatal("expected valid theme JSON import to succeed")
	}
	tester.Frame()
	if app.darkPalette.Peek().Background != "#1A1B1E" || app.darkPalette.Peek().Accent != "琥珀" || app.fontSize.Peek() != 15 || app.contrastValue.Peek() != 80 {
		t.Fatalf("theme import did not apply expected values: palette=%+v fontSize=%d contrast=%d", app.darkPalette.Peek(), app.fontSize.Peek(), app.contrastValue.Peek())
	}

	if err := tester.Click("高级"); err != nil {
		t.Fatalf("failed to collapse advanced appearance section: %v", err)
	}
	tester.Frame()
	if app.advancedOpen.Peek() {
		t.Fatal("expected advanced section to collapse on click")
	}

	if err := tester.Click("常规"); err != nil {
		t.Fatalf("failed to switch to general settings: %v", err)
	}
	tester.Frame()
	if err := tester.Click("列表"); err != nil {
		t.Fatalf("failed to switch default layout to list: %v", err)
	}
	if err := tester.Click("100 项"); err != nil {
		t.Fatalf("failed to switch page size to 100: %v", err)
	}
	tester.Frame()

	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("failed to reload preferences: %v", err)
	}
	if loaded.ThemeMode != ThemeModeDark || loaded.DarkPalette.Background != "#1A1B1E" || loaded.DarkPalette.Accent != "琥珀" || loaded.FontSize != 15 || loaded.Contrast != 80 || loaded.TranslucentSidebar || !loaded.PointerCursor || loaded.MaterialsLayout != "list" || loaded.PageSize != 100 {
		t.Fatalf("unexpected persisted preferences: %+v", loaded)
	}

	if err := tester.Click("恢复默认"); err != nil {
		t.Fatalf("failed to reset preferences: %v", err)
	}
	tester.Frame()
	if app.themeMode.Peek() != ThemeModeDark || app.darkPalette.Peek() != defaultDarkPalette() || app.fontSize.Peek() != defaultFontSize || app.contrastValue.Peek() != defaultContrast || !app.translucentSide.Peek() || app.materialsLayout.Peek() != "grid" || app.pageSize.Peek() != 50 {
		t.Fatalf("reset did not restore defaults: mode=%q palette=%+v fontSize=%d contrast=%d layout=%q pageSize=%d", app.themeMode.Peek(), app.darkPalette.Peek(), app.fontSize.Peek(), app.contrastValue.Peek(), app.materialsLayout.Peek(), app.pageSize.Peek())
	}
}

func TestSettingsStorageClearCacheAction(t *testing.T) {
	clearCalls := 0
	app := NewApp(fakeService{
		overview: func(context.Context) (RuntimeOverview, error) {
			return RuntimeOverview{
				Platform:        "darwin/arm64",
				GoVersion:       "go1.27.3",
				CredentialStore: "macOS 钥匙串 (Keychain)",
				Mount:           MountSummary{Mounted: false, ReadOnly: true, MountLabel: "未挂载", CatalogGeneration: 2, AuthorizedCount: 14, CatalogReady: true},
				Storage:         StorageSummary{Available: true, Entries: 4, UsedBytes: 16 << 20, CapacityBytes: 2 << 30, BlockSizeBytes: 4 << 20, Encrypted: true},
			}, nil
		},
		clearCache: func(context.Context) (StorageSummary, error) {
			clearCalls++
			return StorageSummary{Available: true, Entries: 0, UsedBytes: 0, CapacityBytes: 2 << 30, BlockSizeBytes: 4 << 20, Encrypted: true, ClearedEntries: 4, ClearedBytes: 16 << 20}, nil
		},
	})
	app.account.Set(Account{ID: "emp-01", DisplayName: "West NG", Email: "west@example.invalid"})
	app.signedIn.Set(true)

	overview, err := app.fetchRuntimeOverview(context.Background(), 1)
	if err != nil || overview.Error != "" || overview.Overview.Storage.Entries != 4 {
		t.Fatalf("unexpected runtime overview fetch: %+v, %v", overview, err)
	}
	app.runtimeOverview.Set(overview.Overview)

	cleared, err := app.fetchClearMediaCache(context.Background(), 2)
	if err != nil || cleared.Error != "" || clearCalls != 1 || cleared.Summary.ClearedEntries != 4 || cleared.Summary.UsedBytes != 0 {
		t.Fatalf("unexpected cache clear fetch: %+v, calls=%d, err=%v", cleared, clearCalls, err)
	}
}

func TestSettingsKeyboardShortcuts(t *testing.T) {
	app := newSignedInTestApp()
	tester := mygoui.NewTesterWith(app.View, 1280, 800, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.Frame()

	tester.Key(mygoui.Cmd, mygoui.KeyComma)
	tester.Frame()
	if app.selectedPage.Peek() != PageSettings {
		t.Fatalf("expected Cmd+, to open settings, got page %v", app.selectedPage.Peek())
	}

	tester.Key(0, mygoui.KeyEscape)
	tester.Frame()
	if app.selectedPage.Peek() != PageMaterials {
		t.Fatalf("expected Escape to exit settings back to materials, got page %v", app.selectedPage.Peek())
	}

	tester.Key(mygoui.Cmd, mygoui.KeyBackslash)
	tester.Frame()
	if app.sidebarExpanded.Peek() {
		t.Fatal("expected Cmd+\\ to collapse sidebar")
	}

	tester.Key(mygoui.Cmd, mygoui.Key2)
	tester.Frame()
	if app.selectedPage.Peek() != PageCollections {
		t.Fatalf("expected Cmd+2 to open collections, got page %v", app.selectedPage.Peek())
	}
}

func TestMaterialTagFiltersLoadFromServiceAndDriveSearchQuery(t *testing.T) {
	var lastQueries []MaterialQuery
	sampleGroups := []MaterialTagGroup{
		{
			ID:     "1",
			Name:   "素材渠道",
			AllIDs: []string{"1", "11", "12"},
			Options: []MaterialTagOption{
				{ID: "11", Label: "长沙直播组"},
				{ID: "12", Label: "CID"},
			},
		},
		{
			ID:     "2",
			Name:   "产品名称",
			AllIDs: []string{"2", "21", "22"},
			Options: []MaterialTagOption{
				{ID: "21", Label: "五黑+多莓蛋白粉"},
				{ID: "22", Label: "血糖"},
			},
		},
	}

	app := NewApp(fakeService{
		tags: func(context.Context) ([]MaterialTagGroup, error) {
			return sampleGroups, nil
		},
		search: func(_ context.Context, query MaterialQuery) (MaterialResult, error) {
			lastQueries = append(lastQueries, query)
			return MaterialResult{Items: []Material{{ID: "101", Name: "C3122.MP4"}}, Total: 1, Page: 1, PageSize: 50}, nil
		},
	})
	app.account.Set(Account{ID: "emp-01", DisplayName: "超级管理员"})
	app.signedIn.Set(true)
	app.materialTags.Set(&materialTagGroupsSnapshot{Groups: sampleGroups})

	tester := mygoui.NewTesterWith(app.View, 1280, 800, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.Frame()

	if _, ok := tester.Find("推荐"); ok {
		t.Fatal("hardcoded material category tabs should not be rendered")
	}
	if _, ok := tester.Find("收藏"); ok {
		t.Fatal("hardcoded material category tabs should not be rendered")
	}
	for _, expected := range []string{"素材渠道", "长沙直播组", "CID", "产品名称", "五黑+多莓蛋白粉", "血糖"} {
		if _, ok := tester.Find(expected); !ok {
			t.Fatalf("expected API tag label %q in view", expected)
		}
	}

	if err := tester.Click("素材渠道：长沙直播组"); err != nil {
		t.Fatalf("failed to click channel tag: %v", err)
	}
	tester.Frame()
	if app.selectedTagIDs.Peek() != "11" {
		t.Fatalf("expected selectedTagIDs=11, got %q", app.selectedTagIDs.Peek())
	}
	if err := tester.Click("产品名称：血糖"); err != nil {
		t.Fatalf("failed to click product tag: %v", err)
	}
	tester.Frame()
	if app.selectedTagIDs.Peek() != "11,22" {
		t.Fatalf("expected selectedTagIDs=11,22, got %q", app.selectedTagIDs.Peek())
	}

	outcome, err := app.fetchMaterials(context.Background(), app.searchRequest.Peek())
	if err != nil || outcome.Error != "" {
		t.Fatalf("fetchMaterials failed: %+v, %v", outcome, err)
	}
	if len(lastQueries) == 0 || strings.Join(lastQueries[len(lastQueries)-1].TagIDs, ",") != "11,22" {
		t.Fatalf("expected SearchMaterials to receive TagIDs [11 22], got %+v", lastQueries)
	}

	if err := tester.Click("素材渠道：全部"); err != nil {
		t.Fatalf("failed to clear channel group: %v", err)
	}
	tester.Frame()
	if app.selectedTagIDs.Peek() != "22" {
		t.Fatalf("clearing channel group should keep product tag 22, got %q", app.selectedTagIDs.Peek())
	}

	app.searchKeyword.Set("蛋白粉")
	app.searchFilter.Set("视频")
	tester.Frame()
	if _, ok := tester.Find("新建"); ok {
		t.Fatal("toolbar should render 重置 button instead of 新建")
	}
	if _, ok := tester.Find("更多筛选"); ok {
		t.Fatal("toolbar should not render legacy 更多筛选 button")
	}
	if err := tester.Click("上传时间"); err != nil {
		t.Fatalf("failed to open upload time popover: %v", err)
	}
	tester.Frame()
	now := time.Now()
	leftMonthTitle := fmt.Sprintf("%d年%d月", now.Year(), int(now.Month()))
	nextMonth := firstOfMonth(now).AddDate(0, 1, 0)
	rightMonthTitle := fmt.Sprintf("%d年%d月", nextMonth.Year(), int(nextMonth.Month()))
	if !tester.HasText(leftMonthTitle) || !tester.HasText(rightMonthTitle) {
		t.Fatalf("expected dual-month Chinese headers %q and %q in popover", leftMonthTitle, rightMonthTitle)
	}
	if err := tester.Click("近7天"); err != nil {
		t.Fatalf("failed to select upload time preset: %v", err)
	}
	tester.Frame()
	if app.uploadTimeStart.Peek() == "" || app.uploadTimeEnd.Peek() == "" || app.uploadTimeLabel.Peek() != "近7天" {
		t.Fatalf("expected upload time preset to be applied: start=%q end=%q label=%q",
			app.uploadTimeStart.Peek(), app.uploadTimeEnd.Peek(), app.uploadTimeLabel.Peek())
	}
	if err := tester.Click("上传时间"); err != nil {
		t.Fatalf("failed to reopen upload time popover: %v", err)
	}
	tester.Frame()
	firstDay := firstOfMonth(now)
	startDateLabel := firstDay.Format("2006-01-02")
	endDateLabel := firstDay.AddDate(0, 0, 4).Format("2006-01-02")
	if err := tester.Click(startDateLabel); err != nil {
		t.Fatalf("failed to click start calendar date %q: %v", startDateLabel, err)
	}
	tester.Frame()
	if !app.uploadTimePopoverOpen.Peek() {
		t.Fatal("popover should remain open after selecting range start day")
	}
	if err := tester.Click(endDateLabel); err != nil {
		t.Fatalf("failed to click end calendar date %q: %v", endDateLabel, err)
	}
	tester.Frame()
	if app.uploadTimePopoverOpen.Peek() {
		t.Fatal("popover should close after selecting range end day")
	}
	if app.uploadTimeStart.Peek() != startDateLabel+" 00:00:00" || app.uploadTimeEnd.Peek() != endDateLabel+" 23:59:59" || app.uploadTimeLabel.Peek() != "" {
		t.Fatalf("expected custom dual-month range %s..%s, got start=%q end=%q label=%q",
			startDateLabel, endDateLabel, app.uploadTimeStart.Peek(), app.uploadTimeEnd.Peek(), app.uploadTimeLabel.Peek())
	}
	if err := tester.Click("排序"); err != nil {
		t.Fatalf("failed to open sort popover: %v", err)
	}
	tester.Frame()
	if err := tester.Click("下载最多"); err != nil {
		t.Fatalf("failed to select sort option: %v", err)
	}
	tester.Frame()
	if app.sortValue.Peek() != "download_count:desc" {
		t.Fatalf("expected sortValue=download_count:desc, got %q", app.sortValue.Peek())
	}
	if outcome, err := app.fetchMaterials(context.Background(), app.searchRequest.Peek()); err != nil || outcome.Error != "" {
		t.Fatalf("fetchMaterials with upload time and sort failed: %+v, %v", outcome, err)
	}
	lastQuery := lastQueries[len(lastQueries)-1]
	if lastQuery.UploadTimeStart == "" || lastQuery.UploadTimeEnd == "" || lastQuery.OrderBy != "download_count" || lastQuery.OrderByDirection != "desc" {
		t.Fatalf("expected SearchMaterials to receive upload time and sort params, got %+v", lastQuery)
	}
	if err := tester.Click("重置"); err != nil {
		t.Fatalf("failed to click reset button: %v", err)
	}
	tester.Frame()
	if app.searchKeyword.Peek() != "" || app.searchFilter.Peek() != "" || app.selectedTagIDs.Peek() != "" ||
		app.uploadTimeStart.Peek() != "" || app.uploadTimeEnd.Peek() != "" || app.sortValue.Peek() != "" {
		t.Fatalf("reset button should clear keyword, filter, selected tags, upload time, and sort: keyword=%q filter=%q tags=%q start=%q end=%q sort=%q",
			app.searchKeyword.Peek(), app.searchFilter.Peek(), app.selectedTagIDs.Peek(), app.uploadTimeStart.Peek(), app.uploadTimeEnd.Peek(), app.sortValue.Peek())
	}

	app.startNewMaterialSearch()
	if app.selectedTagIDs.Peek() != "" {
		t.Fatalf("startNewMaterialSearch should clear selected tags, got %q", app.selectedTagIDs.Peek())
	}
}

func TestComputeUploadTimePresetRange(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 30, 0, 0, time.Local)
	cases := []struct {
		preset    string
		wantStart string
		wantEnd   string
	}{
		{preset: "今天", wantStart: "2026-12-12 00:00:00", wantEnd: "2026-12-12 23:59:59"},
		{preset: "昨天", wantStart: "2026-12-11 00:00:00", wantEnd: "2026-12-11 23:59:59"},
		{preset: "近7天", wantStart: "2026-12-06 00:00:00", wantEnd: "2026-12-12 23:59:59"},
		{preset: "近30天", wantStart: "2026-11-13 00:00:00", wantEnd: "2026-12-12 23:59:59"},
		{preset: "本周", wantStart: "2026-12-07 00:00:00", wantEnd: "2026-12-12 23:59:59"},
		{preset: "本月", wantStart: "2026-12-01 00:00:00", wantEnd: "2026-12-12 23:59:59"},
		{preset: "上个月", wantStart: "2026-11-01 00:00:00", wantEnd: "2026-11-30 23:59:59"},
		{preset: "近3个月", wantStart: "2026-09-12 00:00:00", wantEnd: "2026-12-12 23:59:59"},
		{preset: "近1年", wantStart: "2025-12-12 00:00:00", wantEnd: "2026-12-12 23:59:59"},
	}
	for _, tc := range cases {
		start, end, _ := computeUploadTimePresetRange(tc.preset, now)
		if start != tc.wantStart || end != tc.wantEnd {
			t.Fatalf("preset %q = (%q, %q), want (%q, %q)", tc.preset, start, end, tc.wantStart, tc.wantEnd)
		}
	}
}

func TestFetchMaterialTagsMapsForbiddenErrorSafely(t *testing.T) {
	app := NewApp(fakeService{
		tags: func(context.Context) ([]MaterialTagGroup, error) {
			return nil, classifiedTestError{code: "forbidden"}
		},
	})
	outcome, err := app.fetchMaterialTags(context.Background(), 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.Error != "当前账号没有查看素材分类的权限。" {
		t.Fatalf("unexpected tag error message: %q", outcome.Error)
	}
	if strings.Contains(outcome.Error, "private") {
		t.Fatalf("private error details leaked: %q", outcome.Error)
	}
}

func TestMaterialCardClickOpensRightPreviewDrawerAndStepsThroughItems(t *testing.T) {
	var previewedIDs []string
	var previewMu sync.Mutex
	app := NewApp(fakeService{
		preview: func(_ context.Context, materialID, kind string) (MaterialPreview, error) {
			previewMu.Lock()
			defer previewMu.Unlock()
			previewedIDs = append(previewedIDs, materialID+":"+kind)
			return MaterialPreview{Kind: kind, Unsupported: true, Note: "测试预览已就绪"}, nil
		},
	})
	app.account.Set(Account{ID: "emp-01", DisplayName: "超级管理员"})
	app.signedIn.Set(true)
	app.materialsItems.Set(&materialListSnapshot{Items: []Material{
		{ID: "101", Name: "C3122.MP4", Category: "素材渠道/抖音官旗", Status: "available", RelativePath: "素材/C3122.MP4", SizeBytes: 128 << 20},
		{ID: "102", Name: "C3115.MP4", Category: "产品名称/血糖", Status: "available", RelativePath: "素材/C3115.MP4", SizeBytes: 64 << 20},
	}})
	app.materialsEmpty.Set(false)

	tester := mygoui.NewTesterWith(app.View, 1280, 800, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.Frame()

	if _, ok := tester.Find("关闭预览"); ok {
		t.Fatal("preview drawer should be closed initially")
	}

	if err := tester.Click("预览素材：C3122.MP4"); err != nil {
		t.Fatalf("failed to click material card: %v", err)
	}
	tester.Frame()

	if app.previewMaterial.Peek() == nil || app.previewMaterial.Peek().ID != "101" {
		t.Fatalf("expected preview material 101, got %+v", app.previewMaterial.Peek())
	}
	if _, ok := tester.Find("关闭预览"); !ok {
		t.Fatal("expected right preview drawer to open after clicking card")
	}
	if _, ok := tester.Find("素材信息"); !ok {
		t.Fatal("expected material metadata section in preview drawer")
	}

	outcome, err := app.fetchMaterialPreview(context.Background(), app.previewRequest.Peek())
	previewMu.Lock()
	gotIDs := append([]string(nil), previewedIDs...)
	previewMu.Unlock()
	if err != nil || outcome.Error != "" || len(gotIDs) == 0 || gotIDs[len(gotIDs)-1] != "101:video" {
		t.Fatalf("unexpected preview fetch: outcome=%+v ids=%v err=%v", outcome, gotIDs, err)
	}

	if err := tester.Click("下一个素材"); err != nil {
		t.Fatalf("failed to step to next preview item: %v", err)
	}
	tester.Frame()
	if app.previewMaterial.Peek() == nil || app.previewMaterial.Peek().ID != "102" {
		t.Fatalf("expected next preview material 102, got %+v", app.previewMaterial.Peek())
	}

	tester.Key(0, mygoui.KeyEscape)
	tester.Frame()
	if app.previewMaterial.Peek() != nil {
		t.Fatal("expected Escape to close preview drawer")
	}
}

func TestMaterialHoverSelectBadgeAndFloatingBottomToolbar(t *testing.T) {
	app := NewApp(fakeService{})
	app.account.Set(Account{ID: "emp-01", DisplayName: "超级管理员"})
	app.signedIn.Set(true)
	app.materialsItems.Set(&materialListSnapshot{Items: []Material{
		{ID: "101", Name: "C3122.MP4", Status: "available", RelativePath: "素材/C3122.MP4", SizeBytes: 128 << 20},
		{ID: "102", Name: "C3115.MP4", Status: "available", RelativePath: "素材/C3115.MP4", SizeBytes: 64 << 20},
		{ID: "103", Name: "C3123.MP4", Status: "available", RelativePath: "素材/C3123.MP4", SizeBytes: 32 << 20},
	}})
	app.materialsEmpty.Set(false)

	tester := mygoui.NewTesterWith(app.View, 1280, 800, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.Frame()

	if _, ok := tester.Find("取消选择"); ok {
		t.Fatal("bottom selection toolbar should be hidden when nothing is selected")
	}

	cardRect, ok := tester.Find("预览素材：C3122.MP4")
	if !ok {
		t.Fatal("expected material card C3122.MP4")
	}
	tester.MoveTo(mygoui.Point{X: cardRect.X + cardRect.W/2, Y: cardRect.Y + cardRect.H/2})
	tester.Frame()

	if err := tester.Click("选择素材：C3122.MP4"); err != nil {
		t.Fatalf("expected hover selection badge to be clickable: %v", err)
	}
	tester.Frame()

	if app.selectedMaterialIDs.Peek() != "101" {
		t.Fatalf("expected selectedMaterialIDs=101, got %q", app.selectedMaterialIDs.Peek())
	}
	if app.previewMaterial.Peek() != nil {
		t.Fatal("clicking selection badge should not open preview drawer")
	}
	if _, ok := tester.Find("已选择 1 个"); !ok {
		t.Fatal("expected floating bottom toolbar showing 已选择 1 个")
	}
	if _, ok := tester.Find("下载所选素材"); !ok {
		t.Fatal("expected single-selection bottom toolbar download button")
	}

	card2Rect, ok := tester.Find("预览素材：C3115.MP4")
	if !ok {
		t.Fatal("expected material card C3115.MP4")
	}
	tester.MoveTo(mygoui.Point{X: card2Rect.X + card2Rect.W/2, Y: card2Rect.Y + card2Rect.H/2})
	tester.Frame()
	if err := tester.Click("选择素材：C3115.MP4"); err != nil {
		t.Fatalf("failed to select second card: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("已选择 2 个"); !ok {
		t.Fatal("expected floating bottom toolbar showing 已选择 2 个")
	}
	if _, ok := tester.Find("打包下载所选素材"); !ok {
		t.Fatal("expected multi-selection bottom toolbar to switch to 打包下载")
	}

	if err := tester.Click("全选已加载素材"); err != nil {
		t.Fatalf("failed to click select all: %v", err)
	}
	tester.Frame()
	if _, ok := tester.Find("已选择 3 个"); !ok {
		t.Fatal("expected select all to select all 3 visible materials")
	}

	if err := tester.Click("取消选择"); err != nil {
		t.Fatalf("failed to clear selection from bottom toolbar: %v", err)
	}
	tester.Frame()
	if app.selectedMaterialIDs.Peek() != "" {
		t.Fatalf("expected selection to be cleared, got %q", app.selectedMaterialIDs.Peek())
	}
	if _, ok := tester.Find("取消选择"); ok {
		t.Fatal("expected bottom selection toolbar to disappear after clearing selection")
	}
}

func TestMaterialPreviewPaneFullHeightSplitResizeAndTabs(t *testing.T) {
	app := NewApp(fakeService{
		preview: func(_ context.Context, materialID, kind string) (MaterialPreview, error) {
			return MaterialPreview{Kind: kind, Unsupported: true, Note: "测试预览：" + materialID}, nil
		},
	})
	app.account.Set(Account{ID: "emp-01", DisplayName: "超级管理员"})
	app.signedIn.Set(true)
	app.materialsItems.Set(&materialListSnapshot{Items: []Material{
		{ID: "101", Name: "C3122.MP4", Category: "素材渠道/抖音官旗", Status: "available", RelativePath: "素材/C3122.MP4", SizeBytes: 128 << 20},
		{ID: "102", Name: "C3115.MP4", Category: "产品名称/血糖", Status: "available", RelativePath: "素材/C3115.MP4", SizeBytes: 64 << 20},
	}})
	app.materialsEmpty.Set(false)

	tester := mygoui.NewTesterWith(app.View, 1440, 820, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.Frame()

	if err := tester.Click("预览素材：C3122.MP4"); err != nil {
		t.Fatalf("failed to click first material card: %v", err)
	}
	tester.Frame()

	paneRect, ok := tester.Find("右侧预览面板")
	if !ok {
		t.Fatal("expected full-height right preview pane")
	}
	topBarRect, ok := tester.Find("预览顶部栏")
	if !ok {
		t.Fatal("expected preview top bar")
	}
	if paneRect.Y != 0 || topBarRect.Y != 0 {
		t.Fatalf("expected right preview pane to extend to window top (y=0), got pane=%v topBar=%v", paneRect, topBarRect)
	}
	if paneRect.H != 820 {
		t.Fatalf("expected full window height 820, got %v", paneRect.H)
	}
	if paneRect.W != previewDefaultWidth {
		t.Fatalf("expected default preview width %v, got %v", previewDefaultWidth, paneRect.W)
	}

	dividerX := paneRect.X - 0.5
	tester.Drag(mygoui.Point{X: dividerX, Y: 400}, mygoui.Point{X: dividerX - 140, Y: 400})
	tester.Frame()
	if app.previewWidth.Peek() != previewDefaultWidth+140 {
		t.Fatalf("expected preview width %v after dragging wider, got %v", previewDefaultWidth+140, app.previewWidth.Peek())
	}

	paneRect, ok = tester.Find("右侧预览面板")
	if !ok || paneRect.W != previewDefaultWidth+140 {
		t.Fatalf("expected resized preview pane width %v, got %v (ok=%v)", previewDefaultWidth+140, paneRect, ok)
	}

	dividerX = paneRect.X - 0.5
	tester.Drag(mygoui.Point{X: dividerX, Y: 400}, mygoui.Point{X: 1420, Y: 400})
	tester.Frame()
	if app.previewWidth.Peek() != previewMinWidth {
		t.Fatalf("expected preview width clamped to min %v, got %v", previewMinWidth, app.previewWidth.Peek())
	}

	paneRect, _ = tester.Find("右侧预览面板")
	tester.ClickCount(mygoui.Point{X: paneRect.X - 0.5, Y: 400}, 2)
	tester.Frame()
	if app.previewWidth.Peek() != previewDefaultWidth {
		t.Fatalf("expected double-click on divider to reset width to %v, got %v", previewDefaultWidth, app.previewWidth.Peek())
	}

	if err := tester.Click("切换预览宽度"); err != nil {
		t.Fatalf("failed to click expand width toggle: %v", err)
	}
	tester.Frame()
	if app.previewWidth.Peek() != previewExpandedWidth {
		t.Fatalf("expected expanded preview width %v, got %v", previewExpandedWidth, app.previewWidth.Peek())
	}
	if err := tester.Click("切换预览宽度"); err != nil {
		t.Fatalf("failed to click restore width toggle: %v", err)
	}
	tester.Frame()
	if app.previewWidth.Peek() != previewDefaultWidth {
		t.Fatalf("expected restored preview width %v, got %v", previewDefaultWidth, app.previewWidth.Peek())
	}

	if err := tester.Click("预览素材：C3115.MP4"); err != nil {
		t.Fatalf("failed to open second preview tab: %v", err)
	}
	tester.Frame()
	if app.previewMaterial.Peek() == nil || app.previewMaterial.Peek().ID != "102" {
		t.Fatalf("expected active preview 102, got %+v", app.previewMaterial.Peek())
	}
	if _, ok := tester.Find("预览标签：C3122.MP4"); !ok {
		t.Fatal("expected first preview tab to remain open")
	}
	if _, ok := tester.Find("预览标签：C3115.MP4"); !ok {
		t.Fatal("expected second preview tab to appear")
	}

	if err := tester.Click("预览标签：C3122.MP4"); err != nil {
		t.Fatalf("failed to switch back to first preview tab: %v", err)
	}
	tester.Frame()
	if app.previewMaterial.Peek() == nil || app.previewMaterial.Peek().ID != "101" {
		t.Fatalf("expected switched preview 101, got %+v", app.previewMaterial.Peek())
	}

	if err := tester.Click("关闭标签：C3122.MP4"); err != nil {
		t.Fatalf("failed to close first preview tab: %v", err)
	}
	tester.Frame()
	if app.previewMaterial.Peek() == nil || app.previewMaterial.Peek().ID != "102" {
		t.Fatalf("expected closing active tab to activate remaining tab 102, got %+v", app.previewMaterial.Peek())
	}
	if _, ok := tester.Find("预览标签：C3122.MP4"); ok {
		t.Fatal("expected closed tab C3122.MP4 to be removed")
	}

	if err := tester.Click("关闭标签：C3115.MP4"); err != nil {
		t.Fatalf("failed to close final preview tab: %v", err)
	}
	tester.Frame()
	if app.previewMaterial.Peek() != nil {
		t.Fatal("expected closing last preview tab to close preview pane")
	}
	if _, ok := tester.Find("右侧预览面板"); ok {
		t.Fatal("expected right preview pane to close after closing last tab")
	}
}

func TestMaterialPreviewSingleDownloadAndToolbarPackageDownload(t *testing.T) {
	var mu sync.Mutex
	var singleCalls []string
	var packageCalls [][]string
	var saveArchiveFlags []bool

	app := NewApp(fakeService{
		preview: func(_ context.Context, materialID, kind string) (MaterialPreview, error) {
			return MaterialPreview{Kind: kind, Unsupported: true, Note: "就绪"}, nil
		},
		downloadOne: func(_ context.Context, materialID, destinationPath string) (MaterialDownloadResult, error) {
			mu.Lock()
			singleCalls = append(singleCalls, materialID+":"+filepath.Base(destinationPath))
			mu.Unlock()
			return MaterialDownloadResult{FileName: filepath.Base(destinationPath), BytesWritten: 64 << 20, ItemCount: 1}, nil
		},
		downloadZip: func(_ context.Context, materialIDs []string, destinationPath string) (MaterialDownloadResult, error) {
			copied := append([]string(nil), materialIDs...)
			mu.Lock()
			packageCalls = append(packageCalls, copied)
			mu.Unlock()
			return MaterialDownloadResult{FileName: filepath.Base(destinationPath), BytesWritten: 192 << 20, ItemCount: len(materialIDs), IsArchive: true}, nil
		},
	})
	app.chooseSavePath = func(suggestedName string, isArchive bool) (string, error) {
		mu.Lock()
		saveArchiveFlags = append(saveArchiveFlags, isArchive)
		mu.Unlock()
		return filepath.Join("/tmp", suggestedName), nil
	}
	app.account.Set(Account{ID: "emp-01", DisplayName: "超级管理员"})
	app.signedIn.Set(true)
	app.materialsItems.Set(&materialListSnapshot{Items: []Material{
		{ID: "101", Name: "C3122.MP4", Status: "available", RelativePath: "素材/C3122.MP4", SizeBytes: 128 << 20},
		{ID: "102", Name: "C3115.MP4", Status: "available", RelativePath: "素材/C3115.MP4", SizeBytes: 64 << 20},
	}})
	app.materialsEmpty.Set(false)

	tester := mygoui.NewTesterWith(app.View, 1400, 820, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.Frame()

	waitDownloadIdle := func() {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			tester.Frame()
			if !app.downloadBusy.Peek() {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("timed out waiting for async download to finish")
	}

	if err := tester.Click("预览素材：C3122.MP4"); err != nil {
		t.Fatalf("failed to open preview pane: %v", err)
	}
	tester.Frame()

	if err := tester.Click("下载当前素材"); err != nil {
		t.Fatalf("failed to click single download button in preview pane: %v", err)
	}
	req := app.downloadRequest.Peek()
	if req.IsArchive || req.MaterialIDs != "101" || req.SuggestedName != "C3122.MP4" {
		t.Fatalf("unexpected single preview download request: %+v", req)
	}
	waitDownloadIdle()
	if got := app.downloadStatus.Peek(); !strings.Contains(got, "已下载 C3122.MP4") {
		t.Fatalf("unexpected single preview download status: %q", got)
	}

	app.selectedMaterialIDs.Set("102")
	tester.Frame()
	if err := tester.Click("下载所选素材"); err != nil {
		t.Fatalf("failed to click single download button on bottom toolbar: %v", err)
	}
	req = app.downloadRequest.Peek()
	if req.IsArchive || req.MaterialIDs != "102" || req.SuggestedName != "C3115.MP4" {
		t.Fatalf("unexpected toolbar single download request: %+v", req)
	}
	waitDownloadIdle()
	if got := app.downloadStatus.Peek(); !strings.Contains(got, "已下载 C3115.MP4") {
		t.Fatalf("unexpected toolbar single download status: %q", got)
	}

	app.selectedMaterialIDs.Set("101,102")
	tester.Frame()
	if err := tester.Click("打包下载所选素材"); err != nil {
		t.Fatalf("failed to click package download button on bottom toolbar: %v", err)
	}
	req = app.downloadRequest.Peek()
	if !req.IsArchive || req.MaterialIDs != "101,102" || !strings.HasSuffix(req.SuggestedName, ".zip") {
		t.Fatalf("unexpected toolbar package download request: %+v", req)
	}
	waitDownloadIdle()
	if got := app.downloadStatus.Peek(); !strings.Contains(got, "已打包保存 2 个素材") {
		t.Fatalf("unexpected toolbar package download status: %q", got)
	}

	mu.Lock()
	if len(singleCalls) != 2 || len(packageCalls) != 1 || len(packageCalls[0]) != 2 {
		t.Fatalf("unexpected downloader calls: single=%v package=%v", singleCalls, packageCalls)
	}
	if len(saveArchiveFlags) != 3 || saveArchiveFlags[0] || saveArchiveFlags[1] || !saveArchiveFlags[2] {
		t.Fatalf("unexpected save dialog archive flags: %v", saveArchiveFlags)
	}
	mu.Unlock()

	app.chooseSavePath = func(string, bool) (string, error) { return "", nil }
	canceledOutcome, err := app.performMaterialDownload(context.Background(), req)
	if err != nil || !canceledOutcome.Canceled || canceledOutcome.Error != "" {
		t.Fatalf("expected canceled save dialog to return cleanly, got %+v err=%v", canceledOutcome, err)
	}
}

func TestUploadRecheckSurvivesCancelAndLateProgress(t *testing.T) {
	app := NewApp(fakeService{uploadVids: func(_ context.Context, req VideoUploadBatchRequest, emit func(VideoUploadProgress)) error {
		if len(req.Items) != 1 || req.Items[0].RegistrationID != "op-1" {
			t.Fatal("lost registration reference")
		}
		emit(VideoUploadProgress{QueueID: "q", Stage: "validating", RegistrationID: "op-1"})
		emit(VideoUploadProgress{QueueID: "q", Stage: "registered", ResourceID: 12})
		return nil
	}})
	app.signedIn.Set(true)
	app.videoUploadQueue.Set(&videoUploadQueueSnapshot{Items: []videoUploadQueueItem{{ID: "q", State: "unconfirmed", RegistrationID: "op-1"}}})
	app.startVideoUploadPublish("q")
	seq := app.videoUploadPublishSeq.Peek()
	if seq == 0 {
		t.Fatal("registration check required directory or local file")
	}
	app.cancelVideoUploadBatch()
	canceled, _ := app.performVideoUploadPublish(context.Background(), seq)
	app.finishVideoUpload(canceled)
	app.videoUploadBusy.Set(false)
	if row := app.videoUploadQueueItemsPeek()[0]; row.State != "unconfirmed" || row.RegistrationID != "op-1" {
		t.Fatal("cancel lost registration")
	}
	var posted []func()
	app.uiPost = func(fn func()) { posted = append(posted, fn) }
	app.startVideoUploadPublish("q")
	outcome, _ := app.performVideoUploadPublish(context.Background(), app.videoUploadPublishSeq.Peek())
	app.finishVideoUpload(outcome)
	if row := app.videoUploadQueueItemsPeek()[0]; row.State != "registered" || row.ResourceID != 12 || row.RegistrationID != "" {
		t.Fatal("final result must settle queue before late progress")
	}
	app.resetVideoUploadState()
	app.videoUploadQueue.Set(&videoUploadQueueSnapshot{Items: []videoUploadQueueItem{{ID: "q", State: "queued"}}})
	app.videoUploadBusy.Set(true)
	for _, fn := range posted {
		fn()
	}
	if app.videoUploadQueueItemsPeek()[0].State != "queued" {
		t.Fatal("stale progress reached a new queue")
	}
}

func TestUploadVideosStandalonePageWorkspaceTagsAndBatchPublish(t *testing.T) {
	tempDir := t.TempDir()
	mp4One := filepath.Join(tempDir, "clip-a.mp4")
	mp4Two := filepath.Join(tempDir, "clip-b.mp4")
	movInvalid := filepath.Join(tempDir, "invalid.mov")
	if err := os.WriteFile(mp4One, []byte("mp4-payload-1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mp4Two, []byte("mp4-payload-2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(movInvalid, []byte("mov-payload"), 0o644); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var publishedReq VideoUploadBatchRequest

	app := NewApp(fakeService{
		videoWS: func(context.Context) (VideoUploadWorkspaceData, error) {
			return VideoUploadWorkspaceData{
				Directories: []VideoUploadDirectory{
					{ID: -10, Name: "成片库", RelativePath: "资源库/成片库", Depth: 0, CanCreateChild: true, CanUpload: true},
					{ID: -11, Name: "五月成片", RelativePath: "资源库/成片库/五月成片", Depth: 1, CanCreateChild: true, CanUpload: true},
				},
				DefaultDirectoryID: -10,
				TagGroups: []MaterialTagGroup{
					{
						ID:   "200",
						Name: "产品名称",
						Options: []MaterialTagOption{
							{ID: "201", Label: "血糖"},
							{ID: "202", Label: "蛋白粉"},
						},
					},
				},
			}, nil
		},
		createVDir: func(_ context.Context, parentID int64, name string) (VideoUploadDirectory, error) {
			return VideoUploadDirectory{ID: -12, Name: name, RelativePath: "资源库/成片库/" + name, CanCreateChild: true, CanUpload: true}, nil
		},
		uploadVids: func(_ context.Context, req VideoUploadBatchRequest, onProgress func(VideoUploadProgress)) error {
			mu.Lock()
			publishedReq = req
			mu.Unlock()
			for idx, item := range req.Items {
				onProgress(VideoUploadProgress{QueueID: item.QueueID, Stage: "uploading", UploadedBytes: item.SizeBytes / 2, TotalBytes: item.SizeBytes})
				onProgress(VideoUploadProgress{QueueID: item.QueueID, Stage: "registered", UploadedBytes: item.SizeBytes, TotalBytes: item.SizeBytes, ResourceID: int64(901 + idx)})
			}
			return nil
		},
	})
	app.chooseVideoFiles = func() ([]string, error) {
		return []string{mp4One, mp4Two}, nil
	}
	app.account.Set(Account{ID: "emp-01", DisplayName: "超级管理员"})
	app.signedIn.Set(true)

	tester := mygoui.NewTesterWith(app.View, 1400, 860, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.Frame()

	waitUntil := func(check func() bool, desc string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			tester.Frame()
			if check() {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", desc)
	}

	if err := tester.Click("上传成片"); err != nil {
		t.Fatalf("failed to navigate to Upload Videos page: %v", err)
	}
	waitUntil(func() bool {
		return app.selectedPage.Peek() == PageUploadVideos && app.videoUploadWorkspace.Peek() != nil && !app.videoUploadLoading.Peek()
	}, "video upload workspace load")

	if got := app.videoUploadDirID.Peek(); got != -10 {
		t.Fatalf("expected default directory -10, got %d", got)
	}

	if _, err := inspectPickedVideoFiles([]string{movInvalid}); err == nil {
		t.Fatal("expected non-MP4 file to be rejected")
	}
	if _, hasTagBeforeImport := tester.Find("成片标签：血糖"); hasTagBeforeImport {
		t.Fatal("expected empty upload state to hide disabled tag wall before files are imported")
	}
	emptyDirRect, hasDirBeforeImport := tester.Find("选择成片目标目录")
	if !hasDirBeforeImport {
		t.Fatal("expected empty upload state to expose target directory selector in top header")
	}
	if emptyDirRect.Y > 60 {
		t.Fatalf("expected target directory selector in top title bar, got %+v", emptyDirRect)
	}
	emptyPickRect, hasEmptyPick := tester.Find("选择 MP4 文件")
	if !hasEmptyPick {
		t.Fatal("expected centered MP4 picker button in empty upload state")
	}
	if emptyPickRect.Y < 320 || emptyPickRect.Y > 520 {
		t.Fatalf("expected empty upload CTA to be vertically centered, got %+v", emptyPickRect)
	}

	if err := tester.Click("选择 MP4 文件"); err != nil {
		t.Fatalf("failed to click pick MP4 button: %v", err)
	}
	waitUntil(func() bool {
		snap := app.videoUploadQueue.Peek()
		return snap != nil && len(snap.Items) == 2 && !app.videoUploadPickerBusy.Peek()
	}, "picked MP4 files added to queue")

	pickRect, ok := tester.Find("选择 MP4 文件")
	if !ok {
		t.Fatal("expected top toolbar MP4 picker button")
	}
	queueItemRect, ok := tester.Find("编辑成片：clip-a.mp4")
	if !ok {
		t.Fatal("expected queued clip card clip-a.mp4 in left workspace pane")
	}
	queueItemBRect, ok := tester.Find("编辑成片：clip-b.mp4")
	if !ok {
		t.Fatal("expected queued clip card clip-b.mp4 in left workspace pane")
	}
	if queueItemBRect.X <= queueItemRect.X+queueItemRect.W {
		t.Fatalf("expected queued videos to render as side-by-side cards: cardA=%+v cardB=%+v", queueItemRect, queueItemBRect)
	}
	if queueItemBRect.Y != queueItemRect.Y {
		t.Fatalf("expected first-row video cards to align horizontally: cardA=%+v cardB=%+v", queueItemRect, queueItemBRect)
	}
	dirRect, ok := tester.Find("选择成片目标目录")
	if !ok {
		t.Fatal("expected target directory picker in right inspector")
	}
	tagRect, ok := tester.Find("成片标签：血糖")
	if !ok {
		t.Fatal("expected tag chip in right inspector")
	}
	publishRect, ok := tester.Find("发布全部成片")
	if !ok {
		t.Fatal("expected primary publish action in bottom status bar")
	}
	if dirRect.X <= queueItemBRect.X+queueItemBRect.W || tagRect.X <= queueItemBRect.X+queueItemBRect.W {
		t.Fatalf("expected directory and tag controls inside right inspector pane: cardB=%+v dir=%+v tag=%+v", queueItemBRect, dirRect, tagRect)
	}
	if publishRect.Y <= pickRect.Y+600 || publishRect.Y < 760 {
		t.Fatalf("expected primary publish CTA pinned in bottom status bar: pick=%+v publish=%+v", pickRect, publishRect)
	}

	if err := tester.Click("发布全部成片"); err != nil {
		t.Fatalf("failed to click publish without tags: %v", err)
	}
	tester.Frame()
	if !strings.Contains(app.videoUploadError.Peek(), "标签") {
		t.Fatalf("expected missing-tag validation error, got %q", app.videoUploadError.Peek())
	}

	if err := tester.Click("全选"); err != nil {
		t.Fatalf("failed to select all queued videos: %v", err)
	}
	tester.Frame()
	if err := tester.Click("成片标签：血糖"); err != nil {
		t.Fatalf("failed to toggle tag for all videos: %v", err)
	}
	tester.Frame()

	if err := tester.Click("发布所选成片"); err != nil {
		t.Fatalf("failed to trigger batch video upload: %v", err)
	}
	waitUntil(func() bool {
		return !app.videoUploadBusy.Peek() && strings.Contains(app.videoUploadNotice.Peek(), "已成功发布 2 个成片")
	}, "batch video upload completion")

	mu.Lock()
	if publishedReq.ParentID != -10 || len(publishedReq.Items) != 2 || len(publishedReq.Items[0].TagIDs) != 1 || publishedReq.Items[0].TagIDs[0] != "201" {
		t.Fatalf("unexpected published video request: %+v", publishedReq)
	}
	mu.Unlock()

	snap := app.videoUploadQueue.Peek()
	if snap == nil || len(snap.Items) != 2 || snap.Items[0].State != "registered" || snap.Items[0].ResourceID != 901 || snap.Items[1].ResourceID != 902 {
		t.Fatalf("unexpected final queue snapshot: %+v", snap)
	}
}

func TestMacOSApplicationMenuUsesStudioXAndChineseLabels(t *testing.T) {
	if AppDisplayName != "Studio X" {
		t.Fatalf("expected AppDisplayName to be Studio X, got %q", AppDisplayName)
	}

	mygo.App.SetName(AppDisplayName)
	mygo.App.SetLanguages("zh-Hans")
	app := NewApp()
	menu := app.macOSApplicationMenu()
	items := menu.Items()

	wantLabels := []string{"Studio X", "文件", "编辑", "视图", "窗口", "帮助"}
	if len(items) != len(wantLabels) {
		t.Fatalf("expected %d top-level menus, got %d", len(wantLabels), len(items))
	}
	for idx, want := range wantLabels {
		if items[idx].Label != want {
			t.Fatalf("menu[%d] label = %q, want %q", idx, items[idx].Label, want)
		}
	}
	if items[0].Role != mygo.RoleAppMenu || items[5].Role != mygo.RoleHelp {
		t.Fatalf("unexpected menu roles: first=%q last=%q", items[0].Role, items[5].Role)
	}
}
