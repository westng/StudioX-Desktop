//go:build windows

package platform

import (
	"github.com/westng/StudioX-Desktop/platform/ports"
	"github.com/westng/StudioX-Desktop/platform/windows"
)

func HostCredentialStore() ports.CredentialStore { return windows.CredentialStore{} }

func HostFileSystem() ports.ReadOnlyFileSystem { return windows.FileSystem{} }
