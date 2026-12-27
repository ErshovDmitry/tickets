//go:build unix

package index

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	indexTempPublic  os.FileMode = 0o644
	indexTempPrivate os.FileMode = 0o600
	aclAccessAttr                = "system.posix_acl_access"
	aclDefaultAttr               = "system.posix_acl_default"
)

var (
	rightsLstat    = os.Lstat
	rightsGetxattr = unix.Getxattr
)

func isNoAttr(err error) bool {
	return errors.Is(err, errNoAttr) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP)
}

// WHY: the index may only be readable by someone who can read every included
// source. Group bits are never granted: owner/GID/mode alone cannot prove
// access for every member of the index's group. Any POSIX ACL or unclear
// metadata falls back to 0600, which never widens MVP access.
func indexTempMode(dir string, sources []Source) os.FileMode {
	if len(sources) == 0 {
		return indexTempPrivate
	}
	for _, src := range sources {
		if !sourcePublic(dir, src) {
			return indexTempPrivate
		}
	}
	return indexTempPublic
}

func createIndexTemp(path, dir string, sources []Source) (*os.File, error) {
	mode := indexTempMode(dir, sources)
	// #nosec G304,G302 -- WHY: path is the store's validated index path and
	// mode is computed restrictively from the included sources; O_EXCL and
	// O_NOFOLLOW refuse pre-existing files and symlinks before any write.
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, mode)
}

func sourcePublic(dir string, src Source) bool {
	rel, err := filepath.Rel(dir, src.Path)
	if err != nil {
		return false
	}
	if filepath.IsAbs(rel) {
		return false
	}
	if escapesRoot(rel) {
		return false
	}
	info, err := rightsLstat(src.Path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o444 != 0o444 {
		return false
	}
	if !noPosixACL(src.Path) {
		return false
	}
	return dirsPublic(dir, filepath.Dir(rel))
}

func escapesRoot(rel string) bool {
	if rel == ".." {
		return true
	}
	return strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func dirsPublic(dir, relDir string) bool {
	if !dirPublic(dir) {
		return false
	}
	if relDir == "." {
		return true
	}
	cur := dir
	for _, part := range strings.Split(relDir, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		if !dirPublic(cur) {
			return false
		}
	}
	return true
}

func dirPublic(path string) bool {
	info, err := rightsLstat(path)
	if err != nil {
		return false
	}
	if !info.IsDir() || info.Mode().Perm()&0o111 != 0o111 {
		return false
	}
	return noPosixACL(path)
}

func noPosixACL(path string) bool {
	for _, attr := range []string{aclAccessAttr, aclDefaultAttr} {
		_, err := rightsGetxattr(path, attr, nil)
		if err == nil || !isNoAttr(err) {
			return false
		}
	}
	return true
}
