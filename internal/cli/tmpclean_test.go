package cli

// T-0013 end-to-end: the store opened by a command sweeps the .tmp files a
// killed writer left behind, reports the count on the existing warn route and
// keeps every ticket readable. The ticket tree is a t.TempDir() sandbox.

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// reapedPID returns a pid whose process has already exited and been waited
// for, so the sweep can only clean its .tmp.
func reapedPID(t *testing.T) int {
	t.Helper()
	if runtime.GOOS == "windows" {
		cmd := exec.Command("cmd", "/c", "exit")
		if err := runAndReap(cmd); err != nil {
			t.Skipf("cannot spawn a short-lived child: %v", err)
		}
		return cmd.Process.Pid
	}
	cmd := exec.Command("/bin/true")
	if err := runAndReap(cmd); err != nil {
		t.Skipf("cannot spawn a short-lived child: %v", err)
	}
	return cmd.Process.Pid
}

// runAndReap starts cmd and waits for it.
func runAndReap(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Wait()
}

// plantOrphanTmp plants a legacy flat .tmp owned by a reaped pid and backdates
// it past the age at which a .tmp this host cannot attribute is swept
// (tmpForeignAge, 7 days; T-0025), so the case holds on every platform.
func plantOrphanTmp(t *testing.T, dir string, pid int) string {
	t.Helper()
	path := filepath.Join(dir, ".T-0002-wip."+strconv.Itoa(pid)+"-1.md.tmp")
	if err := os.WriteFile(path, []byte("partial body"), 0o600); err != nil {
		t.Fatalf("plant %s: %v", path, err)
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
	return path
}

// gone reports whether path no longer exists.
func gone(path string) bool {
	_, err := os.Lstat(path)
	return os.IsNotExist(err)
}

func TestListSweepsOrphanedTmpAndReportsIt(t *testing.T) {
	dir := verboseFixture(t, "")
	orphan := plantOrphanTmp(t, dir, reapedPID(t))
	env := map[string]string{"TICKETS_DIR": dir}

	code, out, errb := runCLI(t, []string{"--verbose", "list"}, env)
	if code != 0 {
		t.Fatalf("list = %d, want 0; stderr %q", code, errb)
	}
	if !strings.Contains(out, "T-0001") {
		t.Errorf("stdout = %q, want the open ticket", out)
	}
	if !gone(orphan) {
		t.Errorf("orphaned .tmp %s survived list", filepath.Base(orphan))
	}
	want := "ticket: warn: store.tmp.cleanup path=" + strconv.Quote(dir) + " removed=1"
	if !strings.Contains(errb, want) {
		t.Errorf("stderr %q missing the cleanup record %q", errb, want)
	}
}

func TestListWithoutVerboseSweepsSilently(t *testing.T) {
	dir := verboseFixture(t, "")
	orphan := plantOrphanTmp(t, dir, reapedPID(t))
	code, out, errb := runCLI(t, []string{"list"}, map[string]string{"TICKETS_DIR": dir})
	if code != 0 {
		t.Fatalf("list = %d, want 0; stderr %q", code, errb)
	}
	if errb != "" {
		t.Errorf("stderr = %q, want empty", errb)
	}
	if strings.Contains(out, ".tmp") {
		t.Errorf("stdout mentions the artefact: %q", out)
	}
	if !gone(orphan) {
		t.Errorf("orphaned .tmp %s survived list", filepath.Base(orphan))
	}
}
