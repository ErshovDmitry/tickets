//go:build windows

package store

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func TestCreatorStateFromOpenError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want creatorState
	}{
		{"absent pid", windows.ERROR_INVALID_PARAMETER, creatorGone},
		{"denied pid", windows.ERROR_ACCESS_DENIED, creatorUnknown},
		{"other failure", errors.New("synthetic-open-boom"), creatorUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := creatorStateFromOpenError(tc.err); got != tc.want {
				t.Fatalf("creatorStateFromOpenError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestTmpCreatorState_OwnProcessIsAlive(t *testing.T) {
	if got := tmpCreatorState(os.Getpid()); got != creatorAlive {
		t.Fatalf("tmpCreatorState(self) = %v, want alive", got)
	}
}
