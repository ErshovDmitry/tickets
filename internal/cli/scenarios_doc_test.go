package cli_test

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type scenarioBlock struct {
	heading string
	ordinal int
	body    string
}

type scenarioExpect struct {
	code   int
	stdout []string
	stderr []string
}

// WHY: the key is "<## heading>/<ordinal inside that heading>": a block added
// to the document without an expectation, or an expectation whose block
// disappeared, fails instead of silently going unchecked.
var scenarioExpects = map[string]scenarioExpect{
	"Cross-project/1":                          {code: 0, stdout: []string{"T-0001  open     BUG: Cross-project entry"}, stderr: []string{"project 'otherproj' is seen for the first time"}},
	"Project registry and the general store/1": {code: 0, stdout: []string{"ticket: project alpha added", "/home/.config/ticket/tickets"}},
	"Project registry and the general store/2": {code: 0, stdout: []string{"selected=- tier=none path=-", "T-0001  general     open     BUG: general note", "T-0007  beta        open     BUG: beta ticket 7"}, stderr: []string{"project 'beta' is seen for the first time"}},
	"Archive workflow/1":                       {code: 0, stdout: []string{"proj/tickets/archive/T-0006-done.md", "T-0006  done     BUG: ticket 6", "proj/tickets/T-0007-wip.md"}, stderr: []string{"project 'proj' is seen for the first time"}},
	"Long comments from a file or stdin/1":     {code: 0, stdout: []string{"proj/tickets/T-0007-wip.md", "proj/tickets/T-0007-done.md"}, stderr: []string{"project 'proj' is seen for the first time"}},
	"Delete lifecycle/1":                       {code: 1, stdout: []string{"proj/tickets/deleted/T-0007-deleted.md", "T-0006  deleted  BUG: ticket 6", "- Status: deleted"}, stderr: []string{"project 'proj' is seen for the first time", "no terminal to confirm on; re-run with --yes (nothing was changed)"}},
}

func TestScenariosDocBlocks(t *testing.T) {
	requireBin(t)
	// WHY: the blocks reach the general store through ~/.config/ticket/tickets,
	// which equals os.UserConfigDir()/ticket/tickets only on Linux.
	if runtime.GOOS != "linux" {
		t.Skipf("scenario blocks assume the XDG config layout; GOOS=%s", runtime.GOOS)
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skipf("bash not found on PATH: %v", err)
	}
	blocks := extractBashBlocks(t, filepath.Join(requireModuleRoot(t), "docs", "scenarios.md"))
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("os.UserConfigDir: %v", err)
	}
	registry := filepath.Join(configDir, "ticket")
	before, existed, err := snapshotLive(registry)
	if err != nil {
		t.Fatalf("snapshot %s: %v", registry, err)
	}
	pending := maps.Clone(scenarioExpects)
	for _, block := range blocks {
		key := fmt.Sprintf("%s/%d", block.heading, block.ordinal)
		t.Run(key, func(t *testing.T) {
			expect, ok := pending[key]
			if !ok {
				t.Fatalf("no expectation for block %q: add one or fix the document", key)
			}
			delete(pending, key)
			stdout, stderr, code := runScenarioBlock(t, bash, t.TempDir(), block.body)
			if code != expect.code {
				t.Errorf("exit code = %d, want %d\nstdout:\n%s\nstderr:\n%s", code, expect.code, stdout, stderr)
			}
			assertStream(t, "stdout", stdout, expect.stdout)
			assertStream(t, "stderr", stderr, expect.stderr)
		})
	}
	for key := range pending {
		t.Errorf("expectation %q has no block in docs/scenarios.md", key)
	}
	assertUntouched(t, registry, before, existed)
}

func TestScenariosRuMirrorsEn(t *testing.T) {
	root := requireModuleRoot(t)
	en := commandLines(extractBashBlocks(t, filepath.Join(root, "docs", "scenarios.md")))
	ru := commandLines(extractBashBlocks(t, filepath.Join(root, "docs", "ru", "scenarios.md")))
	if len(en) != len(ru) {
		t.Fatalf("command lines: EN %d, RU %d — docs/ru/scenarios.md must carry the same bash blocks", len(en), len(ru))
	}
	for i := range en {
		if en[i] != ru[i] {
			t.Errorf("command line %d differs:\nEN: %s\nRU: %s", i+1, en[i], ru[i])
		}
	}
}

func extractBashBlocks(t *testing.T, path string) []scenarioBlock {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var blocks []scenarioBlock
	var body []string
	heading, ordinal, open := "", 0, false
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case open && trimmed == "```":
			open = false
			ordinal++
			blocks = append(blocks, scenarioBlock{heading, ordinal, strings.Join(body, "\n") + "\n"})
		case open:
			body = append(body, line)
		case trimmed == "```bash":
			open, body = true, nil
		case strings.HasPrefix(line, "## "):
			if h := strings.TrimSpace(line[3:]); h != heading {
				heading, ordinal = h, 0
			}
		}
	}
	return blocks
}

func commandLines(blocks []scenarioBlock) []string {
	var out []string
	for _, block := range blocks {
		for _, line := range strings.Split(block.body, "\n") {
			if i := strings.Index(line, " #"); i >= 0 {
				line = line[:i]
			}
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				out = append(out, line)
			}
		}
	}
	return out
}

func runScenarioBlock(t *testing.T, bash, sandbox, body string) (string, string, int) {
	t.Helper()
	// WHY: the upward scan stops at os.TempDir(), so the child must agree with
	// the test process on the temp root that holds the sandbox.
	tmp, err := filepath.Abs(os.TempDir())
	if err != nil {
		t.Fatalf("abs temp dir: %v", err)
	}
	home := filepath.Join(sandbox, "home")
	cmd := exec.Command(bash, "-c", body)
	cmd.Dir = sandbox
	cmd.Env = []string{
		"PATH=" + filepath.Dir(ticketBin) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"SANDBOX=" + sandbox,
		"TICKET_LANG=en",
		"TMPDIR=" + tmp,
		"TMP=" + tmp,
		"TEMP=" + tmp,
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	var exitErr *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("run block: %v", err)
	}
	code := 0
	if exitErr != nil {
		code = exitErr.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

func assertStream(t *testing.T, name, got string, want []string) {
	t.Helper()
	if len(want) == 0 && got != "" {
		t.Errorf("%s = %q, want empty", name, got)
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%s missing %q; got:\n%s", name, w, got)
		}
	}
}

// WHY: <config>/ticket is the only path these blocks can write outside the
// sandbox (registry, general store, backups), so its snapshot is the proof
// that the real user config stayed byte-identical.
func assertUntouched(t *testing.T, dir string, before map[string]string, existed bool) {
	t.Helper()
	after, existsAfter, err := snapshotLive(dir)
	if err != nil {
		t.Fatalf("re-snapshot %s: %v", dir, err)
	}
	if existed != existsAfter || (existed && !equalTrees(before, after)) {
		t.Fatalf("user config path %s changed during the run", dir)
	}
	t.Logf("user config path %s untouched (exists=%v, files=%d)", dir, existsAfter, len(after))
}
