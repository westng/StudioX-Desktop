package ports

import (
	"context"
	"sync"
)

// MountActivity belongs to one volume. The mount owner serializes drain,
// resume and cache maintenance. File opens and closes run on driver threads.
type MountActivity struct {
	mu       sync.Mutex
	handles  int
	draining bool
	idle     chan struct{}
}

func (a *MountActivity) Open() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.draining {
		return false
	}
	if a.handles == 0 {
		a.idle = make(chan struct{})
	}
	a.handles++
	return true
}

func (a *MountActivity) Release() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.handles--
	if a.handles == 0 {
		close(a.idle)
		a.idle = nil
	}
}

func (a *MountActivity) Count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.handles
}

// BeginDrain closes admission and returns a channel closed by the last
// handle. A nil channel means the volume is already idle.
func (a *MountActivity) BeginDrain() <-chan struct{} {
	a.mu.Lock()
	a.draining = true
	defer a.mu.Unlock()
	return a.idle
}

// A revoked volume stays drained even on timeout. A cancelled normal quit
// calls Resume to let the editor open files again.
func (a *MountActivity) Drain(ctx context.Context) bool {
	idle := a.BeginDrain()
	if idle == nil {
		return true
	}
	select {
	case <-idle:
		return true
	case <-ctx.Done():
		return false
	}
}

func (a *MountActivity) Resume() {
	a.mu.Lock()
	a.draining = false
	a.mu.Unlock()
}

// WhileIdle holds the admission lock through cache deletion, so a new reader
// waits until maintenance completes instead of racing the empty check.
func (a *MountActivity) WhileIdle(fn func()) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.handles != 0 || a.draining {
		return false
	}
	fn()
	return true
}
