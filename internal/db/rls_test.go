package db

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	rlsTablesSQL   = "SELECT (SELECT count(*) FROM ticket.tickets)+(SELECT count(*) FROM ticket.ticket_user_grants)+(SELECT count(*) FROM ticket.ticket_group_grants)+(SELECT count(*) FROM ticket.group_members)+(SELECT count(*) FROM ticket.groups)+(SELECT count(*) FROM ticket.users)"
	rlsTicketByNum = "SELECT count(*) FROM ticket.tickets WHERE number = $1"
)

func TestRLSReadWriteMatrix(t *testing.T) {
	ownerDSN, appDSN := testDB(t)
	ctx := testContext(t)
	owner := openTestDB(t, ownerDSN)
	mustMigrate(t, ctx, owner, ownerDSN)
	fx := seedRLSFx(t, ctx, owner)
	app := openTestDB(t, appDSN)
	requireEmptyContext(t, ctx, app)
	requirePrincipalFunc(t, ctx, app, fx)
	requireVisibility(t, ctx, app, fx)
	checkRoleSpoof(t, ctx, app.Pool(), fx)
	checkAppUserIDParse(t, ctx, app.Pool())
	checkContextAfterCommit(t, ctx, app.Pool(), fx.aliceID)
	expectDenied(t, ctx, app.Pool(), fx.aliceID, "DELETE FROM ticket.tickets")
	expectDenied(t, ctx, app.Pool(), fx.aliceID, "TRUNCATE ticket.tickets")
	expectDenied(t, ctx, app.Pool(), fx.aliceID, "CREATE TABLE ticket.ddl_probe (x int)")
	expectDenied(t, ctx, app.Pool(), fx.aliceID, "SELECT password_hash FROM ticket.users")
	expectDenied(t, ctx, app.Pool(), fx.aliceID, "SELECT * FROM ticket.users")
	actorRequire(t, ctx, app.Pool(), fx.aliceID, fx.users, "allowed users columns", "SELECT count(*) FROM ticket.users")
	expectDenied(t, ctx, app.Pool(), fx.aliceID, "INSERT INTO ticket.tickets (page, state, status, title, owner_user_id) VALUES ('p', 'archive', 'open', 't', $1)", fx.aliceID)
	requireTagRows(t, ctx, app.Pool(), fx.aliceID, 0, "update deleted ticket", "UPDATE ticket.tickets SET title = 'z' WHERE number = $1", fx.deletedTicket)
	requireTagRows(t, ctx, app.Pool(), fx.aliceID, 0, "non-admin users update", "UPDATE ticket.users SET role = 'admin' WHERE id = $1", fx.aliceID)
	requireTagRows(t, ctx, app.Pool(), fx.aliceID, 1, "owner ticket insert", "INSERT INTO ticket.tickets (page, state, status, title, owner_user_id) VALUES ('own', 'main', 'open', 'own', $1)", fx.aliceID)
}
func requireEq[T comparable](t *testing.T, got, want T, label string) {
	if got != want {
		t.Fatalf("%s=%v, want %v", label, got, want)
	}
}
func requireEmptyContext(t *testing.T, ctx context.Context, app *DB) {
	requireEq(t, queryInt(t, ctx, app.Pool(), rlsTablesSQL), int64(0), "empty context protected rows")
	requireEq(t, queryInt(t, ctx, app.Pool(), "SELECT count(*) FROM ticket.users"), int64(0), "empty context users")
	requireEq(t, queryInt(t, ctx, app.Pool(), "SELECT count(*) FROM ticket.env_meta"), int64(0), "env_meta rows")
	requireEq(t, queryInt(t, ctx, app.Pool(), "SELECT count(*) FROM ticket.schema_migrations"), int64(wantVersion(t)), "schema_migrations rows")
}
func requirePrincipalFunc(t *testing.T, ctx context.Context, app *DB, fx rlsFixture) {
	var id int64
	var role string
	if err := app.Pool().QueryRow(ctx, "SELECT user_id, user_role FROM ticket.app_resolve_principal($1)", "ALICE").Scan(&id, &role); err != nil {
		t.Fatalf("resolve ALICE: %v", err)
	}
	requireEq(t, id, fx.aliceID, "resolved id")
	requireEq(t, role, "user", "resolved role")
	for _, login := range []string{"disabled", "nobody", ""} {
		requireEq(t, queryInt(t, ctx, app.Pool(), "SELECT count(*) FROM ticket.app_resolve_principal($1)", login), int64(0), "resolve "+login)
	}
}
func requireVisibility(t *testing.T, ctx context.Context, app *DB, fx rlsFixture) {
	for _, c := range []struct{ actor, own, bob int64 }{{fx.aliceID, 1, 0}, {fx.bobID, 1, 1}, {fx.carolID, 1, 0}} {
		actorRequire(t, ctx, app.Pool(), c.actor, c.own, "own number", rlsTicketByNum, fx.aliceTicket)
		actorRequire(t, ctx, app.Pool(), c.actor, c.own, "own page", "SELECT count(*) FROM ticket.tickets WHERE number = $1 AND page = $2", fx.aliceTicket, "тикет alice")
		actorRequire(t, ctx, app.Pool(), c.actor, c.own, "own tsv", "SELECT count(*) FROM ticket.tickets WHERE number = $1 AND search_tsv @@ to_tsquery('russian', 'тикет:*')", fx.aliceTicket)
		actorRequire(t, ctx, app.Pool(), c.actor, c.bob, "other number", rlsTicketByNum, fx.bobTicket)
	}
	actorRequire(t, ctx, app.Pool(), fx.carolID, fx.groupTables, "group tables", "SELECT (SELECT count(*) FROM ticket.groups)+(SELECT count(*) FROM ticket.group_members)+(SELECT count(*) FROM ticket.ticket_group_grants)")
	actorRequire(t, ctx, app.Pool(), fx.adminID, fx.tickets, "admin view", "SELECT count(*) FROM ticket.tickets")
	actorRequire(t, ctx, app.Pool(), fx.bobID, fx.userGrants, "direct grant row", "SELECT count(*) FROM ticket.ticket_user_grants")
	actorRequire(t, ctx, app.Pool(), fx.carolID, fx.groupGrants, "group grant row", "SELECT count(*) FROM ticket.ticket_group_grants")
	actorRequire(t, ctx, app.Pool(), fx.aliceID, fx.userGrants, "owner sees user grants", "SELECT count(*) FROM ticket.ticket_user_grants")
	actorRequire(t, ctx, app.Pool(), fx.bobID, fx.groupGrants, "grantee sees group grants", "SELECT count(*) FROM ticket.ticket_group_grants")
}
func actorRequire(t *testing.T, ctx context.Context, pool *pgxpool.Pool, actor, want int64, label, query string, args ...any) {
	conn := acquireConn(t, ctx, pool, "count acquire")
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("count begin: %v", err)
	}
	defer rollbackQuietly(ctx, tx)
	setActor(t, ctx, tx, actor)
	var n int64
	if err := tx.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		t.Fatalf("actor count: %v", err)
	}
	requireEq(t, n, want, label)
}
func checkRoleSpoof(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fx rlsFixture) {
	conn := acquireConn(t, ctx, pool, "spoof acquire")
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("spoof begin: %v", err)
	}
	defer rollbackQuietly(ctx, tx)
	setActor(t, ctx, tx, fx.aliceID)
	if _, err := tx.Exec(ctx, "SELECT set_config('app.user_role', 'admin', true)"); err != nil {
		t.Fatalf("spoof role: %v", err)
	}
	var n int64
	if err := tx.QueryRow(ctx, rlsTicketByNum, fx.bobTicket).Scan(&n); err != nil {
		t.Fatalf("spoof query: %v", err)
	}
	requireEq(t, n, int64(0), "role spoof rows")
}
func checkAppUserIDParse(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	conn := acquireConn(t, ctx, pool, "parse acquire")
	defer conn.Release()
	for _, arg := range []any{"abc", "", nil} {
		tx, err := conn.Begin(ctx)
		if err != nil {
			t.Fatalf("parse begin: %v", err)
		}
		defer rollbackQuietly(ctx, tx)
		if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", arg); err != nil {
			t.Fatalf("parse set_config: %v", err)
		}
		var got *int64
		if err := tx.QueryRow(ctx, "SELECT ticket.app_user_id()").Scan(&got); err != nil {
			t.Fatalf("app_user_id: %v", err)
		}
		requireEq(t, got, (*int64)(nil), "app_user_id")
	}
}
func checkContextAfterCommit(t *testing.T, ctx context.Context, pool *pgxpool.Pool, actor int64) {
	conn := acquireConn(t, ctx, pool, "commit acquire")
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("commit begin: %v", err)
	}
	setActor(t, ctx, tx, actor)
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	requireNoActor(t, ctx, conn, "after commit")
	tx, err = conn.Begin(ctx)
	if err != nil {
		t.Fatalf("rollback begin: %v", err)
	}
	setActor(t, ctx, tx, actor)
	rollbackStrict(t, ctx, tx)
	requireNoActor(t, ctx, conn, "after rollback")
}
func requireNoActor(t *testing.T, ctx context.Context, conn *pgxpool.Conn, label string) {
	var current *string
	if err := conn.QueryRow(ctx, "SELECT NULLIF(current_setting('app.user_id', true), '')").Scan(&current); err != nil {
		t.Fatalf("%s read: %v", label, err)
	}
	if current != nil {
		t.Fatalf("app.user_id leaked %s: %q", label, *current)
	}
}
func requireTagRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, actor, want int64, label, query string, args ...any) {
	tag, err := actorExec(t, ctx, pool, actor, query, args...)
	if err != nil {
		t.Fatalf("%s: %v", label, err)
	}
	requireEq(t, int64(tag.RowsAffected()), want, label+" rows")
}
func expectDenied(t *testing.T, ctx context.Context, pool *pgxpool.Pool, actor int64, query string, args ...any) {
	_, err := actorExec(t, ctx, pool, actor, query, args...)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("want denial 42501, got %v: %s", err, query)
	}
}
func TestResolvePrincipal(t *testing.T) {
	ownerDSN, appDSN := testDB(t)
	ctx := testContext(t)
	owner := openTestDB(t, ownerDSN)
	mustMigrate(t, ctx, owner, ownerDSN)
	users := "INSERT INTO ticket.users (login, display_name, role) VALUES ($1, $2, $3) RETURNING id"
	adminID := queryInt(t, ctx, owner.Pool(), users, "Admin", "Admin", "admin")
	userID := queryInt(t, ctx, owner.Pool(), users, "User", "User", "user")
	queryInt(t, ctx, owner.Pool(), "INSERT INTO ticket.users (login, display_name, role, disabled) VALUES ($1, 'Off', 'user', true) RETURNING id", "disabled")
	app := openTestDB(t, appDSN)
	requirePrincipal(t, ctx, app, "user", userID, "user")
	requirePrincipal(t, ctx, app, "ADMIN", adminID, "admin")
	for _, login := range []string{"disabled", "ghost", ""} {
		if _, err := app.ResolvePrincipal(ctx, login); !errors.Is(err, ErrPrincipalMissing) {
			t.Fatalf("ResolvePrincipal(%q) err=%v, want ErrPrincipalMissing", login, err)
		}
	}
}
func requirePrincipal(t *testing.T, ctx context.Context, app *DB, login string, id int64, role string) {
	p, err := app.ResolvePrincipal(ctx, login)
	if err != nil {
		t.Fatalf("ResolvePrincipal(%q): %v", login, err)
	}
	requireEq(t, p.ID, id, login+" id")
	requireEq(t, p.Role, role, login+" role")
}
func TestRoleTicketAppFlags(t *testing.T) {
	ownerDSN, appDSN := testDB(t)
	ctx := testContext(t)
	owner := openTestDB(t, ownerDSN)
	mustMigrate(t, ctx, owner, ownerDSN)
	queryInt(t, ctx, owner.Pool(), "INSERT INTO ticket.users (login, display_name, role) VALUES ('admin', 'Admin', 'admin') RETURNING id")
	app := openTestDB(t, appDSN)
	requireRoleFlags(t, ctx, app)
	requirePolicies(t, ctx, app)
	requireAdminInsert(t, ctx, app)
	requireSimilarity(t, ctx, app)
	requireEq(t, sameIndexSet(validIndexNames(t, ctx, app, appDSN), expectedIndexes), true, "valid named indexes")
}
func requireRoleFlags(t *testing.T, ctx context.Context, app *DB) {
	query := `SELECT ARRAY[r.rolsuper, r.rolbypassrls, r.rolcreatedb, r.rolcreaterole, has_table_privilege('ticket_app','ticket.users','DELETE'), has_table_privilege('ticket_app','ticket.schema_migrations','INSERT'), has_table_privilege('ticket_app','ticket.users','SELECT'), has_column_privilege('ticket_app','ticket.users','password_hash','SELECT'), has_schema_privilege('ticket_app','public','USAGE')]::text FROM pg_roles r WHERE r.rolname = 'ticket_app'`
	var got string
	if err := app.Pool().QueryRow(ctx, query).Scan(&got); err != nil {
		t.Fatalf("role flags: %v", err)
	}
	requireEq(t, got, "{f,f,f,f,f,f,f,f,t}", "role flags")
}
func requirePolicies(t *testing.T, ctx context.Context, app *DB) {
	tableQuery := "SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'ticket' AND c.relkind = 'r' AND c.relname <> 'schema_migrations' AND NOT c.relrowsecurity"
	requireEq(t, queryInt(t, ctx, app.Pool(), tableQuery), int64(0), "tables without RLS")
	policies := "SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'ticket' AND c.relrowsecurity AND (SELECT count(*) FROM pg_policies p WHERE p.schemaname = 'ticket' AND p.tablename = c.relname) < 2"
	requireEq(t, queryInt(t, ctx, app.Pool(), policies), int64(0), "tables with <2 policies")
}
func requireAdminInsert(t *testing.T, ctx context.Context, app *DB) {
	adminID := queryInt(t, ctx, app.Pool(), "SELECT user_id FROM ticket.app_resolve_principal('admin')")
	sql := "INSERT INTO ticket.users (login, display_name, role) VALUES ('newbie', 'Newbie', 'user')"
	requireTagRows(t, ctx, app.Pool(), adminID, 1, "admin users insert", sql)
}
func requireSimilarity(t *testing.T, ctx context.Context, app *DB) {
	var sim float64
	if err := app.Pool().QueryRow(ctx, "SELECT similarity('тикет', 'тикеты')").Scan(&sim); err != nil || sim <= 0 {
		t.Fatalf("similarity=%v err=%v, want > 0", sim, err)
	}
}
