package ui

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
)

const hoverPreviewDelay = 220 * time.Millisecond

// A preview request may need to create a native player. MyGo writes reactive
// state during OpenURL, so only network I/O runs on the worker goroutine.
type previewPlayerOwner struct {
	post   func(func())
	player *ui.VideoPlayer
}

type previewOwnerKey struct{}

func OpenPreviewPlayer(ctx context.Context, open func() (*ui.VideoPlayer, error)) (*ui.VideoPlayer, error) {
	owner, _ := ctx.Value(previewOwnerKey{}).(*previewPlayerOwner)
	if owner == nil {
		return open()
	}
	var player *ui.VideoPlayer
	var err error
	done := make(chan struct{})
	owner.post(func() {
		defer close(done)
		if ctx.Err() != nil {
			return
		}
		player, err = open()
		owner.player = player
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-done:
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return player, err
	}
}

func (owner *previewPlayerOwner) close() {
	if owner.player != nil {
		owner.player.Close()
		owner.player = nil
	}
}

// The watch owns both the outstanding request and the native player. A stale
// async result needs explicit disposal, including when the window closes.
func (a *App) watchPreview(request func() materialPreviewRequest, hover bool, display func(materialPreviewOutcome)) {
	ui.Watch(request, func(req, _ materialPreviewRequest) {
		if req.Sequence == 0 {
			if hover {
				display(materialPreviewOutcome{})
			}
			return
		}
		owner := &previewPlayerOwner{post: ui.Current().Post}
		ctx, cancel := context.WithCancel(context.WithValue(context.Background(), previewOwnerKey{}, owner))
		ui.OnCleanup(func() {
			cancel()
			owner.close()
		})
		result := ui.NewSignal(materialPreviewOutcome{})
		var stopStream context.CancelFunc
		load := func(source bool) {
			streamCtx, stop := context.WithCancel(ctx)
			stopStream = stop
			next := req
			next.Source = source
			go func() {
				if hover && !source {
					select {
					case <-ctx.Done():
						return
					case <-time.After(hoverPreviewDelay):
					}
				}
				outcome, _ := a.fetchMaterialPreview(streamCtx, next)
				owner.post(func() {
					if streamCtx.Err() != nil {
						if outcome.Player != nil {
							outcome.Player.Close()
						}
						return
					}
					owner.player = outcome.Player
					result.Set(outcome)
				})
			}()
		}
		fallback, canRetry := a.service.(videoFallbackProvider)
		retried := false
		ui.Watch(func() materialPreviewOutcome {
			out := result.Get()
			if out.Player != nil && out.Player.Err() != nil {
				out.PlaybackFailed = true
			}
			return out
		}, func(out, _ materialPreviewOutcome) {
			if out.Sequence == 0 || ctx.Err() != nil {
				return
			}
			if out.PlaybackFailed && req.Kind == "video" {
				stopStream()
				owner.close()
				if canRetry {
					fallback.InvalidateVideoPreview(req.MaterialID)
				}
				if canRetry && !retried {
					retried = true
					display(materialPreviewOutcome{Note: "正在切换兼容预览…"})
					result.Set(materialPreviewOutcome{})
					load(true)
					return
				}
				out.Player = nil
				out.Error = "视频播放失败，请重试预览。"
			}
			if p := out.Player; p != nil && req.Kind == "video" {
				ui.Watch(a.previewSound.Get, func(sound, _ bool) { p.SetMuted(!sound) })
				if hover {
					ui.Watch(a.hoverLoop.Get, func(loop, _ bool) { p.SetLoop(loop) })
				}
			}
			display(out)
		})
		load(false)
	})
}

func (a *App) watchFullPreview() {
	hidden := ui.Current().WindowHidden()
	ui.Watch(func() *ui.VideoPlayer {
		if hidden.Get() {
			return a.previewPlayer.Get()
		}
		return nil
	}, func(player, _ *ui.VideoPlayer) {
		if player != nil {
			player.Pause()
		}
	})
	a.watchPreview(func() materialPreviewRequest {
		if a.mediaRevision.Get() == 0 {
			return materialPreviewRequest{}
		}
		return a.previewRequest.Get()
	}, false, func(out materialPreviewOutcome) {
		a.previewLoading.Set(out.Sequence == 0)
		a.previewError.Set(out.Error)
		a.previewNote.Set(out.Note)
		a.previewBitmap.Set(out.Bitmap)
		a.previewPlayer.Set(out.Player)
		a.previewIsProxy.Set(out.IsProxyPreview)
		a.previewUnsupported.Set(out.Unsupported)
	})
}

func (a *App) hoverVideo(entry mediaCardItem, kind string, hovered *ui.Signal[bool]) *ui.Signal[*ui.VideoPlayer] {
	if kind != "video" || entry.Missing || entry.Material.ID == "" {
		return nil
	}
	player := ui.NewSignal[*ui.VideoPlayer](nil)
	hidden := ui.Current().WindowHidden()
	a.watchPreview(func() materialPreviewRequest {
		if !hovered.Get() || !a.hoverAutoplay.Get() || !a.signedIn.Get() || a.signOutBusy.Get() || hidden.Get() || a.previewMaterial.Get() != nil {
			return materialPreviewRequest{}
		}
		return materialPreviewRequest{Sequence: a.mediaRevision.Get(), MaterialID: entry.Material.ID, Kind: kind}
	}, true, func(out materialPreviewOutcome) { player.Set(out.Player) })
	return player
}
