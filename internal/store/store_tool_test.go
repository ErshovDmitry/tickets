package store

// Tests for the Tool writer-version slot (T-0263, GitHub #57): every
// rewriting command stamps "- Tool (Инструмент): ticket vX.Y.Z" when the
// Store is built with WithToolVersion; a Store without the option renders
// the pre-T-0263 bytes. Also pins the A2 normalize ordering (stamp only
// files that are rewritten anyway) and the version-skewed recover pair.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ticket/internal/domain"
)

const toolLineV220 = "- Tool (Инструмент): ticket v2.2.0"

// newToolStore builds a Store with the writer-version stamp enabled.
func newToolStore(t *testing.T, dir, version string) *Store {
	t.Helper()
	s, err := New(dir, WithToolVersion(version))
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	return s
}

func mustContainToolLine(t *testing.T, body []byte, want string) {
	t.Helper()
	if !strings.Contains(string(body), want+"\n") {
		t.Errorf("body missing Tool line %q:\n%s", want, body)
	}
}

func mustLackToolLine(t *testing.T, body []byte) {
	t.Helper()
	if strings.Contains(string(body), "- Tool") {
		t.Errorf("body unexpectedly carries a Tool line:\n%s", body)
	}
}

func TestCreateStampsToolSlot(t *testing.T) {
	s, dir := newStore(t)
	if _, err := s.Create(fakeTicket(0)); err != nil {
		t.Fatalf("Create: %v", err)
	}
	mustLackToolLine(t, mustRead(t, dir, 1))

	toolDir := t.TempDir()
	ts := newToolStore(t, toolDir, "2.2.0")
	if _, err := ts.Create(fakeTicket(0)); err != nil {
		t.Fatalf("Create: %v", err)
	}
	mustContainToolLine(t, mustRead(t, toolDir, 1), toolLineV220)

	devDir := t.TempDir()
	ds := newToolStore(t, devDir, "dev")
	if _, err := ds.Create(fakeTicket(0)); err != nil {
		t.Fatalf("Create: %v", err)
	}
	mustContainToolLine(t, mustRead(t, devDir, 1), "- Tool (Инструмент): ticket dev")
}

// stampVia runs one mutating command against a slot-less ticket through a
// tool-versioned Store and asserts the rewritten file carries the stamp.
func stampVia(t *testing.T, mutate func(s *Store, dir string)) {
	t.Helper()
	s, dir := newStore(t)
	if _, err := s.Create(fakeTicket(0)); err != nil {
		t.Fatalf("Create: %v", err)
	}
	mustLackToolLine(t, mustRead(t, dir, 1))
	mutate(newToolStore(t, dir, "2.2.0"), dir)
	matches, err := filepath.Glob(filepath.Join(dir, "T-0001-*.md"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("glob T-0001: %v (%v)", matches, err)
	}
	body, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	mustContainToolLine(t, body, toolLineV220)
}

func TestSetStatusStampsToolSlot(t *testing.T) {
	// Cross-status transition writes a new file.
	stampVia(t, func(s *Store, dir string) {
		if _, _, err := s.SetStatus(1, domain.StatusDone, "tester", "done"); err != nil {
			t.Fatalf("SetStatus: %v", err)
		}
	})
	// Same-status journal append rewrites in place.
	stampVia(t, func(s *Store, dir string) {
		if _, _, err := s.SetStatus(1, domain.StatusOpen, "tester", "note"); err != nil {
			t.Fatalf("SetStatus same-status: %v", err)
		}
	})
}

func TestEditStampsToolSlot(t *testing.T) {
	stampVia(t, func(s *Store, dir string) {
		title := "renamed"
		if _, err := s.Edit(1, EditOptions{Title: &title}, "tester"); err != nil {
			t.Fatalf("Edit: %v", err)
		}
	})
}

func TestAddCommentStampsToolSlot(t *testing.T) {
	stampVia(t, func(s *Store, dir string) {
		if _, err := s.AddComment(1, "working note", "tester"); err != nil {
			t.Fatalf("AddComment: %v", err)
		}
	})
}

func TestSetSectionStampsToolSlot(t *testing.T) {
	stampVia(t, func(s *Store, dir string) {
		if _, err := s.SetSection(1, domain.SectionComments, "section body", "tester"); err != nil {
			t.Fatalf("SetSection: %v", err)
		}
	})
}

func TestArchiveStampsToolSlot(t *testing.T) {
	s, dir := newStore(t)
	if _, err := s.Create(fakeTicket(0)); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, _, err := s.SetStatus(1, domain.StatusDone, "tester", "done"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	ts := newToolStore(t, dir, "2.2.0")
	if _, err := ts.Archive(1, "tester"); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "archive", "T-0001-done.md"))
	if err != nil {
		t.Fatalf("read archived: %v", err)
	}
	mustContainToolLine(t, body, toolLineV220)
}

func TestDeleteStampsToolSlot(t *testing.T) {
	s, dir := newStore(t)
	if _, err := s.Create(fakeTicket(0)); err != nil {
		t.Fatalf("Create: %v", err)
	}
	ts := newToolStore(t, dir, "2.2.0")
	if _, err := ts.Delete("1", false, "tester"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "deleted", "T-0001-deleted.md"))
	if err != nil {
		t.Fatalf("read deleted: %v", err)
	}
	mustContainToolLine(t, body, toolLineV220)
}

// TestNormalizeToolSlot pins the A2 ordering: a canonical slot-less file
// is a no-op even for a tool-versioned Store (dry-run finds nothing, a
// full run rewrites nothing), while a non-canonical slot-less file is
// rewritten — and stamped — in the same pass.
func TestNormalizeToolSlot(t *testing.T) {
	s, dir := newStore(t)
	p, canonical := canonicalNormalize(t, s, dir)
	mustLackToolLine(t, canonical)
	ts := newToolStore(t, dir, "2.2.0")

	res, err := ts.Normalize(NormalizeOptions{DryRun: true})
	if err != nil {
		t.Fatalf("Normalize dry-run: %v", err)
	}
	if len(res.Changed) != 0 {
		t.Errorf("dry-run on a canonical slot-less store changed %v, want none", res.Changed)
	}
	res, err = ts.Normalize(NormalizeOptions{})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if len(res.Changed) != 0 {
		t.Errorf("full run on a canonical slot-less store changed %v, want none", res.Changed)
	}
	if got := mustRead(t, dir, 1); string(got) != string(canonical) {
		t.Errorf("canonical slot-less file was rewritten for the stamp alone")
	}

	// Non-canonical (delinted) slot-less file: dry-run reports it without
	// writing; the full run rewrites AND stamps it.
	if err := os.WriteFile(p, delint(canonical), 0o644); err != nil {
		t.Fatalf("write delinted: %v", err)
	}
	res, err = ts.Normalize(NormalizeOptions{DryRun: true})
	if err != nil {
		t.Fatalf("Normalize dry-run: %v", err)
	}
	if len(res.Changed) != 1 {
		t.Fatalf("dry-run changed %v, want the delinted file", res.Changed)
	}
	mustLackToolLine(t, mustRead(t, dir, 1))
	res, err = ts.Normalize(NormalizeOptions{})
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if len(res.Changed) != 1 {
		t.Fatalf("full run changed %v, want the delinted file", res.Changed)
	}
	mustContainToolLine(t, mustRead(t, dir, 1), toolLineV220)
}

// TestRecoverPairAcrossToolVersions pins the crashSignature fix: the two
// halves of an interrupted commit stamped by DIFFERENT binary versions
// still form a recoverable pair — the Tool slot is blanked before the
// render comparison, never stamped.
func TestRecoverPairAcrossToolVersions(t *testing.T) {
	dir := t.TempDir()
	s1 := newToolStore(t, dir, "2.2.0")
	if _, err := s1.Create(fakeTicket(0)); err != nil {
		t.Fatalf("Create: %v", err)
	}
	oldPath := filepath.Join(dir, "T-0001-open.md")
	newPath := filepath.Join(dir, domain.Filename(1, domain.StatusDone))

	s2 := newToolStore(t, dir, "2.3.0")
	orig := removeFile
	removeFile = func(p string) error { return fmt.Errorf("boom(%s)", filepath.Base(p)) }
	restored := false
	t.Cleanup(func() {
		if !restored {
			removeFile = orig
		}
	})
	_, _, err := s2.SetStatus(1, domain.StatusDone, "tester", "transition")
	removeFile = orig
	restored = true
	if err == nil {
		t.Fatal("expected the failed old-file removal to surface an error")
	}

	// The pair really is version-skewed: old half v2.2.0, new half v2.3.0.
	oldBody, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatalf("read old half: %v", err)
	}
	newBody, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatalf("read new half: %v", err)
	}
	mustContainToolLine(t, oldBody, toolLineV220)
	mustContainToolLine(t, newBody, "- Tool (Инструмент): ticket v2.3.0")

	kept, err := s2.Recover(1, "T-0001-done.md")
	if err != nil {
		t.Fatalf("Recover refused a version-skewed crash pair: %v", err)
	}
	if kept != newPath {
		t.Errorf("kept %q, want %q", kept, newPath)
	}
	// Recover deletes the extra half only; the kept file keeps its own
	// stamp — recover never re-renders, so no new stamp is applied.
	after := mustRead(t, dir, 1)
	mustContainToolLine(t, after, "- Tool (Инструмент): ticket v2.3.0")
}
