package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"ticket/internal/domain"
	"ticket/internal/index"
)

type failSearchWriter struct{}

func (failSearchWriter) Write(p []byte) (int, error) { return 0, errors.New("disk full") }

func TestSearchCLI_JSONContract(t *testing.T) {
	dir := resolvedTempDir(t)
	seedSearchLocations(t, dir)

	t.Run("typed json is byte exact", func(t *testing.T) { assertSearchTypedJSON(t, dir) })
	t.Run("all locations", func(t *testing.T) { assertSearchAllLocationsJSON(t, dir) })
	t.Run("limit truncates", func(t *testing.T) { assertSearchTruncatedJSON(t, dir) })
}

func assertSearchTypedJSON(t *testing.T, dir string) {
	t.Helper()
	so, se, code := runSearchCLI(t, dir, "en", "QuasarCross", "--type", "BUG", "--json")
	if code != 0 || se != "" {
		t.Fatalf("json: code=%d stderr=%q", code, se)
	}
	wantRaw := `[{"number":"T-0001","status":"open","where":"main","type":"BUG","title":"QuasarCross main item","sections":["title","summary"],"snippet":"# T-0001 · BUG: QuasarCross main item"}]` + "\n"
	if so != wantRaw {
		t.Errorf("byte-exact JSON mismatch:\n got: %s\nwant: %s", so, wantRaw)
	}
	var arr []map[string]any
	if err := json.Unmarshal([]byte(so), &arr); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(arr) != 1 || len(arr[0]) != 7 {
		t.Fatalf("got %d rows, row keys %d, want 1 row of 7 keys", len(arr), len(arr))
	}
	for _, k := range []string{"number", "status", "where", "type", "title", "sections", "snippet"} {
		if _, ok := arr[0][k]; !ok {
			t.Errorf("missing key %q", k)
		}
	}
	if arr[0]["number"] != "T-0001" || arr[0]["status"] != "open" || arr[0]["where"] != "main" ||
		arr[0]["type"] != "BUG" || arr[0]["title"] != "QuasarCross main item" || arr[0]["snippet"] != "# T-0001 · BUG: QuasarCross main item" {
		t.Errorf("JSON values mismatch: %v", arr[0])
	}
	secs, ok := arr[0]["sections"].([]any)
	if !ok || len(secs) == 0 || secs[0] != "title" {
		t.Errorf("sections must be a non-empty array, got %T %v", arr[0]["sections"], arr[0]["sections"])
	}
}

func assertSearchAllLocationsJSON(t *testing.T, dir string) {
	t.Helper()
	so, _, code := runSearchCLI(t, dir, "en", "QuasarCross", "--json")
	if code != 0 {
		t.Fatalf("all locations json code=%d", code)
	}
	var all []map[string]any
	if err := json.Unmarshal([]byte(so), &all); err != nil || len(all) != 3 {
		t.Fatalf("all locations json: err=%v len=%d", err, len(all))
	}
	for i, loc := range []string{"main", "archive", "deleted"} {
		if all[i]["where"] != loc {
			t.Errorf("row %d where = %v, want %s", i, all[i]["where"], loc)
		}
	}
}

func assertSearchTruncatedJSON(t *testing.T, dir string) {
	t.Helper()
	so, se, code := runSearchCLI(t, dir, "en", "QuasarCross", "--limit", "2", "--json")
	if code != 0 {
		t.Fatalf("truncated json code=%d", code)
	}
	var cut []map[string]any
	if err := json.Unmarshal([]byte(so), &cut); err != nil || len(cut) != 2 {
		t.Fatalf("truncated json: err=%v len=%d, want 2", err, len(cut))
	}
	if want := domain.SearchTruncated(domain.LangEN, 2, 3) + "\n"; se != want {
		t.Errorf("truncated json stderr = %q, want %q", se, want)
	}
}

func TestSearchCLI_RussianMessagesAndHelp(t *testing.T) {
	dir := resolvedTempDir(t)
	for i := 0; i < 3; i++ {
		newTicketPath(t, dir, "ru", "КвазарМатч тикет")
	}
	so, se, code := runSearchCLI(t, dir, "ru", "несуществующийтермин")
	if code != 0 || so != "Совпадений нет.\n" || se != "" {
		t.Errorf("RU no matches: code=%d stdout=%q stderr=%q", code, so, se)
	}
	so, se, code = runSearchCLI(t, dir, "ru", "КвазарМатч", "--limit", "1")
	if code != 0 || strings.Count(so, "\n") != 2 || se != "ticket: показано 1 из 3 совпадений (--limit 0 — без лимита)\n" {
		t.Errorf("RU truncation: code=%d stderr=%q", code, se)
	}
	so, se, code = runSearchCLI(t, dir, "ru")
	if code != 1 || so != "" || se != "ticket: search требует хотя бы один термин\n" {
		t.Errorf("RU usage error: code=%d stdout=%q stderr=%q", code, so, se)
	}
	code, so, se = runCLI(t, []string{"search", "-h"}, map[string]string{"TICKET_LANG": "en"})
	if code != 0 || so == "" || se != "" {
		t.Errorf("search -h: code=%d stdout len=%d stderr=%q, want usage exit 0", code, len(so), se)
	}
}

func TestSearchCLI_UsageErrorsE2E(t *testing.T) {
	dir := resolvedTempDir(t)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"search"}, domain.ErrSearchNoTerms(domain.LangEN)},
		{[]string{"search", "  "}, domain.ErrSearchNoTerms(domain.LangEN)},
		{[]string{"search", "x", "--status", "bogus"}, domain.ErrSearchStatusInvalid(domain.LangEN)},
		{[]string{"search", "--where", "bogus"}, domain.ErrSearchWhereInvalid(domain.LangEN)},
		{[]string{"search", "x", "--limit", "abc"}, domain.ErrSearchLimitInvalid(domain.LangEN)},
		{[]string{"search", "x", "--limit", "-1"}, domain.ErrSearchLimitInvalid(domain.LangEN)},
		{[]string{"search", "x", "-P", ""}, domain.ErrFlagPRequiresNonEmpty(domain.LangEN)},
		{[]string{"search", "x", "--type", "BUGX"}, domain.ErrTypeInvalid(domain.LangEN)},
		{[]string{"search", "x", "--priority", "x"}, domain.ErrPriorityInvalid(domain.LangEN)},
		{[]string{"search", "x", "--bogus"}, domain.ErrUnknownFlagList(domain.LangEN, "--bogus")},
		{[]string{"search", "x", "--type"}, domain.ErrFlagRequiresValue(domain.LangEN, "--type")},
		{[]string{"search", "x", "--where"}, domain.ErrFlagRequiresValue(domain.LangEN, "--where")},
		{[]string{"search", "x", "--limit"}, domain.ErrFlagRequiresValue(domain.LangEN, "--limit")},
		{[]string{"search", "x", "--json", "--json"}, domain.ErrRepeatedFlagJson(domain.LangEN)},
		{[]string{"search", "--type", "BOGUS"}, domain.ErrSearchNoTerms(domain.LangEN)},
		{[]string{"search", "x", "--priority", "bad", "--type", "bad"}, domain.ErrTypeInvalid(domain.LangEN)},
		{[]string{"search", "x", "--status", "bad", "--priority", "bad"}, domain.ErrPriorityInvalid(domain.LangEN)},
	}
	for _, tc := range cases {
		so, se, code := runDeleteCLI(t, dir, "en", tc.args...)
		if code != 1 || so != "" || se != tc.want+"\n" {
			t.Errorf("%v: code=%d stdout=%q stderr=%q, want 1 / empty / %q", tc.args, code, so, se, tc.want+"\n")
		}
	}
}

func TestWriteSearchOutput_UnitEdges(t *testing.T) {
	var out, errb bytes.Buffer
	code := writeSearchResult(searchOptions{jsonMode: true}, []index.Hit{{
		Number: "T-0001", Sections: nil,
	}}, domain.LangEN, failSearchWriter{}, &errb)
	if code != exitError || errb.String() == "" {
		t.Errorf("encode error: code=%d stderr=%q, want exitError and message", code, errb.String())
	}

	out.Reset()
	writeSearchHitRow(&out, index.Hit{Number: "T-0003", Status: "open", Where: "main", Type: "TD", Title: "T", Sections: []string{"title"}, Snippet: ""})
	if want := "T-0003  open     main     TD: T\n    ↳ title:\n"; out.String() != want {
		t.Errorf("empty snippet row = %q, want %q (no trailing space)", out.String(), want)
	}
}

func TestSearch_IndexPrefixAndOther(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "ru", "Тикеты сервиса")
	p := newTicketPath(t, dir, "en", "OtherSection needle")
	rewriteTicket(t, p, func(s string) string { return s + "\n## Custom\notherword snippet line\n" })
	so, se, code := runSearchCLI(t, dir, "ru", "тикет")
	idxCheck(t, code == 0 && se == "" && strings.Contains(so, "T-0001"), "prefix = %d stdout=%q stderr=%q", code, so, se)
	so, se, code = runSearchCLI(t, dir, "ru", "икет")
	idxCheck(t, code == 0 && se == "" && so == "Совпадений нет.\n", "middle = %d stdout=%q stderr=%q", code, so, se)
	so, se, code = runSearchCLI(t, dir, "en", "otherword")
	idxCheck(t, code == 0 && se == "" && strings.Contains(so, "    ↳ other: otherword snippet line\n"), "other = %d stdout=%q stderr=%q", code, so, se)
}

func TestSearch_IndexDeletedIndexSilentRebuild(t *testing.T) {
	dir := resolvedTempDir(t)
	p := newTicketPath(t, dir, "en", "RebuildNeedle item")
	runSearchCLI(t, dir, "en", "RebuildNeedle")
	rewriteTicket(t, p, func(s string) string { return strings.Replace(s, "RebuildNeedle item", "RebuildNeedle changed", 1) })
	idxCheck(t, os.Remove(filepath.Join(dir, index.IndexName)) == nil, "remove index")
	so, se, code := runSearchCLI(t, dir, "en", "changed")
	idxCheck(t, code == 0 && se == "" && strings.Contains(so, "T-0001"), "deleted index = %d stdout=%q stderr=%q", code, so, se)
	loadSnap(t, dir)
}

func TestSearch_IndexSourceWarningNotReadable(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod not readable semantics unavailable")
	}
	dir := resolvedTempDir(t)
	p1 := newTicketPath(t, dir, "en", "WarnNeedle first")
	p2 := newTicketPath(t, dir, "en", "WarnNeedle second")
	runSearchCLI(t, dir, "en", "WarnNeedle")
	idxCheck(t, os.Chmod(p1, 0o000) == nil, "chmod first")
	t.Cleanup(func() { _ = os.Chmod(p1, 0o644) })
	rewriteTicket(t, p2, func(s string) string { return strings.Replace(s, "WarnNeedle second", "WarnNeedle neighbor", 1) })
	name := filepath.Base(p1)
	code, so, se, logText := runWithLog(t, []string{"search", "neighbor"}, map[string]string{"TICKETS_DIR": dir, "TICKET_LANG": "en", "USER": "tester"})
	idxCheck(t, code == 0 && strings.Contains(so, "T-0002") && !strings.Contains(so, "T-0001"), "search = %d stdout=%q stderr=%q", code, so, se)
	wantStderr := "ticket: " + name + ": not readable\n"
	idxCheck(t, se == wantStderr, "stderr = %q, want %q", se, wantStderr)
	wantWarnRecords(t, logText, warnLine(name, "not-readable"))
	dump, dse, dcode := runDeleteCLI(t, dir, "en", "index", "dump", "--json")
	idxCheck(t, dcode == 0 && dse == "" && !strings.Contains(dump, "T-0001") && strings.Contains(dump, "T-0002"), "dump = %d stdout=%q stderr=%q", dcode, dump, dse)
}

func TestSearch_IndexUsesIndexOnceAndSetCurrent(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "OnceNeedle item")
	_, se, code := runDeleteCLI(t, dir, "en", "set", "1", "done")
	idxCheck(t, code == 0 && se == "", "set = %d stderr=%q", code, se)
	calls := 0
	prev := syncIndex
	syncIndex = func(dir string, allowWrite bool) index.SyncResult { calls++; return prev(dir, allowWrite) }
	t.Cleanup(func() { syncIndex = prev })
	so, se, code := runSearchCLI(t, dir, "en", "OnceNeedle")
	idxCheck(t, code == 0 && se == "" && calls == 1 && strings.Contains(so, "T-0001  done"), "search = %d calls=%d stdout=%q stderr=%q", code, calls, so, se)
	status, _, err := index.Inspect(dir)
	idxCheck(t, err == nil && status.Pending == 0, "Inspect = %+v err=%v", status, err)
}

func TestSearch_IndexCorruptFallback(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "CorruptNeedle item")
	idxCheck(t, os.WriteFile(filepath.Join(dir, index.IndexName), []byte("corrupt"), 0o600) == nil, "corrupt")
	so, se, code := runSearchCLI(t, dir, "en", "CorruptNeedle")
	idxCheck(t, code == 0 && strings.Contains(so, "T-0001") && se == warnIndexFallback(domain.LangEN)+"\n", "search = %d stdout=%q stderr=%q", code, so, se)
	loadSnap(t, dir)
}

func TestSearch_IndexWriteFailure(t *testing.T) {
	dir := resolvedTempDir(t)
	newTicketPath(t, dir, "en", "WriteNeedle item")
	writeErr := errors.New("disk full")
	prev := syncIndex
	syncIndex = func(dir string, allowWrite bool) index.SyncResult {
		res := prev(dir, allowWrite)
		res.WriteErr = writeErr
		return res
	}
	t.Cleanup(func() { syncIndex = prev })
	so, se, code := runSearchCLI(t, dir, "en", "WriteNeedle")
	idxCheck(t, code == 0 && strings.Contains(so, "T-0001") && se == warnIndexWriteFailed(domain.LangEN, writeErr)+"\n", "search = %d stdout=%q stderr=%q", code, so, se)
}

func TestSearch_IndexRebuildFailureThenSearch(t *testing.T) {
	dir := resolvedTempDir(t)
	p := newTicketPath(t, dir, "en", "RepairNeedle item")
	runSearchCLI(t, dir, "en", "RepairNeedle")
	oldHash := shaFile(t, filepath.Join(dir, index.IndexName))
	rewriteTicket(t, p, func(s string) string { return strings.Replace(s, "RepairNeedle item", "RepairNeedle changed", 1) })
	prevSave := indexRebuildSave
	indexRebuildSave = func(string, *index.Snapshot, []index.Source) error { return errors.New("disk full") }
	t.Cleanup(func() { indexRebuildSave = prevSave })
	_, se, code := runDeleteCLI(t, dir, "en", "index", "rebuild")
	idxCheck(t, code != 0 && se != "" && shaFile(t, filepath.Join(dir, index.IndexName)) == oldHash, "rebuild = %d stderr=%q", code, se)
	indexRebuildSave = prevSave
	so, se, code := runSearchCLI(t, dir, "en", "changed")
	idxCheck(t, code == 0 && se == "" && strings.Contains(so, "T-0001"), "search = %d stdout=%q stderr=%q", code, so, se)
	loadSnap(t, dir)
	idxCheck(t, shaFile(t, filepath.Join(dir, index.IndexName)) != oldHash, "index not repaired")
}
