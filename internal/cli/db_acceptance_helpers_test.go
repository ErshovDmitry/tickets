package cli

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"ticket/internal/db"
	"ticket/internal/domain"
)

const (
	acceptanceCLISecret  = "acc-cli-pw"
	acceptanceCLIVersion = 3
)

type acceptanceRun struct {
	code           int
	stdout, stderr string
}

func acceptanceRequireEnv(t *testing.T) {
	t.Helper()
	if os.Getenv(cliTestDBAllowEnv) != "1" || os.Getenv(cliTestDBDSNEnv) == "" {
		t.Skip(cliTestDBAllowEnv + "=1 and " + cliTestDBDSNEnv + " required")
	}
}

func acceptanceWorkDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	return dir
}

func acceptanceLangEnv(lang domain.Lang, secret bool) map[string]string {
	env := map[string]string{"TICKET_LANG": string(lang)}
	if secret {
		env["TICKETS_DB_PASSWORD"] = acceptanceCLISecret
	}
	return env
}

func acceptanceExec(t *testing.T, env map[string]string, args ...string) acceptanceRun {
	t.Helper()
	code, stdout, stderr := runDBCapture(args, env)
	assertNoLeak(t, stdout+stderr, acceptanceCLISecret)
	return acceptanceRun{code: code, stdout: stdout, stderr: stderr}
}

func acceptanceExpect(t *testing.T, what string, got, want acceptanceRun) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: got %+v, want %+v", what, got, want)
	}
}

func acceptanceExpectError(t *testing.T, what string, got acceptanceRun, lang domain.Lang, wantErr string) {
	t.Helper()
	banner := domain.DBBanner(lang, domain.StateLabelNotSet, "", "") + "\n"
	if got.code != exitError || got.stdout != "" || got.stderr != wantErr || strings.Contains(got.stderr, banner) {
		t.Fatalf("%s: got %+v, want stderr=%q without banner", what, got, wantErr)
	}
}

func acceptanceExpectRefused(t *testing.T, what string, got acceptanceRun, lang domain.Lang) {
	t.Helper()
	banner := domain.DBBanner(lang, domain.StateLabelNotSet, "", "") + "\n"
	if got.code != exitError || got.stdout != "" || got.stderr == "" || strings.Contains(got.stderr, banner) {
		t.Fatalf("%s: got %+v, want an error without banner", what, got)
	}
}

func acceptanceSQL(t *testing.T, dsn string, sqls ...string) {
	t.Helper()
	for _, sql := range sqls {
		if sql == "" {
			continue
		}
		if err := cliTestDBAdminExec(context.Background(), dsn, sql); err != nil {
			t.Fatalf("sql: %v", err)
		}
	}
}

func acceptanceRowSQL(label string) string {
	return "INSERT INTO ticket.env_meta(id,label,set_at,set_by) VALUES (true,'" + label +
		"',now(),'acceptance') ON CONFLICT (id) DO UPDATE SET label=EXCLUDED.label"
}

func acceptanceParamSQL(label string) string {
	return "DO $$ BEGIN EXECUTE format('ALTER DATABASE %I SET ticket.env_label = %L', current_database(), '" + label + "'); END $$"
}

func acceptanceRestoreLabel(t *testing.T, dsn, label string) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		d, err := db.Open(ctx, db.Config{DSN: dsn})
		if err != nil {
			t.Errorf("restore label open: %v", err)
			return
		}
		defer d.Close()
		if err := d.Tx(ctx, db.Principal{}, func(tx pgx.Tx) error {
			var name string
			if err := tx.QueryRow(ctx, "SELECT current_database()").Scan(&name); err != nil {
				return err
			}
			return db.WriteEnvLabel(ctx, tx, label, name, "acceptance")
		}); err != nil {
			t.Errorf("restore label: %v", err)
		}
	})
}

func acceptanceAssertCleanDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read work dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".md") || entry.Name() == "tickets" {
			t.Fatalf("mode D created %q in %s", entry.Name(), dir)
		}
	}
}
