package db

import (
	"context"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type rlsFixture struct{ aliceID, bobID, adminID, carolID, aliceTicket, bobTicket, deletedTicket, users, tickets, groupTables, userGrants, groupGrants int64 }

func seedRLSFx(t *testing.T, ctx context.Context, owner *DB) rlsFixture {
	t.Helper()
	fx := rlsFixture{}
	users := "INSERT INTO ticket.users (login, display_name, role) VALUES ($1, $2, $3) RETURNING id"
	fx.aliceID = queryInt(t, ctx, owner.Pool(), users, "alice", "Alice", "user")
	fx.bobID = queryInt(t, ctx, owner.Pool(), users, "bob", "Bob", "user")
	fx.adminID = queryInt(t, ctx, owner.Pool(), users, "admin", "Admin", "admin")
	fx.carolID = queryInt(t, ctx, owner.Pool(), users, "carol", "Carol", "user")
	queryInt(t, ctx, owner.Pool(), "INSERT INTO ticket.users (login, display_name, role, disabled) VALUES ($1, 'Disabled', 'user', true) RETURNING id", "disabled")
	groupID := queryInt(t, ctx, owner.Pool(), "INSERT INTO ticket.groups (name) VALUES ($1) RETURNING id", "rls-group")
	rows := "INSERT INTO ticket.tickets (page, state, status, title, owner_user_id) VALUES ($1, $2, $3, $4, $5) RETURNING number"
	fx.aliceTicket = queryInt(t, ctx, owner.Pool(), rows, "тикет alice", "main", "open", "alice", fx.aliceID)
	fx.bobTicket = queryInt(t, ctx, owner.Pool(), rows, "тикет bob", "main", "open", "bob", fx.bobID)
	fx.deletedTicket = queryInt(t, ctx, owner.Pool(), rows, "gone", "deleted", "deleted", "gone", fx.aliceID)
	queryInt(t, ctx, owner.Pool(), "INSERT INTO ticket.ticket_user_grants (ticket_number, user_id, granted_by) VALUES ($1, $2, $3) RETURNING 1", fx.aliceTicket, fx.bobID, fx.adminID)
	queryInt(t, ctx, owner.Pool(), "INSERT INTO ticket.ticket_group_grants (ticket_number, group_id, granted_by) VALUES ($1, $2, $3) RETURNING 1", fx.aliceTicket, groupID, fx.adminID)
	queryInt(t, ctx, owner.Pool(), "INSERT INTO ticket.group_members (group_id, user_id) VALUES ($1, $2) RETURNING 1", groupID, fx.carolID)
	counts := owner.Pool().QueryRow(ctx, "SELECT (SELECT count(*) FROM ticket.users), (SELECT count(*) FROM ticket.tickets), (SELECT (SELECT count(*) FROM ticket.groups)+(SELECT count(*) FROM ticket.group_members)+(SELECT count(*) FROM ticket.ticket_group_grants)), (SELECT count(*) FROM ticket.ticket_user_grants), (SELECT count(*) FROM ticket.ticket_group_grants)")
	if err := counts.Scan(&fx.users, &fx.tickets, &fx.groupTables, &fx.userGrants, &fx.groupGrants); err != nil {
		t.Fatalf("fixture counts: %v", err)
	}
	return fx
}
func queryInt(t *testing.T, ctx context.Context, q rowQuerier, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := q.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		t.Fatalf("query int: %v", err)
	}
	return n
}
func setActor(t *testing.T, ctx context.Context, tx pgx.Tx, id int64) {
	t.Helper()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1::text, true)", strconv.FormatInt(id, 10)); err != nil {
		t.Fatalf("set actor %d: %v", id, err)
	}
}
func actorExec(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id int64, query string, args ...any) (pgconn.CommandTag, error) {
	t.Helper()
	conn := acquireConn(t, ctx, pool, "actor acquire")
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("actor begin: %v", err)
	}
	defer rollbackQuietly(ctx, tx)
	setActor(t, ctx, tx, id)
	return tx.Exec(ctx, query, args...)
}
