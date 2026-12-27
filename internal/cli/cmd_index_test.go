package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"ticket/internal/index"
)

type indexFailWriter struct{}

func (indexFailWriter) Write([]byte) (int, error) { return 0, errors.New("write boom") }

func TestIndex_Rebuild(t *testing.T) {
	dir := resolvedTempDir(t)
	p1 := newTicketPath(t, dir, "en", "First rebuild")
	p2 := newTicketPath(t, dir, "en", "Second rebuild")
	idxCheck(t, os.WriteFile(filepath.Join(dir, "T-0003-open.md"), []byte("not a ticket"), 0o644) == nil, "seed broken ticket")
	before1, before2 := shaFile(t, p1), shaFile(t, p2)
	so, se, code := runDeleteCLI(t, dir, "en", "index", "rebuild")
	idxCheck(t, code == 0 && strings.Contains(so, "index rebuilt: 2 tickets"), "rebuild = %d stdout=%q stderr=%q", code, so, se)
	idxCheck(t, strings.Contains(se, "T-0003-open.md"), "warning missing: %q", se)
	idxCheck(t, shaFile(t, p1) == before1 && shaFile(t, p2) == before2 && loadSnap(t, dir) != nil, "ticket files changed or index missing")
}

func TestIndex_StatusStatesAndNoWrite(t *testing.T) {
	dir := resolvedTempDir(t)
	path := newTicketPath(t, dir, "en", "Status ticket")
	idx := filepath.Join(dir, index.IndexName)
	idxCheck(t, os.Remove(idx) == nil, "remove index")
	ticketBefore := shaFile(t, path)
	so, se, code := runDeleteCLI(t, dir, "en", "index", "status")
	msg := indexMessagesFor("en")
	wantOut := "ticket: index state: unavailable\nticket: tickets: 0\nticket: built: -\nticket: format: 1\nticket: read-only: false\nticket: pending changes: 0\nticket: unreadable sources: 0\n" + msg.hint + "\n"
	idxCheck(t, code == 0 && se == "" && so == wantOut, "missing = %d stdout=%q stderr=%q", code, so, se)
	_, statErr := os.Stat(idx)
	idxCheck(t, os.IsNotExist(statErr) && shaFile(t, path) == ticketBefore, "status wrote index or changed ticket")
	_, _, code = runDeleteCLI(t, dir, "en", "index", "rebuild")
	idxCheck(t, code == 0, "rebuild code %d", code)
	before := shaFile(t, idx)
	so, se, code = runDeleteCLI(t, dir, "ru", "index", "status")
	idxCheck(t, code == 0 && se == "" && strings.Contains(so, "ticket: состояние индекса: ok\n") && strings.Contains(so, "ticket: тикетов: 1\n"), "ru = %d stdout=%q stderr=%q", code, so, se)
	snap := loadSnap(t, dir)
	want := "ticket: index state: ok\nticket: tickets: 1\nticket: built: " + snap.Built.Format(time.RFC3339Nano) + "\nticket: format: 1\nticket: read-only: false\nticket: pending changes: 0\nticket: unreadable sources: 0\n" + msg.hint + "\n"
	so, se, code = runDeleteCLI(t, dir, "en", "index", "status")
	idxCheck(t, code == 0 && se == "" && so == want, "en = %d stdout=%q stderr=%q", code, so, se)
	value := strings.TrimPrefix(strings.Split(so, "\n")[2], "ticket: built: ")
	parsed, err := time.Parse(time.RFC3339Nano, value)
	idxCheck(t, err == nil && parsed.Equal(snap.Built), "built parse = %q, %v", value, err)
	idxCheck(t, shaFile(t, idx) == before, "status changed index")
	rewriteTicket(t, path, func(s string) string { return s + "\n" })
	so, se, code = runDeleteCLI(t, dir, "en", "index", "status")
	want = strings.Replace(want, "pending changes: 0", "pending changes: 1", 1)
	idxCheck(t, code == 0 && se == "" && so == want && shaFile(t, idx) == before, "pending = %d stdout=%q stderr=%q", code, so, se)
	statusCorruptAndReadOnly(t, dir, idx)
}

func statusCorruptAndReadOnly(t *testing.T, dir, idx string) {
	t.Helper()
	idxCheck(t, os.WriteFile(idx, []byte("corrupt"), 0o600) == nil, "corrupt index")
	before := shaFile(t, idx)
	so, se, code := runDeleteCLI(t, dir, "ru", "index", "status")
	idxCheck(t, code == 0 && se == "" && strings.Contains(so, "ticket: состояние индекса: повреждён\n") && shaFile(t, idx) == before, "ru corrupt = %d stdout=%q stderr=%q", code, so, se)
	so, se, code = runDeleteCLI(t, dir, "en", "index", "status")
	idxCheck(t, code == 0 && se == "" && strings.Contains(so, "index state: corrupt") && shaFile(t, idx) == before, "corrupt = %d stdout=%q stderr=%q", code, so, se)
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		idxCheck(t, os.Chmod(dir, 0o555) == nil, "chmod")
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		so, se, code = runDeleteCLI(t, dir, "en", "index", "status")
		idxCheck(t, code == 0 && se == "" && strings.Contains(so, "read-only: true") && shaFile(t, idx) == before, "readonly = %d stdout=%q stderr=%q", code, so, se)
	}
}

func TestIndex_DumpJSON(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Dump alpha")
	p2 := newTicketPath(t, dir, "en", "Dump beta")
	rewriteTicket(t, p2, func(string) string {
		return "# T-0002 · BUG: Dump beta\n\n- Status: open\n- Priority: normal\n- Created: 2026-01-01 10:00 · by: tester\n- Project: p\n\n## Summary\n\n## Details\n\n## User comments\n\n## Comments\n\n## Journal\n"
	})
	if _, _, rc := runDeleteCLI(t, dir, "en", "index", "rebuild"); rc != 0 {
		t.Fatalf("rebuild code %d", rc)
	}
	so, se, code := runDeleteCLI(t, dir, "en", "index", "dump")
	wantPlain := "T-0001  open     main     BUG: Dump alpha\n    ↳ title,summary,details,user-comments,comments,journal: Dump alpha\nT-0002  open     main     BUG: Dump beta\n    ↳ title,summary,details,user-comments,comments,journal:\n"
	idxCheck(t, code == 0 && se == "" && so == wantPlain, "plain dump = %d stdout=%q stderr=%q", code, so, se)
	snap := loadSnap(t, dir)
	want, err := json.Marshal(index.Dump(snap))
	idxCheck(t, err == nil, "marshal: %v", err)
	so, se, code = runDeleteCLI(t, dir, "en", "index", "dump", "--json")
	idxCheck(t, code == 0 && se == "" && so == string(want)+"\n", "dump = %d stdout=%q stderr=%q want=%q", code, so, se, string(want)+"\n")
	idxCheck(t, strings.Contains(so, `"number":"T-0001"`) && strings.Contains(so, `"where":"main"`) && strings.Contains(so, `"sections":[`) && strings.Contains(so, `"snippet":`), "json fields missing: %q", so)

	idx := filepath.Join(dir, index.IndexName)
	idxCheck(t, os.Remove(idx) == nil, "remove index")
	msg := indexMessagesFor("en")
	so, se, code = runDeleteCLI(t, dir, "en", "index", "dump")
	idxCheck(t, code == 0 && so == "" && se == msg.dumpUnavailable+"\n", "plain missing = %d stdout=%q stderr=%q", code, so, se)
	so, se, code = runDeleteCLI(t, dir, "en", "index", "dump", "--json")
	idxCheck(t, code == 0 && so == "[]\n" && se == msg.dumpUnavailable+"\n", "missing = %d stdout=%q stderr=%q", code, so, se)
	_, statErr := os.Stat(idx)
	idxCheck(t, os.IsNotExist(statErr), "dump wrote index")
	idxCheck(t, os.WriteFile(idx, []byte("corrupt"), 0o600) == nil, "corrupt index")
	before := shaFile(t, idx)
	so, se, code = runDeleteCLI(t, dir, "en", "index", "dump", "--json")
	idxCheck(t, code == 0 && so == "[]\n" && se == msg.dumpUnavailable+"\n" && shaFile(t, idx) == before, "corrupt = %d stdout=%q stderr=%q", code, so, se)

	var stderr strings.Builder
	code = Run([]string{"index", "dump", "--json"}, map[string]string{"TICKETS_DIR": dir, "TICKET_LANG": "en", "USER": "tester"}, indexFailWriter{}, &stderr)
	idxCheck(t, code == 1 && strings.Contains(stderr.String(), "ticket: JSON encode error: write boom"), "writer failure = %d stderr=%q", code, stderr.String())
}

func TestIndex_RebuildWriteFailure(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Write failure")
	idx := filepath.Join(dir, index.IndexName)
	_, _, code := runDeleteCLI(t, dir, "en", "index", "rebuild")
	idxCheck(t, code == 0, "seed rebuild code %d", code)
	before := shaFile(t, idx)
	prev := indexRebuildSave
	t.Cleanup(func() { indexRebuildSave = prev })
	indexRebuildSave = func(string, *index.Snapshot, []index.Source) error { return errors.New("boom") }
	so, se, code := runDeleteCLI(t, dir, "ru", "index", "rebuild")
	idxCheck(t, code == 1 && so == "" && strings.Contains(se, "ticket: не удалось записать индекс: boom") && shaFile(t, idx) == before, "ru fail = %d stdout=%q stderr=%q", code, so, se)
	so, se, code = runDeleteCLI(t, dir, "en", "index", "rebuild")
	idxCheck(t, code == 1 && so == "" && strings.Contains(se, "ticket: could not write the index: boom") && shaFile(t, idx) == before, "en fail = %d stdout=%q stderr=%q", code, so, se)
	indexRebuildSave = prev
	so, se, code = runDeleteCLI(t, dir, "en", "index", "rebuild")
	idxCheck(t, code == 0 && strings.Contains(so, "index rebuilt: 1 tickets") && se == "", "retry = %d stdout=%q stderr=%q", code, so, se)
}

func TestIndex_Usage(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Usage ticket")
	msg := indexMessagesFor("en")
	for _, args := range [][]string{{"index"}, {"index", "bogus"}, {"index", "status", "extra"}, {"index", "rebuild", "extra"}, {"index", "dump", "--json", "--json"}, {"index", "dump", "--other"}} {
		so, se, code := runDeleteCLI(t, dir, "en", args...)
		idxCheck(t, code == 1 && so == "" && se == msg.usage+"\n", "args %v = %d stdout=%q stderr=%q", args, code, so, se)
	}
	so, se, code := runDeleteCLI(t, dir, "ru", "index", "bogus")
	idxCheck(t, code == 1 && so == "" && se == indexMessagesFor("ru").usage+"\n", "ru usage = %d stdout=%q stderr=%q", code, so, se)
}
