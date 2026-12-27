package cli

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"ticket/internal/domain"
	"ticket/internal/index"
	"time"
)

func idxCheck(t *testing.T, ok bool, format string, args ...any) {
	if !ok {
		t.Fatalf(format, args...)
	}
}
func shaFile(t *testing.T, path string) [32]byte {
	body, err := os.ReadFile(path)
	idxCheck(t, err == nil, "read %s: %v", path, err)
	return sha256.Sum256(body)
}
func loadSnap(t *testing.T, dir string) *index.Snapshot {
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
	idxCheck(t, code == 0 && se == "" && strings.Contains(so, "T-0001"), "list = %d stdout=%q stderr=%q", code, so, se)
	idxCheck(t, shaFile(t, path) == before, "list changed the ticket bytes")
	loadSnap(t, dir)
}
func TestIndexSync_SetImmediatelyCurrent(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Status ticket")
	_, se, code := runDeleteCLI(t, dir, "en", "set", "1", "done")
	idxCheck(t, code == 0, "set = %d stderr=%q", code, se)
	rec, ok := findRec(loadSnap(t, dir), "T-0001-done.md")
	idxCheck(t, ok && rec.Status == string(domain.StatusDone), "record = %+v ok=%v", rec, ok)
	st, _, err := index.Inspect(dir)
	idxCheck(t, err == nil && st.Pending == 0, "Inspect = %+v, %v", st, err)
}
func TestIndexSync_CorruptListFallback(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Corrupt ticket")
	idxCheck(t, os.WriteFile(filepath.Join(dir, index.IndexName), []byte("corrupt"), 0o600) == nil, "corrupt index")
	so, se, code := runDeleteCLI(t, dir, "en", "list")
	idxCheck(t, code == 0 && strings.Contains(so, "T-0001"), "list = %d stdout=%q", code, so)
	idxCheck(t, se == warnIndexFallback(domain.LangEN)+"\n", "stderr = %q", se)
	loadSnap(t, dir)
}
func TestIndexSync_DryRunDoesNotWrite(t *testing.T) {
	dir := resolvedTempDir(t)
	path := newTicketPath(t, dir, "en", "Dry ticket")
	idx := filepath.Join(dir, index.IndexName)
	idxCheck(t, os.Remove(idx) == nil, "remove index")
	_, se, code := runDeleteCLI(t, dir, "en", "normalize", "--dry-run")
	idxCheck(t, code == 0, "dry-run = %d stderr=%q", code, se)
	_, err := os.Stat(idx)
	idxCheck(t, os.IsNotExist(err), "dry-run created the index: %v", err)
	_, se, code = runDeleteCLI(t, dir, "en", "list")
	idxCheck(t, code == 0, "list = %d stderr=%q", code, se)
	body, err := os.ReadFile(path)
	idxCheck(t, err == nil, "read %s: %v", path, err)
	idxCheck(t, os.WriteFile(path, append(body, '\n'), 0o644) == nil, "modify ticket")
	before := shaFile(t, idx)
	_, se, code = runDeleteCLI(t, dir, "en", "normalize", "--dry-run")
	idxCheck(t, code == 0, "dry-run = %d stderr=%q", code, se)
	idxCheck(t, shaFile(t, idx) == before, "dry-run changed the index bytes")
}
func TestIndexSync_NormalizeErrorStillSyncs(t *testing.T) {
	dir := resolvedTempDir(t)
	p1 := newTicketPath(t, dir, "en", "First normalize")
	p2 := newTicketPath(t, dir, "en", "Second normalize")
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, p := range []string{p1, p2} {
		idxCheck(t, os.Chtimes(p, past, past) == nil, "chtimes %s", p)
	}
	_, se, code := runDeleteCLI(t, dir, "en", "list")
	idxCheck(t, code == 0, "list = %d stderr=%q", code, se)
	prev1, ok := findRec(loadSnap(t, dir), "T-0001-open.md")
	idxCheck(t, ok, "missing prev record T-0001")
	rewriteTicket(t, p1, func(s string) string {
		s = strings.ReplaceAll(s, "\n\n## ", "\n## ")
		return regexp.MustCompile(`(## [^\n]*\n)\n`).ReplaceAllString(s, "$1")
	})
	rewriteTicket(t, p2, func(s string) string {
		return regexp.MustCompile(`(?m)^- Created[^\n]*\n`).ReplaceAllString(s, "")
	})
	before2 := shaFile(t, p2)
	so, se, code := runDeleteCLI(t, dir, "en", "normalize")
	idxCheck(t, code == exitError, "normalize = %d stderr=%q", code, se)
	idxCheck(t, strings.Contains(so, p1), "stdout = %q, want %s", so, p1)
	idxCheck(t, shaFile(t, p2) == before2, "incomplete-metadata ticket was rewritten")
	info, err := os.Stat(p1)
	idxCheck(t, err == nil, "stat %s: %v", p1, err)
	rec, ok := findRec(loadSnap(t, dir), "T-0001-open.md")
	idxCheck(t, ok, "missing record T-0001 after normalize")
	idxCheck(t, !rec.ModTime.Equal(prev1.ModTime) && rec.ModTime.Equal(info.ModTime()), "ModTime = %v, want stat %v and different from prev %v", rec.ModTime, info.ModTime(), prev1.ModTime)
	idxCheck(t, rec.Size == prev1.Size && rec.Size == info.Size(), "Size = %d, want prev %d and stat %d", rec.Size, prev1.Size, info.Size())
	st, _, err := index.Inspect(dir)
	idxCheck(t, err == nil && st.Pending == 0, "Inspect = %+v, %v", st, err)
}
func TestIndexSync_ArchiveErrorStillSyncs(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Archive ticket")
	_, se, code := runDeleteCLI(t, dir, "en", "set", "1", "done")
	idxCheck(t, code == 0, "set = %d stderr=%q", code, se)
	idxCheck(t, os.WriteFile(filepath.Join(dir, "T-12-open.md"), []byte("stray"), 0o644) == nil, "write broken neighbor")
	so, se, code := runDeleteCLI(t, dir, "en", "archive")
	idxCheck(t, code == exitError && strings.Contains(so, "T-0001-done.md"), "archive = %d stdout=%q stderr=%q", code, so, se)
	st, _, err := index.Inspect(dir)
	idxCheck(t, err == nil && st.Pending == 0, "Inspect = %+v, %v", st, err)
	snap := loadSnap(t, dir)
	rec, ok := findRec(snap, "T-0001-done.md")
	idxCheck(t, ok && rec.Where == "archive", "record = %+v ok=%v", rec, ok)
	_, inMain := findRec(snap, "T-0001-open.md")
	idxCheck(t, !inMain, "main record still present")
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
	idxCheck(t, code == codeWant && so == soWant, "list = %d stdout=%q, want %d %q", code, so, codeWant, soWant)
	idxCheck(t, se == warnIndexWriteFailed(domain.LangEN, writeErr)+"\n", "stderr = %q", se)
}
func TestIndexSync_RefusalDoesNotSync(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Refusal ticket")
	calls := 0
	prev := syncIndex
	syncIndex = func(string, bool) index.SyncResult {
		calls++
		return index.SyncResult{}
	}
	t.Cleanup(func() { syncIndex = prev })
	_, _, code := runDeleteCLI(t, dir, "en", "set", "1", "open")
	idxCheck(t, code == exitError, "set refusal = %d, want %d", code, exitError)
	_, _, code = runDeleteCLI(t, dir, "en", "archive", "99")
	idxCheck(t, code == exitError, "archive not found = %d", code)
	idxCheck(t, calls == 0, "syncIndex calls = %d, want 0", calls)
}
