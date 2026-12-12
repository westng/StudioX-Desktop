//go:build windows

package windows

import (
	"runtime"
	"syscall"
	"unsafe"

	syswindows "golang.org/x/sys/windows"
)

const (
	moveFileReplaceExisting = 0x1
	moveFileWriteThrough    = 0x8
)

var moveFileExW = syswindows.NewLazySystemDLL("kernel32.dll").NewProc("MoveFileExW")

func replaceWindowsFile(source, destination string) error {
	if err := moveFileExW.Find(); err != nil {
		return err
	}
	sourcePath, err := syscall.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	destinationPath, err := syscall.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	result, _, callErr := moveFileExW.Call(
		uintptr(unsafe.Pointer(sourcePath)),
		uintptr(unsafe.Pointer(destinationPath)),
		moveFileReplaceExisting|moveFileWriteThrough,
	)
	runtime.KeepAlive(sourcePath)
	runtime.KeepAlive(destinationPath)
	if result == 0 {
		return callErr
	}
	return nil
}
