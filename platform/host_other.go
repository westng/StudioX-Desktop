//go:build !windows && !darwin

package platform

import (
	"context"
	"github.com/westng/StudioX-Desktop/platform/ports"
)

type unavailableCredentialStore struct{}

func (unavailableCredentialStore) Ready() bool { return false }
func (unavailableCredentialStore) Load(context.Context, string) ([]byte, error) {
	return nil, ports.ErrUnavailable
}
func (unavailableCredentialStore) Save(context.Context, string, []byte) error {
	return ports.ErrUnavailable
}
func (unavailableCredentialStore) Delete(context.Context, string) error {
	return ports.ErrUnavailable
}

func HostCredentialStore() ports.CredentialStore { return unavailableCredentialStore{} }

func HostFileSystem() ports.ReadOnlyFileSystem { return ports.UnavailableFileSystem{} }
