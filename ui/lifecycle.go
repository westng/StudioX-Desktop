package ui

import (
	"context"
	_ "embed"
	"errors"
	"runtime"
	"time"

	"github.com/egoist/mygo"
)

//go:embed tray.png
var trayIcon []byte

func installTray(show func()) *mygo.Tray {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示 " + AppDisplayName, Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID: "studiox-main", Icon: trayIcon, IconIsTemplate: true, ToolTip: AppDisplayName,
	})
	if err != nil {
		return nil
	}
	if runtime.GOOS == "windows" {
		tray.OnClick(show)
		tray.OnRightClick(func() {
			tray.SetMenu(menu)
			defer tray.SetMenu(nil)
			tray.PopUpMenu()
		})
	} else {
		tray.SetMenu(menu)
	}
	return tray
}

func (a *App) attachLifecycle(window *mygo.Window, show func()) {
	tray := installTray(show)
	stopMonitoring := a.monitorNetwork(window)
	shutdowner, hasShutdown := a.service.(interface{ Shutdown(context.Context) error })
	shutdown := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return shutdowner.Shutdown(ctx)
	}
	// Only the second quit, after a successful drain, may close the window.
	// Keep it available even if quitting from the tray fails.
	complete := false
	mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
		if complete || !hasShutdown || event.SessionEnding {
			if !complete && hasShutdown {
				_ = shutdown()
			}
			complete = true
			return
		}
		event.PreventDefault()
		if a.recovery.quitting {
			return
		}
		a.recovery.quitting = true
		go func() {
			err := shutdown()
			window.Update(func() {
				if err == nil {
					complete = true
					mygo.App.Quit()
					return
				}
				a.recovery.quitting = false
				show()
				message := "挂载尚未安全卸载，请稍后重试退出。"
				if errors.Is(err, ErrMountBusy) {
					message = "工作区仍在使用，请关闭占用素材后重试退出。"
				}
				a.globalError.Set(message)
				a.loginError.Set(message)
				if a.signedIn.Peek() {
					a.refreshRuntimeOverview()
					a.resumeNetworkRefresh()
				}
			})
		}()
	})
	window.OnClose(func(event *mygo.CloseEvent) {
		if complete {
			return
		}
		event.PreventDefault()
		if tray != nil {
			window.Hide()
		} else {
			mygo.App.Quit()
		}
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.recovery.quitting = true
		stopMonitoring()
		if tray != nil {
			tray.Destroy()
		}
	})
}
