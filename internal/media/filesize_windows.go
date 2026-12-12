//go:build windows

package media

import (
	"syscall"
	"unsafe"
)

const (
	fileReadAttributes = 0x0080
	fileShareAll       = syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE | syscall.FILE_SHARE_DELETE
)

var (
	fsKernel32      = syscall.NewLazyDLL("kernel32.dll")
	procGetFileSize = fsKernel32.NewProc("GetFileSizeEx")
)

// liveFileSize reads the true physical file size via GetFileSizeEx so open NTFS
// recording files report current written bytes instead of a stale 0 B entry.
func liveFileSize(path string) (int64, bool) {
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, false
	}
	h, err := syscall.CreateFile(ptr, fileReadAttributes, fileShareAll, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return 0, false
	}
	defer func() { _ = syscall.CloseHandle(h) }()

	var size int64
	r1, _, _ := procGetFileSize.Call(uintptr(h), uintptr(unsafe.Pointer(&size)))
	if r1 == 0 {
		return 0, false
	}
	return size, true
}
