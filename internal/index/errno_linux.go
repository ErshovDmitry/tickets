//go:build linux

package index

import "golang.org/x/sys/unix"

const errNoAttr = unix.ENODATA
