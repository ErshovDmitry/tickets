package db

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

const integrationTimeout = 15 * time.Second

func wantVersion(t *testing.T) int {
	t.Helper()
	migs, err := loadMigrations(embeddedMigrations)
	if err != nil {
		t.Fatal(err)
	}
	maxVersion := 0
	for _, m := range migs {
		maxVersion = max(maxVersion, m.version)
	}
	return maxVersion
}
func TestMigrateIntegration(t *testing.T) {
	t.Run("fresh", testMigrateFresh)
	t.Run("rollback", testMigrateRollback)
}
func testMigrateFresh(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openTestDB(t, ownerDSN)
	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	defer cancel()
	if len(mustMigrate(t, ctx, d, ownerDSN).Applied) == 0 {
		t.Fatalf("expected applied migrations, got none")
	}
	checkCurrentVersion(t, ctx, d, ownerDSN)
	if len(mustMigrate(t, ctx, d, ownerDSN).Applied) != 0 {
		t.Fatalf("second migrate must apply nothing")
	}
	checkCurrentVersion(t, ctx, d, ownerDSN)
}
func mustMigrate(t *testing.T, ctx context.Context, d *DB, dsn string) MigrateResult {
	t.Helper()
	res, err := Migrate(ctx, d)
	if err != nil {
		t.Fatalf("migrate: %s", MaskError(err, DSNPassword(dsn)))
	}
	return res
}
func testMigrateRollback(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openTestDB(t, ownerDSN)
	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	defer cancel()
	_, err := migrate(ctx, d, brokenMigrations())
	if err == nil {
		t.Fatalf("expected migration error")
	}
	if msg := MaskError(err, DSNPassword(ownerDSN)); leaksSQLOrDSN(msg) {
		t.Fatalf("error leaks SQL/DSN: %s", msg)
	}
	checkNoRollbackArtifacts(t, ctx, d, ownerDSN)
}
func leaksSQLOrDSN(msg string) bool {
	for _, fragment := range []string{"postgres://", "CREATE TABLE", "INSERT INTO"} {
		if strings.Contains(msg, fragment) {
			return true
		}
	}
	return false
}
func brokenMigrations() fstest.MapFS {
	return fstest.MapFS{"migrations/0001_broken.sql": {Data: []byte(
		"CREATE TABLE ticket.partial_probe (id int); INSERT INTO ticket.missing_table VALUES (1);")}}
}
func checkNoRollbackArtifacts(t *testing.T, ctx context.Context, d *DB, dsn string) {
	t.Helper()
	migrations := mustCount(t, ctx, d, dsn, "SELECT count(*) FROM ticket.schema_migrations WHERE version = 1")
	partial := mustCount(t, ctx, d, dsn, "SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'ticket' AND c.relname = 'partial_probe'")
	if migrations != 0 || partial != 0 {
		t.Fatalf("rollback left artifacts: migrations=%d partial=%d", migrations, partial)
	}
}
func mustCount(t *testing.T, ctx context.Context, d *DB, dsn, query string) int {
	t.Helper()
	var count int
	if err := d.Pool().QueryRow(ctx, query).Scan(&count); err != nil {
		t.Fatalf("query: %s", MaskError(err, DSNPassword(dsn)))
	}
	return count
}
func checkCurrentVersion(t *testing.T, ctx context.Context, d *DB, dsn string) {
	t.Helper()
	got, err := CurrentVersion(ctx, d)
	if err != nil {
		t.Fatalf("current version: %s", MaskError(err, DSNPassword(dsn)))
	}
	total := mustCount(t, ctx, d, dsn, "SELECT count(*) FROM ticket.schema_migrations")
	distinct := mustCount(t, ctx, d, dsn, "SELECT count(DISTINCT version) FROM ticket.schema_migrations")
	if want := wantVersion(t); got != want || total != distinct || total != want {
		t.Fatalf("version=%d total=%d distinct=%d want=%d", got, total, distinct, want)
	}
}
func TestEnsureSchemaIntegration(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openTestDB(t, ownerDSN)
	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	defer cancel()
	for i := 0; i < 2; i++ {
		if err := EnsureSchema(ctx, d); err != nil {
			t.Fatalf("ensure schema #%d: %s", i+1, MaskError(err, DSNPassword(ownerDSN)))
		}
	}
	migrations := mustCount(t, ctx, d, ownerDSN, "SELECT (to_regclass('ticket.schema_migrations') IS NOT NULL)::int")
	schemas := mustCount(t, ctx, d, ownerDSN, "SELECT count(*) FROM pg_namespace WHERE nspname = 'ticket'")
	if migrations != 1 || schemas != 1 {
		t.Fatalf("ensure schema result: migrations=%d schema=%d", migrations, schemas)
	}
}

type migrateOutcome struct {
	res MigrateResult
	err error
}

func TestParallelMigrate(t *testing.T) {
	ownerDSN, _ := testDB(t)
	first := openTestDB(t, ownerDSN)
	second := openTestDB(t, ownerDSN)
	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	defer cancel()
	for _, out := range runParallelMigrate(ctx, first, second) {
		if out.err != nil {
			t.Fatalf("parallel migrate: %s", MaskError(out.err, DSNPassword(ownerDSN)))
		}
	}
	checkCurrentVersion(t, ctx, first, ownerDSN)
}
func runParallelMigrate(ctx context.Context, dbs ...*DB) []migrateOutcome {
	start := make(chan struct{})
	outcomes := make(chan migrateOutcome, len(dbs))
	for _, d := range dbs {
		go func(d *DB) {
			<-start
			res, err := Migrate(ctx, d)
			outcomes <- migrateOutcome{res: res, err: err}
		}(d)
	}
	close(start)
	out := make([]migrateOutcome, 0, len(dbs))
	for range dbs {
		out = append(out, <-outcomes)
	}
	return out
}
