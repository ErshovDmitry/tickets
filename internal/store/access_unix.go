//go:build !windows

package store

import "golang.org/x/sys/unix"

// WHY: AT_EACCESS answers for the effective UID/GID of the running command; plain faccessat answers for the real IDs and would call a source readable for a user who cannot read it.
func platformAccessCheck(path string) (bool, error) {
	if err := unix.Faccessat(unix.AT_FDCWD, path, unix.R_OK, unix.AT_EACCESS); err != nil {
		return false, err
	}
	return true, nil
}
