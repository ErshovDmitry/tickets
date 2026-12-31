package cli

import (
	"errors"
	"testing"
)

func TestDBInitResetRefusesBadSignature(t *testing.T) {
	owner, _, _ := testDB(t)
	initGuardRunOK(t, owner, nil, enEnv())
	before := initGuardSnapshot(t, owner)
	orig := initVerifyMigrations
	t.Cleanup(func() { initVerifyMigrations = orig })
	initVerifyMigrations = func() error { return errors.New("invalid signature for migration 0001_core.sql") }
	code, stdout, stderr := runInit(t, "--db", owner, "--reset")
	if code != exitError || stdout != "" || stderr == "" {
		t.Fatalf("bad signature: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got := dbInitQuery(t, owner, "SELECT (to_regnamespace('ticket') IS NOT NULL)::text"); got != "true" {
		t.Fatalf("schema ticket = %s, want true", got)
	}
	if after := initGuardSnapshot(t, owner); after != before {
		t.Fatalf("state changed %q -> %q", before, after)
	}
	initVerifyMigrations = orig
	if code, _, _ := runInit(t, "--db", owner, "--reset"); code != exitOK {
		t.Fatalf("valid signature: code=%d, want %d", code, exitOK)
	}
	if got := dbInitQuery(t, owner, "SELECT count(*)::text FROM ticket.schema_migrations"); got != "3" {
		t.Fatalf("schema_migrations rows = %s, want 3", got)
	}
}
