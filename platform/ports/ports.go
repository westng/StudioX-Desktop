// Package ports contains the narrow operating-system ports used by the shared
// StudioX application core. Implementations live under platform/windows and
// platform/macos so the core never imports OS-specific APIs.
package ports

import (
	"context"
	"errors"
	"io"
	"time"
)

var ErrUnavailable = errors.New("studiox platform capability is unavailable")
var ErrDriveOccupied = errors.New("mount drive is already in use")

// CredentialStore stores opaque account material in the current user's secure
// credential vault. Implementations must never write tokens to plain files.
// Load returns a caller-owned slice. Save must finish consuming the supplied
// bytes before returning and must not retain the caller's slice.
type CredentialStore interface {
	Load(ctx context.Context, accountID string) ([]byte, error)
	Save(ctx context.Context, accountID string, secret []byte) error
	Delete(ctx context.Context, accountID string) error
}

// ReadOnlyFileSystem is the OS-facing port for the shared authorized reader.
// Paths are already validated relative paths from the current catalog.
type ReadOnlyFileSystem interface {
	Mount(ctx context.Context, mountPoint string, files []File) (Mount, error)
}

type UnavailableFileSystem struct{}

func (UnavailableFileSystem) Mount(context.Context, string, []File) (Mount, error) {
	return nil, ErrUnavailable
}

type File struct {
	Path      string
	SizeBytes int64
	ReadAt    func(ctx context.Context, offset int64, p []byte) (int, error)
}

type Mount interface {
	Activity() *MountActivity
	MountPoint() string
	Close(ctx context.Context) error
}

// UnavailableMount lets the application report a deterministic capability
// error before a platform extension or driver has been installed.
type UnavailableMount struct{ activity MountActivity }

func (m *UnavailableMount) Activity() *MountActivity  { return &m.activity }
func (*UnavailableMount) MountPoint() string          { return "" }
func (*UnavailableMount) Close(context.Context) error { return nil }

// ValidateReadArgs is shared by platform callbacks before delegating to the
// media engine.
func ValidateReadArgs(offset int64, p []byte, size int64) error {
	if offset < 0 || size < 0 || offset > size {
		return errors.New("invalid read offset")
	}
	if int64(len(p)) > size-offset {
		return errors.New("read exceeds authorized file size")
	}
	return nil
}

// ReadAllAt is a small helper for platform test adapters and smoke checks.
func ReadAllAt(ctx context.Context, readAt func(context.Context, int64, []byte) (int, error), size int64) ([]byte, error) {
	if size < 0 {
		return nil, errors.New("negative file size")
	}
	data := make([]byte, size)
	offset := int64(0)
	for offset < size {
		n, err := readAt(ctx, offset, data[offset:])
		offset += int64(n)
		if err != nil {
			if errors.Is(err, io.EOF) && offset == size {
				break
			}
			return nil, err
		}
		if n == 0 {
			return nil, io.ErrNoProgress
		}
	}
	return data, nil
}

// LeaseDeadline reports a timeout suitable for platform unmount coordination.
func LeaseDeadline(timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return context.WithTimeout(context.Background(), timeout)
}
