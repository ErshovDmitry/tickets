package store

// T-0025: the per-host .tmp layout and the age rule for every .tmp this host
// cannot probe — another host's directory and the legacy flat layout. The
// pid rules of the own-host directory stay pinned by tmpclean_test.go.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// foreignTmpDir creates and returns another host's directory under dir/.tmp.
func foreignTmpDir(t *testing.T, dir, tag string) string {
	t.Helper()
	path := filepath.Join(dir, tmpRootName, tag)
	must(t, os.MkdirAll(path, tmpDirPerm))
	return path
}

// plantIn writes a writeTmp-shaped name for pid directly into dir.
func plantIn(t *testing.T, dir string, pid int) string {
	t.Helper()
	nanos := time.Now().UnixNano() + tmpPlantSeq.Add(1)
	name := fmt.Sprintf(".T-0001-open.%d-%d.md.tmp", pid, nanos)
	return plantNamed(t, filepath.Join(dir, name))
}

// frozenClock pins the sweep clock and returns the frozen instant.
func frozenClock(t *testing.T) time.Time {
	t.Helper()
	frozen := time.Unix(1_700_000_000, 0)
	swapTimeNow(t, func() time.Time { return frozen })
	return frozen
}

// swapHostname replaces the hostname source for the duration of t.
func swapHostname(t *testing.T, fn func() (string, error)) {
	t.Helper()
	orig := osHostname
	osHostname = fn
	t.Cleanup(func() { osHostname = orig })
}

func TestNew_SweepKeepsFreshForeignTmp(t *testing.T) {
	dir := t.TempDir()
	foreign := foreignTmpDir(t, dir, "other-host")
	fresh := plantIn(t, foreign, spawnDeadPID(t))

	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	if !exists(t, fresh) {
		t.Errorf("fresh .tmp of another host %s was removed on a dead local pid", filepath.Base(fresh))
	}
	if !exists(t, foreign) {
		t.Errorf("foreign host directory %s was removed while it still holds a .tmp", foreign)
	}
}

func TestNew_SweepRemovesAgedForeignTmpAndEmptyDir(t *testing.T) {
	dir := t.TempDir()
	foreign := foreignTmpDir(t, dir, "other-host")
	frozen := frozenClock(t)
	aged := plantIn(t, foreign, spawnDeadPID(t))
	setMtime(t, aged, frozen.Add(-tmpForeignAge-time.Second))

	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	if exists(t, aged) {
		t.Errorf("foreign .tmp older than %v survived the sweep", tmpForeignAge)
	}
	if exists(t, foreign) {
		t.Errorf("emptied foreign host directory %s survived the sweep", foreign)
	}
}

// TestNew_SweepKeepsForeignTmpExactlyAtThreshold pins the comparison: a .tmp
// whose age equals tmpForeignAge stays, so the boundary cannot drift to >=.
func TestNew_SweepKeepsForeignTmpExactlyAtThreshold(t *testing.T) {
	dir := t.TempDir()
	foreign := foreignTmpDir(t, dir, "other-host")
	frozen := frozenClock(t)
	edge := plantIn(t, foreign, spawnDeadPID(t))
	setMtime(t, edge, frozen.Add(-tmpForeignAge))

	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	if !exists(t, edge) {
		t.Errorf("foreign .tmp exactly %v old was removed, want kept until strictly older", tmpForeignAge)
	}
}

// TestNew_SweepLegacyTmpOnlyByAge pins the flat layout of an untagged binary:
// its pid may belong to another machine, so only the age decides.
func TestNew_SweepLegacyTmpOnlyByAge(t *testing.T) {
	dir := t.TempDir()
	frozen := frozenClock(t)
	fresh := plantIn(t, dir, spawnDeadPID(t))
	setMtime(t, fresh, frozen.Add(-tmpForeignAge+time.Second))
	aged := plantIn(t, dir, spawnDeadPID(t))
	setMtime(t, aged, frozen.Add(-tmpForeignAge-time.Second))

	if _, err := New(dir); err != nil {
		t.Fatalf("New: %v", err)
	}
	if !exists(t, fresh) {
		t.Errorf("fresh legacy .tmp %s was removed by the pid rule", filepath.Base(fresh))
	}
	if exists(t, aged) {
		t.Errorf("legacy .tmp older than %v survived the sweep", tmpForeignAge)
	}
}

func TestWriteTmp_CreatesHostDirectory(t *testing.T) {
	s, dir := newStore(t)
	tmpPath, err := s.writeTmp(1, "open", []byte("body"), dir)
	if err != nil {
		t.Fatalf("writeTmp: %v", err)
	}
	want := filepath.Join(dir, tmpRootName, hostTmpTag())
	if filepath.Dir(tmpPath) != want {
		t.Fatalf("tmp dir = %s, want %s", filepath.Dir(tmpPath), want)
	}
	info, err := os.Stat(want)
	if err != nil {
		t.Fatalf("stat %s: %v", want, err)
	}
	if !info.IsDir() {
		t.Fatalf("%s is not a directory", want)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if perm := info.Mode().Perm(); perm != tmpDirPerm {
		t.Errorf("host dir mode = %#o, want %#o", perm, tmpDirPerm)
	}
}

func TestHostTmpTag_NormalizesHostname(t *testing.T) {
	cases := []struct {
		host string
		want string
	}{
		{"Build-01", "build-01"},
		{"node_1.local-2", "node_1.local-2"},
		{"HOST A/B", "host_a_b"},
		{"", tmpTagUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.host, func(t *testing.T) {
			swapHostname(t, func() (string, error) { return tc.host, nil })
			if got := hostTmpTag(); got != tc.want {
				t.Fatalf("hostTmpTag(%q) = %q, want %q", tc.host, got, tc.want)
			}
		})
	}
}

func TestHostTmpTag_HostnameFailureFallsBack(t *testing.T) {
	swapHostname(t, func() (string, error) { return "", errors.New("synthetic-hostname-boom") })
	if got := hostTmpTag(); got != tmpTagUnknown {
		t.Fatalf("hostTmpTag() = %q, want %q", got, tmpTagUnknown)
	}
}
