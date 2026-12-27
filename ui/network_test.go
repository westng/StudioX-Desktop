package ui

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNetworkRecoveryWaitsForFreshCatalogAndRestartsPreview(t *testing.T) {
	app := newSignedInTestApp()
	var previews, refreshes, posters atomic.Int32
	pending := make(chan struct{})
	app.service = fakeService{
		refresh: func(ctx context.Context) (int, error) {
			if refreshes.Add(1) == 1 {
				select {
				case <-pending:
				case <-ctx.Done():
					return 0, ctx.Err()
				}
				return 0, errors.New("previous network failed")
			}
			return 3, ErrMountUnavailable
		},
		preview: func(ctx context.Context, id, kind string) (MaterialPreview, error) {
			previews.Add(1)
			return MaterialPreview{Note: "ready"}, nil
		},
		poster: func(context.Context, string) ([]byte, error) {
			posters.Add(1)
			return nil, nil
		},
	}
	tt := ui.NewTester(app.View, 1280, 800)
	defer tt.Close()
	defer app.recovery.cancel()
	tt.Frame()
	app.openMaterialPreview(app.materialsItems.Peek().Items[0])
	waitUntil(t, tt, time.Second, func() bool { return previews.Load() == 1 && posters.Load() > 0 })
	app.refreshAuthorizedCatalog()
	waitUntil(t, tt, time.Second, func() bool { return refreshes.Load() == 1 })
	app.networkChanged(false)
	tt.Frame()
	initialPosters := posters.Load()
	app.networkChanged(true)
	app.networkChanged(true)
	waitUntil(t, tt, 2*time.Second, func() bool { return app.recovery.timer == nil })
	if !app.recovery.queued || refreshes.Load() != 1 || previews.Load() != 1 || app.mediaRevision.Peek() != 0 {
		t.Fatal("network events bypassed the in-flight catalog request")
	}
	close(pending)
	waitUntil(t, tt, time.Second, func() bool { return previews.Load() == 2 && posters.Load() > initialPosters })
	if refreshes.Load() != 2 || app.catalogStatus.Peek() != mountUnavailableText || app.recovery.queued {
		t.Fatal("expected one new catalog and in-app previews without a mount")
	}
}

func TestRecoveryDoesNotResumeOnFailureOrAfterSignOut(t *testing.T) {
	app := newSignedInTestApp()
	defer app.recovery.cancel()
	app.networkChanged(false)
	app.refreshAuthorizedCatalog()
	if app.catalogBusy.Peek() {
		t.Fatal("unexpected offline refresh")
	}
	app.networkChanged(true)
	app.refreshAuthorizedCatalog()
	app.applyCatalogOutcome(catalogOutcome{Sequence: app.catalogRequest.Peek(), Error: "刷新失败"})
	if app.mediaRevision.Peek() != 0 || app.recovery.timer != nil || app.catalogStatus.Peek() != "刷新失败" {
		t.Fatal("failed sync resumed playback or left a duplicate refresh")
	}
	app.networkChanged(true)
	app.submitSignOut()
	app.recovery.timer.Stop()
	app.recovery.timer = nil
	app.resumeNetworkRefresh()
	if app.catalogBusy.Peek() {
		t.Fatal("started catalog sync during sign-out")
	}
}

func TestSessionWaitsForAuthorizationBeforeOpeningVideo(t *testing.T) {
	app := NewApp(fakeService{})
	app.beginSession(Account{ID: "test"})
	app.openMaterialPreview(Material{ID: "7", Name: "clip.mp4", Category: "视频"})
	if !app.previewLoading.Peek() || app.previewRequest.Peek().Sequence != 0 || app.mediaRevision.Peek() != 0 {
		t.Fatal("preview was issued before initial sync completed")
	}
	app.applyCatalogOutcome(catalogOutcome{Sequence: app.catalogRequest.Peek(), Ready: true, Error: mountUnavailableText})
	if app.previewRequest.Peek().MaterialID != "7" || app.serviceStatus.Peek() != "服务已连接" {
		t.Fatal("pending video was not resumed on successful list without mount")
	}
	app.refreshAuthorizedCatalog()
	app.applyCatalogOutcome(catalogOutcome{Sequence: app.catalogRequest.Peek(), Error: "授权目录同步失败"})
	if app.mediaRevision.Peek() != 0 || app.previewError.Peek() == "" || app.serviceStatus.Peek() == "服务已连接" {
		t.Fatal("failed refresh kept the preview or connected status")
	}
}

func TestNetworkRecoveryRetriesOnlyOneTransientFailure(t *testing.T) {
	app := newSignedInTestApp()
	defer app.recovery.cancel()
	app.networkChanged(true)
	for attempt := range 2 {
		app.refreshAuthorizedCatalog()
		app.applyCatalogOutcome(catalogOutcome{Sequence: app.catalogRequest.Peek(), Transient: true, Error: "超时"})
		if app.recovery.queued != (attempt == 0) || app.mediaRevision.Peek() != 0 {
			t.Fatal("expected a single retry with playback suspended")
		}
	}
}
