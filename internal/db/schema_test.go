package db

import (
	"context"
	"errors"
	"testing"
)

const (
	ticketRelationsSQL   = "SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'ticket'"
	ticketDefaultACLsSQL = "SELECT count(*) FROM pg_default_acl a JOIN pg_namespace n ON n.oid = a.defaclnamespace WHERE n.nspname = 'ticket'"
	trgmInPublicSQL      = "SELECT count(*) FROM pg_extension e JOIN pg_namespace n ON n.oid = e.extnamespace WHERE e.extname = 'pg_trgm' AND n.nspname = 'public'"
	ticketAppRoleSQL     = "SELECT count(*) FROM pg_roles WHERE rolname = 'ticket_app'"
	publicSchemaSQL      = "SELECT count(*) FROM pg_namespace WHERE nspname = 'public'"
	appSchemaUsageSQL    = "SELECT has_schema_privilege('ticket_app', 'ticket', 'USAGE')::int"
)

func TestSchemaExists(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openTestDB(t, ownerDSN)
	ctx := testContext(t)
	requireSchemaState(t, ctx, d, false)
	mustMigrate(t, ctx, d, ownerDSN)
	requireSchemaState(t, ctx, d, true)
	dropTicketSchema(t, ctx, d)
	requireSchemaState(t, ctx, d, false)
}

func TestRequireOwner(t *testing.T) {
	ownerDSN, appDSN := testDB(t)
	ctx := testContext(t)
	owner := openTestDB(t, ownerDSN)
	mustMigrate(t, ctx, owner, ownerDSN)
	if err := RequireOwner(ctx, owner.Pool()); err != nil {
		t.Fatalf("owner RequireOwner=%v, want nil", err)
	}
	app := openTestDB(t, appDSN)
	if err := RequireOwner(ctx, app.Pool()); !errors.Is(err, ErrNeedsOwner) {
		t.Fatalf("app RequireOwner=%v, want ErrNeedsOwner", err)
	}
}

func TestDropTicketSchemaKeepsRoleAndExtension(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openTestDB(t, ownerDSN)
	ctx := testContext(t)
	mustMigrate(t, ctx, d, ownerDSN)
	aclsBefore := queryInt(t, ctx, d.Pool(), ticketDefaultACLsSQL)
	if aclsBefore <= 0 {
		t.Fatalf("default privileges before drop=%d, want > 0", aclsBefore)
	}
	dropTicketSchema(t, ctx, d)
	requireEq(t, queryInt(t, ctx, d.Pool(), ticketAppRoleSQL), int64(1), "ticket_app role")
	requireEq(t, queryInt(t, ctx, d.Pool(), trgmInPublicSQL), int64(1), "pg_trgm in public")
	requireEq(t, queryInt(t, ctx, d.Pool(), publicSchemaSQL), int64(1), "public schema")
	requireEq(t, queryInt(t, ctx, d.Pool(), ticketRelationsSQL), int64(0), "ticket relations")
	requireEq(t, queryInt(t, ctx, d.Pool(), ticketDefaultACLsSQL), int64(0), "default privileges after drop")
	mustMigrate(t, ctx, d, ownerDSN)
	requireEq(t, queryInt(t, ctx, d.Pool(), ticketDefaultACLsSQL), aclsBefore, "default privileges restored")
	requireEq(t, queryInt(t, ctx, d.Pool(), appSchemaUsageSQL), int64(1), "ticket_app usage restored")
}

func TestDropTicketSchemaOnMissingSchema(t *testing.T) {
	ownerDSN, _ := testDB(t)
	d := openTestDB(t, ownerDSN)
	ctx := testContext(t)
	if err := DropTicketSchema(ctx, d.Pool()); err == nil {
		t.Fatal("DropTicketSchema without schema ticket must fail so callers keep checking SchemaExists first")
	}
}

func requireSchemaState(t *testing.T, ctx context.Context, d *DB, want bool) {
	t.Helper()
	got, err := SchemaExists(ctx, d.Pool())
	if err != nil || got != want {
		t.Fatalf("SchemaExists=%v err=%v, want %v", got, err, want)
	}
}

func dropTicketSchema(t *testing.T, ctx context.Context, d *DB) {
	t.Helper()
	if err := DropTicketSchema(ctx, d.Pool()); err != nil {
		t.Fatalf("DropTicketSchema: %v", err)
	}
}
