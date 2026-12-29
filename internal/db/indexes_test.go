package db

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

var expectedIndexes = []string{
	"group_members_user_idx",
	"ticket_group_grants_group_idx",
	"ticket_user_grants_user_idx",
	"tickets_owner_number_idx",
	"tickets_page_trgm_gin",
	"tickets_project_number_idx",
	"tickets_search_tsv_gin",
	"tickets_state_number_idx",
	"tickets_status_number_idx",
}

const namedIndexesQuery = `SELECT c.relname FROM pg_index i
	JOIN pg_class c ON c.oid = i.indexrelid
	JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE n.nspname = 'ticket' AND c.relname = ANY($1) AND i.indisvalid`

func TestIndexes(t *testing.T) {
	t.Run("named_indexes_valid", func(t *testing.T) { checkNamedIndexes(t) })
	t.Run("search_tsv_generated", func(t *testing.T) { checkSearchTSVUpdates(t) })
	t.Run("russian_tsquery_matches", func(t *testing.T) { checkRussianTSQuery(t) })
	t.Run("pg_trgm_available", func(t *testing.T) { checkPgTrgm(t) })
}

func checkNamedIndexes(t *testing.T) {
	t.Helper()
	d, dsn := migratedTestDB(t)
	ctx := testContext(t)
	got := validIndexNames(t, ctx, d, dsn)
	if !sameIndexSet(got, expectedIndexes) {
		t.Fatalf("valid indexes mismatch: got %v, want %v", got, expectedIndexes)
	}
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
	t.Cleanup(cancel)
	return ctx
}

func validIndexNames(t *testing.T, ctx context.Context, d *DB, dsn string) []string {
	t.Helper()
	rows, err := d.Pool().Query(ctx, namedIndexesQuery, expectedIndexes)
	if err != nil {
		t.Fatalf("query indexes: %s", MaskError(err, DSNPassword(dsn)))
	}
	names, collectErr := pgx.CollectRows(rows, pgx.RowTo[string])
	if collectErr != nil {
		t.Fatalf("collect indexes: %v", collectErr)
	}
	return names
}

func sameIndexSet(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	a := append([]string(nil), got...)
	b := append([]string(nil), want...)
	sort.Strings(a)
	sort.Strings(b)
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func seededTicketDB(t *testing.T, page string) (*DB, string, int64) {
	t.Helper()
	d, dsn := migratedTestDB(t)
	ctx := testContext(t)
	var userID int64
	if err := d.Pool().QueryRow(ctx, "INSERT INTO ticket.users (login, display_name, role) VALUES ('idx_owner', 'Idx Owner', 'user') RETURNING id").Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	var number int64
	if err := d.Pool().QueryRow(ctx, "INSERT INTO ticket.tickets (page, state, status, title, owner_user_id) VALUES ($1, 'main', 'open', 'idx', $2) RETURNING number", page, userID).Scan(&number); err != nil {
		t.Fatalf("insert ticket: %s", MaskError(err, DSNPassword(dsn)))
	}
	return d, dsn, number
}

func checkSearchTSVUpdates(t *testing.T) {
	t.Helper()
	d, _, number := seededTicketDB(t, "первая редакция")
	ctx := testContext(t)
	before := ticketTSV(t, ctx, d, number)
	if _, err := d.Pool().Exec(ctx, "UPDATE ticket.tickets SET page = $1 WHERE number = $2", "тикеты тикетов", number); err != nil {
		t.Fatalf("update page: %v", err)
	}
	after := ticketTSV(t, ctx, d, number)
	if after == before || !strings.Contains(after, "тикет") {
		t.Fatalf("search_tsv must refresh on update: before=%q after=%q", before, after)
	}
}

func ticketTSV(t *testing.T, ctx context.Context, d *DB, number int64) string {
	t.Helper()
	var tsv string
	if err := d.Pool().QueryRow(ctx, "SELECT search_tsv::text FROM ticket.tickets WHERE number = $1", number).Scan(&tsv); err != nil {
		t.Fatalf("read search_tsv: %v", err)
	}
	return tsv
}

func checkRussianTSQuery(t *testing.T) {
	t.Helper()
	d, _, number := seededTicketDB(t, "тикеты тикетов")
	ctx := testContext(t)
	query := "SELECT count(*) FROM ticket.tickets WHERE number = $1 AND search_tsv @@ to_tsquery('russian', 'тикет:*')"
	var matched int
	if err := d.Pool().QueryRow(ctx, query, number).Scan(&matched); err != nil {
		t.Fatalf("tsquery: %v", err)
	}
	if matched != 1 {
		t.Fatalf("tsquery matched %d rows, want 1", matched)
	}
}

func checkPgTrgm(t *testing.T) {
	t.Helper()
	d, _ := migratedTestDB(t)
	ctx := testContext(t)
	requirePgTrgmExtension(t, ctx, d)
	requireTrgmSimilarity(t, ctx, d)
	requireValidTrgmIndex(t, ctx, d)
}

func requirePgTrgmExtension(t *testing.T, ctx context.Context, d *DB) {
	t.Helper()
	var ext string
	if err := d.Pool().QueryRow(ctx, "SELECT extname FROM pg_extension WHERE extname = 'pg_trgm'").Scan(&ext); err != nil {
		t.Fatalf("pg_trgm extension: %v", err)
	}
}

func requireTrgmSimilarity(t *testing.T, ctx context.Context, d *DB) {
	t.Helper()
	var sim float64
	if err := d.Pool().QueryRow(ctx, "SELECT similarity('тикет', 'тикеты')").Scan(&sim); err != nil {
		t.Fatalf("similarity: %v", err)
	}
	if sim <= 0.3 {
		t.Fatalf("similarity('тикет','тикеты') = %v, want > 0.3", sim)
	}
}

func requireValidTrgmIndex(t *testing.T, ctx context.Context, d *DB) {
	t.Helper()
	var valid bool
	if err := d.Pool().QueryRow(ctx, "SELECT i.indisvalid FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid WHERE c.relname = 'tickets_page_trgm_gin'").Scan(&valid); err != nil || !valid {
		t.Fatalf("tickets_page_trgm_gin valid=%v err=%v", valid, err)
	}
}
