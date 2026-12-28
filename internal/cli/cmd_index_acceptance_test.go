package cli

// T-0043 wave 05c1: CLI-level acceptance for index dump/status on pending
// changes (33a) and unreadable deleted sources (15/31).

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"ticket/internal/index"
	"ticket/internal/store"
)

func TestIndexAcceptance_DumpPendingNoWrite(t *testing.T) {
	dir := resolvedTempDir(t)
	path := newTicketPath(t, dir, "en", "Pending ticket")
	_, _, code := runDeleteCLI(t, dir, "en", "list")
	idxCheck(t, code == 0, "list = %d", code)
	rewriteTicket(t, path, func(s string) string { return s + "\n" })
	before, _, err := index.Inspect(dir)
	idxCheck(t, err == nil && before.Pending > 0, "Inspect before dump = %+v, %v", before, err)
	idx := filepath.Join(dir, index.IndexName)
	digest := shaFile(t, idx)
	for _, args := range [][]string{{"index", "dump"}, {"index", "dump", "--json"}} {
		so, se, rc := runDeleteCLI(t, dir, "en", args...)
		idxCheck(t, rc == 0 && se == "" && so != "", "dump %v = %d stdout=%q stderr=%q", args, rc, so, se)
		idxCheck(t, shaFile(t, idx) == digest, "dump %v changed index", args)
		after, _, err := index.Inspect(dir)
		idxCheck(t, err == nil && after.Pending == before.Pending, "Inspect after %v = %+v, %v", args, after, err)
	}
}

func TestIndexAcceptance_UnreadableStatusAndDump(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod 000 is not enforced on Windows or as root")
	}
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "Readable main")
	second := newTicketPath(t, dir, "en", "Deleted source")
	deleted := deleteTicketByPath(t, dir, "en", second)
	if err := os.Chmod(deleted, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(deleted, 0o644) })
	name := filepath.Base(deleted)
	wantErr := "ticket: " + name + ": not readable\n"
	env := map[string]string{"TICKETS_DIR": dir, "TICKET_LANG": "en"}
	code, so, se, logText := runWithLog(t, []string{"index", "rebuild"}, env)
	idxCheck(t, code == 0 && se == wantErr && strings.Contains(so, "index rebuilt: 1 tickets"), "rebuild = %d stdout=%q stderr=%q", code, so, se)
	wantWarnRecords(t, logText, warnLine(name, store.ReasonNotReadable))
	idx := filepath.Join(dir, index.IndexName)
	digest := shaFile(t, idx)
	code, so, se, logText = runWithLog(t, []string{"index", "status"}, env)
	idxCheck(t, code == 0 && se == wantErr && strings.Contains(so, "ticket: tickets: 1\n") && strings.Contains(so, "ticket: unreadable sources: 1\n"), "status = %d stdout=%q stderr=%q", code, so, se)
	wantWarnRecords(t, logText, warnLine(name, store.ReasonNotReadable))
	idxCheck(t, shaFile(t, idx) == digest, "status changed index")
	so, se, code = runDeleteCLI(t, dir, "en", "index", "dump", "--json")
	idxCheck(t, code == 0 && se == "" && strings.Contains(so, `"number":"T-0001"`) && !strings.Contains(so, `"number":"T-0002"`), "dump = %d stdout=%q stderr=%q", code, so, se)
	idxCheck(t, shaFile(t, idx) == digest, "dump changed index")
}
