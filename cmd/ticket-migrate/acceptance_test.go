package main

import (
	"fmt"
	"strings"
	"testing"

	"ticket/internal/db"
)

const (
	accProdLabel, accTestLabel = "PROD", "TEST"
	accNoPending, accNoSchema  = "no pending migrations", "no schema"
	accLabelErr                = "read env_meta label"
)

func accWant(t *testing.T, code int, wantErr string, args ...string) captured {
	t.Helper()
	got := runCapture(args, nil)
	if got.code != code || (code == 0 && got.stderr != "") || (code != 0 && got.stdout != "") || !strings.Contains(got.stderr, wantErr) {
		t.Fatalf("run %v: code=%d stdout=%q stderr=%q, want code=%d with %q", db.MaskDSN(strings.Join(args, " ")), got.code, got.stdout, got.stderr, code, wantErr)
	}
	return got
}

func accWantUnchanged(t *testing.T, dsn string, before accState) {
	t.Helper()
	if after := accStateOf(t, dsn); after != before {
		t.Fatalf("base changed: %+v -> %+v", before, after)
	}
}

func accFresh(t *testing.T, label string) (accBase, accState) {
	t.Helper()
	b := accNewBase(t)
	accSetParam(t, b.owner, label)
	st := accStateOf(t, b.owner)
	if st.schema || st.migrated {
		t.Fatalf("a fresh base must carry no ticket schema: %+v", st)
	}
	return b, st
}

func accSigned(t *testing.T) []db.SignedMigration {
	t.Helper()
	signed, err := db.LoadSignedMigrations()
	if err != nil {
		t.Fatalf("load signed migrations: %v", err)
	}
	return signed
}

func accWantApplied(t *testing.T, dsn string) accState {
	t.Helper()
	signed := accSigned(t)
	st := accStateOf(t, dsn)
	if !st.schema || !st.migrated || st.rows != len(signed) || st.first != signed[0].Version || st.last != signed[len(signed)-1].Version {
		t.Fatalf("migrations not applied: %+v", st)
	}
	return st
}

func accWantPending(t *testing.T, stdout string) {
	t.Helper()
	for _, want := range []string{"env: " + accTestLabel, accNoSchema} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("dry-run must print %q, got %q", want, stdout)
		}
	}
	if strings.Contains(stdout, accNoPending) {
		t.Fatalf("dry-run must not print %q while migrations are pending", accNoPending)
	}
	for _, m := range accSigned(t) {
		for _, want := range []string{fmt.Sprintf("pending %d %s", m.Version, m.Name), "signer " + m.SignerFingerprint, string(m.SQL)} {
			if !strings.Contains(stdout, want) {
				t.Fatalf("dry-run must print pending %d with its signer fingerprint and full SQL", m.Version)
			}
		}
	}
}

func TestAcceptance(t *testing.T) {
	t.Run("prod_by_parameter_without_prod_refuses", func(t *testing.T) {
		b, before := accFresh(t, accProdLabel)
		accWant(t, 1, prodRefusal, "--db", b.owner)
		accWantUnchanged(t, b.owner, before)
	})
	t.Run("prod_with_prod_applies_pending", func(t *testing.T) {
		b, _ := accFresh(t, accProdLabel)
		accWant(t, 0, "", "--db", b.owner, "--prod")
		st := accWantApplied(t, b.owner)
		if st.row != "" || st.param != accProdLabel {
			t.Fatalf("ticket-migrate must not write the label: %+v", st)
		}
	})
	t.Run("prod_by_row_and_parameter_refuses", func(t *testing.T) {
		b, _ := accFresh(t, accTestLabel)
		accInit(t, b.owner)
		accSetRow(t, b.owner, accProdLabel)
		accSetParam(t, b.owner, accProdLabel)
		before := accStateOf(t, b.owner)
		accWant(t, 1, prodRefusal, "--db", b.owner)
		accWantUnchanged(t, b.owner, before)
		accWant(t, 0, "", "--db", b.owner, "--prod")
		accWantUnchanged(t, b.owner, before)
	})
	t.Run("non_prod_applies_without_prod", func(t *testing.T) {
		b, before := accFresh(t, accTestLabel)
		accWant(t, 0, "", "--db", b.owner)
		st := accWantApplied(t, b.owner)
		if st.row != before.row || st.param != before.param {
			t.Fatalf("ticket-migrate must not write the label: %+v", st)
		}
	})
	t.Run("dry_run_changes_nothing", func(t *testing.T) {
		b, before := accFresh(t, accTestLabel)
		accWantPending(t, accWant(t, 0, "", "--db", b.owner, "--dry-run").stdout)
		accWantUnchanged(t, b.owner, before)
		accInit(t, b.owner)
		settled := accStateOf(t, b.owner)
		got := accWant(t, 0, "", "--db", b.owner, "--dry-run")
		if !strings.Contains(got.stdout, accNoPending) {
			t.Fatalf("an initialised base must report %q, got %q", accNoPending, got.stdout)
		}
		accWantUnchanged(t, b.owner, settled)
	})
	t.Run("dry_run_on_prod_without_prod_refuses", func(t *testing.T) {
		b, before := accFresh(t, accProdLabel)
		accWant(t, 1, prodRefusal, "--db", b.owner, "--dry-run")
		accWantUnchanged(t, b.owner, before)
	})
	t.Run("owner_required", func(t *testing.T) {
		b, before := accFresh(t, accTestLabel)
		accWant(t, 1, db.ErrNeedsOwner.Error(), "--db", b.app)
		accWantUnchanged(t, b.owner, before)
	})
	t.Run("label_read_error_refuses", func(t *testing.T) {
		b, _ := accFresh(t, accTestLabel)
		accSQL(t, b.owner, "CREATE SCHEMA "+accSchema)
		accSQL(t, b.owner, "CREATE TABLE "+accMeta+" (id int)")
		accWant(t, 1, accLabelErr, "--db", b.owner)
		accWant(t, 1, accLabelErr, "--db", b.owner, "--prod")
		var migrated bool
		accSQL(t, b.owner, "SELECT to_regclass('"+accMigrations+"') IS NOT NULL", &migrated)
		if migrated {
			t.Fatal("schema_migrations must stay absent after a refused label read")
		}
	})
}
