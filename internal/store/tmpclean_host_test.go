package store

// T-0025: the per-host .tmp layout and the age rule for every .tmp this host
// cannot probe — another host's directory and the legacy flat layout. The
// pid rules of the own-host directory stay pinned by tmpclean_test.go.

import (
	"errors"
	"fmt"
	"log/slog"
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

// plantAged plants a writeTmp-shaped file in dir that the age rule removes.
func plantAged(t *testing.T, dir string, frozen time.Time) string {
	t.Helper()
	path := plantIn(t, dir, spawnDeadPID(t))
	setMtime(t, path, frozen.Add(-tmpForeignAge-time.Second))
	return path
}

// assertCleanupRecord pins the single store.tmp.cleanup record of a sweep:
// exactly one record, on dir, carrying the removed count.
func assertCleanupRecord(t *testing.T, rec *logRecorder, dir, wantRemoved string) {
	t.Helper()
	got := rec.find(tmpCleanupEvent)
	if len(got) != 1 {
		t.Fatalf("cleanup records = %v, want exactly one for %s", rec.all(), dir)
	}
	if got[0].attrs["removed"] != wantRemoved || got[0].attrs["path"] != dir {
		t.Errorf("cleanup record = %v, want removed=%s path=%s", got[0], wantRemoved, dir)
	}
}

// makeTmpRoot creates and returns dir's .tmp root.
func makeTmpRoot(t *testing.T, dir string) string {
	t.Helper()
	root := filepath.Join(dir, tmpRootName)
	must(t, os.MkdirAll(root, tmpDirPerm))
	return root
}

// TestNew_SweepCountsRemovedPerSource pins the removed counter of the
// store.tmp.cleanup record for every source the sweep counts — a legacy flat
// file, a file lying directly in .tmp/, a host directory — alone and summed,
// so a dropped or negated term cannot hide behind a file that vanished.
func TestNew_SweepCountsRemovedPerSource(t *testing.T) {
	cases := []struct {
		name  string
		plant func(t *testing.T, dir string, frozen time.Time)
		want  string
	}{
		{"legacy flat only", func(t *testing.T, dir string, frozen time.Time) {
			plantAged(t, dir, frozen)
		}, "1"},
		{"file in .tmp root only", func(t *testing.T, dir string, frozen time.Time) {
			plantAged(t, makeTmpRoot(t, dir), frozen)
		}, "1"},
		{"one host dir only", func(t *testing.T, dir string, frozen time.Time) {
			plantAged(t, foreignTmpDir(t, dir, "other-host"), frozen)
		}, "1"},
		{"two host dirs", func(t *testing.T, dir string, frozen time.Time) {
			plantAged(t, foreignTmpDir(t, dir, "host-a"), frozen)
			plantAged(t, foreignTmpDir(t, dir, "host-b"), frozen)
		}, "2"},
		{"legacy flat and file in .tmp root", func(t *testing.T, dir string, frozen time.Time) {
			plantAged(t, dir, frozen)
			plantAged(t, makeTmpRoot(t, dir), frozen)
		}, "2"},
		{"legacy flat and host dir", func(t *testing.T, dir string, frozen time.Time) {
			plantAged(t, dir, frozen)
			plantAged(t, foreignTmpDir(t, dir, "other-host"), frozen)
		}, "2"},
		{"only one of two sources", func(t *testing.T, dir string, frozen time.Time) {
			plantAged(t, dir, frozen)
			plantIn(t, foreignTmpDir(t, dir, "other-host"), spawnDeadPID(t))
		}, "1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			frozen := frozenClock(t)
			tc.plant(t, dir, frozen)
			rec := &logRecorder{}
			if _, err := New(dir, WithLogger(slog.New(rec))); err != nil {
				t.Fatalf("New: %v", err)
			}
			assertCleanupRecord(t, rec, dir, tc.want)
		})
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
		{"Zulu-09", "zulu-09"},
		{"HOST A/B", "host_a_b"},
		{"", tmpTagUnknown},
		{".", tmpTagUnknown},
		{"..", tmpTagUnknown},
		{"...", "..."},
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

// TestNew_SweepDotHostnameKeepsTmpInsideRoot pins the sweep side of the same
// guard: a host named "." or ".." gets the ordinary host directory, so its
// orphaned .tmp is removed by the pid rules and nothing outside .tmp is
// touched.
func TestNew_SweepDotHostnameKeepsTmpInsideRoot(t *testing.T) {
	for _, host := range []string{".", ".."} {
		t.Run(host, func(t *testing.T) {
			swapHostname(t, func() (string, error) { return host, nil })
			dir := t.TempDir()
			orphan := plantIn(t, foreignTmpDir(t, dir, tmpTagUnknown), spawnDeadPID(t))
			stray := plantIn(t, dir, spawnDeadPID(t))

			if _, err := New(dir); err != nil {
				t.Fatalf("New: %v", err)
			}
			if exists(t, orphan) {
				t.Errorf("orphaned .tmp %s of host %q survived the sweep", filepath.Base(orphan), host)
			}
			if !exists(t, stray) {
				t.Errorf("fresh flat .tmp %s in %s was removed by the pid rule", filepath.Base(stray), dir)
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
