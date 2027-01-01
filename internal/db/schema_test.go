package db_test

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

type tableRow struct {
	name string
	sql  string
}

func tables(t *testing.T, d *db.DB) []tableRow {
	t.Helper()
	rows, _ := d.Query(context.Background(),
		"SELECT name, sql FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	got, err := db.CollectRows(rows, func(row db.CollectableRow) (tableRow, error) {
		var r tableRow
		err := row.Scan(&r.name, &r.sql)
		return r, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestSchema(t *testing.T) {
	d := dbtest.Open(t)
	ctx := context.Background()

	var appID int64
	if err := d.QueryRow(ctx, "PRAGMA application_id").Scan(&appID); err != nil {
		t.Fatal(err)
	}
	if appID != db.ApplicationID {
		t.Fatalf("application_id is %d, want %d", appID, db.ApplicationID)
	}

	applied, missing, err := db.Missing(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if !applied {
		t.Fatal("Missing says the migrated database is empty")
	}
	if len(missing) != 0 {
		t.Fatalf("Missing reports %v", missing)
	}

	found := map[string]bool{}
	for _, table := range tables(t, d) {
		found[strings.ToLower(table.name)] = true
		if !strings.Contains(strings.ToUpper(table.sql), "STRICT") {
			t.Errorf("table %s is not STRICT: %s", table.name, table.sql)
		}
	}
	if found["plugin_instances"] {
		t.Error("the table plugin_instances is still there")
	}

	// The decimal columns of the old schema's numeric ones: no more, no fewer.
	want := map[string][]string{
		"transactions":         {"quantity", "price", "amount", "fees"},
		"fx_rates":             {"rate"},
		"quotes":               {"price"},
		"instrument_overrides": {"stock_share"},
		"plugin_documents":     {"n1", "n2", "n3", "n4"},
		"plan_lines":           {"amount"},
	}
	count := 0
	for _, table := range tables(t, d) {
		count += strings.Count(strings.ToLower(table.sql), "collate decimal")
		for _, col := range want[strings.ToLower(table.name)] {
			re := regexp.MustCompile(`(?i)(^|[\n,])\s*` + col + `\s+TEXT\s+COLLATE\s+decimal`)
			if !re.MatchString(table.sql) {
				t.Errorf("%s.%s is not TEXT COLLATE decimal", table.name, col)
			}
		}
	}
	total := 0
	for _, cols := range want {
		total += len(cols)
	}
	if count != total {
		t.Errorf("%d columns are TEXT COLLATE decimal, want %d", count, total)
	}
}

func TestNullableUniqueKeys(t *testing.T) {
	d := dbtest.Open(t)
	ctx := context.Background()
	dbtest.Exec(t, d, "INSERT INTO users (id, username, password_hash) VALUES ('u', 'u', 'h')")

	// plugin_enablements: one enabling for the whole installation, without an owner.
	dbtest.Exec(t, d, "INSERT INTO plugin_enablements (plugin_id, owner_id) VALUES ('p', NULL)")
	if _, err := d.Exec(ctx, "INSERT INTO plugin_enablements (plugin_id, owner_id) VALUES ('p', NULL)"); !db.IsUniqueViolation(err) {
		t.Fatalf("a second enabling without an owner gave %v", err)
	}
	dbtest.Exec(t, d, `INSERT INTO plugin_enablements (plugin_id, owner_id, enabled_at) VALUES ('p', NULL, '2020-01-01T00:00:00.000000Z')
		ON CONFLICT (plugin_id, owner_id_key) DO UPDATE SET enabled_at = excluded.enabled_at`)
	var enablings int
	if err := d.QueryRow(ctx, "SELECT count(*) FROM plugin_enablements").Scan(&enablings); err != nil {
		t.Fatal(err)
	}
	if enablings != 1 {
		t.Fatalf("the upsert made %d enablements, want 1", enablings)
	}
	var enabledAt string
	if err := d.QueryRow(ctx, "SELECT enabled_at FROM plugin_enablements").Scan(&enabledAt); err != nil {
		t.Fatal(err)
	}
	if enabledAt != "2020-01-01T00:00:00.000000Z" {
		t.Fatalf("the upsert left enabled_at %q", enabledAt)
	}

	// job_runs_active_key: one active run per job and owner, an owner of none.
	dbtest.Exec(t, d, "INSERT INTO jobs (id, key, scope, time_zone, timeout_seconds) VALUES ('j.active', 'active', 'system', 'UTC', 60)")
	dbtest.Exec(t, d, "INSERT INTO job_runs (id, job_id, owner_id, state, run_at) VALUES ('r1', 'j.active', NULL, 'queued', '2026-01-01T00:00:00.000000Z')")
	if _, err := d.Exec(ctx, "INSERT INTO job_runs (id, job_id, owner_id, state, run_at) VALUES ('r2', 'j.active', NULL, 'queued', '2026-01-01T00:00:00.000000Z')"); !db.IsUniqueViolation(err) {
		t.Fatalf("a second active run gave %v", err)
	}

	// job_runs_slot_key: one run per slot, of a finished state so the active key does not catch it.
	dbtest.Exec(t, d, "INSERT INTO jobs (id, key, scope, time_zone, timeout_seconds) VALUES ('j.slot', 'slot', 'system', 'UTC', 60)")
	dbtest.Exec(t, d, "INSERT INTO job_runs (id, job_id, owner_id, slot, state, run_at) VALUES ('s1', 'j.slot', NULL, '2026-02-01T00:00:00.000000Z', 'succeeded', '2026-02-01T00:00:00.000000Z')")
	if _, err := d.Exec(ctx, "INSERT INTO job_runs (id, job_id, owner_id, slot, state, run_at) VALUES ('s2', 'j.slot', NULL, '2026-02-01T00:00:00.000000Z', 'succeeded', '2026-02-01T00:00:00.000000Z')"); !db.IsUniqueViolation(err) {
		t.Fatalf("a second run of one slot gave %v", err)
	}

	// instruments_identity: the same listing found again, with no exchange.
	dbtest.Exec(t, d, "INSERT INTO instruments (id, kind, symbol, name, currency) VALUES ('i1', 'bond', 'B1', 'Bond 1', 'EUR')")
	if _, err := d.Exec(ctx, "INSERT INTO instruments (id, kind, symbol, name, currency) VALUES ('i2', 'bond', 'B1', 'Bond 1 again', 'EUR')"); !db.IsUniqueViolation(err) {
		t.Fatalf("the same instrument twice gave %v", err)
	}

	// plugin_documents_key: a shared document, without an owner.
	dbtest.Exec(t, d, "INSERT INTO plugin_collections (id, plugin_id, name, layout) VALUES ('c', 'p', 'notes', '{}')")
	dbtest.Exec(t, d, "INSERT INTO plugin_documents (collection_id, owner_id, key, body) VALUES ('c', NULL, 'k', '{\"a\":1}')")
	if _, err := d.Exec(ctx, "INSERT INTO plugin_documents (collection_id, owner_id, key, body) VALUES ('c', NULL, 'k', '{\"a\":2}')"); !db.IsUniqueViolation(err) {
		t.Fatalf("a second document under one key gave %v", err)
	}
	dbtest.Exec(t, d, `INSERT INTO plugin_documents (collection_id, owner_id, key, body) VALUES ('c', NULL, 'k', '{"a":3}')
		ON CONFLICT (collection_id, owner_id_key, key) DO UPDATE SET body = excluded.body`)
	var documents int
	if err := d.QueryRow(ctx, "SELECT count(*) FROM plugin_documents").Scan(&documents); err != nil {
		t.Fatal(err)
	}
	if documents != 1 {
		t.Fatalf("the upsert made %d documents, want 1", documents)
	}
	var body string
	if err := d.QueryRow(ctx, "SELECT body FROM plugin_documents").Scan(&body); err != nil {
		t.Fatal(err)
	}
	if body != `{"a":3}` {
		t.Fatalf("the upsert left body %s", body)
	}

	// plugin_batch_operations_key: an operation of a call for no owner.
	dbtest.Exec(t, d, "INSERT INTO plugin_batch_operations (plugin_id, owner_id, key, digest) VALUES ('p', NULL, 'k', 'd')")
	if _, err := d.Exec(ctx, "INSERT INTO plugin_batch_operations (plugin_id, owner_id, key, digest) VALUES ('p', NULL, 'k', 'd')"); !db.IsUniqueViolation(err) {
		t.Fatalf("a second operation under one key gave %v", err)
	}
}

func TestDecimalChecks(t *testing.T) {
	d := dbtest.Open(t)
	ctx := context.Background()
	dbtest.Exec(t, d, "INSERT INTO users (id, username, password_hash) VALUES ('u', 'u', 'h')")
	dbtest.Exec(t, d, "INSERT INTO brokerages (id, owner_id, name, name_key) VALUES ('b', 'u', 'Broker', 'broker')")
	dbtest.Exec(t, d, "INSERT INTO accounts (id, owner_id, brokerage_id, name, name_key, currency) VALUES ('a', 'u', 'b', 'Main', 'main', 'EUR')")

	insert := `INSERT INTO transactions (id, owner_id, account_id, type, date, amount, currency, settlement, source)
		VALUES ('t1', 'u', 'a', 'deposit', '2026-11-28', $1, 'EUR', 'cash', 'user')`
	if _, err := d.Exec(ctx, insert, "-1"); !db.IsCheckViolation(err) {
		t.Fatalf("a negative amount gave %v", err)
	}
	dbtest.Exec(t, d, insert, "0.00")
}

func TestDecimalChecksInstrumentOverride(t *testing.T) {
	d := dbtest.Open(t)
	ctx := context.Background()
	dbtest.Exec(t, d, "INSERT INTO users (id, username, password_hash) VALUES ('u', 'u', 'h')")
	dbtest.Exec(t, d, "INSERT INTO instruments (id, kind, symbol, name, currency, exchange) VALUES ('i', 'equity', 'ABC', 'ABC', 'EUR', 'XETR')")

	insert := "INSERT INTO instrument_overrides (owner_id, instrument_id, stock_share) VALUES ('u', 'i', $1)"
	if _, err := d.Exec(ctx, insert, "1.5"); !db.IsCheckViolation(err) {
		t.Fatalf("a stock share over 1 gave %v", err)
	}
	dbtest.Exec(t, d, insert, "1.0")
}

func TestOneRowTables(t *testing.T) {
	d := dbtest.Open(t)
	ctx := context.Background()

	dbtest.Exec(t, d, "INSERT INTO setup_code (code_hash) VALUES (x'61')")
	var onlyRow int
	if err := d.QueryRow(ctx, "SELECT only_row FROM setup_code").Scan(&onlyRow); err != nil {
		t.Fatal(err)
	}
	if onlyRow != 1 {
		t.Fatalf("only_row is %d, want 1", onlyRow)
	}
	if _, err := d.Exec(ctx, "INSERT INTO setup_code (code_hash) VALUES (x'62')"); !db.IsUniqueViolation(err) {
		t.Fatalf("a second setup code gave %v", err)
	}

	var id int
	if err := d.QueryRow(ctx, "SELECT id FROM backup_settings").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id != 1 {
		t.Fatalf("the seeded backup_settings row has id %d, want 1", id)
	}
}

func TestUpToFirstMigration(t *testing.T) {
	ctx := context.Background()
	d, err := db.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := db.MigrateUpTo(ctx, d, "0001_schema.sql"); err != nil {
		t.Fatal(err)
	}
	applied, missing, err := db.Missing(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if !applied {
		t.Fatal("Missing says nothing was applied")
	}
	if want := db.Names()[1:]; !slices.Equal(missing, want) {
		t.Fatalf("missing %v, want %v", missing, want)
	}
}

// A user's own plugin documents go with the user; the shared ones, which have no owner, stay.
func TestAPluginDocumentGoesWithItsUserAndTheSharedOnesStay(t *testing.T) {
	d := dbtest.Open(t)
	dbtest.Exec(t, d, "INSERT INTO users (id, username, password_hash) VALUES ('eve', 'Eve', 'h')")
	dbtest.Exec(t, d, "INSERT INTO plugin_collections (id, plugin_id, name, layout) VALUES ('c', 'probe', 'purchases', '{}')")
	dbtest.Exec(t, d, `INSERT INTO plugin_documents (collection_id, owner_id, key, body)
		VALUES ('c', 'eve', 'mine', '{}'), ('c', NULL, 'shared', '{}')`)

	dbtest.Exec(t, d, "DELETE FROM users WHERE id = 'eve'")
	for key, want := range map[string]int{"mine": 0, "shared": 1} {
		var n int
		if err := d.QueryRow(context.Background(), "SELECT count(*) FROM plugin_documents WHERE key = $1", key).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("%d documents are left under %q, want %d", n, key, want)
		}
	}
}
