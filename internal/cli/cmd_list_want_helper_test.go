package cli

// T-0250: listTicketsForWant is the shared dispatch of the single-store and
// multi-store list paths. These tests drive it against a real store in a
// t.TempDir() sandbox and pin the three branches: archive reads
// tickets/archive/, deleted reads tickets/deleted/ and every other want
// (active, empty, unknown) stays main-only.

import (
	"fmt"
	"path/filepath"
	"testing"

	"ticket/internal/store"
)

// ticketNumberFromPath reads the number out of a T-NNNN-<status>.md path.
func ticketNumberFromPath(t *testing.T, path string) int {
	t.Helper()
	var n int
	if _, err := fmt.Sscanf(filepath.Base(path), "T-%04d", &n); err != nil {
		t.Fatalf("parse number from %s: %v", path, err)
	}
	return n
}

// listWantFixture seeds one main, one archived and one deleted ticket in dir
// and returns their numbers.
func listWantFixture(t *testing.T, dir string) (mainNum, archiveNum, deletedNum int) {
	t.Helper()

	// T-0001: created, marked done and archived — leaves tickets/archive/.
	newTicketPath(t, dir, "ru", "archived ticket")
	if _, se, code := runDeleteCLI(t, dir, "ru", "set", "1", "done"); code != 0 {
		t.Fatalf("set 1 done: code=%d stderr=%q", code, se)
	}
	if _, se, code := runDeleteCLI(t, dir, "ru", "archive", "1"); code != 0 {
		t.Fatalf("archive 1: code=%d stderr=%q", code, se)
	}
	archivePath := filepath.Join(dir, "archive", "T-0001-done.md")

	// T-0002: created then deleted — leaves tickets/deleted/.
	deletedPath := deleteTicketByPath(t, dir, "ru", newTicketPath(t, dir, "ru", "deleted ticket"))

	// T-0003: stays untouched in the main directory.
	mainPath := newTicketPath(t, dir, "ru", "main ticket")

	return ticketNumberFromPath(t, mainPath),
		ticketNumberFromPath(t, archivePath),
		ticketNumberFromPath(t, deletedPath)
}

// TestListTicketsForWant_Dispatch pins that want selects the directory:
// archive→archive/, deleted→deleted/ and anything else→main only.
func TestListTicketsForWant_Dispatch(t *testing.T) {
	dir := resolvedTempDir(t)
	mainNum, archiveNum, deletedNum := listWantFixture(t, dir)

	st, err := store.New(dir)
	if err != nil {
		t.Fatalf("store.New(%q): %v", dir, err)
	}

	cases := []struct {
		name string
		want string
		num  int
	}{
		{"archive", "archive", archiveNum},
		{"deleted", "deleted", deletedNum},
		{"active falls through to main", "active", mainNum},
		{"empty want falls through to main", "", mainNum},
		{"unknown want falls through to main", "bogus", mainNum},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tickets, warnings := listTicketsForWant(st, tc.want)
			if len(warnings) != 0 {
				t.Errorf("want %q: warnings = %v, want none", tc.want, warnings)
			}
			if len(tickets) != 1 {
				t.Fatalf("want %q: got %d tickets, want 1", tc.want, len(tickets))
			}
			if got := tickets[0].Number; got != tc.num {
				t.Errorf("want %q: number = %d, want %d", tc.want, got, tc.num)
			}
		})
	}
}
