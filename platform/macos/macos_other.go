//go:build !darwin

package macos

import (
	"context"
	"github.com/westng/StudioX-Desktop/platform/ports"
)

type FileSystem struct{}

func (FileSystem) Mount(context.Context, string, []ports.File) (ports.Mount, error) {
	return nil, ports.ErrUnavailable
}
