package index

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestStatus_States(t *testing.T) {
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	hook(t, &buildNow, func() time.Time { return fixed })
	root := bRoot(t)
	wt(t, filepath.Join(root, "T-0001-open.md"), 1)
	wt(t, filepath.Join(root, "T-0002-open.md"), 2)
	st, _, err := Inspect(root)
	ck(t, err == nil, "missing err %v", err)
	ck(t, st.State == StateUnavailable && st.Tickets == 0 && st.Built.IsZero(), "missing: %+v", st)
	ck(t, st.FormatVersion == FormatVersion && !st.ReadOnly, "missing meta: %+v", st)
	if _, _, err := Inspect(filepath.Join(root, "absent")); err == nil {
		t.Fatal("expected validation error")
	}
	built := Build(root)
	ck(t, Save(root, built.Snapshot, built.Sources) == nil, "save")
	st, warns, err := Inspect(root)
	ck(t, err == nil && len(warns) == 0, "ok err: %v %v", warns, err)
	ck(t, st.State == StateOK && st.Tickets == 2 && st.Built.Equal(fixed), "ok: %+v", st)
	ck(t, st.FormatVersion == FormatVersion && st.Pending == 0 && st.Unreadable == 0 && !st.ReadOnly, "ok meta: %+v", st)
	checkCorruptStates(t, root)
}

func checkCorruptStates(t *testing.T, root string) {
	t.Helper()
	idx := filepath.Join(root, IndexName)
	orig := rd(t, idx)
	flipped := append([]byte(nil), orig...)
	flipped[len(flipped)-1] ^= 0xff
	version := append([]byte(nil), orig...)
	binary.BigEndian.PutUint32(version[8:12], FormatVersion+1)
	cases := map[string][]byte{"truncated": orig[:1], "bitflip": flipped, "version": version}
	for name, raw := range cases {
		ck(t, os.WriteFile(idx, raw, 0o600) == nil, "write %s", name)
		st, _, err := Inspect(root)
		ck(t, err == nil && st.State == StateCorrupt && st.Tickets == 0, "%s: %+v %v", name, st, err)
		ck(t, st.Built.IsZero() && st.FormatVersion == FormatVersion, "%s meta: %+v", name, st)
	}
}

func TestStatus_ReconcileCounters(t *testing.T) {
	fixed := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	hook(t, &buildNow, func() time.Time { return fixed })
	root := bRoot(t)
	p1, p2 := filepath.Join(root, "T-0001-open.md"), filepath.Join(root, "T-0002-open.md")
	wt(t, p1, 1)
	wt(t, p2, 2)
	first := Build(root)
	ck(t, Save(root, first.Snapshot, first.Sources) == nil, "save")
	wr(t, p1, "# T-0001 · BUG: T\n\n- Status: open\n\n## Details\nchanged body\n")
	wt(t, filepath.Join(root, "T-0003-open.md"), 3)
	ck(t, os.Remove(p2) == nil, "remove")
	snap, _, _ := Load(root)
	want := Reconcile(snap, root).Pending
	st, _, err := Inspect(root)
	ck(t, err == nil && want == 3 && st.Pending == want && st.Pending == 3, "pending %d want %d st=%+v err=%v", st.Pending, want, st, err)
	hook(t, &sourceReadable, func(p string) bool { return p != p1 })
	st, warns, err := Inspect(root)
	ck(t, err == nil && st.Unreadable == 1 && hasReason(warns, "not-readable"), "unreadable: %+v %+v %v", st, warns, err)
	hook(t, &statusWritable, func(string) (bool, error) { return false, nil })
	st, _, err = Inspect(root)
	ck(t, err == nil && st.ReadOnly && st.State == StateOK, "readonly: %+v %v", st, err)
}

func hasReason(warnings []Warning, reason string) bool {
	for _, w := range warnings {
		if w.Reason == reason {
			return true
		}
	}
	return false
}

func TestStatus_DoesNotWrite(t *testing.T) {
	root := bRoot(t)
	wt(t, filepath.Join(root, "T-0001-open.md"), 1)
	built := Build(root)
	ck(t, Save(root, built.Snapshot, built.Sources) == nil, "save")
	idx := filepath.Join(root, IndexName)
	before, beforeInfo := sha256.Sum256(rd(t, idx)), mustStat(t, idx)
	st, _, err := Inspect(root)
	after, afterInfo := sha256.Sum256(rd(t, idx)), mustStat(t, idx)
	ck(t, err == nil && st.State == StateOK && before == after && beforeInfo.ModTime().Equal(afterInfo.ModTime()) && beforeInfo.Size() == afterInfo.Size(), "index changed: %v %v", before, after)
	empty := bRoot(t)
	st, _, err = Inspect(empty)
	ck(t, err == nil && st.State == StateUnavailable && missing(filepath.Join(empty, IndexName)), "created index: %+v %v", st, err)
}

func mustStat(t *testing.T, p string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(p)
	ck(t, err == nil, "stat %s: %v", p, err)
	return info
}

func TestDump(t *testing.T) {
	raw, err := json.Marshal(Dump(nil))
	ck(t, err == nil && string(raw) == "[]", "nil json %s %v", raw, err)
	ck(t, Dump(&Snapshot{}) != nil && len(Dump(&Snapshot{})) == 0, "empty snapshot")
	emptyRec, err := BuildRecord("T-0001-open.md", "main", []byte("# T-0001 · BUG: Empty\n\n- Status: open\n\n## Summary\n\n   \n## Details\n\t\n## User comments\n## Comments\n## Journal\n"), 1, time.Time{})
	ck(t, err == nil && emptyRec.Snippet == "", "empty fixture %v", err)
	dumpRec, err := BuildRecord("T-0037-open.md", "main", []byte(recordDumpRaw), 2, time.Time{})
	ck(t, err == nil, "dump fixture %v", err)
	dumpRec.Sections = append(dumpRec.Sections, Section{ID: "summary"})
	snap := &Snapshot{Records: []Record{dumpRec, emptyRec, {Number: "T-0002"}}}
	got := Dump(snap)
	wantIDs := []string{"title", "summary", "details", "user-comments", "comments", "journal", "other", "summary"}
	ck(t, len(got) == 3 && got[0].Number == "T-0037" && got[1].Number == "T-0001" && got[2].Number == "T-0002" && got[1].Snippet == "", "order/empty %+v", got)
	ck(t, reflect.DeepEqual(got[0].Sections, wantIDs) && got[0].Snippet == "  detail line  " && got[0].Title == "Title" && got[0].Type == "ENH" && got[0].Status == "open" && got[0].Where == "main", "fields %+v", got[0])
	got[0].Sections[0] = "changed"
	ck(t, len(snap.Records[0].Sections) == 8 && snap.Records[0].Sections[0].ID == "title" && snap.Records[1].Snippet == "", "snapshot mutated")
}
