//go:build linux

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"ticket/internal/index"
	"time"
)

func must(t *testing.T, err error) {
	if err != nil {
		t.Fatal(err)
	}
}
func TestWatch_LinuxRuntimeOverflow(t *testing.T) {
	if os.Getenv("TICKET_WATCH_OVERFLOW_TEST") != "1" {
		t.Skip("set TICKET_WATCH_OVERFLOW_TEST=1 to run the inotify overflow scenario")
	}
	const maxQueuedEvents = 100000
	raw, err := os.ReadFile("/proc/sys/fs/inotify/max_queued_events")
	if err != nil {
		t.Fatalf("BLOCKED environment: read max_queued_events: %v", err)
	}
	lim, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || lim <= 0 || lim > maxQueuedEvents {
		t.Fatalf("BLOCKED environment: max_queued_events=%q unusable", raw)
	}
	dir := resolvedTempDir(t)
	path := newTicketPath(t, dir, "en", "Overflow ticket")
	must(t, os.Remove(filepath.Join(dir, index.IndexName)))
	cmd, out, errb := watchHelper(t, "watch", dir)
	t.Cleanup(func() { _ = cmd.Process.Signal(syscall.SIGCONT); _ = cmd.Process.Kill(); _ = cmd.Wait() })
	waitFor(t, "initial index", func() bool { _, err := os.Stat(filepath.Join(dir, index.IndexName)); return err == nil })
	must(t, cmd.Process.Signal(syscall.SIGSTOP))
	must(t, os.Rename(path, filepath.Join(dir, "T-0001-done.md")))
	for events, i := 0, 0; events <= lim && i < lim; i++ {
		name := filepath.Join(dir, fmt.Sprintf("churn-%d.tmp", i%7))
		must(t, os.WriteFile(name, []byte("x"), 0o600))
		must(t, os.Rename(name, name+".m"))
		must(t, os.Remove(name+".m"))
		events += 6
	}
	must(t, cmd.Process.Signal(syscall.SIGCONT))
	ready := func() bool {
		snap, state, err := index.Load(dir)
		return err == nil && state == index.StateOK && strings.Contains(errb.String(), "queue overflow; full rescan") &&
			slices.ContainsFunc(snap.Records, func(r index.Record) bool { return r.Number == "T-0001" && r.Status == "done" })
	}
	for deadline := time.Now().Add(40 * time.Second); !ready() && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
	must(t, cmd.Process.Signal(os.Interrupt))
	if err := cmd.Wait(); err != nil || out.String() != "" || !ready() {
		t.Fatalf("helper = %v stdout=%q stderr=%q overflowReady=%v", err, out.String(), errb.String(), ready())
	}
}
func TestWatch_LinuxRlimitSubscribeFailure(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Rlimit ticket")
	cmd, out, errb := watchHelper(t, "rlimit", dir)
	if err := cmd.Wait(); cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("helper = %v, want exit 1; stdout=%q stderr=%q", err, out.String(), errb.String())
	}
	se := errb.String()
	if out.String() != "" || !strings.Contains(se, "too many open files") || !strings.Contains(se, "cannot subscribe to index events") ||
		strings.Contains(se, "fatal error") || strings.Contains(se, "panic:") {
		t.Fatalf("stdout=%q stderr=%q", out.String(), se)
	}
}
func watchHelper(t *testing.T, mode, dir string) (*exec.Cmd, *syncWriter, *syncWriter) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWatch_LinuxHelperProcess$")
	cmd.Env = append(os.Environ(), "TICKET_WATCH_HELPER="+mode, "TICKET_WATCH_DIR="+dir)
	var out, errb syncWriter
	cmd.Stdout, cmd.Stderr = &out, &errb
	must(t, cmd.Start())
	return cmd, &out, &errb
}
func TestWatch_LinuxHelperProcess(t *testing.T) {
	mode, dir := os.Getenv("TICKET_WATCH_HELPER"), os.Getenv("TICKET_WATCH_DIR")
	switch mode {
	case "":
		t.Skip("helper process only")
	case "rlimit":
		os.Exit(runRlimitExhaustedWatch(dir))
	}
	os.Exit(Run([]string{"index", "watch"}, watchEnv(dir), os.Stdout, os.Stderr))
}
func runRlimitExhaustedWatch(dir string) int {
	const safeNofile = 256
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &lim); err != nil {
		return 2
	}
	if lim.Cur > safeNofile {
		lim.Cur = safeNofile
		lim.Max = max(lim.Max, lim.Cur)
		if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &lim); err != nil {
			return 2
		}
	}
	n := 0
	var openErr error
	for openErr == nil {
		if _, err := syscall.Open(os.DevNull, syscall.O_RDONLY, 0); err != nil {
			openErr = err
			break
		}
		n++
	}
	fmt.Fprintf(os.Stderr, "rlimit nofile=%d dummy_fds=%d open_err=%v\n", lim.Cur, n, openErr)
	if !errors.Is(openErr, syscall.EMFILE) {
		return 2
	}
	return Run([]string{"index", "watch"}, watchEnv(dir), os.Stdout, os.Stderr)
}
