package windows

import (
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/westng/StudioX-Desktop/platform/ports"
)

func TestReadOnlyTreeRejectsUnsafeWindowsPaths(t *testing.T) {
	invalidPaths := []string{
		"",
		"/absolute.mov",
		`\absolute.mov`,
		"../outside.mov",
		"folder/../../outside.mov",
		"folder/file:stream.mov",
		"folder/file?.mov",
		"folder/CON.mov",
		"folder/LPT2.txt",
		"folder/name.",
		"folder/name ",
		"folder//name.mov",
		"folder/name.mov/",
	}
	for _, relativePath := range invalidPaths {
		t.Run(strings.ReplaceAll(relativePath, "/", "_"), func(t *testing.T) {
			if _, err := newReadOnlyTree([]ports.File{{Path: relativePath, ReadAt: testReadAt("data")}}, context.Background()); err == nil {
				t.Fatalf("unsafe path %q was accepted", relativePath)
			}
		})
	}
}

func TestReadOnlyTreeRejectsCaseAndFileDirectoryConflicts(t *testing.T) {
	tests := []struct {
		name  string
		files []ports.File
	}{
		{
			name:  "case-insensitive file collision",
			files: []ports.File{{Path: "Folder/Clip.mov", ReadAt: testReadAt("a")}, {Path: "folder/clip.mov", ReadAt: testReadAt("b")}},
		},
		{
			name:  "directory case collision",
			files: []ports.File{{Path: "Folder/Clip.mov", ReadAt: testReadAt("a")}, {Path: "folder/Other.mov", ReadAt: testReadAt("b")}},
		},
		{
			name:  "file used as directory",
			files: []ports.File{{Path: "Folder", ReadAt: testReadAt("a")}, {Path: "Folder/Clip.mov", ReadAt: testReadAt("b")}},
		},
		{
			name:  "directory used as file",
			files: []ports.File{{Path: "Folder/Clip.mov", ReadAt: testReadAt("a")}, {Path: "Folder", ReadAt: testReadAt("b")}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := newReadOnlyTree(test.files, context.Background()); err == nil {
				t.Fatal("conflicting tree was accepted")
			}
		})
	}
}

func TestReadOnlyTreeReadsFilesAndEnumeratesDirectories(t *testing.T) {
	tree, err := newReadOnlyTree([]ports.File{
		{Path: "Media/second.mov", SizeBytes: 6, ReadAt: testReadAt("second")},
		{Path: "Media/first.mov", SizeBytes: 5, ReadAt: testReadAt("first")},
	}, context.Background())
	if err != nil {
		t.Fatal(err)
	}
	file, err := tree.openFile(`\media\FIRST.MOV`, os.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 8)
	n, err := file.ReadAt(buffer, 2)
	if !errors.Is(err, io.EOF) || n != 3 || string(buffer[:n]) != "rst" {
		t.Fatalf("unexpected range read %q, %d, %v", buffer[:n], n, err)
	}
	info, err := file.Stat()
	if err != nil || info.Size() != 5 || info.IsDir() || info.Mode().Perm()&0o222 != 0 {
		t.Fatalf("file metadata is not read-only: %+v, %v", info, err)
	}
	if _, err := file.Write([]byte("x")); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("Write returned %v", err)
	}
	if _, err := file.WriteAt([]byte("x"), 0); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("WriteAt returned %v", err)
	}
	if err := file.Truncate(0); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("Truncate returned %v", err)
	}

	directory, err := tree.openFile(`\MEDIA`, os.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	children, err := directory.Readdir(-1)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{children[0].Name(), children[1].Name()}
	if !reflect.DeepEqual(names, []string{"first.mov", "second.mov"}) {
		t.Fatalf("directory entries were not stable: %v", names)
	}
	if err := tree.Remove(`\Media\first.mov`); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("Remove returned %v", err)
	}
	if err := tree.Rename(`\Media\first.mov`, `\Media\renamed.mov`); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("Rename returned %v", err)
	}
	if err := tree.Mkdir(`\Media\new`, 0o777); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("Mkdir returned %v", err)
	}
}

func TestReadOnlyTreeRejectsWriteOpenFlags(t *testing.T) {
	tree, err := newReadOnlyTree([]ports.File{{Path: "clip.mov", SizeBytes: 1, ReadAt: testReadAt("x")}}, context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []int{os.O_WRONLY, os.O_RDWR, os.O_CREATE, os.O_TRUNC, os.O_APPEND, os.O_CREATE | os.O_WRONLY} {
		if _, err := tree.openFile("clip.mov", flag); !errors.Is(err, os.ErrPermission) {
			t.Errorf("open flags %d returned %v", flag, err)
		}
	}
	if _, err := tree.openFile("clip.mov", os.O_RDONLY); err != nil {
		t.Fatalf("read-only open returned %v", err)
	}
}

func testReadAt(value string) func(context.Context, int64, []byte) (int, error) {
	return func(_ context.Context, offset int64, p []byte) (int, error) {
		if offset >= int64(len(value)) {
			return 0, io.EOF
		}
		return copy(p, value[offset:]), nil
	}
}

func TestOpenFileDrainWaitsForLastRead(t *testing.T) {
	started := make(chan struct{})
	finish := make(chan struct{})
	tree, err := newReadOnlyTree([]ports.File{{Path: "clip.mp4", SizeBytes: 1, ReadAt: func(ctx context.Context, offset int64, p []byte) (int, error) {
		close(started)
		select {
		case <-finish:
			return copy(p, "x"), nil
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}}}, t.Context())
	if err != nil {
		t.Fatal(err)
	}
	first, err := tree.openFile("clip.mp4", os.O_RDONLY)
	if err != nil {
		t.Fatal(err)
	}
	other, err := tree.openFile("clip.mp4", os.O_RDONLY)
	if err != nil || tree.activity.Count() != 2 {
		t.Fatal("concurrent opens were not tracked", err)
	}
	_ = other.Close()
	_ = other.Close()
	if tree.activity.Count() != 1 {
		t.Fatal("duplicate close released another handle")
	}
	readDone := make(chan error, 1)
	go func() { _, readErr := first.ReadAt(make([]byte, 1), 0); readDone <- readErr }()
	<-started
	idle := tree.activity.BeginDrain()
	if _, err := tree.openFile("clip.mp4", os.O_RDONLY); !errors.Is(err, os.ErrClosed) {
		t.Fatal("drain admitted a new file")
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- first.Close() }()
	until := time.Now().Add(time.Second)
	for !first.closed.Load() && time.Now().Before(until) {
		runtime.Gosched()
	}
	if !first.closed.Load() || tree.activity.Count() != 1 {
		t.Fatal("handle released while read pending")
	}
	close(finish)
	if err := <-readDone; err != nil {
		t.Fatal(err)
	}
	if err := <-closeDone; err != nil {
		t.Fatal(err)
	}
	select {
	case <-idle:
	case <-time.After(time.Second):
		t.Fatal("drain missed final close")
	}
	if tree.activity.Count() != 0 {
		t.Fatal("last handle was not released")
	}
}
