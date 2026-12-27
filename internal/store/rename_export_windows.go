//go:build windows

package store

// WHY: the index rename in 04d must go through the existing Windows retry
// policy in renameWithRetry instead of duplicating or bypassing it.
func RenameWithRetry(oldpath, newpath string) error {
	return renameWithRetry(oldpath, newpath)
}
