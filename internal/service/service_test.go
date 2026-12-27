package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"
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

type fixtureTransport struct {
	handler func(*http.Request) (*http.Response, error)
}

func (f fixtureTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if f.handler != nil {
		return f.handler(request)
	}
	var body string
	switch request.URL.Path {
	case "/admin/passport/login":
		body = `{"code":200,"data":{"access_token":"fixture-access","refresh_token":"fixture-refresh"}}`
	case "/admin/passport/getInfo":
		body = `{"code":200,"data":{"username":"employee-1","nickname":"Clip Editor","email":"editor@example.invalid"}}`
	case "/admin/passport/logout":
		body = `{"code":200,"data":null}`
	default:
		return nil, errors.New("unexpected fixture request")
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
}

type fixtureCredentials struct {
	value  cloud.Credentials
	clears int
}

func (f *fixtureCredentials) Load(context.Context) (cloud.Credentials, error) {
	return f.value, nil
}

func (f *fixtureCredentials) Save(_ context.Context, value cloud.Credentials) error {
	f.value = value
	return nil
}

func (f *fixtureCredentials) Clear(context.Context) error {
	f.value = cloud.Credentials{}
	f.clears++
	return nil
}

type fixtureCatalogCloud struct {
	materials []cloud.Material
	err       error
}

func (*fixtureCatalogCloud) CurrentUser(context.Context) (cloud.Session, error) {
	return cloud.Session{SubjectID: "employee-1"}, nil
}

func (f *fixtureCatalogCloud) ListAllMaterials(context.Context, cloud.ListQuery) ([]cloud.Material, error) {
	return f.materials, f.err
}

type fixtureFileSystem struct {
	files      []ports.File
	mountPoint string
	calls      int
	mount      ports.Mount
	err        error
}

func (f *fixtureFileSystem) Mount(_ context.Context, mountPoint string, files []ports.File) (ports.Mount, error) {
	f.calls++
	f.mountPoint = mountPoint
	f.files = append([]ports.File(nil), files...)
	return f.mount, f.err
}

type fixtureMount struct {
	activity ports.MountActivity
	closes   int
	point    string
	close    func(context.Context) error
}

func (f *fixtureMount) Activity() *ports.MountActivity { return &f.activity }

func (f *fixtureMount) MountPoint() string {
	if f.point != "" {
		return f.point
	}
	return "S:"
}

func (f *fixtureMount) Close(ctx context.Context) error {
	f.closes++
	if f.close != nil {
		return f.close(ctx)
	}
	return nil
}

type fixtureCloser struct {
	calls int
	close func() error
}

func (f *fixtureCloser) Close() error {
	f.calls++
	if f.close != nil {
		return f.close()
	}
	return nil
}

type fixtureInspectableCache struct {
	entries  int
	bytes    int64
	capacity int64
	closed   bool
}

func (c *fixtureInspectableCache) Snapshot() cache.Snapshot {
	return cache.Snapshot{Entries: c.entries, Bytes: c.bytes, Capacity: c.capacity}
}

func (c *fixtureInspectableCache) Clear() cache.Snapshot {
	previous := c.Snapshot()
	c.entries = 0
	c.bytes = 0
	return previous
}

func (c *fixtureInspectableCache) Close() error {
	c.closed = true
	return nil
}

type fixtureLeaseProvider struct {
	files []domain.AuthorizedFile
}

func (f *fixtureLeaseProvider) Acquire(_ context.Context, file domain.AuthorizedFile) (domain.ReadLease, error) {
	f.files = append(f.files, file)
	return domain.ReadLease{
		SubjectID: file.SubjectID, CatalogGeneration: file.CatalogGeneration,
		MaterialID: file.MaterialID, VersionID: file.VersionID,
		SizeBytes: file.SizeBytes, ContentDigest: file.ContentDigest, ReadBinding: file.ReadBinding,
		ReadURL: &url.URL{Scheme: "https", Host: "media.example.invalid"}, ExpiresAt: time.Now().Add(time.Minute),
	}, nil
}

type fixtureRangeSource struct{}

func (fixtureRangeSource) Head(_ context.Context, lease domain.ReadLease) (domain.MediaSourceMetadata, error) {
	return domain.MediaSourceMetadata{SizeBytes: lease.SizeBytes, SupportsRanges: true, ETag: lease.VersionID}, nil
}

func (fixtureRangeSource) Range(_ context.Context, lease domain.ReadLease, _ domain.MediaSourceMetadata, _ int64, length int) ([]byte, error) {
	return []byte(strings.Repeat(lease.MaterialID, length)), nil
}

type serviceFixture struct {
	service     *Service
	catalog     *catalog.Store
	cloud       *fixtureCatalogCloud
	credentials *fixtureCredentials
	tokens      *cloud.SessionCredentials
	fileSystem  *fixtureFileSystem
	mount       *fixtureMount
	cache       *fixtureCloser
	leases      *fixtureLeaseProvider
}

func newServiceFixture(t *testing.T, transport http.RoundTripper) serviceFixture {
	t.Helper()
	if transport == nil {
		transport = fixtureTransport{}
	}
	tokens := cloud.NewSessionCredentials()
	client, err := cloud.NewClient("https://cloud.example.invalid", &http.Client{Transport: transport}, tokens)
	if err != nil {
		t.Fatal(err)
	}
	credentials := &fixtureCredentials{}
	auth, err := cloud.NewAuthService(client, tokens, credentials)
	if err != nil {
		t.Fatal(err)
	}
	store := catalog.NewStore()
	catalogCloud := &fixtureCatalogCloud{materials: []cloud.Material{
		{ID: "1", VersionID: "version-1", RelativePath: "clips/one.mov", SizeBytes: 4, HasSizeBytes: true, ContentDigest: "digest-1"},
		{ID: "2", VersionID: "version-2", RelativePath: "clips/two.mov", SizeBytes: 4, HasSizeBytes: true, ContentDigest: "digest-2"},
	}}
	synchronizer, err := syncer.New(catalogCloud, store)
	if err != nil {
		t.Fatal(err)
	}
	leases := &fixtureLeaseProvider{}
	blocks, err := cache.NewMemory(64)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := media.NewReader(leases, fixtureRangeSource{}, blocks, store, 4)
	if err != nil {
		t.Fatal(err)
	}
	mount := &fixtureMount{}
	fileSystem := &fixtureFileSystem{mount: mount}
	cacheCloser := &fixtureCloser{}
	service, err := New(auth, client, synchronizer, store, diagnostics.New("", 16), fileSystem, reader, "S:", cacheCloser)
	if err != nil {
		t.Fatal(err)
	}
	return serviceFixture{service, store, catalogCloud, credentials, tokens, fileSystem, mount, cacheCloser, leases}
}

func TestSignInAndRestoreProjectAccount(t *testing.T) {
	f := newServiceFixture(t, nil)
	want := ui.Account{ID: "employee-1", DisplayName: "Clip Editor", Email: "editor@example.invalid"}
	account, err := f.service.SignIn(context.Background(), "employee-1", "fixture-secret")
	if err != nil || account != want {
		t.Fatalf("sign-in account = %+v, error = %v", account, err)
	}
	if f.credentials.value.AccessToken == "" || f.credentials.value.RefreshToken == "" {
		t.Fatal("successful sign-in did not persist a restorable session")
	}
	if err := f.tokens.Clear(); err != nil {
		t.Fatal(err)
	}
	account, err = f.service.RestoreSession(context.Background())
	if err != nil || account != want {
		t.Fatalf("restored account = %+v, error = %v", account, err)
	}
	if f.fileSystem.calls != 0 {
		t.Fatal("authentication mounted a volume before a complete catalog refresh")
	}
}

func TestRestoreWithoutSavedSessionReturnsEmptyAccount(t *testing.T) {
	f := newServiceFixture(t, nil)
	account, err := f.service.RestoreSession(context.Background())
	if err != nil || account != (ui.Account{}) {
		t.Fatalf("empty restore returned %+v, %v", account, err)
	}
}

func TestRefreshMountsCompleteCatalogAndBindsEachRead(t *testing.T) {
	f := newServiceFixture(t, nil)
	count, err := f.service.RefreshAuthorizedCatalog(context.Background())
	if err != nil || count != 2 || f.fileSystem.calls != 1 || f.fileSystem.mountPoint != "S:" {
		t.Fatalf("refresh did not mount the complete catalog: count %d, calls %d, error %v", count, f.fileSystem.calls, err)
	}
	if f.service.mounted != f.mount || len(f.fileSystem.files) != 2 {
		t.Fatal("mounted volume or projected files were not retained")
	}
	snapshot := f.catalog.Current()
	for index, file := range f.fileSystem.files {
		buffer := make([]byte, 2)
		n, err := file.ReadAt(context.Background(), 1, buffer)
		want := strings.Repeat(snapshot.Files[index].MaterialID, 2)
		if err != nil || n != 2 || string(buffer) != want {
			t.Fatalf("file %d read = %q, %d, %v", index, buffer, n, err)
		}
		if file.Path != snapshot.Files[index].RelativePath || file.SizeBytes != snapshot.Files[index].SizeBytes || f.leases.files[index] != snapshot.Files[index] {
			t.Fatalf("file %d callback used another file identity", index)
		}
	}
	oldFiles := append([]ports.File(nil), f.fileSystem.files...)
	if _, err := f.service.RefreshAuthorizedCatalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.mount.closes != 1 {
		t.Fatal("catalog replacement did not close the previous mount")
	}
	if _, err := oldFiles[0].ReadAt(context.Background(), 0, make([]byte, 1)); !errors.Is(err, domain.ErrCatalogAuthorization) {
		t.Fatalf("old generation remained readable after refresh: %v", err)
	}
}

func TestResolveMaterialDragPathsUsesActiveAuthorizedMount(t *testing.T) {
	f := newServiceFixture(t, nil)
	f.mount.point = t.TempDir()
	if _, err := f.service.SignIn(t.Context(), "employee-1", "fixture"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RefreshAuthorizedCatalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	result, err := f.service.ResolveMaterialDragPaths(context.Background(), []string{"1", "2", "1"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(f.mount.point, "clips", "one.mov"), filepath.Join(f.mount.point, "clips", "two.mov")}
	if !slices.Equal(result.Paths, want) || len(result.MissingIDs) != 0 {
		t.Fatalf("unexpected drag paths %+v, missing %+v", result.Paths, result.MissingIDs)
	}
	result, err = f.service.ResolveMaterialDragPaths(context.Background(), []string{"1", "unknown"})
	if err != nil || !slices.Equal(result.Paths, want[:1]) || !slices.Equal(result.MissingIDs, []string{"unknown"}) {
		t.Fatalf("unexpected partial drag result %+v, error %v", result, err)
	}
}

func TestDragRejectsChangedSessionAndUnpublishedMount(t *testing.T) {
	f := newServiceFixture(t, nil)
	f.mount.point = t.TempDir()
	if _, err := f.service.SignIn(t.Context(), "employee-1", "fixture"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RefreshAuthorizedCatalog(t.Context()); err != nil {
		t.Fatal(err)
	}
	reject := func() {
		t.Helper()
		result, err := f.service.ResolveMaterialDragPaths(t.Context(), []string{"1"})
		if err == nil || len(result.Paths) > 0 {
			t.Fatal("stale mount exposed a path")
		}
	}
	if err := f.tokens.Clear(); err != nil {
		t.Fatal(err)
	}
	reject()
	if _, err := f.service.SignIn(t.Context(), "employee-1", "fixture"); err != nil {
		t.Fatal(err)
	}
	f.mount.close = func(context.Context) error { return errors.New("busy") }
	if _, err := f.service.RefreshAuthorizedCatalog(t.Context()); !errors.Is(err, ErrMount) {
		t.Fatal("expected failed unmount")
	}
	reject()
}

func TestResolveMaterialDragPathsRejectsMissingMount(t *testing.T) {
	f := newServiceFixture(t, nil)
	result, err := f.service.ResolveMaterialDragPaths(context.Background(), []string{"1"})
	if !errors.Is(err, ports.ErrUnavailable) || len(result.Paths) != 0 {
		t.Fatalf("unmounted drag unexpectedly returned %+v, error %v", result, err)
	}
}

func TestLoadMaterialPosterUsesCurrentAuthorizedIdentity(t *testing.T) {
	ticketRequests := 0
	transport := fixtureTransport{handler: func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/admin/video-collab/network/probe" {
			return serviceFixtureResponse("{\"code\":200,\"data\":{\"probe_required\":false}}"), nil
		}
		if request.URL.Path == "/admin/video-collab/network/media-ticket" {
			if request.Header.Get("Authorization") != "Bearer fixture-access" {
				t.Error("poster ticket did not use the active Cloud session")
			}
			var body map[string]any
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				return nil, err
			}
			if body["id"] != float64(1) || body["purpose"] != "poster" || body["business_type"] != "material" {
				t.Error("poster ticket did not match the authorized video material")
			}
			ticketRequests++
			return serviceFixtureResponse(`{"code":200,"data":{"url":"https://media.example.invalid/signed-poster","expires_at":4102444800,"status":"ready"}}`), nil
		}
		if request.URL.Path == "/signed-poster" {
			if request.Header.Get("Authorization") != "" {
				t.Error("Cloud credentials were forwarded to the media host")
			}
			response := &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/jpeg"}},
				Body:       io.NopCloser(strings.NewReader("poster-bytes")),
			}
			return response, nil
		}
		return (fixtureTransport{}).RoundTrip(request)
	}}
	f := newServiceFixture(t, transport)
	if _, err := f.service.SignIn(context.Background(), "employee-1", "fixture-secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RefreshAuthorizedCatalog(context.Background()); err != nil {
		t.Fatal(err)
	}

	poster, err := f.service.LoadMaterialPoster(context.Background(), "1")
	if err != nil || string(poster) != "poster-bytes" || ticketRequests != 1 {
		t.Fatalf("authorized poster load returned %q with %d ticket requests and error %v", poster, ticketRequests, err)
	}
	if _, err := f.service.LoadMaterialPoster(context.Background(), "unlisted"); !errors.Is(err, domain.ErrCatalogAuthorization) {
		t.Fatalf("poster load accepted a material outside the current catalog: %v", err)
	}
	if ticketRequests != 1 {
		t.Fatal("unlisted material caused a poster ticket request")
	}
}

func serviceFixtureResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestFailedSyncRevokesBeforeClosingOldMount(t *testing.T) {
	f := newServiceFixture(t, nil)
	if _, err := f.service.RefreshAuthorizedCatalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	oldFile := f.catalog.Current().Files[0]
	f.mount.close = func(ctx context.Context) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("mount close has no deadline")
		}
		if !errors.Is(f.catalog.Authorize(oldFile), domain.ErrCatalogAuthorization) {
			t.Error("failed synchronization left authorization active during unmount")
		}
		return nil
	}
	syncError := errors.New("fixture catalog unavailable")
	f.cloud.err = syncError
	count, err := f.service.RefreshAuthorizedCatalog(context.Background())
	if !errors.Is(err, syncError) || count != 0 || f.mount.closes != 1 || f.service.mounted != nil {
		t.Fatalf("failed sync did not clean up the old mount: count %d, closes %d, error %v", count, f.mount.closes, err)
	}
	if f.fileSystem.calls != 1 || len(f.catalog.Current().Files) != 0 {
		t.Fatal("failed synchronization published or mounted a replacement catalog")
	}
}

func TestSignOutRevokesBeforeCloudLogoutAndUnmount(t *testing.T) {
	var f serviceFixture
	logoutObserved := false
	transport := fixtureTransport{handler: func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/admin/passport/logout" {
			logoutObserved = true
			if len(f.catalog.Current().Files) != 0 {
				t.Error("cloud logout ran before authorization revocation")
			}
		}
		return (fixtureTransport{}).RoundTrip(request)
	}}
	f = newServiceFixture(t, transport)
	if _, err := f.service.SignIn(context.Background(), "employee-1", "fixture-secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RefreshAuthorizedCatalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.mount.close = func(context.Context) error {
		if len(f.catalog.Current().Files) != 0 || f.tokens.AccessToken() != "" || f.credentials.value != (cloud.Credentials{}) {
			t.Error("unmount ran before authorization and credentials were cleared")
		}
		return nil
	}
	if err := f.service.SignOut(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !logoutObserved || f.mount.closes != 1 || f.credentials.clears != 1 || f.service.mounted != nil {
		t.Fatal("sign-out did not complete cloud, credential and mount cleanup")
	}
}

func TestBusyWorkspaceKeepsCurrentReadsAndRejectsCacheClearAndQuit(t *testing.T) {
	f := newServiceFixture(t, nil)
	ctx := t.Context()
	disk := &fixtureInspectableCache{entries: 2, bytes: 12}
	f.service.cacheCloser = disk
	if _, err := f.service.RefreshAuthorizedCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	activity := f.mount.Activity()
	if !activity.Open() {
		t.Fatal("new mount did not accept files")
	}
	generation := f.catalog.Current().Generation
	read := f.fileSystem.files[0].ReadAt
	slices.Reverse(f.cloud.materials)
	if _, err := f.service.RefreshAuthorizedCatalog(ctx); err != nil || f.catalog.Current().Generation != generation || f.mount.closes != 0 {
		t.Fatal("unchanged listing disrupted an active file", err)
	}
	if _, err := f.service.ClearMediaCache(ctx); !errors.Is(err, ui.ErrMountBusy) || disk.entries != 2 {
		t.Fatal("cleared an active cache", err)
	}
	expired, cancel := context.WithCancel(ctx)
	cancel()
	if err := f.service.Shutdown(expired); !errors.Is(err, ui.ErrMountBusy) || disk.closed || f.mount.closes != 0 {
		t.Fatal("busy quit disposed a resource", err)
	}
	if !activity.Open() {
		t.Fatal("failed quit did not resume opens")
	}
	activity.Release()
	if n, err := read(ctx, 0, make([]byte, 1)); err != nil || n != 1 {
		t.Fatal("failed quit revoked the original file", err)
	}
	overview, err := f.service.LoadRuntimeOverview(ctx)
	if err != nil || overview.Mount.ActiveHandles != 1 || overview.Mount.PendingUnmount {
		t.Fatal("wrong active mount status")
	}
	activity.Release()
	if _, err := f.service.ClearMediaCache(ctx); err != nil || disk.entries != 0 {
		t.Fatal("idle cache clear failed", err)
	}
	if err := f.service.Shutdown(ctx); err != nil || !disk.closed || f.mount.closes != 1 {
		t.Fatal("idle quit did not finish", err)
	}
	if _, err := f.service.RefreshAuthorizedCatalog(ctx); err == nil || f.service.mounted != nil {
		t.Fatal("queued refresh reopened a closed service")
	}
}

func TestBusyVolumeRevokesStaleFilesBeforeUnmount(t *testing.T) {
	for _, mode := range []string{"version", "binding", "removed", "syncFailure", "logout"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			f := newServiceFixture(t, nil)
			if _, err := f.service.RefreshAuthorizedCatalog(ctx); err != nil {
				t.Fatal(err)
			}
			read := f.fileSystem.files[0].ReadAt
			activity := f.mount.Activity()
			if !activity.Open() {
				t.Fatal("failed open")
			}
			switch mode {
			case "version":
				f.cloud.materials[0].VersionID = "version-new"
			case "binding":
				f.cloud.materials[0].ReadBinding = "changed-binding"
			case "removed":
				f.cloud.materials = f.cloud.materials[1:]
			case "syncFailure":
				f.cloud.err = errors.New("fetch failed")
			}
			if mode == "logout" {
				if err := f.service.SignOut(ctx); err == nil || f.credentials.clears == 0 {
					t.Fatal("signout did not clear session before pending unmount")
				}
			} else if _, err := f.service.RefreshAuthorizedCatalog(ctx); !errors.Is(err, ui.ErrMountBusy) {
				t.Fatal("expected pending unmount", err)
			}
			if f.mount.closes != 0 || activity.Open() {
				t.Fatal("busy stale mount was detached or allowed new opens")
			}
			if _, err := read(ctx, 0, make([]byte, 1)); !errors.Is(err, domain.ErrCatalogAuthorization) {
				t.Fatal("revoked handle still readable", err)
			}
			overview, err := f.service.LoadRuntimeOverview(ctx)
			if err != nil || !overview.Mount.PendingUnmount || overview.Mount.ActiveHandles != 1 {
				t.Fatal("pending unmount was hidden")
			}
			activity.Release()
			deadline := time.Now().Add(time.Second)
			for overview.Mount.Mounted && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
				overview, err = f.service.LoadRuntimeOverview(ctx)
			}
			if err != nil || overview.Mount.Mounted || f.mount.closes != 1 || f.fileSystem.calls != 1 {
				t.Fatal("stale volume did not unmount after the last release", err)
			}
			if err := f.service.Shutdown(ctx); err != nil || f.mount.closes != 1 {
				t.Fatal("quit closed the drained mount twice", err)
			}
		})
	}
}

func TestOccupiedDriveDoesNotClaimMountOrRevokePreviewCatalog(t *testing.T) {
	f := newServiceFixture(t, nil)
	f.fileSystem.mount = nil
	f.fileSystem.err = ports.ErrDriveOccupied
	count, err := f.service.RefreshAuthorizedCatalog(t.Context())
	if !errors.Is(err, ui.ErrDriveOccupied) || count != 2 || f.service.mounted != nil || len(f.catalog.Current().Files) != 2 {
		t.Fatal("drive conflict corrupted catalog or mounted state", err)
	}
	if result, err := f.service.ResolveMaterialDragPaths(t.Context(), []string{"1"}); err == nil || len(result.Paths) != 0 {
		t.Fatal("drag used occupied drive")
	}
}

func TestShutdownRevokesAndClosesCacheAfterUnmount(t *testing.T) {
	f := newServiceFixture(t, nil)
	if _, err := f.service.SignIn(context.Background(), "employee-1", "fixture-secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.RefreshAuthorizedCatalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.mount.close = func(context.Context) error {
		if len(f.catalog.Current().Files) != 0 || f.cache.calls != 0 {
			t.Error("shutdown did not revoke before unmount and defer cache close until afterward")
		}
		return nil
	}
	f.cache.close = func() error {
		if f.service.mounted != nil {
			t.Error("cache closed while the volume remained mounted")
		}
		return nil
	}
	if err := f.service.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := f.service.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.mount.closes != 1 || f.cache.calls != 1 || f.credentials.value.AccessToken == "" || f.credentials.clears != 0 {
		t.Fatal("shutdown did not close resources once and retain the saved session")
	}
}

func TestShutdownFailedUnmountCanBeRetried(t *testing.T) {
	f := newServiceFixture(t, nil)
	if _, err := f.service.RefreshAuthorizedCatalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.mount.close = func(context.Context) error { return errors.New("fixture handle still active") }
	if err := f.service.Shutdown(context.Background()); err != ErrMount {
		t.Fatalf("failed shutdown did not return a safe mount error: %v", err)
	}
	if f.service.mounted == nil || f.cache.calls != 0 || len(f.catalog.Current().Files) != 0 {
		t.Fatal("failed unmount lost its retry handle, closed the cache, or retained authorization")
	}
	f.mount.close = nil
	if err := f.service.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.mount.closes != 2 || f.cache.calls != 1 || f.service.mounted != nil {
		t.Fatal("shutdown retry did not finish resource cleanup")
	}
}

func TestMountFailureReturnsRedactedError(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
	}{
		{name: "platform failure", err: errors.New("fixture platform detail that must remain private")},
		{name: "missing mount"},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newServiceFixture(t, nil)
			f.fileSystem.mount = nil
			f.fileSystem.err = test.err
			count, err := f.service.RefreshAuthorizedCatalog(context.Background())
			if count != 0 || err != ErrMount || f.service.mounted != nil {
				t.Fatalf("mount failure returned count %d, mount %v, error %v", count, f.service.mounted, err)
			}
		})
	}
}

func TestUnsupportedMountKeepsAuthorizedPreviewsUntilRevocation(t *testing.T) {
	ctx := t.Context()
	tickets := 0
	f := newServiceFixture(t, fixtureTransport{handler: func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/admin/video-collab/network/probe":
			return serviceFixtureResponse(`{"code":200,"data":{"probe_required":false}}`), nil
		case "/admin/video-collab/network/media-ticket":
			var body struct {
				ID      int64  `json:"id"`
				Purpose string `json:"purpose"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.ID != 1 {
				t.Fatal("requested ticket outside the catalog")
			}
			tickets++
			return serviceFixtureResponse(fmt.Sprintf(`{"code":200,"data":{"url":"https://media.example.invalid/%s","expires_at":4102444800,"status":"ready"}}`, body.Purpose)), nil
		case "/poster":
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"image/jpeg"}}, Body: io.NopCloser(strings.NewReader("fixture"))}, nil
		default:
			return (fixtureTransport{}).RoundTrip(req)
		}
	}})
	if _, err := f.service.SignIn(ctx, "employee-1", "fixture-secret"); err != nil {
		t.Fatal(err)
	}
	f.fileSystem.mount = nil
	f.fileSystem.err = ports.ErrUnavailable
	if _, err := f.service.RefreshAuthorizedCatalog(ctx); !errors.Is(err, ui.ErrMountUnavailable) {
		t.Fatal("mount status lost", err)
	}
	if data, err := f.service.LoadMaterialPoster(ctx, "1"); err != nil || len(data) == 0 {
		t.Fatal("unsupported mount blocked authorized poster", err)
	}
	player := &mygoui.VideoPlayer{}
	f.service.openVideoURL = func(string) (*mygoui.VideoPlayer, error) { return player, nil }
	if preview, err := f.service.LoadMaterialPreview(ctx, "1", "video"); err != nil || preview.Player != player {
		t.Fatal("unsupported mount blocked authorized playback", err)
	}
	if _, err := f.service.LoadMaterialPreview(ctx, "999", "video"); !errors.Is(err, domain.ErrCatalogAuthorization) {
		t.Fatal("unlisted preview allowed")
	}
	if result, err := f.service.ResolveMaterialDragPaths(ctx, []string{"1"}); !errors.Is(err, ports.ErrUnavailable) || len(result.Paths) > 0 {
		t.Fatal("unmounted files were draggable")
	}
	f.cloud.materials[0].VersionID = "revised"
	if _, err := f.service.RefreshAuthorizedCatalog(ctx); !errors.Is(err, ui.ErrMountUnavailable) {
		t.Fatal("revised catalog should still allow previews", err)
	}
	if _, err := f.service.LoadMaterialPreview(ctx, "1", "video"); err != nil || tickets != 3 {
		t.Fatal("new catalog reused a video ticket from an earlier version", err)
	}
	f.cloud.err = errors.New("incomplete catalog")
	if _, err := f.service.RefreshAuthorizedCatalog(ctx); err == nil {
		t.Fatal("expected refresh failure")
	}
	if _, err := f.service.LoadMaterialPreview(ctx, "1", "video"); !errors.Is(err, domain.ErrCatalogAuthorization) || tickets != 3 {
		t.Fatal("failed refresh did not revoke previews")
	}
}

func TestPartialMountFailureRevokesCatalogAndClosesReturnedMount(t *testing.T) {
	f := newServiceFixture(t, nil)
	privateError := errors.New("fixture mount setup details")
	f.fileSystem.err = privateError
	f.mount.close = func(context.Context) error {
		if len(f.catalog.Current().Files) != 0 {
			t.Error("partial mount cleanup ran before catalog revocation")
		}
		return nil
	}

	count, err := f.service.RefreshAuthorizedCatalog(context.Background())
	if count != 0 || err != ErrMount || f.mount.closes != 1 || f.service.mounted != nil {
		t.Fatalf("partial mount was not revoked and closed: count %d, closes %d, mount %v, error %v", count, f.mount.closes, f.service.mounted, err)
	}
	if len(f.catalog.Current().Files) != 0 {
		t.Fatal("failed mount left the refreshed catalog authorized")
	}
}

func TestLoadRuntimeOverviewProjectsCatalogMountAndRedactsPaths(t *testing.T) {
	f := newServiceFixture(t, nil)
	before, err := f.service.LoadRuntimeOverview(context.Background())
	if err != nil {
		t.Fatalf("LoadRuntimeOverview failed: %v", err)
	}
	if before.Mount.Mounted || before.Mount.CatalogReady || before.Mount.AuthorizedCount != 0 || before.Mount.MountLabel != "未挂载" {
		t.Fatalf("unexpected initial runtime overview: %+v", before)
	}

	if _, err := f.service.RefreshAuthorizedCatalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	after, err := f.service.LoadRuntimeOverview(context.Background())
	if err != nil {
		t.Fatalf("LoadRuntimeOverview after refresh failed: %v", err)
	}
	if !after.Mount.Mounted || !after.Mount.CatalogReady || after.Mount.CatalogGeneration != 1 || after.Mount.AuthorizedCount != 2 || after.Mount.MountLabel != "S:" {
		t.Fatalf("unexpected mounted runtime overview: %+v", after)
	}

	f.mount.point = "/Users/editor/private/StudioXMount"
	redacted, err := f.service.LoadRuntimeOverview(context.Background())
	if err != nil {
		t.Fatalf("LoadRuntimeOverview with path failed: %v", err)
	}
	if strings.Contains(redacted.Mount.MountLabel, "Users") || strings.Contains(redacted.Mount.MountLabel, "/") {
		t.Fatalf("mount label leaked raw filesystem path: %q", redacted.Mount.MountLabel)
	}
	if redacted.Mount.MountLabel != "已挂载（只读虚拟卷）" {
		t.Fatalf("unexpected redacted mount label: %q", redacted.Mount.MountLabel)
	}
}

func TestClearMediaCacheClearsInspectableCacheAndRecordsDiagnostics(t *testing.T) {
	f := newServiceFixture(t, nil)
	diskCache := &fixtureInspectableCache{entries: 3, bytes: 12 << 20, capacity: 2 << 30}
	f.service.cacheCloser = diskCache

	overview, err := f.service.LoadRuntimeOverview(context.Background())
	if err != nil {
		t.Fatalf("LoadRuntimeOverview failed: %v", err)
	}
	if !overview.Storage.Available || overview.Storage.Entries != 3 || overview.Storage.UsedBytes != 12<<20 || overview.Storage.CapacityBytes != 2<<30 {
		t.Fatalf("unexpected storage overview: %+v", overview.Storage)
	}

	cleared, err := f.service.ClearMediaCache(context.Background())
	if err != nil {
		t.Fatalf("ClearMediaCache failed: %v", err)
	}
	if cleared.ClearedEntries != 3 || cleared.ClearedBytes != 12<<20 || cleared.Entries != 0 || cleared.UsedBytes != 0 {
		t.Fatalf("unexpected clear media cache summary: %+v", cleared)
	}
	diag, err := f.service.LoadDiagnostics(context.Background())
	if err != nil || !strings.Contains(diag.Details, `"cache.clear":1`) {
		t.Fatalf("expected cache.clear counter in diagnostics: %+v, %v", diag, err)
	}
}

func TestListMaterialTagsMapsGroupsAndSearchForwardsTagIDs(t *testing.T) {
	var capturedTagQuery string
	var capturedListQuery string
	f := newServiceFixture(t, fixtureTransport{handler: func(request *http.Request) (*http.Response, error) {
		var body string
		switch request.URL.Path {
		case "/admin/tags/material/list":
			capturedTagQuery = request.URL.RawQuery
			body = `{"code":200,"data":{"set":{"id":1,"business_type":"material"},"items":[{"id":10,"name":"素材渠道","full_name":"素材渠道","children":[{"id":11,"name":"长沙直播组","full_name":"素材渠道/长沙直播组","children":[]},{"id":12,"name":"CID","full_name":"素材渠道/CID","children":[]}]},{"id":20,"name":"产品名称","full_name":"产品名称","children":[{"id":21,"name":"血糖","full_name":"产品名称/血糖","children":[{"id":22,"name":"礼盒装","full_name":"产品名称/血糖/礼盒装","children":[]}]}]},{"id":30,"name":"单层分类","full_name":"单层分类","children":[]}]}}`
		case "/admin/library/material/list":
			capturedListQuery = request.URL.RawQuery
			body = `{"code":200,"data":{"list":[{"id":101,"name":"C3122.MP4","status":"available","relative_path":"素材/C3122.MP4","size_byte":1024,"tags":[{"id":11,"name":"长沙直播组","full_name":"素材渠道/长沙直播组"}]}],"total":1,"page":1,"page_size":50}}`
		default:
			return nil, errors.New("unexpected path: " + request.URL.Path)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	}})
	if err := f.tokens.Update(cloud.Credentials{AccessToken: "fixture-access", RefreshToken: "fixture-refresh"}); err != nil {
		t.Fatal(err)
	}

	groups, err := f.service.ListMaterialTags(context.Background())
	if err != nil {
		t.Fatalf("ListMaterialTags failed: %v", err)
	}
	if capturedTagQuery != "business_type=material&scene=select" {
		t.Fatalf("unexpected tag query: %q", capturedTagQuery)
	}
	if len(groups) != 3 {
		t.Fatalf("expected 3 tag groups, got %+v", groups)
	}
	if groups[0].Name != "素材渠道" || len(groups[0].Options) != 2 || groups[0].Options[0].ID != "11" || groups[0].Options[0].Label != "长沙直播组" {
		t.Fatalf("unexpected first tag group: %+v", groups[0])
	}
	if len(groups[1].Options) != 2 || groups[1].Options[1].ID != "22" || groups[1].Options[1].Label != "血糖 / 礼盒装" {
		t.Fatalf("expected nested child label flattening, got %+v", groups[1].Options)
	}
	if len(groups[2].Options) != 1 || groups[2].Options[0].ID != "30" || groups[2].Options[0].Label != "单层分类" {
		t.Fatalf("expected leaf root tag fallback option, got %+v", groups[2].Options)
	}

	result, err := f.service.SearchMaterials(context.Background(), ui.MaterialQuery{
		Keyword:          "蛋白粉",
		TagIDs:           []string{"11", "22"},
		UploadTimeStart:  "2026-12-01 00:00:00",
		UploadTimeEnd:    "2026-12-12 23:59:59",
		OrderBy:          "upload_time",
		OrderByDirection: "desc",
		Page:             1,
		PageSize:         50,
	})
	if err != nil {
		t.Fatalf("SearchMaterials failed: %v", err)
	}
	if !strings.Contains(capturedListQuery, "tag_ids=11%2C22") ||
		!strings.Contains(capturedListQuery, "order_by=upload_time") ||
		!strings.Contains(capturedListQuery, "order_by_direction=desc") ||
		!strings.Contains(capturedListQuery, "upload_time%5B%5D=2026-12-01+00%3A00%3A00") ||
		!strings.Contains(capturedListQuery, "upload_time%5B%5D=2026-12-12+23%3A59%3A59") {
		t.Fatalf("expected tag_ids, upload_time[], and sort params in material list query, got %q", capturedListQuery)
	}
	if len(result.Items) != 1 || result.Items[0].ID != "101" {
		t.Fatalf("unexpected materials result: %+v", result)
	}
}

func TestLoadMaterialPreviewIssuesVideoTicketAndSanitizesPlayerErrors(t *testing.T) {
	var openedURL string
	f := newServiceFixture(t, fixtureTransport{handler: func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/admin/video-collab/network/media-ticket" {
			return serviceFixtureResponse(`{"code":200,"data":{"url":"https://media.example.invalid/proxy/clip.mp4?ticket=secret-token","expires_at":4102444800,"status":"ready","is_proxy_preview":true}}`), nil
		}
		return nil, errors.New("unexpected path: " + request.URL.Path)
	}})
	if err := f.tokens.Update(cloud.Credentials{AccessToken: "fixture-access", RefreshToken: "fixture-refresh"}); err != nil {
		t.Fatal(err)
	}

	f.service.openVideoURL = func(rawURL string) (*mygoui.VideoPlayer, error) {
		openedURL = rawURL
		return nil, errors.New("decoder failed on " + rawURL)
	}
	_, err := f.service.LoadMaterialPreview(context.Background(), "1", "video")
	if err == nil {
		t.Fatal("expected error when player opener fails")
	}
	if strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), "media.example.invalid") {
		t.Fatalf("preview error leaked signed URL: %v", err)
	}
	if !strings.Contains(openedURL, "https://media.example.invalid/proxy/clip.mp4") {
		t.Fatalf("expected opener to receive signed preview URL, got %q", openedURL)
	}

	fakePlayer := &mygoui.VideoPlayer{}
	f.service.openVideoURL = func(string) (*mygoui.VideoPlayer, error) {
		return fakePlayer, nil
	}
	preview, err := f.service.LoadMaterialPreview(context.Background(), "1", "video")
	if err != nil {
		t.Fatalf("LoadMaterialPreview failed: %v", err)
	}
	if preview.Kind != "video" || !preview.IsProxyPreview || preview.Player != fakePlayer {
		t.Fatalf("unexpected video preview result: %+v", preview)
	}

	if _, err := f.service.RefreshAuthorizedCatalog(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.LoadMaterialPreview(context.Background(), "999", "video"); !errors.Is(err, domain.ErrCatalogAuthorization) {
		t.Fatalf("expected catalog authorization failure for unlisted material when catalog is ready, got %v", err)
	}
}

func TestDownloadMaterialAndPackageWriteAtomicFilesAndKeepDiagnosticsClean(t *testing.T) {
	f := newServiceFixture(t, fixtureTransport{handler: func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/admin/library/material/download-ticket/101":
			return serviceFixtureResponse(`{"code":200,"data":{"mode":"mediahub","download_url":"https://media.example.invalid/download/101?ticket=secret-one","name":"C3123.MP4","mime_type":"video/mp4"}}`), nil
		case "/download/101":
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        http.Header{"Content-Type": []string{"video/mp4"}},
				ContentLength: int64(len("single-video-bytes")),
				Body:          io.NopCloser(strings.NewReader("single-video-bytes")),
			}, nil
		case "/admin/library/material/resources/download":
			return serviceFixtureResponse(`{"code":200,"data":{"mode":"mediahub_stream","export_id":"exp-99","status":"stream_ready","name":"batch.zip","mime_type":"application/zip","download_url":"https://media.example.invalid/exports/exp-99/stream?ticket=secret-zip","manifest":"{\"schema_version\":\"mediahub.export-stream.v1\"}","expires_at":4102444800}}`), nil
		case "/exports/exp-99/stream":
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        http.Header{"Content-Type": []string{"application/zip"}},
				ContentLength: int64(len("PK\x03\x04bundle")),
				Body:          io.NopCloser(strings.NewReader("PK\x03\x04bundle")),
			}, nil
		default:
			return nil, errors.New("unexpected path: " + request.URL.Path)
		}
	}})
	if err := f.tokens.Update(cloud.Credentials{AccessToken: "fixture-access", RefreshToken: "fixture-refresh"}); err != nil {
		t.Fatal(err)
	}

	tempDir := t.TempDir()
	singleTarget := filepath.Join(tempDir, "C3123.MP4")
	singleResult, err := f.service.DownloadMaterial(context.Background(), "101", singleTarget)
	if err != nil {
		t.Fatalf("DownloadMaterial failed: %v", err)
	}
	if singleResult.FileName != "C3123.MP4" || singleResult.ItemCount != 1 || singleResult.IsArchive || singleResult.BytesWritten != int64(len("single-video-bytes")) {
		t.Fatalf("unexpected single download result: %+v", singleResult)
	}
	gotSingle, err := os.ReadFile(singleTarget)
	if err != nil || string(gotSingle) != "single-video-bytes" {
		t.Fatalf("unexpected written single file: content=%q err=%v", string(gotSingle), err)
	}

	zipTarget := filepath.Join(tempDir, "StudioX素材.zip")
	pkgResult, err := f.service.DownloadMaterialsPackage(context.Background(), []string{"101", "102"}, zipTarget)
	if err != nil {
		t.Fatalf("DownloadMaterialsPackage failed: %v", err)
	}
	if pkgResult.FileName != "StudioX素材.zip" || pkgResult.ItemCount != 2 || !pkgResult.IsArchive || pkgResult.BytesWritten != int64(len("PK\x03\x04bundle")) {
		t.Fatalf("unexpected package download result: %+v", pkgResult)
	}
	gotZip, err := os.ReadFile(zipTarget)
	if err != nil || string(gotZip) != "PK\x03\x04bundle" {
		t.Fatalf("unexpected written zip file: content=%q err=%v", string(gotZip), err)
	}

	diag, err := f.service.LoadDiagnostics(context.Background())
	if err != nil {
		t.Fatalf("LoadDiagnostics failed: %v", err)
	}
	if strings.Contains(diag.Details, tempDir) || strings.Contains(diag.Details, "secret-one") || strings.Contains(diag.Details, "secret-zip") {
		t.Fatalf("diagnostics leaked local path or signed ticket: %s", diag.Details)
	}
}

func TestVideoUploadWorkspaceCreateDirAndBatchUpload(t *testing.T) {
	tempDir := t.TempDir()
	mp4Path := filepath.Join(tempDir, "finished-01.mp4")
	mp4Bytes := []byte("studiox-finished-video-mp4-payload")
	if err := os.WriteFile(mp4Path, mp4Bytes, 0o644); err != nil {
		t.Fatal(err)
	}

	expires := time.Now().Add(5 * time.Minute).Unix()
	f := newServiceFixture(t, fixtureTransport{handler: func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/admin/ingest/videos/tree":
			return serviceFixtureResponse(`{"code":200,"data":{"items":[{"id":-10,"name":"成片库","type":"directory","relative_path":"资源库/成片库","permissions":{"can_create_child":true,"can_upload":true},"children":[]}]}}`), nil
		case "/admin/ingest/videos/create":
			return serviceFixtureResponse(`{"code":200,"data":{"id":-15,"name":"新品成片","type":"directory","relative_path":"资源库/成片库/新品成片","permissions":{"can_create_child":true,"can_upload":true},"children":[]}}`), nil
		case "/admin/tags/videos/list":
			return serviceFixtureResponse(`{"code":200,"data":{"set":{"business_type":"videos"},"items":[{"id":301,"name":"素材方向","full_name":"素材方向","children":[{"id":302,"name":"口播","full_name":"素材方向/口播","children":[]}]}]}}`), nil
		case "/admin/library/material/status":
			return serviceFixtureResponse(`{"code":200,"data":{"recommended_mode":"external_fallback","external_upload_available":true,"external_upload_node_id":"node-wan-01"}}`), nil
		case "/admin/video-collab/network/upload-batch":
			return serviceFixtureResponse(`{"code":200,"data":{"batch_id":"batch-svc-01"}}`), nil
		case "/admin/video-collab/network/upload-ticket":
			payload, _ := json.Marshal(map[string]any{
				"code": 200,
				"data": map[string]any{
					"upload_mode":            "mediahub",
					"upload_session_id":      "op-svc-01",
					"operation_id":           "op-svc-01",
					"target_node_id":         "node-wan-01",
					"target_storage_root_id": "root-01",
					"transfer_mode":          "wan",
					"protocol_version":       "offset_v3",
					"upload_protocol":        "offset_v3",
					"generation":             1,
					"max_chunk_size":         1024,
					"expires_at":             expires,
					"ingress_candidates": []map[string]any{
						{"kind": "public_ingress", "base_url": "https://media.example.invalid", "health_url": "https://media.example.invalid/healthz", "available": true},
					},
					"create":  map[string]any{"url": "https://media.example.invalid/api/v3/uploads", "authorization": "Bearer secret-create", "expires_at": expires, "body_json": `{"session_id":"op-svc-01"}`},
					"status":  map[string]any{"url": "https://media.example.invalid/api/v3/uploads/op-svc-01", "authorization": "Bearer secret-status", "expires_at": expires},
					"content": map[string]any{"url": "https://media.example.invalid/api/v3/uploads/op-svc-01/content", "authorization": "Bearer secret-content", "expires_at": expires},
					"cancel":  map[string]any{"url": "https://media.example.invalid/api/v3/uploads/op-svc-01/cancel", "authorization": "Bearer secret-cancel", "expires_at": expires},
				},
			})
			return serviceFixtureResponse(string(payload)), nil
		case "/healthz":
			return serviceFixtureResponse(`{"ok":true}`), nil
		case "/api/v3/uploads":
			return serviceFixtureResponse(`{"schema_version":"mediahub.upload-session.v3","protocol_version":"offset_v3","session_id":"op-svc-01","operation_id":"op-svc-01","target_node_id":"node-wan-01","target_storage_root_id":"root-01","generation":1,"total_size":34,"max_chunk_size":1024,"committed_offset":0,"state":"receiving"}`), nil
		case "/api/v3/uploads/op-svc-01/content":
			_, _ = io.ReadAll(request.Body)
			return serviceFixtureResponse(`{"schema_version":"mediahub.upload-session.v3","protocol_version":"offset_v3","session_id":"op-svc-01","operation_id":"op-svc-01","target_node_id":"node-wan-01","target_storage_root_id":"root-01","generation":1,"total_size":34,"max_chunk_size":1024,"committed_offset":34,"state":"sealing"}`), nil
		case "/admin/video-collab/network/upload-result/op-svc-01":
			return serviceFixtureResponse(`{"code":200,"data":{"operation":{"operation_id":"op-svc-01","business_type":"videos","status":"registered","registered_asset_id":777},"item":{"id":777,"business_type":"videos"},"projection_cursor":"cur-done"}}`), nil
		default:
			return nil, errors.New("unexpected path: " + request.URL.Path)
		}
	}})
	if err := f.tokens.Update(cloud.Credentials{AccessToken: "fixture-access", RefreshToken: "fixture-refresh"}); err != nil {
		t.Fatal(err)
	}

	ws, err := f.service.LoadVideoUploadWorkspace(context.Background())
	if err != nil || ws.DefaultDirectoryID != -10 || len(ws.Directories) != 1 || len(ws.TagGroups) != 1 {
		t.Fatalf("unexpected video upload workspace: %+v err=%v", ws, err)
	}
	dir, err := f.service.CreateVideoUploadDirectory(context.Background(), -10, "新品成片")
	if err != nil || dir.ID != -15 {
		t.Fatalf("unexpected created video dir: %+v err=%v", dir, err)
	}

	var lastProgress ui.VideoUploadProgress
	err = f.service.UploadVideoBatch(context.Background(), ui.VideoUploadBatchRequest{
		ParentID: -15,
		Items: []ui.VideoUploadItemSpec{
			{
				QueueID:      "vu-1",
				LocalPath:    mp4Path,
				FileName:     "finished-01.mp4",
				RelativePath: "finished-01.mp4",
				SizeBytes:    int64(len(mp4Bytes)),
				TagIDs:       []string{"302"},
			},
		},
	}, func(p ui.VideoUploadProgress) {
		lastProgress = p
	})
	if err != nil {
		t.Fatalf("UploadVideoBatch failed: %v", err)
	}
	if lastProgress.Stage != "registered" || lastProgress.ResourceID != 777 {
		t.Fatalf("unexpected final upload progress: %+v", lastProgress)
	}
	diag, err := f.service.LoadDiagnostics(context.Background())
	if err != nil {
		t.Fatalf("LoadDiagnostics failed: %v", err)
	}
	if strings.Contains(diag.Details, tempDir) || strings.Contains(diag.Details, "secret-content") {
		t.Fatalf("diagnostics leaked local path or upload grant: %s", diag.Details)
	}
}

func TestRegistrationRetryOnlyReadsOriginalOperation(t *testing.T) {
	calls := 0
	f := newServiceFixture(t, fixtureTransport{handler: func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/admin/video-collab/network/upload-result/op-1" {
			t.Fatal("registration retry requested a new upload")
		}
		calls++
		switch calls {
		case 1:
			return nil, context.DeadlineExceeded
		case 2:
			return serviceFixtureResponse(`{"code":200,"data":{"operation":{"operation_id":"op-1","business_type":"videos","status":"registered","registered_asset_id":12},"item":{"id":12,"business_type":"videos"}}}`), nil
		default:
			return serviceFixtureResponse(`{"code":200,"data":{"operation":{"operation_id":"op-1","business_type":"videos","status":"failed","recovery":{"reservation_released":true}}}}`), nil
		}
	}})
	if err := f.tokens.Update(cloud.Credentials{AccessToken: "fixture-access", RefreshToken: "fixture-refresh"}); err != nil {
		t.Fatal(err)
	}
	req := ui.VideoUploadBatchRequest{Items: []ui.VideoUploadItemSpec{{QueueID: "q", RegistrationID: "op-1", SizeBytes: 34}}}
	var last ui.VideoUploadProgress
	record := func(progress ui.VideoUploadProgress) { last = progress }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := f.service.UploadVideoBatch(ctx, req, record)
	if !errors.Is(err, context.Canceled) || calls != 0 || last.Stage != "unconfirmed" || last.RegistrationID != "op-1" {
		t.Fatal("queued cancellation lost the original operation")
	}
	err = f.service.UploadVideoBatch(context.Background(), req, record)
	if !errors.Is(err, errRegistrationPending) || last.Stage != "unconfirmed" || last.RegistrationID != "op-1" {
		t.Fatal("timeout lost the original operation", err)
	}
	err = f.service.UploadVideoBatch(context.Background(), req, record)
	if err != nil || last.Stage != "registered" || last.ResourceID != 12 || last.RegistrationID != "" {
		t.Fatal("did not confirm original operation", err)
	}
	err = f.service.UploadVideoBatch(context.Background(), req, record)
	if err == nil || last.Stage != "failed" || last.RegistrationID != "" || calls != 3 {
		t.Fatal("released reservation was not cleared")
	}
}

func TestServiceLoadCollectionDetailProjectsVideos(t *testing.T) {
	f := newServiceFixture(t, fixtureTransport{handler: func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/admin/library/material/collections/91":
			return serviceFixtureResponse(`{"code":200,"data":{"collection":{"id":91,"name":"项目素材","description":"春季成片","owner_label":"剪辑师A","item_count":1,"updated_at":"2026-12-10 18:20:00"},"items":[{"id":1001,"resource_id":5001,"snapshot_name":"clip.mp4","snapshot_relative_path":"spring/clip.mp4","resource":{"id":5001,"name":"clip.mp4","relative_path":"spring/clip.mp4","status":"available","size_byte":4096,"owner_label":"剪辑师A","upload_time":"2026-12-09 10:00:00","download_count":7,"display_tag_label":"宣传片","tags":[{"name":"宣传片","full_name":"项目/宣传片"}],"is_missing":false}}]}}`), nil
		default:
			return nil, errors.New("unexpected path: " + request.URL.Path)
		}
	}})
	if err := f.tokens.Update(cloud.Credentials{AccessToken: "fixture-access", RefreshToken: "fixture-refresh"}); err != nil {
		t.Fatal(err)
	}

	detail, err := f.service.LoadCollectionDetail(context.Background(), "91")
	if err != nil {
		t.Fatalf("LoadCollectionDetail failed: %v", err)
	}
	if detail.Collection.ID != "91" || detail.Collection.Name != "项目素材" || detail.Collection.Description != "春季成片" {
		t.Fatalf("unexpected collection summary: %+v", detail.Collection)
	}
	if len(detail.Items) != 1 || detail.Items[0].ResourceID != "5001" || detail.Items[0].Name != "clip.mp4" || detail.Items[0].SizeBytes != 4096 || detail.Items[0].DownloadCount != 7 || !detail.Items[0].HasDownloadCount || len(detail.Items[0].Tags) != 1 {
		t.Fatalf("unexpected collection items: %+v", detail.Items)
	}
}

func TestLoadMaterialPosterFallsBackWhenCatalogNotReady(t *testing.T) {
	var purposes []string
	transport := fixtureTransport{handler: func(request *http.Request) (*http.Response, error) {
		if request.URL.Path == "/admin/video-collab/network/media-ticket" {
			var body map[string]any
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				return nil, err
			}
			purpose, _ := body["purpose"].(string)
			purposes = append(purposes, purpose)
			if body["id"] == float64(10) && purpose == "poster" {
				return serviceFixtureResponse(`{"code":200,"data":{"url":"https://media.example.invalid/poster-10","expires_at":4102444800,"status":"ready"}}`), nil
			}
			if body["id"] == float64(11) && purpose == "poster" {
				return serviceFixtureResponse(`{"code":200,"data":{"url":"","expires_at":4102444800,"status":"preview_unavailable"}}`), nil
			}
			if body["id"] == float64(11) && purpose == "preview" {
				return serviceFixtureResponse(`{"code":200,"data":{"url":"https://media.example.invalid/preview-11","expires_at":4102444800,"status":"ready"}}`), nil
			}
		}
		if request.URL.Path == "/poster-10" || request.URL.Path == "/preview-11" {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/jpeg"}},
				Body:       io.NopCloser(strings.NewReader("image-bytes-" + strings.TrimPrefix(request.URL.Path, "/"))),
			}, nil
		}
		return (fixtureTransport{}).RoundTrip(request)
	}}
	f := newServiceFixture(t, transport)
	if err := f.tokens.Update(cloud.Credentials{AccessToken: "fixture-access", RefreshToken: "fixture-refresh"}); err != nil {
		t.Fatal(err)
	}

	data, err := f.service.LoadMaterialPoster(context.Background(), "10")
	if err != nil || string(data) != "image-bytes-poster-10" {
		t.Fatalf("expected direct poster fallback, got %q err=%v", data, err)
	}

	imgData, err := f.service.LoadMaterialPoster(context.Background(), "11")
	if err != nil || string(imgData) != "image-bytes-preview-11" {
		t.Fatalf("expected preview fallback for image asset, got %q err=%v", imgData, err)
	}
	if len(purposes) != 3 || purposes[0] != "poster" || purposes[1] != "poster" || purposes[2] != "preview" {
		t.Fatalf("unexpected poster ticket purposes: %+v", purposes)
	}
}

func TestFeishuLoginExchangeAndPhoneFlow(t *testing.T) {
	transport := fixtureTransport{handler: func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/admin/passport/feishu/connections/list":
			return serviceFixtureResponse(`{"code":200,"data":[{"id":5,"name":"杭州工作室"}]}`), nil
		case "/admin/passport/feishu/5/authorize":
			return serviceFixtureResponse(`{"code":200,"data":{"url":"https://open.feishu.cn/authen/v1/authorize?state=xyz","state":"xyz"}}`), nil
		case "/admin/passport/feishu/exchange":
			return serviceFixtureResponse(`{"code":200,"data":{"result_code":"FEISHU_LOGIN_PHONE_REQUIRED","phone_ticket":"` + strings.Repeat("a", 64) + `"}}`), nil
		case "/admin/passport/feishu/phone":
			return serviceFixtureResponse(`{"code":200,"data":{"result_code":"FEISHU_LOGIN_SUCCESS","tokens":{"access_token":"feishu-access","refresh_token":"feishu-refresh","expire_at":3600}}}`), nil
		case "/admin/passport/getInfo":
			return serviceFixtureResponse(`{"code":200,"data":{"id":"42","username":"feishu-editor","nickname":"飞书剪辑师"}}`), nil
		default:
			return (fixtureTransport{}).RoundTrip(request)
		}
	}}
	f := newServiceFixture(t, transport)

	connections, err := f.service.ListFeishuLoginConnections(context.Background())
	if err != nil || len(connections) != 1 || connections[0].ID != 5 || connections[0].Name != "杭州工作室" {
		t.Fatalf("unexpected feishu connections: %+v err=%v", connections, err)
	}

	authURL, err := f.service.FeishuAuthorizeURL(context.Background(), 5)
	if err != nil || authURL == "" {
		t.Fatalf("unexpected authorize url: %q err=%v", authURL, err)
	}

	exchangeRes, err := f.service.ExchangeFeishuLoginTicket(context.Background(), strings.Repeat("b", 64))
	if err != nil || exchangeRes.ResultCode != "FEISHU_LOGIN_PHONE_REQUIRED" || exchangeRes.PhoneTicket != strings.Repeat("a", 64) {
		t.Fatalf("unexpected exchange result: %+v err=%v", exchangeRes, err)
	}

	phoneRes, err := f.service.CompleteFeishuPhone(context.Background(), exchangeRes.PhoneTicket, "13800138000")
	if err != nil || phoneRes.ResultCode != "FEISHU_LOGIN_SUCCESS" || phoneRes.Account.ID != "feishu-editor" || phoneRes.Account.DisplayName != "飞书剪辑师" {
		t.Fatalf("unexpected phone completion result: %+v err=%v", phoneRes, err)
	}
}

func TestCardUsesPublicPosterAndBinaryImageFallbackWithoutMount(t *testing.T) {
	var ticketCount int
	f := newServiceFixture(t, fixtureTransport{handler: func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/admin/library/material/list":
			return serviceFixtureResponse(`{"code":200,"data":{"total":2,"list":[{"id":1,"relative_path":"a.mp4","poster_url":"https://example.invalid/api/v1/public/posters/root/aa/` + strings.Repeat("a", 64) + `.jpg"},{"id":2,"relative_path":"b.mov"}]}}`), nil
		case "/admin/video-collab/network/media-ticket":
			ticketCount++
			return serviceFixtureResponse(`{"code":200,"data":{"url":"https://example.invalid/thumbnail","expires_at":4102444800}}`), nil
		default:
			if !strings.HasPrefix(r.URL.Path, "/api/v1/public/posters/") && r.URL.Path != "/thumbnail" {
				return nil, errors.New("unexpected request")
			}
			if r.Header.Get("Authorization") != "" {
				t.Error("credentials forwarded")
			}
			res := serviceFixtureResponse(string([]byte{0xff, 0xd8, 0xff, 0xd9}))
			res.Header.Set("Content-Type", "application/octet-stream")
			return res, nil
		}
	}})
	if err := f.tokens.Update(cloud.Credentials{AccessToken: "test", RefreshToken: "test"}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	page, err := f.service.SearchMaterials(ctx, ui.MaterialQuery{})
	if err != nil || len(page.Items) != 2 {
		t.Fatal("list unavailable", err)
	}
	for i, item := range page.Items {
		data, err := item.LoadPoster(ctx)
		if err != nil || len(data) != 4 || ticketCount != i {
			t.Fatalf("poster %d failed: %v", i, err)
		}
	}
}
