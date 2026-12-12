//go:build windows

// Package windows contains the WinFsp and DPAPI adapters. The filesystem
// adapter requires the approved WinFsp runtime on the target Windows machine
// for a real mount.
package windows

import (
	"context"

	"github.com/westng/StudioX-Desktop/platform/ports"
)

type CredentialStore struct{}

func (CredentialStore) Ready() bool {
	store, err := newCredentialStore()
	return err == nil && store.Ready()
}

func (CredentialStore) Load(ctx context.Context, accountID string) ([]byte, error) {
	store, err := newCredentialStore()
	if err != nil {
		return nil, ports.ErrVaultOperation
	}
	return store.Load(ctx, accountID)
}

func (CredentialStore) Save(ctx context.Context, accountID string, secret []byte) error {
	store, err := newCredentialStore()
	if err != nil {
		return ports.ErrVaultOperation
	}
	return store.Save(ctx, accountID, secret)
}

func (CredentialStore) Delete(ctx context.Context, accountID string) error {
	store, err := newCredentialStore()
	if err != nil {
		return ports.ErrVaultOperation
	}
	return store.Delete(ctx, accountID)
}

type FileSystem struct{}

func (FileSystem) Mount(ctx context.Context, mountPoint string, files []ports.File) (ports.Mount, error) {
	return mountReadOnly(ctx, mountPoint, files)
}
