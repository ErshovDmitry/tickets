package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ticket/internal/domain"
	"ticket/internal/store"
)

// journalCTLInputs mirrors the store's refusal set (internal/store/journal_ctl_test.go):
// ESC SGR, an OSC title sequence, NUL, DEL and a raw C1 CSI byte (0x9B).
var journalCTLInputs = []struct{ name, value string }{
	{"ESC SGR", "note \x1b[5;1mBLINK\x1b[0m"},
	{"OSC title", "note \x1b]0;x\x07"},
	{"NUL", "note\x00"},
	{"DEL", "note\x7f"},
	{"C1 CSI", "note\x9b"},
}

// TestCmdSetStoreJournalError pins T-0106: the store rejects a journal
// input carrying CR/LF (T-0065 defense-in-depth), and cmdSet must
// localize that rejection through domain.ErrJournalNewline instead of
// surfacing the raw store error.
//
// The CLI validates the comment before the store call (cmd_set.go), so the
// store branch is reachable only through "who" — the dispatch layer strips
// TICKET_WHO before cmdSet runs, hence the direct white-box call with a
// real store. The store rejects the value before any file lookup, so no
// ticket file is created.
func TestCmdSetStoreJournalError(t *testing.T) {
	for _, lang := range []domain.Lang{domain.LangRU, domain.LangEN} {
		t.Run(string(lang), func(t *testing.T) {
			dir := t.TempDir()
			st, err := store.New(dir)
			if err != nil {
				t.Fatal(err)
			}

			var stdout, stderr bytes.Buffer
			rc := cmdSet(st, []string{"1", "wip"}, "evil\n- 1999-01-01 — forged (root)", "tickets", lang, &stdout, &stderr)
			if rc != 1 {
				t.Fatalf("cmdSet rc = %d, want 1; stderr: %q", rc, stderr.String())
			}
			if want := domain.ErrJournalNewline(lang) + "\n"; stderr.String() != want {
				t.Fatalf("stderr = %q, want %q", stderr.String(), want)
			}
			if stdout.Len() != 0 {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
			if created, _ := filepath.Glob(filepath.Join(dir, "T-*.md")); len(created) != 0 {
				t.Fatalf("ticket file created despite rejected journal input: %v", created)
			}
		})
	}
}

// TestRunRejectsJournalCTLInSet pins T-0010 (pentest N-1): an ESC/OSC/NUL/DEL/
// C1 sequence in the `set` comment or in TICKET_WHO exits 1 with the localized
// journal message, and leaves the ticket name, its bytes and its journal
// byte-identical — the guard runs before any mutation.
func TestRunRejectsJournalCTLInSet(t *testing.T) {
	langs := []struct {
		name string
		lang domain.Lang
	}{{"RU", domain.LangRU}, {"EN", domain.LangEN}}

	for _, lang := range langs {
		for _, in := range journalCTLInputs {
			for _, field := range []string{"comment", "who"} {
				t.Run(lang.name+"/"+field+"/"+in.name, func(t *testing.T) {
					dir, before := seededStore(t)
					env := map[string]string{"TICKETS_DIR": dir, "TICKET_LANG": string(lang.lang)}
					args := []string{"set", "1", "wip", in.value}
					if field == "who" {
						env["TICKET_WHO"] = in.value
						args = []string{"set", "1", "wip"}
					}
					code, out, stderr := runCLI(t, args, env)
					if code != 1 {
						t.Fatalf("code = %d, want 1; stderr %q", code, stderr)
					}
					if out != "" {
						t.Fatalf("stdout = %q, want empty", out)
					}
					if want := domain.ErrJournalNewline(lang.lang) + "\n"; stderr != want {
						t.Fatalf("stderr = %q, want %q", stderr, want)
					}
					assertStoreUntouched(t, dir, before)
				})
			}
		}
	}
}

// TestRunRejectsJournalCTLInWho pins the dispatch gate (T-0010): a `who` with a
// terminal sequence is refused with the same localized message for every
// command that writes it, before the store is even opened. The gate sees only
// the environment value; the `-w` override is covered by
// TestRunRejectsJournalCTLInNewWhoFlag.
func TestRunRejectsJournalCTLInWho(t *testing.T) {
	for _, in := range journalCTLInputs {
		for _, args := range [][]string{{"new", "проба"}, {"comment", "1", "-"}, {"archive", "1"}} {
			t.Run(in.name+"/"+args[0], func(t *testing.T) {
				dir, before := seededStore(t)
				env := map[string]string{"TICKETS_DIR": dir, "TICKET_WHO": in.value}
				code, out, stderr := runCLI(t, args, env)
				if code != 1 {
					t.Fatalf("code = %d, want 1; stderr %q", code, stderr)
				}
				if out != "" {
					t.Fatalf("stdout = %q, want empty", out)
				}
				if want := domain.ErrJournalNewline(domain.LangRU) + "\n"; stderr != want {
					t.Fatalf("stderr = %q, want %q", stderr, want)
				}
				assertStoreUntouched(t, dir, before)
			})
		}
	}
}

// TestRunRejectsJournalCTLInNewWhoFlag pins the T-0010 follow-up: `new -w`
// assigns the author AFTER the pre-dispatch gate, so the store's Create guard
// is what refuses it and createError localizes the refusal. Nothing is created
// and no number is consumed.
func TestRunRejectsJournalCTLInNewWhoFlag(t *testing.T) {
	inputs := []struct{ name, value string }{
		{"LF forged entry", "evil\n- forged (root)"},
		{"encoded C1 CSI", "evil\u009b2J"},
	}
	inputs = append(inputs, journalCTLInputs...)

	for _, lang := range []struct {
		name string
		lang domain.Lang
	}{{"RU", domain.LangRU}, {"EN", domain.LangEN}} {
		for _, in := range inputs {
			t.Run(lang.name+"/"+in.name, func(t *testing.T) {
				dir := t.TempDir()
				before := storeSnapshot(t, dir)
				env := map[string]string{"TICKETS_DIR": dir, "TICKET_LANG": string(lang.lang)}
				code, out, stderr := runCLI(t, []string{"new", "w bypass", "-w", in.value}, env)
				if code != 1 {
					t.Fatalf("code = %d, want 1; stderr %q", code, stderr)
				}
				if out != "" {
					t.Fatalf("stdout = %q, want empty", out)
				}
				if want := domain.ErrJournalNewline(lang.lang) + "\n"; stderr != want {
					t.Fatalf("stderr = %q, want %q", stderr, want)
				}
				assertStoreUntouched(t, dir, before)
				if files, _ := filepath.Glob(filepath.Join(dir, "T-*.md")); len(files) != 0 {
					t.Fatalf("ticket file created despite a rejected -w value: %v", files)
				}
			})
		}
	}
}

// TestNewWhoFlagAllowsPrintableInput pins the other half of the `-w` contract:
// a plain author, TAB and emoji are accepted and written verbatim.
func TestNewWhoFlagAllowsPrintableInput(t *testing.T) {
	for _, who := range []string{"Иван", "тест\t🚀"} {
		t.Run(who, func(t *testing.T) {
			dir := t.TempDir()
			code, out, stderr := runCLI(t, []string{"new", "проба", "-w", who}, map[string]string{"TICKETS_DIR": dir})
			if code != 0 {
				t.Fatalf("code = %d, stderr %q; want 0", code, stderr)
			}
			body, err := os.ReadFile(filepath.Join(dir, "T-0001-open.md"))
			if err != nil {
				t.Fatalf("read created ticket (stdout %q): %v", out, err)
			}
			if !strings.Contains(string(body), who) {
				t.Fatalf("who %q not written verbatim:\n%s", who, body)
			}
		})
	}
}

// TestJournalCTLUnchangedElsewhere pins the blast radius of T-0010: only the
// journal-bound inputs moved. The title keeps the T-0075 rule (C0+DEL refused,
// TAB and emoji allowed) and the comment payload stays a body write.
func TestJournalCTLUnchangedElsewhere(t *testing.T) {
	t.Run("title C0 and DEL refused", func(t *testing.T) {
		for _, in := range journalCTLInputs[:4] {
			dir, before := seededStore(t)
			code, _, stderr := runCLI(t, []string{"new", in.value}, map[string]string{"TICKETS_DIR": dir})
			if code != 1 || stderr != domain.ErrTitleCTL(domain.LangRU)+"\n" {
				t.Fatalf("%s: code = %d, stderr = %q; want 1 with the T-0075 title message", in.name, code, stderr)
			}
			assertStoreUntouched(t, dir, before)
		}
	})

	t.Run("title C1 byte still accepted", func(t *testing.T) {
		// WHY: the title rule is domain.ContainsCTL, which walks runes; a raw C1
		// byte is invalid UTF-8 and decodes to U+FFFD, so T-0075 never saw it.
		// Widening the title contract is a separate ticket — this wave only
		// pins that its behaviour did not move.
		dir, _ := seededStore(t)
		code, _, stderr := runCLI(t, []string{"new", "x\x9by"}, map[string]string{"TICKETS_DIR": dir})
		if code != 0 {
			t.Fatalf("code = %d, stderr %q; want 0 (unchanged title contract)", code, stderr)
		}
	})

	t.Run("comment payload unchanged", func(t *testing.T) {
		// WHY: the `comment` payload is body text, not a journal field; T-0010
		// deliberately leaves it alone (sanitizing `show` is out of scope).
		const payload = "payload \x1b[31mRED\x1b[0m"
		dir, _ := seededStore(t)
		stdinFor(t, payload+"\n")
		code, _, stderr := runCLI(t, []string{"comment", "1", "-"}, map[string]string{"TICKETS_DIR": dir})
		if code != 0 {
			t.Fatalf("code = %d, stderr %q; want 0", code, stderr)
		}
		body, err := os.ReadFile(filepath.Join(dir, "T-0001-open.md"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), payload) {
			t.Fatalf("comment body lost the payload:\n%s", body)
		}
		for _, line := range strings.Split(string(body), "\n") {
			if strings.HasPrefix(line, "- ") && strings.ContainsRune(line, '\x1b') {
				t.Fatalf("journal line carries the payload ESC: %q", line)
			}
		}
	})
}

// seededStore creates a fresh store holding one open ticket and returns the dir
// with a snapshot of every file in it (name → bytes).
func seededStore(t *testing.T) (string, map[string]string) {
	t.Helper()
	dir := t.TempDir()
	if code, _, stderr := runCLI(t, []string{"new", "проба"}, map[string]string{"TICKETS_DIR": dir}); code != 0 {
		t.Fatalf("seed new: code %d, stderr %q", code, stderr)
	}
	return dir, storeSnapshot(t, dir)
}

// storeSnapshot hashes nothing away: it returns every regular file under dir
// with its exact bytes, so a refused command can be proven to leave the tree
// alone (including any leftover .tmp).
func storeSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	snap := make(map[string]string, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, rerr := os.ReadFile(filepath.Join(dir, e.Name()))
		if rerr != nil {
			t.Fatalf("read %s: %v", e.Name(), rerr)
		}
		snap[e.Name()] = string(data)
	}
	return snap
}

// assertStoreUntouched fails when a refused command changed a ticket name, a
// ticket byte, or left a stray entry behind.
func assertStoreUntouched(t *testing.T, dir string, before map[string]string) {
	t.Helper()
	after := storeSnapshot(t, dir)
	for name, data := range before {
		if after[name] != data {
			t.Errorf("file %s changed after a refused command", name)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok && name != lockFileName {
			t.Errorf("refused command left %s behind", name)
		}
	}
	if names, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(names) != 0 {
		t.Errorf("refused command left tmp files: %v", names)
	}
}

// stdinFor replaces the CLI stdin reader for one test.
func stdinFor(t *testing.T, payload string) {
	t.Helper()
	orig := stdinReader
	stdinReader = strings.NewReader(payload)
	t.Cleanup(func() { stdinReader = orig })
}
