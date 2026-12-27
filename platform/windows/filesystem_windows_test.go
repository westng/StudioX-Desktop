//go:build windows

package windows

import (
	"context"
	"testing"

	winfsp "github.com/winfsp/go-winfsp"
	"github.com/winfsp/go-winfsp/gofs"
	syswindows "golang.org/x/sys/windows"
)

func TestDriveOccupied(t *testing.T) {
	drives := uint32(1<<18 | 1<<25)
	if !driveOccupied("s:", drives) || !driveOccupied("Z:", drives) || driveOccupied("T:", drives) {
		t.Fatal("incorrect logical drive mapping")
	}
}

func TestValidDriveMountPoint(t *testing.T) {
	for _, value := range []string{"S:", "s:", "Z:"} {
		if !validDriveMountPoint(value) {
			t.Errorf("drive mount point %q was rejected", value)
		}
	}
	for _, value := range []string{"", "S", "S:\\", "SS:", "1:", "\\\\server\\share", "C:/"} {
		if validDriveMountPoint(value) {
			t.Errorf("invalid mount point %q was accepted", value)
		}
	}
}

func TestGofsBehaviorCanBeWrappedForReadOnlyMount(t *testing.T) {
	tree, err := newReadOnlyTree(nil, context.Background())
	if err != nil {
		t.Fatal(err)
	}
	base, err := gofs.NewOptions(
		&winFSPTreeAdapter{tree: tree},
		gofs.WithCaseInsensitive(true),
		gofs.WithAttribReadOnlyTransMode(gofs.AttribReadOnlyAlways),
	)
	if err != nil {
		t.Fatal(err)
	}
	inner, ok := base.(winFSPGofsBehavior)
	if !ok {
		t.Fatal("gofs behavior does not satisfy the callbacks used by the wrapper")
	}
	_ = &winFSPReadOnlyBehavior{winFSPGofsBehavior: inner}
}

func TestReadOnlyBehaviorRejectsDeleteAndVolumeLabelChanges(t *testing.T) {
	behavior := &winFSPReadOnlyBehavior{}
	if err := behavior.CanDelete(nil, 0, "clip.mov"); err != syswindows.STATUS_ACCESS_DENIED {
		t.Fatalf("CanDelete returned %v", err)
	}
	if err := behavior.SetVolumeLabel(nil, "changed", &winfsp.FSP_FSCTL_VOLUME_INFO{}); err != syswindows.STATUS_ACCESS_DENIED {
		t.Fatalf("SetVolumeLabel returned %v", err)
	}
	if err := behavior.Rename(nil, 0, "clip.mov", "renamed.mov", false); err != syswindows.STATUS_ACCESS_DENIED {
		t.Fatalf("Rename returned %v", err)
	}
	if err := behavior.Overwrite(nil, 0, 0, false, 0, nil); err != syswindows.STATUS_ACCESS_DENIED {
		t.Fatalf("Overwrite returned %v", err)
	}
	if _, err := behavior.Write(nil, 0, []byte("x"), 0, false, false, nil); err != syswindows.STATUS_ACCESS_DENIED {
		t.Fatalf("Write returned %v", err)
	}
	if err := behavior.SetBasicInfo(nil, 0, winfsp.SetBasicInfoAttributes, 0, 0, 0, 0, 0, nil); err != syswindows.STATUS_ACCESS_DENIED {
		t.Fatalf("SetBasicInfo returned %v", err)
	}
	if err := behavior.SetFileSize(nil, 0, 0, false, nil); err != syswindows.STATUS_ACCESS_DENIED {
		t.Fatalf("SetFileSize returned %v", err)
	}
	if err := behavior.SetSecurity(nil, 0, 0, nil); err != syswindows.STATUS_ACCESS_DENIED {
		t.Fatalf("SetSecurity returned %v", err)
	}
	if _, err := behavior.Create(nil, "created.mov", 0, 0, 0, nil, 0, nil); err != syswindows.STATUS_ACCESS_DENIED {
		t.Fatalf("Create returned %v", err)
	}
	behavior.Cleanup(nil, 0, "clip.mov", winfsp.FspCleanupDelete)
}

func TestReadOnlyBehaviorRejectsMutatingOpenRequests(t *testing.T) {
	behavior := &winFSPReadOnlyBehavior{}
	readOpen := uint32(syswindows.FILE_OPEN << 24)
	requests := []struct {
		name    string
		options uint32
		access  uint32
	}{
		{name: "write data", options: readOpen, access: syswindows.FILE_WRITE_DATA},
		{name: "write attributes", options: readOpen, access: syswindows.FILE_WRITE_ATTRIBUTES},
		{name: "delete", options: readOpen, access: syswindows.DELETE},
		{name: "delete on close", options: readOpen | syswindows.FILE_DELETE_ON_CLOSE, access: syswindows.FILE_READ_DATA},
		{name: "create disposition", options: uint32(syswindows.FILE_OPEN_IF << 24), access: syswindows.FILE_READ_DATA},
	}
	for _, request := range requests {
		t.Run(request.name, func(t *testing.T) {
			if _, err := behavior.Open(nil, "clip.mov", request.options, request.access, nil); err != syswindows.STATUS_ACCESS_DENIED {
				t.Fatalf("Open returned %v", err)
			}
		})
	}
}
