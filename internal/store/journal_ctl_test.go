package store

// T-0010 (pentest N-1): a journal comment or "who" carrying a terminal escape
// sequence must be refused by the store, before any read, tmp write, rename or
// journal append — `show` prints the journal verbatim, so a stored ESC/OSC/C1
// lets an attacker repaint, blink or retitle the reader's terminal. The guard
// covers every journal write site that funnels through validateJournalInput.

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"ticket/internal/domain"
)

// journalCTLInputs are the values the guard must refuse: ESC SGR, an OSC title
// sequence, NUL, DEL and a raw C1 CSI byte (0x9B, the single-byte CSI).
var journalCTLInputs = []struct {
	name  string
	value string
}{
	{"ESC SGR", "note \x1b[5;1mBLINK\x1b[0m"},
	{"OSC title", "note \x1b]0;x\x07"},
	{"NUL", "note\x00"},
	{"DEL", "note\x7f"},
	{"C1 CSI", "note\x9b"},
}

// journalSite is one journal write path plus the direction of the offending
// value ("comment" or "who") it accepts.
type journalSite struct {
	name   string
	setup  func(t *testing.T) (*Store, string)
	call   func(s *Store, who, comment string) error
	fields []string
}

// journalSites enumerates the journal write paths (Create, cross-status set,
// same-status set, edit, archive, delete) plus the two text writers (comment,
// section set), each reached through the real Store, never a mock.
func journalSites() []journalSite {
	crossStatus := func(t *testing.T) (*Store, string) {
		t.Helper()
		s, dir := newStore(t)
		if _, err := s.Create(fakeTicket(0)); err != nil {
			t.Fatalf("Create: %v", err)
		}
		return s, dir
	}
	done := func(t *testing.T) (*Store, string) {
		t.Helper()
		return makeDone(t)
	}
	return []journalSite{
		{name: "new", setup: emptyStore, call: createWithWho, fields: []string{"who"}},
		{
			name:  "set",
			setup: crossStatus,
			call: func(s *Store, who, comment string) error {
				_, _, err := s.SetStatus(1, domain.StatusWip, who, comment)
				return err
			},
			fields: []string{"comment", "who"},
		},
		{
			name:  "set same status",
			setup: crossStatus,
			call: func(s *Store, who, comment string) error {
				_, _, err := s.SetStatus(1, domain.StatusOpen, who, comment)
				return err
			},
			fields: []string{"comment", "who"},
		},
		{
			name:  "edit",
			setup: crossStatus,
			call: func(s *Store, who, _ string) error {
				_, err := s.Edit(1, EditOptions{Title: new("New name")}, who)
				return err
			},
			fields: []string{"who"},
		},
		{
			name:  "archive",
			setup: done,
			call: func(s *Store, who, _ string) error {
				_, err := s.Archive(1, who)
				return err
			},
			fields: []string{"who"},
		},
		{
			name:  "delete",
			setup: crossStatus,
			call: func(s *Store, who, _ string) error {
				_, err := s.Delete("1", false, who)
				return err
			},
			fields: []string{"who"},
		},
		{
			name:  "comment",
			setup: crossStatus,
			call: func(s *Store, who, _ string) error {
				_, err := s.AddComment(1, "a note", who)
				return err
			},
			fields: []string{"who"},
		},
		{
			name:  "section set",
			setup: crossStatus,
			call: func(s *Store, who, _ string) error {
				_, err := s.SetSection(1, domain.SectionComments, "a note", who)
				return err
			},
			fields: []string{"who"},
		},
	}
}

// emptyStore is the setup of the creation path: a store with no ticket yet.
func emptyStore(t *testing.T) (*Store, string) {
	t.Helper()
	return newStore(t)
}

// createWithWho drives Store.Create, the site that sees the author after the
// CLI pre-dispatch gate (`new -w`).
func createWithWho(s *Store, who, _ string) error {
	tk := fakeTicket(0)
	tk.Who = who
	_, err := s.Create(tk)
	return err
}

// TestJournalCTLRefused pins the T-0010 contract on every journal write site:
// each escape/control input is refused with *ErrInvalidJournalInput naming the
// offending field, while the whole tickets tree — file names, journal bytes and
// any leftover .tmp — stays byte-identical.
func TestJournalCTLRefused(t *testing.T) {
	for _, site := range journalSites() {
		for _, field := range site.fields {
			for _, in := range journalCTLInputs {
				t.Run(site.name+"/"+field+"/"+in.name, func(t *testing.T) {
					s, dir := site.setup(t)
					before := snapshotTree(t, dir)

					who, comment := "tester", "a note"
					if field == "who" {
						who = in.value
					} else {
						comment = in.value
					}
					err := site.call(s, who, comment)

					var inv *ErrInvalidJournalInput
					if !errors.As(err, &inv) {
						t.Fatalf("err = %v, want *ErrInvalidJournalInput{%s}", err, field)
					}
					if inv.Field != field {
						t.Fatalf("Field = %q, want %q", inv.Field, field)
					}
					assertPrintable(t, inv.Value)
					if after := snapshotTree(t, dir); !reflect.DeepEqual(before, after) {
						t.Fatalf("refused %s input changed the tree:\nbefore: %v\nafter:  %v", field, before, after)
					}
				})
			}
		}
	}
}

// TestJournalCTLCreateRefusesBeforeNumbering pins the T-0010 follow-up on the
// creation path: the refusal happens before the lock, the number and the file,
// so no number is burned and no .tmp is left behind. The creation entry's own
// author is checked too, because the creation line renders that slot first.
func TestJournalCTLCreateRefusesBeforeNumbering(t *testing.T) {
	inputs := []struct{ name, value string }{
		{"LF forged entry", "evil\n- forged (root)"},
		{"encoded C1 CSI", "evil\u009b2J"},
	}
	inputs = append(inputs, journalCTLInputs...)

	for _, in := range inputs {
		t.Run("who/"+in.name, func(t *testing.T) {
			s, dir := newStore(t)
			assertCreateRefused(t, s, dir, func(tk *domain.Ticket) { tk.Who = in.value })
		})
	}
	t.Run("creation journal entry", func(t *testing.T) {
		s, dir := newStore(t)
		assertCreateRefused(t, s, dir, func(tk *domain.Ticket) {
			tk.Journal = []domain.JournalEntry{{From: domain.StatusOpen, To: domain.StatusOpen, Who: "evil\n- forged (root)"}}
		})
	})
}

// assertCreateRefused applies mutate to a fake ticket, runs Create on a store
// without tickets and pins the whole contract: *ErrInvalidJournalInput naming
// "who", an unchanged tree, no assigned number, and a following valid Create
// that still receives number 1.
func assertCreateRefused(t *testing.T, s *Store, dir string, mutate func(*domain.Ticket)) {
	t.Helper()
	before := snapshotTree(t, dir)
	tk := fakeTicket(0)
	mutate(tk)
	var inv *ErrInvalidJournalInput
	if _, err := s.Create(tk); !errors.As(err, &inv) {
		t.Fatalf("Create err = %v, want *ErrInvalidJournalInput", err)
	}
	if inv.Field != "who" {
		t.Fatalf("Field = %q, want who", inv.Field)
	}
	assertPrintable(t, inv.Value)
	if tk.Number != 0 {
		t.Fatalf("refused Create assigned Number = %d, want 0", tk.Number)
	}
	if after := snapshotTree(t, dir); !reflect.DeepEqual(before, after) {
		t.Fatalf("refused Create changed the tree:\nbefore: %v\nafter:  %v", before, after)
	}
	if n, err := s.Create(fakeTicket(0)); err != nil || n != 1 {
		t.Fatalf("next Create = (%d, %v), want (1, nil): the refused call burned a number", n, err)
	}
}

// assertPrintable fails when the rejection preview still carries a byte a
// terminal would act on: the error text must not replay the sequence it names.
func assertPrintable(t *testing.T, value string) {
	t.Helper()
	for _, r := range value {
		if r < 0x20 || r == 0x7F || (r >= 0x80 && r <= 0x9F) {
			t.Fatalf("Value %q carries the raw control rune %#U", value, r)
		}
	}
}

// TestJournalCTLAllowed pins the other half of the contract: TAB and multi-byte
// UTF-8 (emoji, Cyrillic) are still accepted verbatim in the journal comment and
// who, so the widened guard does not start refusing ordinary input.
func TestJournalCTLAllowed(t *testing.T) {
	const comment = "шаг\t1 🚀"
	const who = "тест\t🚀"
	s, dir := newStore(t)
	if _, err := s.Create(fakeTicket(0)); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, _, err := s.SetStatus(1, domain.StatusWip, who, comment); err != nil {
		t.Fatalf("SetStatus with TAB and emoji: %v", err)
	}
	body := string(mustRead(t, dir, 1))
	assertJournalTransition(t, body, "open", "wip", comment, who)
	if !strings.Contains(body, comment) || !strings.Contains(body, who) {
		t.Fatalf("journal lost the allowed input:\n%s", body)
	}
}
