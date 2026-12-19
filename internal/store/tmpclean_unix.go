//go:build !windows

package store

import (
	"errors"
	"os"
	"syscall"
)

// WHY: os.FindProcess never fails on unix and the zero signal decides: kill(pid, 0)
// delivers nothing and answers ESRCH only when the process is gone, which os maps
// to os.ErrProcessDone, while EPERM (another user's process) proves it exists.
// Anything but ErrProcessDone is alive, never gone.
func platformTmpCreatorState(pid int) creatorState {
	p, err := os.FindProcess(pid)
	if err != nil {
		return creatorUnknown
	}
	defer func() { _ = p.Release() }()
	if errors.Is(p.Signal(syscall.Signal(0)), os.ErrProcessDone) {
		return creatorGone
	}
	return creatorAlive
}
