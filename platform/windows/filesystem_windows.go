//go:build windows

package windows

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/westng/StudioX-Desktop/platform/ports"
	"github.com/winfsp/go-winfsp"
	"github.com/winfsp/go-winfsp/gofs"
	syswindows "golang.org/x/sys/windows"
)

const unmountTimeout = 10 * time.Second

var errInvalidMountPoint = errors.New("mount point must be a drive letter")

var _ ports.ReadOnlyFileSystem = FileSystem{}

type winFSPTreeAdapter struct {
	tree *readOnlyTree
}

var _ gofs.FileSystem = (*winFSPTreeAdapter)(nil)

func (a *winFSPTreeAdapter) OpenFile(name string, flag int, _ os.FileMode) (gofs.File, error) {
	return a.tree.openFile(name, flag)
}

func (a *winFSPTreeAdapter) Mkdir(string, os.FileMode) error { return os.ErrPermission }
func (a *winFSPTreeAdapter) Remove(string) error             { return os.ErrPermission }
func (a *winFSPTreeAdapter) Rename(string, string) error     { return os.ErrPermission }

func (a *winFSPTreeAdapter) Stat(name string) (os.FileInfo, error) {
	node, err := a.tree.lookup(name)
	if err != nil {
		return nil, err
	}
	name = node.name
	size := int64(0)
	if node.file != nil {
		size = node.file.SizeBytes
	}
	return readOnlyInfo{name: name, size: size, directory: node.directory}, nil
}

// winFSPGofsBehavior captures the optional callbacks that gofs provides for
// its standard file system implementation. Keeping them in one embedded
// interface lets the read-only wrapper override mutating callbacks while
// retaining gofs' directory buffering, metadata, and read implementations.
type winFSPGofsBehavior interface {
	winfsp.BehaviourBase
	winfsp.BehaviourGetSecurityByName
	winfsp.BehaviourCreate
	winfsp.BehaviourOverwrite
	winfsp.BehaviourCleanup
	winfsp.BehaviourRead
	winfsp.BehaviourWrite
	winfsp.BehaviourFlush
	winfsp.BehaviourGetFileInfo
	winfsp.BehaviourSetBasicInfo
	winfsp.BehaviourSetFileSize
	winfsp.BehaviourCanDelete
	winfsp.BehaviourRename
	winfsp.BehaviourGetSecurity
	winfsp.BehaviourGetVolumeInfo
	winfsp.BehaviourSetVolumeLabel
	winfsp.BehaviourReadDirectory
	winfsp.BehaviourDefaultOptions
}

type winFSPReadOnlyBehavior struct {
	winFSPGofsBehavior
}

var _ winfsp.BehaviourBase = (*winFSPReadOnlyBehavior)(nil)
var _ winfsp.BehaviourCanDelete = (*winFSPReadOnlyBehavior)(nil)
var _ winfsp.BehaviourSetSecurity = (*winFSPReadOnlyBehavior)(nil)
var _ winfsp.BehaviourSetVolumeLabel = (*winFSPReadOnlyBehavior)(nil)

func (*winFSPReadOnlyBehavior) CanDelete(*winfsp.FileSystemRef, uintptr, string) error {
	return syswindows.STATUS_ACCESS_DENIED
}

func (b *winFSPReadOnlyBehavior) Open(
	ref *winfsp.FileSystemRef,
	name string,
	createOptions, grantedAccess uint32,
	info *winfsp.FSP_FSCTL_FILE_INFO,
) (uintptr, error) {
	disposition := (createOptions >> 24) & 0xff
	if disposition != syswindows.FILE_OPEN ||
		createOptions&syswindows.FILE_DELETE_ON_CLOSE != 0 ||
		grantedAccess&readOnlyDeniedAccess != 0 {
		return 0, syswindows.STATUS_ACCESS_DENIED
	}
	return b.winFSPGofsBehavior.Open(ref, name, createOptions, grantedAccess, info)
}

func (*winFSPReadOnlyBehavior) Create(
	*winfsp.FileSystemRef,
	string,
	uint32, uint32, uint32,
	*syswindows.SECURITY_DESCRIPTOR,
	uint64,
	*winfsp.FSP_FSCTL_FILE_INFO,
) (uintptr, error) {
	return 0, syswindows.STATUS_ACCESS_DENIED
}

func (*winFSPReadOnlyBehavior) Overwrite(
	*winfsp.FileSystemRef,
	uintptr,
	uint32,
	bool,
	uint64,
	*winfsp.FSP_FSCTL_FILE_INFO,
) error {
	return syswindows.STATUS_ACCESS_DENIED
}

func (*winFSPReadOnlyBehavior) Write(
	*winfsp.FileSystemRef,
	uintptr,
	[]byte,
	uint64,
	bool,
	bool,
	*winfsp.FSP_FSCTL_FILE_INFO,
) (int, error) {
	return 0, syswindows.STATUS_ACCESS_DENIED
}

func (*winFSPReadOnlyBehavior) SetBasicInfo(
	*winfsp.FileSystemRef,
	uintptr,
	winfsp.SetBasicInfoFlags,
	uint32,
	uint64, uint64, uint64, uint64,
	*winfsp.FSP_FSCTL_FILE_INFO,
) error {
	return syswindows.STATUS_ACCESS_DENIED
}

func (*winFSPReadOnlyBehavior) SetFileSize(
	*winfsp.FileSystemRef,
	uintptr,
	uint64,
	bool,
	*winfsp.FSP_FSCTL_FILE_INFO,
) error {
	return syswindows.STATUS_ACCESS_DENIED
}

func (*winFSPReadOnlyBehavior) SetSecurity(
	*winfsp.FileSystemRef,
	uintptr,
	syswindows.SECURITY_INFORMATION,
	*syswindows.SECURITY_DESCRIPTOR,
) error {
	return syswindows.STATUS_ACCESS_DENIED
}

func (*winFSPReadOnlyBehavior) Rename(
	*winfsp.FileSystemRef,
	uintptr,
	string,
	string,
	bool,
) error {
	return syswindows.STATUS_ACCESS_DENIED
}

func (*winFSPReadOnlyBehavior) Cleanup(
	*winfsp.FileSystemRef,
	uintptr,
	string,
	uint32,
) {
	// Cleanup has no return value. Never forward delete-on-close flags because
	// gofs' standard handler removes the file during this callback.
}

func (*winFSPReadOnlyBehavior) SetVolumeLabel(
	*winfsp.FileSystemRef,
	string,
	*winfsp.FSP_FSCTL_VOLUME_INFO,
) error {
	return syswindows.STATUS_ACCESS_DENIED
}

type winFSPMount struct {
	native     *winfsp.FileSystem
	activity   *ports.MountActivity
	mountPoint string
	cancel     context.CancelFunc
	done       chan struct{}
	once       sync.Once
}

func (m *winFSPMount) Activity() *ports.MountActivity { return m.activity }

func (m *winFSPMount) MountPoint() string { return m.mountPoint }

func (m *winFSPMount) Close(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(ctx, unmountTimeout)
	defer cancel()
	if !m.activity.Drain(ctx) {
		return ctx.Err()
	}
	m.once.Do(func() {
		m.cancel()
		go func() {
			m.native.Unmount()
			close(m.done)
		}()
	})
	select {
	case <-m.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func mountReadOnly(ctx context.Context, mountPoint string, files []ports.File) (ports.Mount, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validDriveMountPoint(mountPoint) {
		return nil, errInvalidMountPoint
	}
	drives, err := syswindows.GetLogicalDrives()
	if err != nil {
		return nil, errors.New("could not check drive availability")
	}
	if driveOccupied(mountPoint, drives) {
		return nil, ports.ErrDriveOccupied
	}
	treeContext, cancel := context.WithCancel(context.Background())
	tree, err := newReadOnlyTree(files, treeContext)
	if err != nil {
		cancel()
		return nil, err
	}
	baseBehavior, err := gofs.NewOptions(
		&winFSPTreeAdapter{tree: tree},
		gofs.WithCaseInsensitive(true),
		gofs.WithAttribReadOnlyTransMode(gofs.AttribReadOnlyAlways),
	)
	if err != nil {
		cancel()
		return nil, errors.New("could not configure read-only WinFsp adapter")
	}
	innerBehavior, ok := baseBehavior.(winFSPGofsBehavior)
	if !ok {
		cancel()
		return nil, errors.New("could not configure read-only WinFsp callbacks")
	}
	behavior := &winFSPReadOnlyBehavior{winFSPGofsBehavior: innerBehavior}
	native, err := winfsp.Mount(
		behavior,
		mountPoint,
		winfsp.CaseSensitive(false),
		winfsp.CasePreserveNames(true),
		winfsp.FileSystemName("StudioX"),
	)
	if err != nil {
		cancel()
		return nil, errors.New("could not mount the StudioX WinFsp volume")
	}
	mount := &winFSPMount{native: native, activity: &tree.activity, mountPoint: strings.ToUpper(mountPoint), cancel: cancel, done: make(chan struct{})}
	// Return ownership even after cancellation so the service can revoke
	// the catalog and coordinate the driver teardown, including retries.
	return mount, ctx.Err()
}

func driveOccupied(mountPoint string, drives uint32) bool {
	letter := strings.ToUpper(mountPoint)[0]
	return drives&(1<<(letter-'A')) != 0
}

func validDriveMountPoint(value string) bool {
	if len(value) != 2 || value[1] != ':' {
		return false
	}
	letter := strings.ToUpper(value[:1])
	return letter[0] >= 'A' && letter[0] <= 'Z'
}

const readOnlyDeniedAccess = syswindows.FILE_WRITE_DATA |
	syswindows.FILE_APPEND_DATA |
	syswindows.FILE_WRITE_EA |
	syswindows.FILE_WRITE_ATTRIBUTES |
	syswindows.DELETE |
	syswindows.WRITE_DAC |
	syswindows.WRITE_OWNER |
	syswindows.GENERIC_WRITE |
	syswindows.GENERIC_ALL |
	syswindows.MAXIMUM_ALLOWED |
	0x00000040 // FILE_DELETE_CHILD
