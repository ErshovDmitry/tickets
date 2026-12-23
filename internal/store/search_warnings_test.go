package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ticket/internal/domain"
)

func TestSearch_WarningsMatchListAndBadFilesExcluded(t *testing.T) {
	s, dir := newStore(t)
	seedSearchTicket(t, dir, baseSearchTicket(1, "keep-one"), domain.StatusOpen)
	makeFile(t, dir, "T-0002-open.md", "# T-0099 · TD: wrong h1\n\n- Status: open\n")
	makeFile(t, dir, "T-12-open.md", "# T-12 · TD: bad name\n")
	makeFile(t, dir, "notes.txt", "keep-one foreign text")
	makeFile(t, dir, "README.md", "keep-one readme")

	archDir := filepath.Join(dir, "archive")
	delDir := filepath.Join(dir, "deleted")
	seedSubdirTicket(t, dir, "archive", baseSearchTicket(3, "keep-three"), domain.StatusDone)
	seedSubdirTicket(t, dir, "deleted", baseSearchTicket(5, "keep-five"), domain.StatusDeleted)
	makeFile(t, archDir, "T-0004-done.md", "# T-0098 · TD: wrong h1\n\n- Status: done\n")
	makeFile(t, delDir, "T-0006-deleted.md", "# T-0097 · TD: wrong h1\n\n- Status: deleted\n")

	_, listMainW := s.List()
	_, listArchW := s.ListArchive()
	_, listDelW := s.ListDeleted()
	wantReason := map[string]string{}
	for _, w := range listMainW {
		wantReason["main/"+w.Name] = w.Reason
	}
	for _, w := range listArchW {
		wantReason["archive/"+w.Name] = w.Reason
	}
	for _, w := range listDelW {
		wantReason["deleted/"+w.Name] = w.Reason
	}

	hits, warns := s.Search(SearchQuery{})
	if !slices.Equal(hitNumbers(hits), []int{1, 3, 5}) {
		t.Fatalf("hits = %v, want [1 3 5]", hitNumbers(hits))
	}
	for _, loc := range []string{LocationMain, LocationArchive, LocationDeleted} {
		got, _ := s.Search(SearchQuery{Terms: []string{"keep"}, Where: []string{loc}})
		for _, h := range got {
			if h.Location != loc {
				t.Fatalf("Where=%q returned location %q", loc, h.Location)
			}
		}
	}
	if len(warns) != 4 {
		t.Fatalf("warnings = %+v, want 4", warns)
	}
	wantByName := map[string]string{
		"T-12-open.md":      "main/T-12-open.md",
		"T-0002-open.md":    "main/T-0002-open.md",
		"T-0004-done.md":    "archive/T-0004-done.md",
		"T-0006-deleted.md": "deleted/T-0006-deleted.md",
	}
	for _, w := range warns {
		key, ok := wantByName[w.Name]
		if !ok {
			t.Fatalf("unexpected warning name %q: %+v", w.Name, w)
		}
		if w.Reason != wantReason[key] || w.Err == nil {
			t.Fatalf("warning %q reason = %q, want List parity %q", w.Name, w.Reason, wantReason[key])
		}
	}
}

func TestSearch_NotReadableContinuesAndWarns(t *testing.T) {
	s, dir := newStore(t)
	seedSearchTicket(t, dir, baseSearchTicket(1, "secret-denied"), domain.StatusOpen)
	seedSearchTicket(t, dir, baseSearchTicket(2, "readable-after-denied"), domain.StatusOpen)
	denyProbe(t, os.ErrPermission, filepath.Join(dir, "T-0001-open.md"))

	hits, warns := s.Search(SearchQuery{})
	if !slices.Equal(hitNumbers(hits), []int{2}) {
		t.Fatalf("hits = %v, want only readable T-0002 after denied T-0001", hitNumbers(hits))
	}
	if len(warns) != 1 || warns[0].Reason != reasonNotReadable || warns[0].Name != "T-0001-open.md" {
		t.Fatalf("warns = %+v, want one not-readable for T-0001", warns)
	}
	hits, _ = s.Search(SearchQuery{Terms: []string{"secret-denied"}})
	if len(hits) != 0 {
		t.Fatalf("denied file content leaked into search: %+v", hits)
	}
}

func TestSearch_DirErrorsAndInvalidProtectedDirs(t *testing.T) {
	t.Run("invalid archive and deleted files", func(t *testing.T) {
		s, dir := newStore(t)
		seedSearchTicket(t, dir, baseSearchTicket(1, "main survivor"), domain.StatusOpen)
		makeFile(t, dir, "archive", "not a dir")
		makeFile(t, dir, "deleted", "not a dir")
		hits, warns := s.Search(SearchQuery{})
		if !slices.Equal(hitNumbers(hits), []int{1}) || len(warns) != 2 {
			t.Fatalf("hits/warns = %v / %+v", hitNumbers(hits), warns)
		}
		if warns[0].Reason != reasonArchiveDir || warns[0].Name != filepath.Join(dir, "archive") ||
			warns[1].Reason != reasonDeletedDir || warns[1].Name != filepath.Join(dir, "deleted") {
			t.Fatalf("protected dir warnings = %+v", warns)
		}
	})

	t.Run("injected dir read errors", func(t *testing.T) {
		s, dir := newStore(t)
		seedSearchTicket(t, dir, baseSearchTicket(1, "main ticket"), domain.StatusOpen)
		seedSubdirTicket(t, dir, "archive", baseSearchTicket(2, "arch ticket"), domain.StatusDone)
		seedSubdirTicket(t, dir, "deleted", baseSearchTicket(3, "del ticket"), domain.StatusDeleted)
		archDir := filepath.Join(dir, "archive")
		delDir := filepath.Join(dir, "deleted")

		origReadDir := readDir
		t.Cleanup(func() { readDir = origReadDir })
		for _, tc := range []struct {
			failPath string
			wantWarn string
			wantNums []int
		}{
			{dir, s.Dir, []int{2, 3}},
			{archDir, archDir, []int{1, 3}},
			{delDir, delDir, []int{1, 2}},
		} {
			readDir = func(p string) ([]os.DirEntry, error) {
				if p == tc.failPath {
					return nil, errors.New("injected dir failure")
				}
				return origReadDir(p)
			}
			hits, warns := s.Search(SearchQuery{})
			if !slices.Equal(hitNumbers(hits), tc.wantNums) || len(warns) != 1 ||
				warns[0].Reason != reasonDirRead || warns[0].Name != tc.wantWarn {
				t.Fatalf("fail %s: hits=%v warns=%+v", tc.failPath, hitNumbers(hits), warns)
			}
		}
	})
}

func TestSearch_EmptyStoreAndMissingArchiveDeleted(t *testing.T) {
	s, dir := newStore(t)
	hits, warns := s.Search(SearchQuery{})
	if len(hits) != 0 || len(warns) != 0 {
		t.Fatalf("empty store = %v / %v, want empty", hits, warns)
	}
	seedSearchTicket(t, dir, baseSearchTicket(1, "only main"), domain.StatusOpen)
	for _, q := range []SearchQuery{{Where: []string{"archive"}}, {Where: []string{"deleted"}}, {Where: []string{"archive", "deleted"}}} {
		hits, warns = s.Search(q)
		if len(hits) != 0 || len(warns) != 0 {
			t.Fatalf("missing subdirs with %+v = %v / %v", q.Where, hits, warns)
		}
	}
	hits, warns = s.Search(SearchQuery{})
	if !slices.Equal(hitNumbers(hits), []int{1}) || len(warns) != 0 {
		t.Fatalf("main-only store = %v / %+v", hitNumbers(hits), warns)
	}
}
