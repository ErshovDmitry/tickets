package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"ticket/internal/index"
	"ticket/internal/lock"
)

func TestWatch_OSInterruptExitZero(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix signal semantics; Windows Ctrl+C is not a Unix os.Interrupt signal")
	}
	dir := resolvedTempDir(t)
	ready := filepath.Join(dir, "ready")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWatch_OSInterruptHelperProcess$")
	cmd.Env = append(os.Environ(), "TICKET_WATCH_HELPER=osinterrupt", "TICKET_WATCH_DIR="+dir, "TICKET_WATCH_READY="+ready)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	waitFor(t, "helper ready", func() bool { _, err := os.Stat(ready); return err == nil })
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil || out.String() != "" {
		t.Fatalf("helper = %v stdout=%q stderr=%q", err, out.String(), errb.String())
	}
}

func TestWatch_OSInterruptHelperProcess(t *testing.T) {
	if os.Getenv("TICKET_WATCH_HELPER") != "osinterrupt" {
		t.Skip("helper process only")
	}
	dir, ready := os.Getenv("TICKET_WATCH_DIR"), os.Getenv("TICKET_WATCH_READY")
	prev := runIndexWatch
	runIndexWatch = func(ctx context.Context, _ string, _ time.Duration, _ func(index.WatchUpdate)) error {
		if err := os.WriteFile(ready, []byte("ready"), 0o600); err != nil {
			return err
		}
		<-ctx.Done()
		return nil
	}
	defer func() { runIndexWatch = prev }()
	os.Exit(Run([]string{"index", "watch"}, watchEnv(dir), os.Stdout, os.Stderr))
}

func TestWatch_StoreLockNotHeld(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skipf("watch is supported on linux and windows only; GOOS=%s", runtime.GOOS)
	}
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Lock ticket")
	idx := filepath.Join(dir, index.IndexName)
	if err := os.Remove(idx); err != nil {
		t.Fatal(err)
	}
	_, cancel := withWatchContext(t)
	var out, errb syncWriter
	done := make(chan int, 1)
	go func() { done <- Run([]string{"index", "watch"}, watchEnv(dir), &out, &errb) }()
	stopped := false
	t.Cleanup(func() {
		cancel()
		if !stopped {
			<-done
		}
	})
	waitFor(t, "initial index", func() bool { _, err := os.Stat(idx); return err == nil })
	lockFree(t, dir, "watch holds the store lock")
	_, se, code := runDeleteCLI(t, dir, "en", "set", "1", "done")
	if code != 0 {
		t.Fatalf("set while watch = %d stderr=%q", code, se)
	}
	waitFor(t, "watch picks up set", func() bool {
		st, _, err := index.Inspect(dir)
		return err == nil && st.Pending == 0 && strings.Contains(errb.String(), "T-0001-done.md")
	})
	cancel()
	select {
	case rc := <-done:
		stopped = true
		if rc != 0 || out.String() != "" {
			t.Fatalf("watch = %d stdout=%q stderr=%q", rc, out.String(), errb.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("watch did not stop")
	}
	lockFree(t, dir, "lock after stop")
}
func lockFree(t *testing.T, dir, msg string) {
	release, err := lock.TryAcquire(filepath.Join(dir, ".lock"))
	if err == nil {
		err = release()
	}
	if err != nil {
		t.Fatalf("%s: %v", msg, err)
	}
}
