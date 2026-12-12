//go:build !darwin

package macos

import "github.com/westng/StudioX-Desktop/platform/ports"

func newSystemKeychain() (credentialBackend, error) {
	return nil, ports.ErrUnavailable
}
