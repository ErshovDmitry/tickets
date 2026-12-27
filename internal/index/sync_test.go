package index

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func syncWritableOK(t *testing.T) {
	t.Helper()
	hook(t, &syncWritable, func(string) (bool, error) { return true, nil })
}

func spySave(t *testing.T, calls *int, err error) {
	t.Helper()
	hook(t, &syncSave, func(dir string, snap *Snapshot, src []Source) error {
		*calls++
		if err != nil {
			return err
		}
		return Save(dir, snap, src)
	})
}

func syncedRoot(t *testing.T, n int) string {
	t.Helper()
	root := bRoot(t)
	wt(t, filepath.Join(root, "T-0001-open.md"), 1)
	wt(t, filepath.Join(root, "T-0003-wip.md"), 3)
	built := Build(root)
	ck(t, Save(root, built.Snapshot, built.Sources) == nil, "seed save")
	return root
}

func TestSync_MissingSilentRebuild(t *testing.T) {
	root := bRoot(t)
	wt(t, filepath.Join(root, "T-0001-open.md"), 1)
	calls := 0
	spySave(t, &calls, nil)
	syncWritableOK(t)
	res := Sync(root, true)
	ck(t, res.State == StateUnavailable && res.LoadErr == nil && !res.DirectScan, "missing: %+v", res)
	ck(t, calls == 1 && !missing(filepath.Join(root, IndexName)) && len(res.Snapshot.Records) == 1, "missing save %d", calls)
	again := Sync(root, true)
	ck(t, calls == 1 && again.State == StateOK && again.Build.Pending == 0 && !again.DirectScan, "extra save %+v", again)
	ck(t, os.Remove(filepath.Join(root, IndexName)) == nil, "remove index")
	deleted := Sync(root, true)
	ck(t, calls == 2 && deleted.State == StateUnavailable && deleted.LoadErr == nil && len(deleted.Snapshot.Records) == 1, "deleted %+v", deleted)
	ck(t, !missing(filepath.Join(root, IndexName)), "deleted not rebuilt")
}

func TestSync_ChangedReconcile(t *testing.T) {
	root := syncedRoot(t, 1)
	calls := 0
	spySave(t, &calls, nil)
	syncWritableOK(t)
	ck(t, os.Remove(filepath.Join(root, "T-0001-open.md")) == nil, "remove open")
	wr(t, filepath.Join(root, "T-0001-closed.md"), "# T-0001 · BUG: T\n\n- Status: closed\n\n## Details\nchanged\n")
	wt(t, filepath.Join(root, "T-0002-open.md"), 2)
	ck(t, os.Remove(filepath.Join(root, "T-0003-wip.md")) == nil, "remove source")
	res := Sync(root, true)
	ck(t, res.State == StateOK && res.LoadErr == nil && res.WriteErr == nil && calls == 1, "reconcile %+v", res)
	ck(t, res.Build.Pending > 0 && len(res.Snapshot.Records) == 2, "pending %+v", res.Build)
	ck(t, res.Snapshot.Records[0].Status == "closed", "status %+v", res.Snapshot.Records[0])
	st, _, err := Inspect(root)
	ck(t, err == nil && st.Pending == 0 && st.Tickets == 2, "inspect %+v %v", st, err)
	calls = 0
	clean := Sync(root, true)
	ck(t, calls == 0 && clean.Build.Pending == 0 && !clean.DirectScan, "no extra save %+v", clean)
}

func TestSync_CorruptRebuild(t *testing.T) {
	root := syncedRoot(t, 1)
	idx := filepath.Join(root, IndexName)
	ck(t, os.WriteFile(idx, rd(t, idx)[:1], 0o600) == nil, "corrupt")
	ck(t, os.Remove(filepath.Join(root, "T-0001-open.md")) == nil && os.Remove(filepath.Join(root, "T-0003-wip.md")) == nil, "remove source")
	wt(t, filepath.Join(root, "T-0002-open.md"), 2)
	calls := 0
	spySave(t, &calls, nil)
	syncWritableOK(t)
	res := Sync(root, true)
	ck(t, res.State == StateCorrupt && res.LoadErr != nil && res.DirectScan && res.WriteErr == nil, "corrupt %+v", res)
	ck(t, calls == 1 && len(res.Snapshot.Records) == 1 && res.Snapshot.Records[0].Number == "T-0002", "records %+v", res.Snapshot.Records)
	_, state, err := Load(root)
	ck(t, state == StateOK && err == nil, "rebuilt %s %v", state, err)
}

func TestSync_WriteFailure(t *testing.T) {
	root := syncedRoot(t, 1)
	idx := filepath.Join(root, IndexName)
	before := sha256.Sum256(rd(t, idx))
	wt(t, filepath.Join(root, "T-0002-open.md"), 2)
	calls := 0
	spySave(t, &calls, errors.New("disk full"))
	syncWritableOK(t)
	res := Sync(root, true)
	ck(t, calls == 1 && res.WriteErr != nil && res.DirectScan && res.LoadErr == nil, "write err %+v", res)
	ck(t, len(res.Snapshot.Records) == 3 && res.Snapshot.Records[1].Number == "T-0002", "fresh %+v", res.Snapshot.Records)
	ck(t, sha256.Sum256(rd(t, idx)) == before, "old index changed")
}

func TestSync_ReadOnly(t *testing.T) {
	root := bRoot(t)
	wt(t, filepath.Join(root, "T-0001-open.md"), 1)
	calls := 0
	spySave(t, &calls, nil)
	hook(t, &syncWritable, func(string) (bool, error) { return false, nil })
	res := Sync(root, true)
	ck(t, res.ReadOnly && res.DirectScan && res.WriteErr == nil && res.LoadErr == nil && calls == 0, "readonly %+v", res)
	ck(t, missing(filepath.Join(root, IndexName)) && len(res.Snapshot.Records) == 1, "created or empty")
}

func TestSync_NoWrite(t *testing.T) {
	root := syncedRoot(t, 1)
	idx := filepath.Join(root, IndexName)
	calls := 0
	spySave(t, &calls, nil)
	syncWritableOK(t)
	clean := Sync(root, false)
	ck(t, calls == 0 && !clean.DirectScan && clean.Build.Pending == 0, "clean dry %+v", clean)
	before := sha256.Sum256(rd(t, idx))
	wt(t, filepath.Join(root, "T-0002-open.md"), 2)
	res := Sync(root, false)
	ck(t, calls == 0 && res.DirectScan && res.WriteErr == nil && len(res.Snapshot.Records) == 3, "dry %+v", res)
	ck(t, sha256.Sum256(rd(t, idx)) == before, "pending changed index")
	empty := bRoot(t)
	wt(t, filepath.Join(empty, "T-0003-open.md"), 3)
	res = Sync(empty, false)
	ck(t, calls == 0 && res.DirectScan && missing(filepath.Join(empty, IndexName)) && len(res.Snapshot.Records) == 1, "dry missing %+v", res)
}

func TestSync_ProbeError(t *testing.T) {
	root := bRoot(t)
	wt(t, filepath.Join(root, "T-0001-open.md"), 1)
	calls := 0
	spySave(t, &calls, nil)
	hook(t, &syncWritable, func(string) (bool, error) { return false, errors.New("probe denied") })
	res := Sync(root, true)
	ck(t, res.LoadErr != nil && !res.ReadOnly && res.DirectScan && calls == 0, "probe %+v", res)
	ck(t, len(res.Snapshot.Records) == 1 && missing(filepath.Join(root, IndexName)), "probe snapshot")
}
