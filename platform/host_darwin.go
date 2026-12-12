//go:build darwin

package platform

import (
	"github.com/westng/StudioX-Desktop/platform/macos"
	"github.com/westng/StudioX-Desktop/platform/ports"
)

func HostCredentialStore() ports.CredentialStore { return macos.CredentialStore{} }

func HostFileSystem() ports.ReadOnlyFileSystem { return macos.FileSystem{} }
