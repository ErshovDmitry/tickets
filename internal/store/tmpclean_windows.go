//go:build windows

package store

import (
	"errors"

	"golang.org/x/sys/windows"
)

// WHY: a wait on the process handle needs SYNCHRONIZE and nothing else, so the
// probe never asks for a right it does not use; a handle the process DACL
// refuses fails with ERROR_ACCESS_DENIED and leaves the pid unprovable.
const tmpLivenessAccess = windows.SYNCHRONIZE

// WHY: an OpenProcess failure still answers the liveness question, because
// ERROR_INVALID_PARAMETER is the platform saying no process carries this pid.
// Every other failure, ACCESS_DENIED included, is a probe the platform refused,
// and the caller falls back to the file's age.
func creatorStateFromOpenError(err error) creatorState {
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return creatorGone
	}
	return creatorUnknown
}

// WHY: os.FindProcess plus the zero signal cannot tell a finished process from a
// running one on Windows (the signal answers EWINDOWS), and a process object held
// by a foreign handle keeps OpenProcess succeeding after exit. A handle opened
// with SYNCHRONIZE is signalled exactly when the process has terminated, so the
// wait answers the liveness question even while the object outlives its process.
func platformTmpCreatorState(pid int) creatorState {
	h, err := windows.OpenProcess(tmpLivenessAccess, false, uint32(pid))
	if err != nil {
		return creatorStateFromOpenError(err)
	}
	defer func() { _ = windows.CloseHandle(h) }()

	event, err := windows.WaitForSingleObject(h, 0)
	if err != nil {
		return creatorUnknown
	}
	if event == windows.WAIT_OBJECT_0 {
		return creatorGone
	}
	return creatorAlive
}
