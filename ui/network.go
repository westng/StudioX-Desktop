package ui

import (
	"fmt"
	"net"
	"slices"
	"time"

	"github.com/egoist/mygo"
)

// All recovery state is owned by the UI thread. A timer may already have
// posted when it is stopped, so its callback also checks the event number.
type networkRecovery struct {
	event        uint64
	timer        *time.Timer
	queued       bool
	retryAllowed bool
	offline      bool
	suspended    bool
	quitting     bool
}

func (r *networkRecovery) cancel() {
	r.event++
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
	r.queued = false
}

func (a *App) monitorNetwork(window *mygo.Window) func() {
	baseline := make(chan struct{}, 1)
	changed := func(status mygo.NetworkStatus) {
		// A native notification already accounts for this address change.
		select {
		case baseline <- struct{}{}:
		default:
		}
		a.networkChanged(status.Online)
	}
	offNetwork := mygo.Network.OnChanged(changed)
	offSuspend := mygo.Power.OnSuspend(func() {
		a.recovery.suspended = true
		a.networkChanged(false)
	})
	offResume := mygo.Power.OnResume(func() {
		a.recovery.suspended = false
		changed(mygo.Network.Status())
	})
	done := make(chan struct{})
	go watchAddresses(done, baseline, func() {
		window.Update(func() {
			if !a.recovery.suspended {
				a.networkChanged(mygo.Network.Status().Online)
			}
		})
	})
	return func() {
		offNetwork()
		offSuspend()
		offResume()
		close(done)
		a.recovery.cancel()
	}
}

// MyGo coalesces online-to-online changes with the same metering status.
// Compare only local unicast addresses, in memory, without probing a host.
func watchAddresses(done, baseline <-chan struct{}, changed func()) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	var previous []string
	for {
		if addresses, err := net.InterfaceAddrs(); err == nil {
			current := make([]string, 0, len(addresses))
			for _, address := range addresses {
				if network, ok := address.(*net.IPNet); ok && network.IP.IsGlobalUnicast() {
					current = append(current, network.String())
				}
			}
			slices.Sort(current)
			if previous != nil && !slices.Equal(previous, current) {
				changed()
			}
			previous = current
		}
		select {
		case <-done:
			return
		case <-baseline:
			previous = nil
		case <-ticker.C:
		}
	}
}

func (a *App) networkChanged(online bool) {
	r := &a.recovery
	r.cancel()
	r.offline = !online || r.suspended
	if provider, ok := a.service.(interface{ ResetNetwork() }); ok {
		provider.ResetNetwork()
	}
	if !a.ServiceAvailable() {
		return
	}
	if r.offline {
		a.serviceStatus.Set("网络已断开")
	} else {
		a.serviceStatus.Set("服务已接入")
	}
	if !a.signedIn.Peek() || a.signOutBusy.Peek() {
		return
	}
	r.retryAllowed = !r.offline
	message := "等待网络恢复后重新同步"
	if !r.offline {
		message = "网络变化，正在重新同步…"
		a.queueNetworkRefresh(time.Second)
	}
	a.catalogStatus.Set(message)
	a.suspendPreviews(message)
}

func (a *App) suspendPreviews(message string) {
	a.mediaRevision.Set(0)
	a.previewPlayer.Set(nil)
	a.previewBitmap.Set(nil)
	a.previewLoading.Set(false)
	if a.previewMaterial.Peek() != nil {
		a.previewError.Set(message)
	}
}

func (a *App) queueNetworkRefresh(delay time.Duration) {
	r := &a.recovery
	r.queued = true
	event := r.event
	r.timer = time.AfterFunc(delay, func() {
		a.postUI(func() {
			if event == r.event {
				r.timer = nil
				a.resumeNetworkRefresh()
			}
		})
	})
}

func (a *App) resumeNetworkRefresh() {
	r := &a.recovery
	if r.queued && r.timer == nil && !r.quitting && !a.signOutBusy.Peek() && !a.catalogBusy.Peek() {
		a.refreshAuthorizedCatalog()
	}
}

func (a *App) applyCatalogOutcome(result catalogOutcome) {
	if result.Sequence == 0 || !a.signedIn.Peek() || result.Sequence != a.catalogRequest.Peek() {
		return
	}
	a.catalogBusy.Set(false)
	a.refreshRuntimeOverview()
	if a.recovery.queued || a.recovery.offline {
		a.resumeNetworkRefresh()
		return
	}
	retry := a.recovery.retryAllowed && result.Transient && !a.signOutBusy.Peek()
	a.recovery.retryAllowed = false
	if retry {
		message := "连接暂时不可用，3 秒后重试"
		a.catalogStatus.Set(message)
		a.suspendPreviews(message)
		a.queueNetworkRefresh(3 * time.Second)
		return
	}
	if result.Error != "" {
		a.catalogStatus.Set(result.Error)
	} else {
		a.catalogStatus.Set(fmt.Sprintf("授权目录已更新，共 %d 项", result.Count))
	}
	if !result.Ready {
		a.serviceStatus.Set("授权目录不可用")
		a.suspendPreviews(result.Error)
		return
	}
	a.serviceStatus.Set("服务已连接")
	if a.mediaRevision.Peek() != 0 || a.signOutBusy.Peek() {
		return
	}
	a.mediaRevision.Set(result.Sequence)
	a.startMaterialPreview()
}
