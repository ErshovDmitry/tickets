package cli_test

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// zeroCreatedFixture drops the Created metadata line so the parsed ticket has
// a zero Created date and trips the incomplete-meta guard (T-0018).
func zeroCreatedFixture(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	lines := strings.Split(string(body), "\n")
	kept := lines[:0]
	for _, line := range lines {
		if !strings.HasPrefix(line, "- Created") {
			kept = append(kept, line)
		}
	}
	out := []byte(strings.Join(kept, "\n"))
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return out
}

func TestCmdNormalize_IncompleteExitCode(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mixed  bool
		dryRun bool
		runs   int
	}{
		{"single-idempotent", false, false, 2},
		{"mixed-batch", true, false, 1},
		{"dry-run", true, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := normalizeEnv(t)
			good := ""
			var goodLegacy []byte
			if tc.mixed {
				good = seedNormalizeTicket(t, env, "Legacy good")
				goodLegacy = delintTicket(t, good)
			}
			path := seedNormalizeTicket(t, env, "Missing created")
			before := zeroCreatedFixture(t, path)
			sumBefore := sha256.Sum256(before)
			args := []string{"normalize"}
			if tc.dryRun {
				args = append(args, "--dry-run")
			}
			wantOut := ""
			if tc.mixed {
				wantOut = good + "\n"
			}
			for run := 1; run <= tc.runs; run++ {
				stdout, stderr, code := runNormalizeCLI(t, args, env)
				if code != 1 {
					t.Fatalf("run %d: normalize = %d, want 1; stderr: %q", run, code, stderr)
				}
				if stdout != wantOut {
					t.Errorf("run %d: stdout = %q, want %q", run, stdout, wantOut)
				}
				if !strings.Contains(stderr, "ticket: "+filepath.Base(path)+":") ||
					!strings.Contains(stderr, "incomplete metadata, file left unchanged") {
					t.Errorf("run %d: stderr = %q, want incomplete-meta warning", run, stderr)
				}
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(after, before) || sha256.Sum256(after) != sumBefore {
				t.Errorf("skipped file changed: bytes equal=%v sha equal=%v err=%v", bytes.Equal(after, before), sha256.Sum256(after) == sumBefore, err)
			}
			if tc.mixed {
				goodAfter, rerr := os.ReadFile(good)
				unchanged := bytes.Equal(goodAfter, goodLegacy)
				if rerr != nil || unchanged == !tc.dryRun {
					t.Errorf("normalizable file rewrite mismatch: unchanged=%v dryRun=%v err=%v", unchanged, tc.dryRun, rerr)
				}
			}
		})
	}
}
