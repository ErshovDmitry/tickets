package index

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func bRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	ck(t, os.MkdirAll(filepath.Join(root, "archive"), 0o755) == nil && os.MkdirAll(filepath.Join(root, "deleted"), 0o755) == nil, "mkdir")
	return root
}
func bNames(records []Record) string {
	out := ""
	for _, r := range records {
		out += r.Where + ":" + r.Name + ";"
	}
	return out
}
func TestBuild(t *testing.T) {
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	hook(t, &buildNow, func() time.Time { return fixed })
	root := bRoot(t)
	wt(t, filepath.Join(root, "T-0001-open.md"), 1)
	wt(t, filepath.Join(root, "archive", "T-0002-wip.md"), 2)
	wt(t, filepath.Join(root, "deleted", "T-0003-done.md"), 3)
	wr(t, filepath.Join(root, "T-0004-open.md"), "# T-0006 · BUG: bad\n\n- Status: open\n\n## Details\nx\n")
	res := Build(root)
	ck(t, bNames(res.Snapshot.Records) == "main:T-0001-open.md;archive:T-0002-wip.md;deleted:T-0003-done.md;", "order %s", bNames(res.Snapshot.Records))
	ck(t, len(res.Sources) == 3 && len(res.Warnings) == 1 && res.Warnings[0].Name == "T-0004-open.md" && res.Warnings[0].Where == "main" && res.Warnings[0].Reason == "parse" && res.Warnings[0].Err != nil, "warnings %+v", res.Warnings)
	ck(t, res.Pending == 0 && res.Unreadable == 0 && res.Snapshot.Built.Equal(fixed) && res.Snapshot.Postings != nil && len(Search(res.Snapshot.Records, res.Snapshot.Postings, Query{Terms: []string{"bug"}})) == 3, "meta")
	empty := Build(bRoot(t))
	ck(t, len(empty.Snapshot.Records) == 0 && empty.Snapshot.Postings != nil && empty.Pending == 0 && len(empty.Warnings) == 0, "empty")
}
func TestReconcile(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	hook(t, &buildNow, func() time.Time { return clock })
	root := bRoot(t)
	p1 := filepath.Join(root, "T-0001-open.md")
	wt(t, p1, 1)
	wt(t, filepath.Join(root, "archive", "T-0002-wip.md"), 2)
	wt(t, filepath.Join(root, "deleted", "T-0003-done.md"), 3)
	first := Reconcile(nil, root)
	ck(t, first.Pending == 0 && len(first.Snapshot.Records) == 3 && first.Snapshot.Built.Equal(clock), "initial")
	clock = clock.Add(time.Hour)
	same := Reconcile(first.Snapshot, root)
	ck(t, same.Pending == 0 && same.Snapshot.Built.Equal(first.Snapshot.Built), "unchanged pending=%d", same.Pending)
	clock = clock.Add(time.Hour)
	wt(t, filepath.Join(root, "T-0004-open.md"), 4)
	wr(t, p1, "# T-0001 · BUG: changed body here\n\n- Status: open\n\n## Details\ny\n")
	ck(t, os.Chtimes(p1, clock, clock) == nil, "chtimes")
	ck(t, os.Remove(filepath.Join(root, "archive", "T-0002-wip.md")) == nil && os.Rename(filepath.Join(root, "deleted", "T-0003-done.md"), filepath.Join(root, "archive", "T-0003-done.md")) == nil, "remove and move")
	next := Reconcile(first.Snapshot, root)
	ck(t, next.Pending == 5, "pending %d", next.Pending)
	ck(t, bNames(next.Snapshot.Records) == "main:T-0001-open.md;main:T-0004-open.md;archive:T-0003-done.md;", "order %s", bNames(next.Snapshot.Records))
	ck(t, next.Snapshot.Built.Equal(clock) && len(Search(next.Snapshot.Records, next.Snapshot.Postings, Query{Terms: []string{"changed"}})) == 1, "built and search change, built=%v", next.Snapshot.Built)
	settled := Reconcile(next.Snapshot, root)
	ck(t, settled.Pending == 0 && settled.Snapshot.Built.Equal(next.Snapshot.Built), "settled")
	wr(t, p1, "# T-0099 · BUG: bad\n\n- Status: open\n\n## Details\nz\n")
	broken := Reconcile(settled.Snapshot, root)
	ck(t, broken.Pending == 1 && len(broken.Sources) == 2 && bNames(broken.Snapshot.Records) == "main:T-0004-open.md;archive:T-0003-done.md;", "broken pending=%d sources=%d records=%s", broken.Pending, len(broken.Sources), bNames(broken.Snapshot.Records))
	ck(t, len(broken.Warnings) == 1 && broken.Warnings[0].Name == "T-0001-open.md" && broken.Warnings[0].Where == "main" && broken.Warnings[0].Reason == "parse" && broken.Warnings[0].Err != nil, "warnings %+v", broken.Warnings)
}
func TestReconcile_SameSizeSameModTime(t *testing.T) {
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	hook(t, &buildNow, func() time.Time { return clock })
	root := bRoot(t)
	p := filepath.Join(root, "T-0001-open.md")
	oldText := "# T-0001 · BUG: alpha\n\n- Status: open\n\n## Details\naaaa\n"
	newText := "# T-0001 · BUG: omega\n\n- Status: open\n\n## Details\nbbbb\n"
	ck(t, len(oldText) == len(newText), "same length")
	wr(t, p, oldText)
	first := Build(root)
	info, err := os.Stat(p)
	ck(t, err == nil, "stat %v", err)
	wr(t, p, newText)
	ck(t, os.Chtimes(p, info.ModTime(), info.ModTime()) == nil, "chtimes")
	clock = clock.Add(time.Hour)
	same := Reconcile(first.Snapshot, root)
	ck(t, same.Pending == 0 && same.Snapshot.Records[0].Title == "alpha" && same.Snapshot.Built.Equal(first.Snapshot.Built), "reuse title=%q pending=%d", same.Snapshot.Records[0].Title, same.Pending)
	full := Build(root)
	ck(t, full.Snapshot.Records[0].Title == "omega", "rebuild title=%q", full.Snapshot.Records[0].Title)
	ck(t, os.Chtimes(p, clock, clock) == nil, "mtime")
	moved := Reconcile(full.Snapshot, root)
	ck(t, moved.Pending == 1 && moved.Snapshot.Records[0].Title == "omega", "mtime change pending=%d", moved.Pending)
	wr(t, p, oldText+"x")
	ck(t, os.Chtimes(p, clock, clock) == nil, "mtime2")
	bigger := Reconcile(moved.Snapshot, root)
	ck(t, bigger.Pending == 1 && bigger.Snapshot.Records[0].Size == int64(len(oldText)+1), "size change pending=%d size=%d", bigger.Pending, bigger.Snapshot.Records[0].Size)
}
func bTap(root string, t *testing.T) (string, string) {
	t.Helper()
	p1, p2 := filepath.Join(root, "T-0001-open.md"), filepath.Join(root, "T-0002-open.md")
	wt(t, p1, 1)
	wt(t, p2, 2)
	return p1, p2
}
func bDropped(t *testing.T, res BuildResult, pending int) {
	t.Helper()
	ck(t, bNames(res.Snapshot.Records) == "main:T-0002-open.md;" && res.Pending == pending && len(res.Warnings) == 1 && res.Warnings[0].Reason == "not-readable" && res.Warnings[0].Name == "T-0001-open.md" && res.Unreadable == 1, "records %s pending %d warnings %+v unreadable %d", bNames(res.Snapshot.Records), res.Pending, res.Warnings, res.Unreadable)
}
func TestNotReadable_Rebuild(t *testing.T) {
	root := bRoot(t)
	p1, _ := bTap(root, t)
	hook(t, &sourceReadable, func(p string) bool { return p != p1 })
	bDropped(t, Build(root), 0)
}
func TestNotReadable_Incremental(t *testing.T) {
	root := bRoot(t)
	p1, _ := bTap(root, t)
	first := Build(root)
	hook(t, &sourceReadable, func(p string) bool { return p != p1 })
	bDropped(t, Reconcile(first.Snapshot, root), 1)
}

// WHY: TestSourceReadable_InjectedOutcomes in internal/store proves any probe error becomes false; this couples that verdict to index exclusion.
func TestReconcile_AccessCheckFailure(t *testing.T) {
	root := bRoot(t)
	p1, _ := bTap(root, t)
	first := Build(root)
	hook(t, &sourceReadable, func(p string) bool { return p != p1 })
	bDropped(t, Reconcile(first.Snapshot, root), 1)
}
func TestReconcile_PermissionsRecomputed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX mode bits are not enforced on windows")
	}
	root := bRoot(t)
	p1, p2 := bTap(root, t)
	ctrl := filepath.Join(root, "control")
	ck(t, os.WriteFile(ctrl, []byte("x"), 0o644) == nil && os.Chmod(root, 0o755) == nil && os.Chmod(p1, 0o644) == nil && os.Chmod(p2, 0o644) == nil, "fixtures public")
	cinfo, err := os.Stat(ctrl)
	ck(t, err == nil, "stat control %v", err)
	public := cinfo.Mode().Perm()
	first := Build(root)
	ck(t, Save(root, first.Snapshot, first.Sources) == nil, "save public")
	info, err := os.Stat(filepath.Join(root, IndexName))
	ck(t, err == nil && info.Mode().Perm() == public, "public mode %o want %o", info.Mode().Perm(), public)
	ck(t, os.Chmod(p1, 0o600) == nil, "chmod 600")
	wr(t, p2, "# T-0002 · BUG: T\n\n- Status: open\n\n## Details\nchanged\n")
	res := Reconcile(first.Snapshot, root)
	ck(t, res.Pending == 1 && Save(root, res.Snapshot, res.Sources) == nil, "save narrowed pending %d", res.Pending)
	info, err = os.Stat(filepath.Join(root, IndexName))
	ck(t, err == nil && info.Mode().Perm()&0o077 == 0, "narrowed mode %o", info.Mode().Perm())
}
