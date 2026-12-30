package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"ticket/internal/db"
	"ticket/internal/domain"
)

func TestDBStatus(t *testing.T) {
	en, langs := domain.LangEN, []domain.Lang{domain.LangEN, domain.LangRU}
	t.Run("help needs no connection", func(t *testing.T) {
		for _, flag := range []string{"-h", "--help"} {
			code, stdout, stderr := runDBCapture([]string{"db", "status", flag, "--db", unreachableDSN}, enEnv())
			if code != 0 || stderr != "" || stdout != domain.DBUsage(en)+"\n" {
				t.Fatalf("%s: code=%d stdout=%q stderr=%q", flag, code, stdout, stderr)
			}
		}
	})
	t.Run("configuration errors", func(t *testing.T) {
		env := map[string]string{"TICKET_LANG": "en", "TICKETS_DB_PASSWORD": "statuspw"}
		code, stdout, stderr := runDBCapture([]string{"db", "status", "--db", unreachableDSN}, env)
		if code != 1 || stdout != "" || stderr == "" || strings.Contains(stderr, domain.DBBanner(en, domain.StateLabelNotSet, "", "")) {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		assertNoLeak(t, stderr, "statuspw", unreachableDSN)
		broken := writeConfig(t, `{"db_password":"statuscfgpw","bad":1}`, 0o600)
		if code, stdout, stderr := runDBCapture([]string{"db", "status", "--config", broken}, enEnv()); code != 1 || stdout != "" || stderr != domain.DBConfigError(en)+"\n" {
			t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})
	t.Run("helpers", func(t *testing.T) {
		for in, exp := range map[time.Duration]time.Duration{0: 5 * time.Second, 300 * time.Millisecond: 300 * time.Millisecond, 30 * time.Second: 10 * time.Second} {
			if got := dbReadTimeout(db.Config{ConnectTimeout: in}); got != exp {
				t.Fatalf("dbReadTimeout(%v) = %v, want %v", in, got, exp)
			}
		}
		if got := mapDBState(db.LabelState("BOGUS")); got != domain.StateLabelNotSet {
			t.Fatalf("unknown state = %v", got)
		}
	})
	t.Run("default dsn under guard", func(t *testing.T) {
		_ = requireTestDB(t)
		if code, _, stderr := runDBCapture([]string{"db", "status"}, enEnv()); code != 0 && (code != 1 || stderr == "") {
			t.Fatalf("default DSN: code=%d stderr=%q", code, stderr)
		}
	})
	dbStatusStateCases(t, langs)
}

type dbStatusCase struct {
	name, sql              string
	migrate, app           bool
	state                  domain.DBState
	tableLabel, paramLabel string
	version                int
}

func dbStatusStateCases(t *testing.T, langs []domain.Lang) {
	for _, tc := range []dbStatusCase{
		{"clean database", "", false, false, domain.StateLabelNotSet, "", "", 0},
		{"migrated with label", "", true, true, domain.StateOK, "TEST", "TEST", 3},
		{"mismatch", "UPDATE ticket.env_meta SET label = 'PROD'", true, false, domain.StateMismatch, "PROD", "TEST", 3},
		{"missing parameter", "DO $$ BEGIN EXECUTE format('ALTER DATABASE %I RESET ticket.env_label', current_database()); END $$", true, false, domain.StateMissingParam, "TEST", "", 3},
		{"missing row", "DELETE FROM ticket.env_meta", true, false, domain.StateMissingRow, "", "TEST", 3},
	} {
		t.Run(tc.name, func(t *testing.T) { dbStatusOneCase(t, tc, langs) })
	}
}

func dbStatusOneCase(t *testing.T, tc dbStatusCase, langs []domain.Lang) {
	owner, app, _ := testDB(t)
	if tc.migrate {
		migrateAndLabel(t, owner)
	}
	execStatusCaseSQL(t, owner, tc.sql)
	for _, lang := range langs {
		assertStatus(t, owner, lang, tc.state, tc.tableLabel, tc.paramLabel, tc.version)
		if tc.app {
			assertStatus(t, app, lang, tc.state, tc.tableLabel, tc.paramLabel, tc.version)
		}
	}
}

func execStatusCaseSQL(t *testing.T, owner, sql string) {
	t.Helper()
	if sql == "" {
		return
	}
	if err := cliTestDBAdminExec(context.Background(), owner, sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func TestDBStatusBanner(t *testing.T) {
	en := domain.LangEN
	owner, _, _ := testDB(t)
	banner := domain.DBBanner(en, domain.StateLabelNotSet, "", "") + "\n"
	for _, tc := range []struct{ sub, wantOut string }{
		{"ping", domain.DBPingOK(en) + "\n"},
		{"status", domain.DBStatusLine(en, domain.StateLabelNotSet, "", "") + "\n" + domain.DBSchemaVersion(en, 0) + "\n"},
		{"migrate", domain.DBSchemaVersion(en, 3) + "\n"},
	} {
		if code, stdout, stderr := runDBCapture([]string{"db", tc.sub, "--db", owner}, enEnv()); code != 0 || stderr != banner || stdout != tc.wantOut {
			t.Fatalf("%s: code=%d stdout=%q stderr=%q", tc.sub, code, stdout, stderr)
		}
	}
	for _, sub := range []string{"ping", "status", "migrate"} {
		if code, stdout, stderr := runDBCapture([]string{"db", sub, "--db", unreachableDSN}, enEnv()); code != 1 || stdout != "" || strings.Contains(stderr, banner) {
			t.Fatalf("%s unreachable: code=%d stdout=%q stderr=%q", sub, code, stdout, stderr)
		}
	}
}

func TestDBStatusQueryTimeout(t *testing.T) {
	owner, _, _ := testDB(t)
	migrateAndLabel(t, owner)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, owner)
	if err != nil {
		t.Fatalf("lock connect: %v", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if _, err := conn.Exec(ctx, "BEGIN; LOCK TABLE ticket.env_meta IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatalf("lock: %v", err)
	}
	cfg := writeConfig(t, `{"db":"`+owner+`","connect_timeout":"300ms"}`, 0o600)
	start := time.Now()
	code, stdout, stderr := runDBCapture([]string{"db", "status", "--config", cfg}, enEnv())
	elapsed := time.Since(start)
	if _, err := conn.Exec(context.Background(), "ROLLBACK"); err != nil {
		t.Fatalf("release lock: %v", err)
	}
	if code != 1 || stdout != "" || stderr == "" || elapsed > 2*time.Second {
		t.Fatalf("code=%d elapsed=%v stdout=%q stderr=%q", code, elapsed, stdout, stderr)
	}
	assertNoLeak(t, stderr, owner)
}

func assertStatus(t *testing.T, dsn string, lang domain.Lang, state domain.DBState, tableLabel, paramLabel string, version int) {
	code, stdout, stderr := runDBCapture([]string{"db", "status", "--db", dsn}, map[string]string{"TICKET_LANG": string(lang)})
	wantOut := domain.DBStatusLine(lang, state, tableLabel, paramLabel) + "\n" + domain.DBSchemaVersion(lang, version) + "\n"
	if wantErr := domain.DBBanner(lang, state, tableLabel, paramLabel) + "\n"; code != 0 || stdout != wantOut || stderr != wantErr {
		t.Fatalf("%s %s: code=%d stdout=%q stderr=%q, want stdout=%q stderr=%q", dsn, lang, code, stdout, stderr, wantOut, wantErr)
	}
}

func migrateAndLabel(t *testing.T, owner string) {
	ctx := context.Background()
	d, err := db.Open(ctx, db.Config{DSN: owner, ConnectTimeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer d.Close()
	if _, err := db.Migrate(ctx, d); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := d.Tx(ctx, db.Principal{}, func(tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, "SELECT current_database()").Scan(&name); err != nil {
			return err
		}
		return db.WriteEnvLabel(ctx, tx, "TEST", name, "test")
	}); err != nil {
		t.Fatalf("write label: %v", err)
	}
}
