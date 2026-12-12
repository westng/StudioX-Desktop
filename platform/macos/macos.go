//go:build darwin

// Package macos contains the Keychain and FSKit/macFUSE adapters. The actual
// extension is intentionally a narrow platform boundary and is selected only
// after the P0 FSKit versus macFUSE decision.
package macos

import (
	"context"
	"github.com/westng/StudioX-Desktop/platform/ports"
)

type FileSystem struct{}

func (FileSystem) Mount(context.Context, string, []ports.File) (ports.Mount, error) {
	return nil, ports.ErrUnavailable
}
