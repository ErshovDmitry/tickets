package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"ticket/internal/domain"
)

// WHY: a denied source that was actually read would land in the result, so its absence proves no read.
func notReadableBody(n int) string {
	return fmt.Sprintf("# T-%04d · BUG: body\n\n- Status (Статус): open\n", n)
}

// WHY: denies exactly the listed paths, so one store mixes readable and denied sources; swapAccessCheck restores the probe.
func denyProbe(t *testing.T, probeErr error, denied ...string) {
	t.Helper()
	blocked := make(map[string]bool, len(denied))
	for _, p := range denied {
		blocked[p] = true
	}
	swapAccessCheck(t, func(path string) (bool, error) {
		if blocked[path] {
			return false, probeErr
		}
		return true, nil
	})
}

// WHY: each denied body is a parse error of its own (h1 mismatch, empty), so any other reason would prove an open.
func deniedSourcesStore(t *testing.T) *Store {
	t.Helper()
	s, dir := newStore(t)
	archiveDir := filepath.Join(dir, "archive")
	deletedDir := filepath.Join(dir, "deleted")
	for _, d := range []string{archiveDir, deletedDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	makeFile(t, dir, "T-0001-open.md", notReadableBody(1))
	makeFile(t, dir, "T-0002-open.md", "# T-0009 · BUG: wrong h1\n\n- Status (Статус): open\n")
	// WHY: T-0007 sorts after the denied T-0002, so a scan that stopped at the denial would drop it.
	makeFile(t, dir, "T-0007-open.md", notReadableBody(7))
	makeFile(t, archiveDir, "T-0003-open.md", "")
	makeFile(t, archiveDir, "T-0005-open.md", notReadableBody(5))
	makeFile(t, deletedDir, "T-0004-open.md", notReadableBody(4))
	makeFile(t, deletedDir, "T-0006-open.md", notReadableBody(6))
	denyProbe(t, os.ErrPermission,
		filepath.Join(dir, "T-0002-open.md"),
		filepath.Join(archiveDir, "T-0003-open.md"),
		filepath.Join(deletedDir, "T-0004-open.md"))
	return s
}

func TestNotReadable_ReadPaths(t *testing.T) {
	s := deniedSourcesStore(t)
	cases := []struct {
		path string
		list func() ([]domain.Ticket, []ParseWarning)
		kept []int
		deny string
	}{
		{"main", s.List, []int{1, 7}, "T-0002-open.md"},
		{"archive", s.ListArchive, []int{5}, "T-0003-open.md"},
		{"deleted", s.ListDeleted, []int{6}, "T-0004-open.md"},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			tickets, warns := tc.list()
			assertDeniedSource(t, tickets, warns, tc.kept, tc.deny)
		})
	}
}

func assertDeniedSource(t *testing.T, tickets []domain.Ticket, warns []ParseWarning, kept []int, deny string) {
	t.Helper()
	found := make(map[int]bool, len(tickets))
	for _, tk := range tickets {
		found[tk.Number] = true
	}
	for _, n := range kept {
		if !found[n] {
			t.Fatalf("tickets = %+v, want readable ticket %d", tickets, n)
		}
	}
	var got []ParseWarning
	for _, w := range warns {
		if w.Name == deny {
			got = append(got, w)
		}
	}
	if len(got) != 1 {
		t.Fatalf("warnings for %s = %+v, want exactly one", deny, got)
	}
	if got[0].Reason != reasonNotReadable || !errors.Is(got[0].Err, errNotReadable) {
		t.Fatalf("warning = %+v (reason %q), want %q", got[0], got[0].Reason, reasonNotReadable)
	}
}

// WHY: acceptance 34 — a probe failure that is not a permission denial must fail closed to the same reason.
func TestNotReadable_ProbeFailureFailClosed(t *testing.T) {
	cases := []struct {
		name string
		ok   bool
		err  error
	}{
		{"arbitrary failure", false, errors.New("injected probe failure")},
		{"failure overrides readable", true, errors.New("injected probe failure")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, dir := newStore(t)
			makeFile(t, dir, "T-0001-open.md", notReadableBody(1))
			swapAccessCheck(t, func(string) (bool, error) { return tc.ok, tc.err })

			tickets, warns := s.List()
			if len(tickets) != 0 {
				t.Fatalf("List returned %+v, want no ticket from a failed probe", tickets)
			}
			if len(warns) != 1 || warns[0].Reason != reasonNotReadable {
				t.Fatalf("warnings = %+v, want one %q", warns, reasonNotReadable)
			}
		})
	}
}
