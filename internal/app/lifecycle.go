package app

import (
	"context"
	"errors"
	"sync"
)

// Component is an application-owned resource. Start is called once and Stop is
// called in reverse registration order during shutdown.
type Component interface {
	Start(context.Context) error
	Stop(context.Context) error
}

type Lifecycle struct {
	mu         sync.Mutex
	components []Component
	started    bool
	stopped    bool
}

func (l *Lifecycle) Add(component Component) error {
	if component == nil {
		return errors.New("nil app component")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.started {
		return errors.New("cannot add component after lifecycle start")
	}
	if l.stopped {
		return errors.New("cannot add component after lifecycle stop")
	}
	l.components = append(l.components, component)
	return nil
}

func (l *Lifecycle) Start(ctx context.Context) error {
	l.mu.Lock()
	if l.started {
		l.mu.Unlock()
		return errors.New("lifecycle already started")
	}
	if l.stopped {
		l.mu.Unlock()
		return errors.New("lifecycle already stopped")
	}
	components := append([]Component(nil), l.components...)
	l.started = true
	l.mu.Unlock()

	started := 0
	for _, component := range components {
		if err := component.Start(ctx); err != nil {
			stopCtx := context.Background()
			if ctx != nil {
				stopCtx = ctx
			}
			for i := started - 1; i >= 0; i-- {
				_ = components[i].Stop(stopCtx)
			}
			return err
		}
		started++
	}
	return nil
}

func (l *Lifecycle) Stop(ctx context.Context) error {
	l.mu.Lock()
	if l.stopped {
		l.mu.Unlock()
		return nil
	}
	components := append([]Component(nil), l.components...)
	l.stopped = true
	l.mu.Unlock()

	var combined error
	for i := len(components) - 1; i >= 0; i-- {
		if err := components[i].Stop(ctx); err != nil {
			combined = errors.Join(combined, err)
		}
	}
	return combined
}
