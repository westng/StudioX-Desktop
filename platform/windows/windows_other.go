//go:build !windows

package windows

import (
	"context"
	"github.com/westng/StudioX-Desktop/platform/ports"
)

// The non-Windows build keeps command and contract tests portable. It never
// pretends to provide a WinFsp mount on a developer workstation.
type CredentialStore struct{}

func (CredentialStore) Ready() bool { return false }

func (CredentialStore) Load(context.Context, string) ([]byte, error) {
	return nil, ports.ErrUnavailable
}
func (CredentialStore) Save(context.Context, string, []byte) error { return ports.ErrUnavailable }
func (CredentialStore) Delete(context.Context, string) error       { return ports.ErrUnavailable }

type FileSystem struct{}

func (FileSystem) Mount(context.Context, string, []ports.File) (ports.Mount, error) {
	return nil, ports.ErrUnavailable
}
