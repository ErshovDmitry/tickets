package cli_test

// T-0188 / GitHub #21: `ticket list --type` and `--priority` value flags.
// Everything runs through the black-box cli.Run entry against t.TempDir()
// stores — never the real tickets/ directory.

import (
	"bytes"
	"strings"
	"testing"

	"ticket/internal/cli"
)

// setupTypePriorityStore seeds five tickets with distinct type/priority/
// project/status combinations and archives the TD/normal one, so the fixture
// covers the main directory and tickets/archive/:
//
//	T-0001  open  BUG  high    projA  (main)
//	T-0002  open  OPS  low     projB  (main)
//	T-0003  done  TD   normal  projA  (archive)
//	T-0004  open  ENH  high    projB  (main)
//	T-0005  wip   BUG  high    projA  (main; differs from T-0001 by status only)
func setupTypePriorityStore(t *testing.T) (string, map[string]string) {
	t.Helper()
	dir := t.TempDir()
	env := map[string]string{"TICKETS_DIR": dir}
	seed := []struct {
		title, typ, prio, project string
	}{
		{"bug high", "BUG", "high", "projA"},
		{"ops low", "OPS", "low", "projB"},
		{"td normal", "TD", "normal", "projA"},
		{"enh high", "ENH", "high", "projB"},
		{"bug high wip", "BUG", "high", "projA"},
	}
	for i, s := range seed {
		var stdout, stderr bytes.Buffer
		args := []string{"new", s.title, "-t", s.typ, "-p", s.prio, "-P", s.project}
		if code := cli.Run(args, env, &stdout, &stderr); code != 0 {
			t.Fatalf("seed new #%d = %d, stderr: %q", i+1, code, stderr.String())
		}
	}
	// T-0003 goes to archive/; T-0005 becomes the status twin of T-0001.
	for _, fix := range []struct{ num, state string }{{"3", "done"}, {"5", "wip"}} {
		var stdout, stderr bytes.Buffer
		if code := cli.Run([]string{"set", fix.num, fix.state, "fixture"}, env, &stdout, &stderr); code != 0 {
			t.Fatalf("set %s %s = %d, stderr: %q", fix.num, fix.state, code, stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	stdout.Reset()
	stderr.Reset()
	if code := cli.Run([]string{"archive"}, env, &stdout, &stderr); code != 0 {
		t.Fatalf("archive = %d, stderr: %q", code, stderr.String())
	}
	return dir, env
}

// runList invokes `list` with args and returns stdout, stderr, exit code.
func runList(t *testing.T, env map[string]string, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.Run(append([]string{"list"}, args...), env, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

// TestListTypeFilter checks --type alone (AND default status active).
func TestListTypeFilter(t *testing.T) {
	_, env := setupTypePriorityStore(t)
	out, errOut, code := runList(t, env, "--type", "BUG")
	if code != 0 {
		t.Fatalf("list --type BUG = %d, stderr: %q", code, errOut)
	}
	if !strings.Contains(out, "T-0001") {
		t.Errorf("list --type BUG missing T-0001: %q", out)
	}
	for _, banned := range []string{"T-0002", "T-0003", "T-0004"} {
		if strings.Contains(out, banned) {
			t.Errorf("list --type BUG leaked %s: %q", banned, out)
		}
	}
}

// TestListPriorityFilter checks --priority alone.
func TestListPriorityFilter(t *testing.T) {
	_, env := setupTypePriorityStore(t)
	out, errOut, code := runList(t, env, "--priority", "high")
	if code != 0 {
		t.Fatalf("list --priority high = %d, stderr: %q", code, errOut)
	}
	if !strings.Contains(out, "T-0001") || !strings.Contains(out, "T-0004") {
		t.Errorf("list --priority high missing high-priority tickets: %q", out)
	}
	if strings.Contains(out, "T-0002") || strings.Contains(out, "T-0003") {
		t.Errorf("list --priority high leaked non-high tickets: %q", out)
	}
}

// TestListTypePriorityAndStatusAndProject checks the full AND combination.
func TestListTypePriorityAndStatusAndProject(t *testing.T) {
	_, env := setupTypePriorityStore(t)
	out, errOut, code := runList(t, env, "open", "-P", "projA", "--type", "BUG", "--priority", "high")
	if code != 0 {
		t.Fatalf("combined list = %d, stderr: %q", code, errOut)
	}
	if !strings.Contains(out, "T-0001") {
		t.Errorf("combined list missing T-0001: %q", out)
	}
	for _, banned := range []string{"T-0002", "T-0003", "T-0004"} {
		if strings.Contains(out, banned) {
			t.Errorf("combined list leaked %s: %q", banned, out)
		}
	}
	// T-0005 is BUG/high/projA exactly like T-0001, so it survives the
	// type+priority+-P legs; only the `open` status leg can exclude it.
	if strings.Contains(out, "T-0005") {
		t.Errorf("combined list (open) leaked wip T-0005: the status leg is not applied: %q", out)
	}
	// Proof that the exclusion above is caused by status alone: the very
	// same type/priority/-P query with status wip returns T-0005, not T-0001.
	out, errOut, code = runList(t, env, "wip", "-P", "projA", "--type", "BUG", "--priority", "high")
	if code != 0 {
		t.Fatalf("combined list (wip) = %d, stderr: %q", code, errOut)
	}
	if !strings.Contains(out, "T-0005") {
		t.Errorf("combined list (wip) missing T-0005: %q", out)
	}
	if strings.Contains(out, "T-0001") {
		t.Errorf("combined list (wip) leaked open T-0001: %q", out)
	}
	// One negative leg proves the priority leg is really applied: same
	// status/project/type but the wrong priority must be empty.
	out, errOut, code = runList(t, env, "open", "-P", "projA", "--type", "BUG", "--priority", "low")
	if code != 0 {
		t.Fatalf("combined list (low) = %d, stderr: %q", code, errOut)
	}
	if strings.Contains(out, "T-0001") {
		t.Errorf("combined list with --priority low showed a high ticket: %q", out)
	}
}

// TestListTypePriorityArchive checks that both filters apply to archive,
// where the status leg is intentionally not evaluated.
func TestListTypePriorityArchive(t *testing.T) {
	_, env := setupTypePriorityStore(t)
	out, errOut, code := runList(t, env, "archive", "--type", "TD", "--priority", "normal")
	if code != 0 {
		t.Fatalf("list archive --type TD --priority normal = %d, stderr: %q", code, errOut)
	}
	if !strings.Contains(out, "T-0003") {
		t.Errorf("list archive filters missing T-0003: %q", out)
	}
	if strings.Contains(out, "T-0001") || strings.Contains(out, "T-0004") {
		t.Errorf("list archive filters leaked main-dir tickets: %q", out)
	}
	// Negative leg inside the archive source: nothing there is BUG/high
	// (only T-0003 TD/normal), so the AND of both value flags must be empty
	// while exit stays 0 and the pinned notice names every active filter.
	out, errOut, code = runList(t, env, "archive", "--type", "BUG", "--priority", "high")
	if code != 0 {
		t.Fatalf("list archive --type BUG --priority high = %d, stderr: %q", code, errOut)
	}
	if strings.Contains(out, "T-0003") {
		t.Errorf("archive negative leg leaked T-0003: %q", out)
	}
	wantEmpty := "Нет тикетов (archive --type BUG --priority high)."
	if !strings.Contains(out, wantEmpty) {
		t.Errorf("archive negative leg stdout = %q, want %q", out, wantEmpty)
	}
}

// TestListTypePriorityRepeatLastWins: repeating --type/--priority is not an
// error; the last value wins (an invalid earlier value is overwritten too).
func TestListTypePriorityRepeatLastWins(t *testing.T) {
	_, env := setupTypePriorityStore(t)
	out, errOut, code := runList(t, env, "all", "--type", "OPS", "--type", "BUG", "--priority", "low", "--priority", "high")
	if code != 0 {
		t.Fatalf("repeated filters = %d, stderr: %q", code, errOut)
	}
	// Repeating a value flag is silent: no warning, no ambiguity note.
	if errOut != "" {
		t.Errorf("repeated filters stderr = %q, want empty", errOut)
	}
	if !strings.Contains(out, "T-0001") {
		t.Errorf("repeated filters (last wins) missing T-0001: %q", out)
	}
	if strings.Contains(out, "T-0002") {
		t.Errorf("repeated filters kept the overwritten OPS/low value: %q", out)
	}

	// An earlier invalid value is fully overwritten by the last one and is
	// never validated (BOGUS would be rejected on its own).
	out, errOut, code = runList(t, env, "all", "--type", "BOGUS", "--type", "BUG", "--priority", "nope", "--priority", "high")
	if code != 0 {
		t.Fatalf("repeated flags with invalid first = %d, stderr: %q", code, errOut)
	}
	if errOut != "" {
		t.Errorf("repeated flags stderr = %q, want empty (overwritten values must not be validated)", errOut)
	}
	if !strings.Contains(out, "T-0001") || !strings.Contains(out, "T-0005") {
		t.Errorf("repeated flags last-wins missing BUG/high rows: %q", out)
	}
	if strings.Contains(out, "T-0002") || strings.Contains(out, "T-0004") {
		t.Errorf("repeated flags kept an overwritten value: %q", out)
	}
}

// TestListRepeatJsonStillError: --json stays a bare flag and keeps its
// duplicate rejection.
func TestListRepeatJsonStillError(t *testing.T) {
	_, env := setupTypePriorityStore(t)
	_, errOut, code := runList(t, env, "--json", "--type", "BUG", "--json")
	if code != 1 {
		t.Fatalf("list --json ... --json = %d, want 1", code)
	}
	if !strings.Contains(errOut, "повторный флаг --json") {
		t.Errorf("stderr = %q, want repeated --json rejection", errOut)
	}
}

// TestListTypePriorityEmptyPlain: the plain "no tickets" line names every
// active filter, exit stays 0.
func TestListTypePriorityEmptyPlain(t *testing.T) {
	_, env := setupTypePriorityStore(t)
	out, errOut, code := runList(t, env, "done", "-P", "projA", "--type", "BUG", "--priority", "low")
	if code != 0 {
		t.Fatalf("empty plain list = %d, stderr: %q", code, errOut)
	}
	want := "Нет тикетов (done -P projA --type BUG --priority low)."
	if !strings.Contains(out, want) {
		t.Errorf("stdout = %q, want %q", out, want)
	}
}

// TestListTypePriorityEmptyJSON: filtered JSON is `[]`, not null.
func TestListTypePriorityEmptyJSON(t *testing.T) {
	_, env := setupTypePriorityStore(t)
	out, errOut, code := runList(t, env, "done", "--type", "BUG", "--json")
	if code != 0 {
		t.Fatalf("empty JSON list = %d, stderr: %q", code, errOut)
	}
	if got := strings.TrimSpace(out); got != "[]" {
		t.Errorf("filtered empty JSON = %q, want []", got)
	}
}
