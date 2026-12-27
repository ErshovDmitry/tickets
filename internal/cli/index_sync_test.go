package cli

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"ticket/internal/domain"
	"ticket/internal/index"
	"ticket/internal/store"
)

func idxCheck(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}

func shaFile(t *testing.T, path string) [32]byte {
	t.Helper()
	body, err := os.ReadFile(path)
	idxCheck(t, err == nil, "read %s: %v", path, err)
	return sha256.Sum256(body)
}

func loadSnap(t *testing.T, dir string) *index.Snapshot {
	t.Helper()
	snap, state, err := index.Load(dir)
	idxCheck(t, err == nil && state == index.StateOK, "Load = %q, %v", state, err)
	return snap
}

func findRec(snap *index.Snapshot, name string) (index.Record, bool) {
	for _, rec := range snap.Records {
		if rec.Name == name {
			return rec, true
		}
	}
	return index.Record{}, false
}

func rewriteTicket(t *testing.T, path string, edit func(string) string) {
	t.Helper()
	body, err := os.ReadFile(path)
	idxCheck(t, err == nil, "read %s: %v", path, err)
	err = os.WriteFile(path, []byte(edit(string(body))), 0o644)
	idxCheck(t, err == nil, "write %s: %v", path, err)
}

func TestIndexSync_FirstListCreates(t *testing.T) {
	dir := resolvedTempDir(t)
	path := newTicketPath(t, dir, "en", "First ticket")
	idxCheck(t, os.Remove(filepath.Join(dir, index.IndexName)) == nil, "remove index")
	before := shaFile(t, path)
	so, se, code := runDeleteCLI(t, dir, "en", "list")
	idxCheck(t, code == 0 && se == "" && strings.Contains(so, "T-0001") && shaFile(t, path) == before && loadSnap(t, dir) != nil, "list = %d stdout=%q stderr=%q", code, so, se)
}

func TestIndexSync_SetImmediatelyCurrent(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Status ticket")
	_, se, code := runDeleteCLI(t, dir, "en", "set", "1", "done")
	rec, ok := findRec(loadSnap(t, dir), "T-0001-done.md")
	st, _, err := index.Inspect(dir)
	idxCheck(t, code == 0 && ok && rec.Status == string(domain.StatusDone) && err == nil && st.Pending == 0, "set = %d stderr=%q record=%+v ok=%v Inspect=%+v err=%v", code, se, rec, ok, st, err)
}

func TestIndexSync_CorruptListFallback(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Corrupt ticket")
	idxCheck(t, os.WriteFile(filepath.Join(dir, index.IndexName), []byte("corrupt"), 0o600) == nil, "corrupt index")
	so, se, code := runDeleteCLI(t, dir, "en", "list")
	idxCheck(t, code == 0 && strings.Contains(so, "T-0001") && se == warnIndexFallback(domain.LangEN)+"\n" && loadSnap(t, dir) != nil, "list = %d stdout=%q stderr=%q", code, so, se)
}

func TestIndexSync_DryRunDoesNotWrite(t *testing.T) {
	dir := resolvedTempDir(t)
	path := newTicketPath(t, dir, "en", "Dry ticket")
	idx := filepath.Join(dir, index.IndexName)
	idxCheck(t, os.Remove(idx) == nil, "remove index")
	_, se, code := runDeleteCLI(t, dir, "en", "normalize", "--dry-run")
	_, err := os.Stat(idx)
	idxCheck(t, code == 0 && se == "" && os.IsNotExist(err), "dry-run = %d stderr=%q stat=%v", code, se, err)
	_, se, code = runDeleteCLI(t, dir, "en", "list")
	idxCheck(t, code == 0, "list = %d stderr=%q", code, se)
	rewriteTicket(t, path, func(s string) string { return s + "\n" })
	before := shaFile(t, idx)
	_, se, code = runDeleteCLI(t, dir, "en", "normalize", "--dry-run")
	idxCheck(t, code == 0 && se == "" && shaFile(t, idx) == before, "dry-run = %d stderr=%q", code, se)
}

func TestIndexSync_NormalizeErrorStillSyncs(t *testing.T) {
	dir := resolvedTempDir(t)
	p1, p2 := newTicketPath(t, dir, "en", "First normalize"), newTicketPath(t, dir, "en", "Second normalize")
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	idxCheck(t, os.Chtimes(p1, past, past) == nil && os.Chtimes(p2, past, past) == nil, "chtimes")
	_, se, code := runDeleteCLI(t, dir, "en", "list")
	prev1, ok := findRec(loadSnap(t, dir), "T-0001-open.md")
	idxCheck(t, code == 0 && ok, "list = %d stderr=%q prev = %+v ok=%v", code, se, prev1, ok)
	re1 := regexp.MustCompile(`(## [^\n]*\n)\n`)
	rewriteTicket(t, p1, func(s string) string { return re1.ReplaceAllString(strings.ReplaceAll(s, "\n\n## ", "\n## "), "$1") })
	rewriteTicket(t, p2, func(s string) string { return regexp.MustCompile(`(?m)^- Created[^\n]*\n`).ReplaceAllString(s, "") })
	before2 := shaFile(t, p2)
	so, se, code := runDeleteCLI(t, dir, "en", "normalize")
	info, err := os.Stat(p1)
	idxCheck(t, code == exitError && strings.Contains(so, p1) && err == nil && shaFile(t, p2) == before2, "normalize = %d stdout=%q stderr=%q stat=%v", code, so, se, err)
	rec, ok := findRec(loadSnap(t, dir), "T-0001-open.md")
	st, _, ierr := index.Inspect(dir)
	idxCheck(t, ok && !rec.ModTime.Equal(prev1.ModTime) && rec.ModTime.Equal(info.ModTime()) && rec.Size == prev1.Size && rec.Size == info.Size() && ierr == nil && st.Pending == 0, "record = %+v prev = %+v stat = %v Inspect = %+v err = %v", rec, prev1, info, st, ierr)
}

func TestIndexSync_ArchiveErrorStillSyncs(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Archive ticket")
	_, se, code := runDeleteCLI(t, dir, "en", "set", "1", "done")
	idxCheck(t, code == 0 && os.WriteFile(filepath.Join(dir, "T-12-open.md"), []byte("stray"), 0o644) == nil, "set = %d stderr=%q", code, se)
	so, se, code := runDeleteCLI(t, dir, "en", "archive")
	st, _, err := index.Inspect(dir)
	idxCheck(t, code == exitError && strings.Contains(so, "T-0001-done.md") && err == nil && st.Pending == 0, "archive = %d stdout=%q stderr=%q Inspect=%+v err=%v", code, so, se, st, err)
	rec, ok := findRec(loadSnap(t, dir), "T-0001-done.md")
	_, inMain := findRec(loadSnap(t, dir), "T-0001-open.md")
	idxCheck(t, ok && rec.Where == "archive" && !inMain, "record = %+v ok=%v inMain=%v", rec, ok, inMain)
}

func TestIndexSync_WriteFailureWarning(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Write failure ticket")
	soWant, _, codeWant := runDeleteCLI(t, dir, "en", "list")
	writeErr := errors.New("disk full")
	prev := syncIndex
	syncIndex = func(string, bool) index.SyncResult { return index.SyncResult{WriteErr: writeErr} }
	t.Cleanup(func() { syncIndex = prev })
	so, se, code := runDeleteCLI(t, dir, "en", "list")
	idxCheck(t, code == codeWant && so == soWant && se == warnIndexWriteFailed(domain.LangEN, writeErr)+"\n", "list = %d stdout=%q stderr=%q", code, so, se)
}
func TestIndexSync_RefusalDoesNotSync(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Refusal ticket")
	calls := 0
	prev := syncIndex
	syncIndex = func(string, bool) index.SyncResult { calls++; return index.SyncResult{} }
	t.Cleanup(func() { syncIndex = prev })
	_, _, code := runDeleteCLI(t, dir, "en", "set", "1", "open")
	_, _, archiveCode := runDeleteCLI(t, dir, "en", "archive", "99")
	idxCheck(t, code == exitError && archiveCode == exitError && calls == 0, "set=%d archive=%d syncIndex calls=%d, want 0", code, archiveCode, calls)
}
func TestIndexSync_ReportIndexWarnings(t *testing.T) {
	dir := resolvedTempDir(t)
	var logBuf, se bytes.Buffer
	lg, _, _ := newLogger(&logBuf, map[string]string{}, true)
	st, err := store.NewReadOnly(dir, store.WithLogger(lg))
	idxCheck(t, err == nil, "store.NewReadOnly: %v", err)
	check := func(warnings []index.Warning, stderr string, logs ...string) {
		se.Reset()
		logBuf.Reset()
		reportIndexWarnings(st, warnings, &se)
		idxCheck(t, se.String() == stderr, "stderr = %q, want %q", se.String(), stderr)
		wantWarnRecords(t, logBuf.String(), logs...)
	}
	check(nil, "")
	check([]index.Warning{{Name: "T-0001-open.md", Reason: "not-readable", Err: errors.New("not readable")}}, "ticket: T-0001-open.md: not readable\n", warnLine("T-0001-open.md", "not-readable"))
	check([]index.Warning{{Name: "T-0001-open.md", Reason: "not-readable", Err: errors.New("not readable")}, {Name: "T-0002-open.md", Reason: "not-readable", Err: errors.New("not readable")}}, "ticket: T-0001-open.md: not readable\nticket: T-0002-open.md: not readable\n", warnLine("T-0001-open.md", "not-readable"), warnLine("T-0002-open.md", "not-readable"))
}
