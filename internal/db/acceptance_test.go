package db

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const (
	acceptanceSchemaVersion = 3
	acceptanceInvalidIndex  = "acceptance_invalid_idx"
)

const acceptanceValidIndexSQL = `SELECT count(*) FROM pg_index i
	JOIN pg_class c ON c.oid = i.indexrelid
	JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE n.nspname = 'ticket' AND c.relname = ANY($1) AND i.indisvalid`

const acceptanceInvalidIndexSQL = `SELECT count(*) FROM pg_index i
	JOIN pg_class c ON c.oid = i.indexrelid
	JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE n.nspname = 'ticket' AND c.relname = $1 AND NOT i.indisvalid`

func TestAcceptancePing(t *testing.T) {
	requireAcceptanceEnv(t)
	ownerDSN, appDSN := testDB(t)
	ctx := testContext(t)
	owner := openTestDB(t, ownerDSN)
	if err := owner.Ping(ctx); err != nil {
		t.Fatalf("owner ping: %s", MaskError(err, DSNPassword(ownerDSN)))
	}
	requireEq(t, queryInt(t, ctx, owner.Pool(), "SELECT count(*) FROM pg_namespace WHERE nspname = 'ticket'"), int64(0), "clean db ticket schema")
	mustMigrate(t, ctx, owner, ownerDSN)
	requireEq(t, queryInt(t, ctx, owner.Pool(), "SELECT count(*) FROM pg_roles WHERE rolname = 'ticket_app'"), int64(1), "ticket_app role")
	app := openTestDB(t, appDSN)
	if err := app.Ping(ctx); err != nil {
		t.Fatalf("app ping: %s", MaskError(err, DSNPassword(appDSN)))
	}
	requireUnreachableDSN(t)
	requireBoundedPing(t, ownerDSN)
}

const (
	acceptanceConnectTimeout = 2 * time.Second
	acceptanceFailureBudget  = 5 * time.Second
)

// WHY: RFC 5737 TEST-NET-1 address never answers, so the connect attempt ends by timeout; a refused port would return instantly and leave ConnectTimeout unexercised.
const acceptanceUnreachableAddr = "192.0.2.1:5432"

func requireUnreachableDSN(t *testing.T) {
	t.Helper()
	dsn := "postgres://ticket_owner:" + acceptanceSecret + "@" + acceptanceUnreachableAddr + "/tickets?sslmode=disable"
	pc, err := poolConfig(Config{DSN: dsn, ConnectTimeout: acceptanceConnectTimeout})
	if err != nil {
		t.Fatalf("pool config: %s", MaskError(err))
	}
	if pc.ConnConfig.ConnectTimeout != acceptanceConnectTimeout {
		t.Fatalf("pool connect timeout=%v, want %v", pc.ConnConfig.ConnectTimeout, acceptanceConnectTimeout)
	}
	start := time.Now()
	_, err = Open(context.Background(), Config{DSN: dsn, ConnectTimeout: acceptanceConnectTimeout})
	elapsed := time.Since(start)
	t.Logf("unreachable DSN failed after %s", elapsed)
	if err == nil {
		t.Fatal("unreachable DSN must fail to open")
	}
	if elapsed > acceptanceFailureBudget {
		t.Fatalf("unreachable DSN took %s, want an error within %s", elapsed, acceptanceFailureBudget)
	}
	requireNoSecretLeak(t, err)
}

func requireBoundedPing(t *testing.T, dsn string) {
	t.Helper()
	d, err := Open(context.Background(), Config{DSN: dsn, MaxConns: 1, ConnectTimeout: acceptanceConnectTimeout})
	if err != nil {
		t.Fatalf("open: %s", MaskError(err, DSNPassword(dsn)))
	}
	t.Cleanup(d.Close)
	ctx, cancel := context.WithTimeout(context.Background(), testDBTimeout)
	defer cancel()
	held, err := d.Pool().Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire: %s", MaskError(err, DSNPassword(dsn)))
	}
	defer held.Release()
	start := time.Now()
	err = d.Ping(context.Background())
	elapsed := time.Since(start)
	t.Logf("ping on exhausted pool failed after %s", elapsed)
	if err == nil {
		t.Fatal("ping on exhausted pool must fail")
	}
	if elapsed > acceptanceFailureBudget {
		t.Fatalf("ping on exhausted pool took %s, want an error within %s", elapsed, acceptanceFailureBudget)
	}
}

func requireNoSecretLeak(t *testing.T, err error) {
	t.Helper()
	if msg := err.Error(); strings.Contains(msg, acceptanceSecret) || strings.Contains(msg, "postgres://") {
		t.Fatal("error message leaks DSN or password")
	}
}

func TestAcceptanceMigrateIdempotent(t *testing.T) {
	requireAcceptanceEnv(t)
	ownerDSN, appDSN := testDB(t)
	ctx := testContext(t)
	owner := openTestDB(t, ownerDSN)
	first := mustMigrate(t, ctx, owner, ownerDSN)
	if len(first.Applied) != acceptanceSchemaVersion || first.To != acceptanceSchemaVersion {
		t.Fatalf("first migrate applied=%v to=%d, want %d applied", first.Applied, first.To, acceptanceSchemaVersion)
	}
	requireEq(t, len(mustMigrate(t, ctx, owner, ownerDSN).Applied), 0, "second migrate applied")
	requireAcceptanceVersion(t, ctx, owner)
	app := openTestDB(t, appDSN)
	requireAcceptanceVersion(t, ctx, app)
	if _, err := Migrate(ctx, app); !errors.Is(err, ErrNeedsOwner) {
		t.Fatalf("app Migrate err=%v, want ErrNeedsOwner", err)
	}
}

func requireAcceptanceVersion(t *testing.T, ctx context.Context, d *DB) {
	t.Helper()
	got, err := CurrentVersion(ctx, d)
	if err != nil || got != acceptanceSchemaVersion {
		t.Fatalf("CurrentVersion=%d err=%s, want %d", got, MaskError(err), acceptanceSchemaVersion)
	}
}

func TestAcceptanceIndexes(t *testing.T) {
	requireAcceptanceEnv(t)
	ownerDSN, _ := testDB(t)
	ctx := testContext(t)
	owner := openTestDB(t, ownerDSN)
	mustMigrate(t, ctx, owner, ownerDSN)
	login := acceptanceLogin("acceptance_idx")
	userID := queryInt(t, ctx, owner.Pool(), "INSERT INTO ticket.users (login, display_name, role) VALUES ($1, 'Acceptance', 'user') RETURNING id", login)
	number := queryInt(t, ctx, owner.Pool(), "INSERT INTO ticket.tickets (page, state, status, title, owner_user_id) VALUES ('первая редакция', 'main', 'open', 'acceptance', $1) RETURNING number", userID)
	acceptanceCleanup(t, owner, login)
	before := ticketTSV(t, ctx, owner, number)
	acceptanceExec(t, ctx, owner, "UPDATE ticket.tickets SET page = 'тикеты тикетов' WHERE number = $1", number)
	after := ticketTSV(t, ctx, owner, number)
	if after == before || !strings.Contains(after, "тикет") {
		t.Fatalf("search_tsv must refresh on UPDATE page: before=%q after=%q", before, after)
	}
	tsquery := "SELECT count(*) FROM ticket.tickets WHERE number = $1 AND search_tsv @@ to_tsquery('russian', 'тикет:*')"
	requireEq(t, queryInt(t, ctx, owner.Pool(), tsquery, number), int64(1), "russian tsquery rows")
	requireEq(t, queryInt(t, ctx, owner.Pool(), "SELECT count(*) FROM ticket.tickets WHERE page % 'тикеты'"), int64(1), "pg_trgm % rows")
	requireTrgmSimilarity(t, ctx, owner)
	requireEq(t, queryInt(t, ctx, owner.Pool(), acceptanceValidIndexSQL, expectedIndexes), int64(len(expectedIndexes)), "valid named indexes")
	acceptanceRequireInvalidIndex(t, ctx, owner)
	requireEq(t, queryInt(t, ctx, owner.Pool(), acceptanceValidIndexSQL, []string{acceptanceInvalidIndex}), int64(0), "invalid index counted as valid")
}

func acceptanceRequireInvalidIndex(t *testing.T, ctx context.Context, d *DB) {
	t.Helper()
	dup := "INSERT INTO ticket.tickets (page, state, status, title, owner_user_id) SELECT 'дубль', 'main', 'open', title, owner_user_id FROM ticket.tickets ORDER BY number LIMIT 1"
	acceptanceExec(t, ctx, d, dup)
	if _, err := d.Pool().Exec(ctx, "CREATE UNIQUE INDEX CONCURRENTLY "+acceptanceInvalidIndex+" ON ticket.tickets (title)"); err == nil {
		t.Fatal("concurrent unique index over duplicate titles must fail")
	}
	requireEq(t, queryInt(t, ctx, d.Pool(), acceptanceInvalidIndexSQL, acceptanceInvalidIndex), int64(1), "invalid probe index")
}

func TestAcceptanceLabelStates(t *testing.T) {
	requireAcceptanceEnv(t)
	ownerDSN, _ := testDB(t)
	ctx := testContext(t)
	owner := openTestDB(t, ownerDSN)
	mustMigrate(t, ctx, owner, ownerDSN)
	t.Cleanup(func() { acceptanceWriteLabel(t, owner, labelTest) })
	acceptanceRequireState(t, ctx, ownerDSN, LabelAllMissing)
	writeLabelTx(t, ctx, owner.Pool(), labelTest, nil)
	acceptanceRequireState(t, ctx, ownerDSN, LabelOK)
	writeLabelTx(t, ctx, owner.Pool(), labelProd, nil)
	requireLabel(t, ctx, openTestDB(t, ownerDSN), labelProd)
	writeLabelTx(t, ctx, owner.Pool(), labelProd, nil)
	requireLabel(t, ctx, openTestDB(t, ownerDSN), labelProd)
	execOK(t, ctx, owner.Pool(), "DO $$ BEGIN EXECUTE format('ALTER DATABASE %I RESET ticket.env_label', current_database()); END $$")
	acceptanceRequireState(t, ctx, ownerDSN, LabelMissingParam)
	writeLabelTx(t, ctx, owner.Pool(), labelTest, nil)
	execOK(t, ctx, owner.Pool(), "DELETE FROM ticket.env_meta WHERE id")
	acceptanceRequireState(t, ctx, ownerDSN, LabelMissingRow)
	writeLabelTx(t, ctx, owner.Pool(), labelTest, nil)
	execOK(t, ctx, owner.Pool(), "UPDATE ticket.env_meta SET label = 'PROD' WHERE id")
	acceptanceRequireState(t, ctx, ownerDSN, LabelMismatch)
	acceptanceWriteLabel(t, owner, labelTest)
	requireLabel(t, ctx, openTestDB(t, ownerDSN), labelTest)
}

func TestAcceptanceGUCAndRLSSmoke(t *testing.T) {
	requireAcceptanceEnv(t)
	ownerDSN, appDSN := testDB(t)
	ctx := testContext(t)
	owner := openTestDB(t, ownerDSN)
	mustMigrate(t, ctx, owner, ownerDSN)
	login := acceptanceLogin("acceptance_rls")
	userID := queryInt(t, ctx, owner.Pool(), "INSERT INTO ticket.users (login, display_name, role) VALUES ($1, 'Acceptance', 'user') RETURNING id", login)
	queryInt(t, ctx, owner.Pool(), "INSERT INTO ticket.tickets (page, state, status, title, owner_user_id) VALUES ('acceptance page', 'main', 'open', 'acceptance', $1) RETURNING number", userID)
	acceptanceCleanup(t, owner, login)
	app := openTestDB(t, appDSN)
	requireEq(t, queryInt(t, ctx, app.Pool(), "SELECT count(*) FROM ticket.tickets"), int64(0), "empty context tickets")
	requireEq(t, queryInt(t, ctx, app.Pool(), "SELECT count(*) FROM ticket.schema_migrations"), int64(acceptanceSchemaVersion), "app schema_migrations select")
	requireEq(t, queryInt(t, ctx, app.Pool(), "SELECT count(*) FROM ticket.env_meta"), int64(0), "app env_meta select")
	checkContextAfterCommit(t, ctx, app.Pool(), userID)
	requireResetAfterAcquire(t, ctx, app.Pool(), "after acceptance tx")
	expectDenied(t, ctx, app.Pool(), userID, "DELETE FROM ticket.tickets")
	expectDenied(t, ctx, app.Pool(), userID, "CREATE TABLE ticket.acceptance_ddl_probe (x int)")
	expectDenied(t, ctx, app.Pool(), userID, "SELECT password_hash FROM ticket.users")
}
