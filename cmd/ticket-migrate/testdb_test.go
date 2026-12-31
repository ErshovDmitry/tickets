package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"ticket/internal/db"
)

const (
	accAllowEnv, accDSNEnv    = "TICKETS_TEST_DB_ALLOW", "TICKETS_TEST_DB_DSN"
	accPrefix, accAdminDB     = "tickets_test_", "postgres"
	accOwnerRole, accAppRole  = "ticket_owner", "ticket_app"
	accSchema, accMeta        = "ticket", "ticket.env_meta"
	accMigrations, accTimeout = "ticket.schema_migrations", 10 * time.Second
)

var accCounter atomic.Uint64
var accNameRe = regexp.MustCompile("^" + accPrefix + "[a-z0-9_]+$")

type accBase struct{ owner, app string }

type accState struct {
	schema, migrated  bool
	first, last, rows int
	param, row        string
}

func accNewBase(t *testing.T) accBase {
	t.Helper()
	raw := os.Getenv(accDSNEnv)
	if os.Getenv(accAllowEnv) != "1" || raw == "" {
		t.Skip(accAllowEnv + "=1 and " + accDSNEnv + " required")
	}
	u, err := url.Parse(raw)
	if err != nil || u.User == nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatalf("test db: %s is not a postgres URL with a user", accDSNEnv)
	}
	if host := u.Hostname(); host != "127.0.0.1" && host != "::1" && host != "localhost" {
		t.Fatalf("test db: %s must target a loopback host", accDSNEnv)
	}
	name := fmt.Sprintf("%s%d_%d", accPrefix, os.Getpid(), accCounter.Add(1))
	dsn := func(dbName string, user *url.Userinfo) string {
		clone := *u
		clone.User, clone.Path, clone.RawPath = user, "/"+dbName, ""
		return clone.String()
	}
	admin := dsn(accAdminDB, u.User)
	accSQL(t, admin, "CREATE DATABASE "+name+" OWNER "+accOwnerRole)
	t.Cleanup(func() {
		if !accNameRe.MatchString(name) {
			t.Fatalf("test db cleanup refused: %q", name)
		}
		if err := accExec(admin, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("test db: drop %s: %s", name, db.MaskError(err, db.DSNPassword(admin)))
		}
	})
	return accBase{owner: dsn(name, u.User), app: dsn(name, url.User(accAppRole))}
}

func accExec(dsn, sql string, dest ...any) error {
	ctx, cancel := context.WithTimeout(context.Background(), accTimeout)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if len(dest) > 0 {
		return conn.QueryRow(ctx, sql).Scan(dest...)
	}
	_, err = conn.Exec(ctx, sql)
	return err
}

func accSQL(t *testing.T, dsn, sql string, dest ...any) {
	t.Helper()
	if err := accExec(dsn, sql, dest...); err != nil {
		t.Fatalf("test db sql: %s", db.MaskError(err, db.DSNPassword(dsn)))
	}
}

func accStateOf(t *testing.T, dsn string) accState {
	t.Helper()
	var st accState
	var hasMeta bool
	var param *string
	accSQL(t, dsn, "SELECT to_regnamespace('"+accSchema+"') IS NOT NULL, to_regclass('"+accMigrations+"') IS NOT NULL, to_regclass('"+accMeta+"') IS NOT NULL, current_setting('ticket.env_label', true)", &st.schema, &st.migrated, &hasMeta, &param)
	if param != nil {
		st.param = *param
	}
	if st.migrated {
		accSQL(t, dsn, "SELECT COALESCE(min(version),0), COALESCE(max(version),0), count(*) FROM "+accMigrations, &st.first, &st.last, &st.rows)
	}
	if hasMeta {
		accSQL(t, dsn, "SELECT COALESCE((SELECT label FROM "+accMeta+" WHERE id),'')", &st.row)
	}
	return st
}

func accInit(t *testing.T, dsn string) {
	t.Helper()
	accWant(t, 0, "", "--db", dsn)
	accSetRow(t, dsn, accTestLabel)
	accSetParam(t, dsn, accTestLabel)
}

func accSetParam(t *testing.T, dsn, label string) {
	t.Helper()
	accSQL(t, dsn, "DO $$ BEGIN EXECUTE format('ALTER DATABASE %I SET ticket.env_label = %L', current_database(), '"+label+"'); END $$")
}

func accSetRow(t *testing.T, dsn, label string) {
	t.Helper()
	accSQL(t, dsn, "INSERT INTO "+accMeta+"(id,label,set_at,set_by) VALUES (true,'"+label+"',now(),'acceptance') ON CONFLICT (id) DO UPDATE SET label=EXCLUDED.label")
}

func TestMigrateTimeout(t *testing.T) {
	if migrateTimeout != time.Minute {
		t.Fatalf("migrateTimeout = %v, want 1m", migrateTimeout)
	}
}
