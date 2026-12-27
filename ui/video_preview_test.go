package ui

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPlaybackPreferencesMigrateAndPersist(t *testing.T) {
	file := filepath.Join(t.TempDir(), "preferences.json")
	if err := os.WriteFile(file, []byte(`{"theme_mode":"light"}`), 0600); err != nil {
		t.Fatal(err)
	}
	store := NewFilePreferencesStore(file)
	app := newSignedInTestApp()
	app.SetPreferencesStore(store)
	if !app.hoverAutoplay.Peek() || !app.hoverLoop.Peek() || app.previewSound.Peek() {
		t.Fatal("wrong legacy playback defaults")
	}
	app.openSettingsSection(settingsPlayback)
	tt := ui.NewTester(app.View, 1280, 800)
	defer tt.Close()
	tt.Frame()
	app.hoverAutoplay.Set(false)
	app.hoverLoop.Set(false)
	app.previewSound.Set(true)
	tt.Frame()
	saved, err := store.Load()
	if err != nil || saved.HoverAutoplay || saved.HoverLoop || !saved.PreviewSound || saved.ThemeMode != "light" {
		t.Fatal("playback settings not persisted")
	}
}

func TestHoverStartsAndCancelsVideoWithoutMount(t *testing.T) {
	app := newSignedInTestApp()
	started := make(chan context.Context, 1)
	app.service = fakeService{preview: func(ctx context.Context, id, kind string) (MaterialPreview, error) {
		if id != "m-1" || kind != "video" {
			t.Error("wrong hovered item")
		}
		started <- ctx
		<-ctx.Done()
		return MaterialPreview{}, ctx.Err()
	}}
	tt := ui.NewTester(app.View, 1280, 800)
	defer tt.Close()
	tt.Frame()
	if err := tt.Hover("预览素材：开场镜头.mp4"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case ctx := <-started:
		tt.MoveTo(ui.Point{X: 1, Y: 1})
		tt.Frame()
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
			t.Fatal("hover survived pointer exit")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("hover did not request video")
	}
}

type failingVideoService struct {
	fakeService
	retries atomic.Int32
}

func (s *failingVideoService) LoadCompatibleVideo(context.Context, string) (MaterialPreview, error) {
	s.retries.Add(1)
	return MaterialPreview{}, ErrVideoPlayback
}
func (*failingVideoService) InvalidateVideoPreview(string) {}

func TestPlaybackFailureRetriesOnlyOnce(t *testing.T) {
	service := &failingVideoService{}
	service.preview = func(context.Context, string, string) (MaterialPreview, error) {
		return MaterialPreview{}, ErrVideoPlayback
	}
	app := newSignedInTestApp()
	app.service = service
	app.hoverAutoplay.Set(false)
	tt := ui.NewTester(app.View, 1280, 800)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("预览素材：开场镜头.mp4"); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Second)
	for app.previewError.Peek() == "" && time.Now().Before(until) {
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if service.retries.Load() != 1 || app.previewLoading.Peek() || app.previewError.Peek() == "" {
		t.Fatal("expected one fallback then a retry prompt")
	}
}
