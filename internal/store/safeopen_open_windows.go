//go:build windows

package store

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// WHY: opens with FILE_SHARE_DELETE so a concurrent store.SetStatus
// (remove old) does not fail with ERROR_SHARING_VIOLATION while watch
// is reading — Go's os.Open shares only READ|WRITE and blocks the
// delete. READ|WRITE sharing stays for other readers/writers; the
// FILE_FLAG_OPEN_REPARSE_POINT flag opens a link itself instead of
// following it, keeping the Lstat precheck and the opened-handle
// SameFile guard in openValidated as TOCTOU containment.
func openNoFollowBlock(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, &os.PathError{Op: "open", Path: path, Err: errors.New("invalid handle")}
	}
	return f, nil
}
