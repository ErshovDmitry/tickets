package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"ticket/internal/domain"
	"ticket/internal/store"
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
	wantRaw := `[{"number":1,"status":"open","location":"main","type":"BUG","title":"QuasarCross main item","sections":["title","summary"],"snippet":"QuasarCross main item"}]` + "\n"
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
	for _, k := range []string{"number", "status", "location", "type", "title", "sections", "snippet"} {
		if _, ok := arr[0][k]; !ok {
			t.Errorf("missing key %q", k)
		}
	}
	if arr[0]["number"] != float64(1) || arr[0]["status"] != "open" || arr[0]["location"] != "main" ||
		arr[0]["type"] != "BUG" || arr[0]["title"] != "QuasarCross main item" || arr[0]["snippet"] != "QuasarCross main item" {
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
		if all[i]["location"] != loc {
			t.Errorf("row %d location = %v, want %s", i, all[i]["location"], loc)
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
	code := writeSearchResult(searchOptions{jsonMode: true}, []store.SearchHit{{
		Number: 1, Sections: nil,
	}}, domain.LangEN, failSearchWriter{}, &errb)
	if code != exitError || errb.String() == "" {
		t.Errorf("encode error: code=%d stderr=%q, want exitError and message", code, errb.String())
	}

	out.Reset()
	writeSearchHitRow(&out, store.SearchHit{Number: 3, Status: "open", Location: "main", Type: "TD", Title: "T", Sections: []string{"title"}, Snippet: ""})
	if want := "T-0003  open     main     TD: T\n    [title]\n"; out.String() != want {
		t.Errorf("empty snippet row = %q, want %q (no trailing space)", out.String(), want)
	}
}
