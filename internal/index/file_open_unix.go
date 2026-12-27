//go:build unix

package index

import (
	"os"
	"syscall"
)

// WHY: O_NOFOLLOW refuses a symlink swapped in after Lstat and O_NONBLOCK
// keeps a swapped-in FIFO from blocking the open; SameFile after open confirms
// the handle is the regular file that Lstat saw.
func openIndexFile(path string) (*os.File, error) {
	// #nosec G304 -- WHY: path is <dir>/.ticket-index.gob guarded by Lstat, no-follow open and SameFile.
	return os.OpenFile(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}

func renameIndex(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}
