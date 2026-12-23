package cli_test

// WHY: T-0006 — the 423-line file exceeded the file-size gate; the JSON DTO
// shape and the rejection matrix move here, sharing the fixture helpers of
// cmd_list_type_priority_test.go.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// fixtureCreatedLayout is how the Created meta line stores the timestamp.
const fixtureCreatedLayout = "2006-01-02 15:04"

// fixtureCreatedRegexp captures the timestamp of the Created meta line.
var fixtureCreatedRegexp = regexp.MustCompile(`(?m)^- Created \(Создан\): (\d{4}-\d{2}-\d{2} \d{2}:\d{2})`)

// fixtureCreated returns the Created value of ticket num as written on disk,
// so a JSON assertion can compare against the fixture itself instead of an
// arbitrary time.
func fixtureCreated(t *testing.T, dir string, num int) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, fmt.Sprintf("T-%04d-*.md", num)))
	if err != nil {
		t.Fatalf("glob T-%04d: %v", num, err)
	}
	if len(matches) != 1 {
		t.Fatalf("T-%04d files = %v, want exactly 1", num, matches)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read %s: %v", matches[0], err)
	}
	m := fixtureCreatedRegexp.FindStringSubmatch(string(data))
	if m == nil {
		t.Fatalf("no Created meta line in %s", matches[0])
	}
	return m[1]
}

// TestListTypePriorityJSONShape pins the DTO: exactly the 6 documented field
// names and the real fixture values (number/status/type/priority/title and a
// created timestamp that matches the ticket file), not merely a field count.
func TestListTypePriorityJSONShape(t *testing.T) {
	dir, env := setupTypePriorityStore(t)
	out, errOut, code := runList(t, env, "all", "--type", "BUG", "--priority", "high", "--json")
	if code != 0 {
		t.Fatalf("JSON list = %d, stderr: %q", code, errOut)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("JSON decode: %v (raw %q)", err, out)
	}
	// The AND of type+priority must return exactly the two BUG/high tickets,
	// each with its own status: T-0001 open and T-0005 wip.
	want := map[int]struct{ status, title string }{
		1: {"open", "bug high"},
		5: {"wip", "bug high wip"},
	}
	if len(rows) != len(want) {
		t.Fatalf("JSON rows = %d, want %d (raw %q)", len(rows), len(want), out)
	}
	seen := make(map[int]bool, len(rows))
	for _, row := range rows {
		if len(row) != 6 {
			t.Errorf("JSON row has %d fields, want 6: %v", len(row), row)
		}
		for _, k := range []string{"number", "status", "type", "priority", "title", "created"} {
			if _, ok := row[k]; !ok {
				t.Errorf("JSON row missing field %q: %v", k, row)
			}
		}
		for _, k := range []string{"details", "who", "project", "comments", "lang"} {
			if _, ok := row[k]; ok {
				t.Errorf("JSON row has unexpected field %q: %v", k, row)
			}
		}
		numF, ok := row["number"].(float64)
		if !ok {
			t.Fatalf("JSON number is not a JSON number: %T (%v)", row["number"], row)
		}
		num := int(numF)
		exp, ok := want[num]
		if !ok {
			t.Fatalf("unexpected ticket in JSON: T-%04d (%v)", num, row)
		}
		seen[num] = true
		if row["type"] != "BUG" || row["priority"] != "high" {
			t.Errorf("T-%04d type/priority = %v/%v, want BUG/high", num, row["type"], row["priority"])
		}
		if row["status"] != exp.status {
			t.Errorf("T-%04d status = %v, want %q", num, row["status"], exp.status)
		}
		if row["title"] != exp.title {
			t.Errorf("T-%04d title = %v, want %q", num, row["title"], exp.title)
		}
		created, ok := row["created"].(string)
		if !ok {
			t.Fatalf("T-%04d created is not a string: %T", num, row["created"])
		}
		ts, err := time.Parse(time.RFC3339, created)
		if err != nil {
			t.Errorf("T-%04d created not RFC3339: %q (%v)", num, created, err)
			continue
		}
		if got, wantCreated := ts.Format(fixtureCreatedLayout), fixtureCreated(t, dir, num); got != wantCreated {
			t.Errorf("T-%04d created = %q, want the fixture value %q", num, got, wantCreated)
		}
	}
	for num := range want {
		if !seen[num] {
			t.Errorf("JSON output missing T-%04d: %q", num, out)
		}
	}
}

// TestListTypePriorityErrors pins every rejection, in both locales, and the
// error precedence (flags → positional → enum → store).
func TestListTypePriorityErrors(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantRU   string
		wantEN   string
		wantCode int
	}{
		{"bad type", []string{"--type", "BUGX"}, "тип — один из: BUG OPS TD ENH", "type must be one of: BUG OPS TD ENH", 1},
		{"bad priority", []string{"--priority", "urgent"}, "приоритет — один из: low normal high", "priority must be one of: low normal high", 1},
		{"type without value", []string{"--type"}, "флаг --type требует значение", "flag --type requires a value", 1},
		{"priority without value", []string{"--priority"}, "флаг --priority требует значение", "flag --priority requires a value", 1},
		{"type equals form", []string{"--type=BUG"}, "неизвестный флаг: --type=BUG", "unknown flag: --type=BUG", 1},
		{"priority equals form", []string{"--priority=high"}, "неизвестный флаг: --priority=high", "unknown flag: --priority=high", 1},
		{"empty type", []string{"--type", ""}, "тип — один из: BUG OPS TD ENH", "type must be one of: BUG OPS TD ENH", 1},
		{"empty priority", []string{"--priority", ""}, "приоритет — один из: low normal high", "priority must be one of: low normal high", 1},
		{"status as type", []string{"--type", "open"}, "тип — один из: BUG OPS TD ENH", "type must be one of: BUG OPS TD ENH", 1},
		{"flag as type value", []string{"--type", "--json"}, "тип — один из: BUG OPS TD ENH", "type must be one of: BUG OPS TD ENH", 1},
		{"status beats type", []string{"bogus", "--type", "BUGX"}, "фильтр — один из: active open wip done closed archive deleted all", "filter must be one of: active open wip done closed archive deleted all", 1},
		{"positional count beats type", []string{"open", "extra", "--type", "BUGX"}, "список принимает не более одного аргумента (фильтр)", "list accepts at most one argument (filter)", 1},
		// Parse-time flag errors beat every later validation: a dangling
		// --type after a bad status is reported as a missing value, not as a
		// bad status (flags → positional → enum → store).
		{"missing type value beats bad status", []string{"bogus", "--type"}, "флаг --type требует значение", "flag --type requires a value", 1},
		{"missing priority value beats bad status", []string{"bogus", "--priority"}, "флаг --priority требует значение", "flag --priority requires a value", 1},
		{"unknown flag beats bad type", []string{"--nope", "--type", "BUGX"}, "неизвестный флаг: --nope", "unknown flag: --nope", 1},
		{"unknown flag beats bad status", []string{"bogus", "--nope"}, "неизвестный флаг: --nope", "unknown flag: --nope", 1},
		// Enum order: type is validated before priority, so a run with both
		// values bad reports the type.
		{"type enum beats priority enum", []string{"--priority", "urgent", "--type", "BUGX"}, "тип — один из: BUG OPS TD ENH", "type must be one of: BUG OPS TD ENH", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name+"/ru", func(t *testing.T) {
			_, env := setupTypePriorityStore(t)
			out, errOut, code := runList(t, env, tc.args...)
			if code != tc.wantCode {
				t.Fatalf("code = %d, want %d (stderr %q)", code, tc.wantCode, errOut)
			}
			if out != "" {
				t.Errorf("stdout = %q, want empty on an error path", out)
			}
			if !strings.Contains(errOut, tc.wantRU) {
				t.Errorf("stderr = %q, want substring %q", errOut, tc.wantRU)
			}
		})
		t.Run(tc.name+"/en", func(t *testing.T) {
			_, env := setupTypePriorityStore(t)
			env["TICKET_LANG"] = "en"
			out, errOut, code := runList(t, env, tc.args...)
			if code != tc.wantCode {
				t.Fatalf("code = %d, want %d (stderr %q)", code, tc.wantCode, errOut)
			}
			if out != "" {
				t.Errorf("stdout = %q, want empty on an error path", out)
			}
			if !strings.Contains(errOut, tc.wantEN) {
				t.Errorf("stderr = %q, want substring %q", errOut, tc.wantEN)
			}
			assertNoCyrillic(t, "en stderr", errOut)
			assertNoCyrillic(t, "en stdout", out)
		})
	}
}
