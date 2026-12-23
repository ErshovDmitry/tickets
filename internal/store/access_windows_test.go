//go:build windows

package store

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func writeWindowsTicket(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "T-0001-open.md")
	if err := os.WriteFile(path, []byte("body"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPlatformAccessCheck_ReadableFile(t *testing.T) {
	if !SourceReadable(writeWindowsTicket(t)) {
		t.Fatal("SourceReadable = false for a readable file, want true")
	}
}

func TestPlatformAccessCheck_DeniedRead(t *testing.T) {
	path := writeWindowsTicket(t)

	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		t.Skipf("cannot read the process token: %v", err)
	}
	defer token.Close()

	user, err := token.GetTokenUser()
	if err != nil {
		t.Skipf("cannot resolve the current user SID: %v", err)
	}
	sid := "*" + user.User.Sid.String()

	out, err := exec.Command("icacls", path, "/deny", sid+":(R)").CombinedOutput()
	if err != nil {
		t.Skipf("cannot create a deny ACE for the current user: %v: %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("icacls", path, "/remove:d", sid).Run() })

	if SourceReadable(path) {
		t.Fatal("SourceReadable = true for a file with a deny read ACE, want false")
	}
}

func TestSourceReadable_ProbeFailure(t *testing.T) {
	swapAccessCheck(t, func(string) (bool, error) { return false, errors.New("injected") })
	if SourceReadable(writeWindowsTicket(t)) {
		t.Fatal("SourceReadable = true for a failing probe, want false")
	}
}
