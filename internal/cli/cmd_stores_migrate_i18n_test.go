package cli_test

// T-0256: localization of the migration surface (К-3) and the rule that the
// legacy-store hint never changes an exit code or stdout (К-7). Both languages
// are driven by TICKET_LANG, exactly like every other localized command.

import (
	"strings"
	"testing"
)

// TestMigrateMessagesPerLanguage covers К-3: the plan, the conflict report and
// the legacy hint switch with the language, and the plan uses the same
// machine-readable action tokens in both.
func TestMigrateMessagesPerLanguage(t *testing.T) {
	t.Run("ru plan", func(t *testing.T) {
		root := regSandbox(t)
		migWriteFile(t, migLegacyDir(root), "T-0001-open.md", migTicketBody(1, "main"))
		code, stdout, _ := runRegCLI(t, []string{"stores", "migrate"}, map[string]string{"TICKET_LANG": "ru"})
		if code != 0 {
			t.Fatalf("stores migrate = %d, want 0", code)
		}
		if !strings.Contains(stdout, "ticket: план: файлов 1") {
			t.Errorf("RU plan = %q", stdout)
		}
		if !strings.Contains(stdout, "T-0001-open.md new") {
			t.Errorf("RU plan rows = %q, want the unlocalized action token", stdout)
		}
	})

	t.Run("en plan", func(t *testing.T) {
		root := regSandbox(t)
		migWriteFile(t, migLegacyDir(root), "T-0001-open.md", migTicketBody(1, "main"))
		code, stdout, _ := runRegCLI(t, []string{"stores", "migrate"}, map[string]string{"TICKET_LANG": "en"})
		if code != 0 {
			t.Fatalf("stores migrate = %d, want 0", code)
		}
		if !strings.Contains(stdout, "ticket: plan: 1 file(s) into") {
			t.Errorf("EN plan = %q", stdout)
		}
	})

	t.Run("ru conflict", func(t *testing.T) {
		root := regSandbox(t)
		migWriteFile(t, migLegacyDir(root), "T-0001-open.md", migTicketBody(1, "legacy"))
		migWriteFile(t, regGeneralDir(root), "T-0001-open.md", migTicketBody(1, "target"))
		code, _, stderr := runRegCLI(t, []string{"stores", "migrate", "--yes"}, map[string]string{"TICKET_LANG": "ru"})
		if code != 1 {
			t.Fatalf("stores migrate --yes = %d, want 1", code)
		}
		if !strings.Contains(stderr, "ticket: конфликт: T-0001-open.md") {
			t.Errorf("RU conflict = %q", stderr)
		}
		if !strings.Contains(stderr, "перенос отменён: конфликтов 1") {
			t.Errorf("RU abort = %q", stderr)
		}
	})

	t.Run("ru via LANG", func(t *testing.T) {
		// К-3: LANG is the last of the three variables the resolver reads, so a
		// bare LANG must localize the command too.
		root := regSandbox(t)
		migWriteFile(t, migLegacyDir(root), "T-0001-open.md", migTicketBody(1, "main"))
		code, stdout, _ := runRegCLI(t, []string{"stores", "migrate"}, map[string]string{"LANG": "ru_RU.UTF-8"})
		if code != 0 {
			t.Fatalf("stores migrate = %d, want 0", code)
		}
		if !strings.Contains(stdout, "ticket: план: файлов 1") {
			t.Errorf("LANG=ru plan = %q", stdout)
		}
	})

	t.Run("ru hint", func(t *testing.T) {
		root := regSandbox(t)
		migWriteFile(t, migLegacyDir(root), "T-0001-open.md", migTicketBody(1, "main"))
		_, _, stderr := runRegCLI(t, []string{"stores"}, map[string]string{"TICKET_LANG": "ru"})
		if !strings.Contains(stderr, "найден старый стор") {
			t.Errorf("RU hint = %q", stderr)
		}
	})

	t.Run("en hint", func(t *testing.T) {
		root := regSandbox(t)
		migWriteFile(t, migLegacyDir(root), "T-0001-open.md", migTicketBody(1, "main"))
		_, _, stderr := runRegCLI(t, []string{"stores"}, map[string]string{"TICKET_LANG": "en"})
		if !strings.Contains(stderr, "legacy store found at") {
			t.Errorf("EN hint = %q", stderr)
		}
	})
}

// TestLegacyHintKeepsExitCodes covers К-7: the same commands with and without a
// legacy store produce the same exit code and the same stdout; only stderr gains
// the hint.
func TestLegacyHintKeepsExitCodes(t *testing.T) {
	for _, cmd := range [][]string{{"stores"}, {"projects"}} {
		t.Run(strings.Join(cmd, " "), func(t *testing.T) {
			root := regSandbox(t)
			base, baseOut, baseErr := runRegCLI(t, cmd, map[string]string{"TICKET_LANG": "en"})
			if strings.Contains(baseErr, "legacy store found at") {
				t.Fatalf("hint printed without a legacy store: %q", baseErr)
			}
			migWriteFile(t, migLegacyDir(root), "T-0001-open.md", migTicketBody(1, "main"))
			withLegacy, withOut, withErr := runRegCLI(t, cmd, map[string]string{"TICKET_LANG": "en"})
			if withLegacy != base {
				t.Errorf("exit changed by the hint: %d -> %d", base, withLegacy)
			}
			if withOut != baseOut {
				t.Errorf("stdout changed by the hint:\n%q\n->\n%q", baseOut, withOut)
			}
			if !strings.Contains(withErr, "legacy store found at") {
				t.Errorf("hint missing: %q", withErr)
			}
			if !strings.Contains(withErr, migLegacyDir(root)) {
				t.Errorf("hint does not name the legacy store: %q", withErr)
			}
		})
	}
}
