//go:build windows

package index

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"

	"ticket/internal/store"
)

// WHY: FILE_FLAG_OPEN_REPARSE_POINT opens the link itself instead of following
// a reparse point, so Lstat and SameFile see the same non-regular entry.
func openIndexFile(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	if f == nil {
		_ = windows.CloseHandle(h)
		return nil, errors.New("index file: invalid handle")
	}
	return f, nil
}

func renameIndex(oldpath, newpath string) error {
	return store.RenameWithRetry(oldpath, newpath)
}
