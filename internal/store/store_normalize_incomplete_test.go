package store

import (
	"bytes"
	"strings"
	"testing"
)

func TestNormalize_IncompleteSkippedCounter(t *testing.T) {
	s, dir := newStore(t)
	goodPath, _ := canonicalNormalize(t, s, dir)
	goodLegacy := delint(mustRead(t, dir, 1))
	writeTicketFileBytes(t, dir, "T-0001-open.md", goodLegacy)

	tk := normalizeTicket("tickets")
	tk.Number = 2
	var kept []string
	for line := range strings.SplitSeq(string(renderTicket(t, tk)), "\n") {
		if !strings.HasPrefix(line, "- Created") {
			kept = append(kept, line)
		}
	}
	incompleteBody := []byte(strings.Join(kept, "\n"))
	writeTicketFileBytes(t, dir, "T-0002-open.md", incompleteBody)
	bashBody := []byte("# T-0003 · ENH: Bash era\n\n- Статус: open\n- Приоритет: normal\n- Проект: tickets\n\n## Краткое описание\n\nBody.\n")
	writeTicketFileBytes(t, dir, "T-0003-open.md", bashBody)

	dry, err := s.Normalize(NormalizeOptions{DryRun: true})
	if err != nil {
		t.Fatalf("Normalize dry-run: %v", err)
	}
	if dry.IncompleteSkipped != 1 || len(dry.Changed) != 1 || dry.Changed[0] != goodPath {
		t.Fatalf("dry-run IncompleteSkipped = %d, Changed = %v; want 1 and [%s]", dry.IncompleteSkipped, dry.Changed, goodPath)
	}
	if got := mustRead(t, dir, 1); !bytes.Equal(got, goodLegacy) {
		t.Fatalf("dry-run rewrote normalizable file")
	}

	res, err := s.Normalize(NormalizeOptions{})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if res.IncompleteSkipped != 1 {
		t.Errorf("IncompleteSkipped = %d, want 1 (unrecognized-meta must not count)", res.IncompleteSkipped)
	}
	if !strings.Contains(string(mustRead(t, dir, 1)), "\n\n## ") {
		t.Errorf("normalizable file was not rewritten")
	}
	if got := mustRead(t, dir, 2); !bytes.Equal(got, incompleteBody) {
		t.Errorf("incomplete file was modified")
	}

	s2, dir2 := newStore(t)
	writeTicketFileBytes(t, dir2, "T-0003-open.md", bashBody)
	if onlyBash, berr := s2.Normalize(NormalizeOptions{}); berr != nil || onlyBash.IncompleteSkipped != 0 {
		t.Errorf("bash-only IncompleteSkipped = %d (err %v), want 0", onlyBash.IncompleteSkipped, berr)
	}
}
