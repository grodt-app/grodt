package db_test

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

const schemaMigrations = `CREATE TABLE schema_migrations (name TEXT PRIMARY KEY) STRICT;`

const parentAndChild = `
CREATE TABLE parent (id TEXT PRIMARY KEY) STRICT;
CREATE TABLE child (id TEXT PRIMARY KEY, parent_id TEXT NOT NULL REFERENCES parent ON DELETE CASCADE) STRICT;
INSERT INTO parent (id) VALUES ('p');
INSERT INTO child (id, parent_id) VALUES ('c', 'p');
`

func TestMigrateAppliesEachFileOnce(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	files := fstest.MapFS{
		"0001_schema_migrations.sql": {Data: []byte(schemaMigrations)},
		"0002_one.sql":               {Data: []byte("CREATE TABLE one (id TEXT PRIMARY KEY) STRICT;")},
		"0003_two.sql":               {Data: []byte("CREATE TABLE two (id TEXT PRIMARY KEY) STRICT;")},
	}
	for i := 0; i < 2; i++ {
		if err := db.MigrateFS(ctx, d, files, ""); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	rows, _ := d.Query(ctx, "SELECT name FROM schema_migrations ORDER BY name")
	got, err := db.CollectRows(rows, db.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"0001_schema_migrations.sql", "0002_one.sql", "0003_two.sql"}
	if len(got) != len(want) {
		t.Fatalf("schema_migrations holds %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("schema_migrations holds %v, want %v", got, want)
		}
	}
}

func TestMigrateUpToLeavesTheRestMissing(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	files := fstest.MapFS{
		"0001_schema_migrations.sql": {Data: []byte(schemaMigrations)},
		"0002_one.sql":               {Data: []byte("CREATE TABLE one (id TEXT PRIMARY KEY) STRICT;")},
		"0003_two.sql":               {Data: []byte("CREATE TABLE two (id TEXT PRIMARY KEY) STRICT;")},
	}
	if err := db.MigrateFS(ctx, d, files, "0002_one.sql"); err != nil {
		t.Fatal(err)
	}
	applied, missing, err := db.MissingFS(ctx, d, files)
	if err != nil {
		t.Fatal(err)
	}
	if !applied {
		t.Fatal("Missing says nothing was applied")
	}
	if len(missing) != 1 || missing[0] != "0003_two.sql" {
		t.Fatalf("missing %v, want [0003_two.sql]", missing)
	}

	if err := db.MigrateFS(ctx, d, files, "9999_nowhere.sql"); err == nil ||
		!strings.Contains(err.Error(), "this Grodt has no migration 9999_nowhere.sql") {
		t.Fatalf("an unknown upTo gave %v", err)
	}
}

func TestNewerNamesMigrationsThisBinaryDoesNotHave(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	both := fstest.MapFS{
		"0001_a.sql": {Data: []byte(schemaMigrations)},
		"0002_b.sql": {Data: []byte("CREATE TABLE b (id TEXT PRIMARY KEY) STRICT;")},
	}
	if err := db.MigrateFS(ctx, d, both, ""); err != nil {
		t.Fatal(err)
	}

	newer, err := db.NewerFS(ctx, d, fstest.MapFS{"0001_a.sql": both["0001_a.sql"]})
	if err != nil {
		t.Fatal(err)
	}
	if len(newer) != 1 || newer[0] != "0002_b.sql" {
		t.Fatalf("newer %v, want [0002_b.sql]", newer)
	}

	newer, err = db.NewerFS(ctx, d, both)
	if err != nil {
		t.Fatal(err)
	}
	if len(newer) != 0 {
		t.Fatalf("newer %v, want none", newer)
	}

	fresh := openDB(t)
	newer, err = db.NewerFS(ctx, fresh, both)
	if err != nil {
		t.Fatal(err)
	}
	if len(newer) != 0 {
		t.Fatalf("newer on a fresh database is %v, want none", newer)
	}
}

func TestMigrateFailingFileLeavesNothingApplied(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	files := fstest.MapFS{
		"0001_schema_migrations.sql": {Data: []byte(schemaMigrations)},
		"0002_one.sql":               {Data: []byte("CREATE TABLE one (id TEXT PRIMARY KEY) STRICT;")},
		"0003_bad.sql":               {Data: []byte("CREATE TABLE one (id TEXT PRIMARY KEY) STRICT;")},
	}
	if err := db.MigrateFS(ctx, d, files, ""); err == nil {
		t.Fatal("the failing file was accepted")
	}
	applied, missing, err := db.MissingFS(ctx, d, files)
	if err != nil {
		t.Fatal(err)
	}
	if applied {
		t.Fatal("a rolled back run left the database applied")
	}
	if len(missing) != len(files) {
		t.Fatalf("missing %v, want all %d files", missing, len(files))
	}
}

func TestMigrateRebuildsATableWithForeignKeysOff(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	files := fstest.MapFS{
		"0001_schema_migrations.sql": {Data: []byte(schemaMigrations)},
		"0002_tables.sql":            {Data: []byte(parentAndChild)},
		"0003_rebuild.sql": {Data: []byte(`-- grodt: foreign keys off
CREATE TABLE parent_new (id TEXT PRIMARY KEY, note TEXT) STRICT;
INSERT INTO parent_new (id) SELECT id FROM parent;
DROP TABLE parent;
ALTER TABLE parent_new RENAME TO parent;
`)},
	}
	if err := db.MigrateFS(ctx, d, files, ""); err != nil {
		t.Fatal(err)
	}

	var parents, children int
	if err := d.QueryRow(ctx, "SELECT count(*) FROM parent").Scan(&parents); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(ctx, "SELECT count(*) FROM child").Scan(&children); err != nil {
		t.Fatal(err)
	}
	if parents != 1 || children != 1 {
		t.Fatalf("after the rebuild %d parents and %d children, want 1 and 1", parents, children)
	}
}

func TestMigrateForeignKeyCheckFailsTheRebuild(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	files := fstest.MapFS{
		"0001_schema_migrations.sql": {Data: []byte(schemaMigrations)},
		"0002_tables.sql":            {Data: []byte(parentAndChild)},
		"0003_break.sql": {Data: []byte(`-- grodt: foreign keys off
DELETE FROM parent;
`)},
	}
	err := db.MigrateFS(ctx, d, files, "")
	if err == nil || !strings.Contains(err.Error(), "foreign_key_check found 1 rows") {
		t.Fatalf("the broken rebuild gave %v", err)
	}

	var parents int
	if err := d.QueryRow(ctx, "SELECT count(*) FROM parent").Scan(&parents); err != nil {
		t.Fatal(err)
	}
	if parents != 1 {
		t.Fatalf("the failed rebuild left %d parents, want 1", parents)
	}

	// The failed file must not leave foreign keys off on the connection the pool hands out next.
	_, err = d.Exec(ctx, "INSERT INTO child (id, parent_id) VALUES ('x', 'nope')")
	if !db.IsForeignKeyViolation(err) {
		t.Fatalf("a child pointing at nothing was accepted: %v", err)
	}
}

// TestMigration0008DeletesTheNoteAndKeepsTheRow checks that a transaction stored before 0008 keeps every other column
// when the migration deletes its note.
func TestMigration0008DeletesTheNoteAndKeepsTheRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := dbtest.NewAt(t, "0007_drop_portfolio_targets.sql")
	d, err := db.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	}()
	owner, _, account := dbtest.Owner(t, d)
	id := uuid.NewV7()
	dbtest.Exec(t, d, `INSERT INTO transactions (id, owner_id, account_id, type, date, amount, currency, settlement, source, note)
		VALUES ($1, $2, $3, 'deposit', '2026-01-02', '10.25', 'EUR', 'cash', 'user', 'Saved note')`, id, owner, account)

	if err := db.Migrate(ctx, d); err != nil {
		t.Fatal(err)
	}
	if cols := dbtest.Strings(t, d, "SELECT name FROM pragma_table_info('transactions') WHERE name = 'note'"); len(cols) != 0 {
		t.Errorf("transactions still holds the column %v, want none", cols)
	}
	var gotID, typ, date, amount, currency, settlement, source string
	if err := d.QueryRow(ctx, `SELECT id, type, date, amount, currency, settlement, source FROM transactions
		WHERE id = $1`, id).Scan(&gotID, &typ, &date, &amount, &currency, &settlement, &source); err != nil {
		t.Fatal(err)
	}
	if gotID != id.String() || typ != "deposit" || date != "2026-01-02" || amount != "10.25" || currency != "EUR" ||
		settlement != "cash" || source != "user" {
		t.Errorf("row after 0008 = %s, %s, %s, %s, %s, %s, %s; want the deposit's other columns kept",
			gotID, typ, date, amount, currency, settlement, source)
	}
}

// TestMigration0009AddsSplitsAndKeepsInstrumentPrices checks that 0009 gives an instrument_prices row as_traded 0,
// refuses a bad status and ratio, and deletes an owner's kept_splits with them.
func TestMigration0009AddsSplitsAndKeepsInstrumentPrices(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := dbtest.NewAt(t, "0008_drop_transaction_notes.sql")
	d, err := db.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	}()
	dbtest.Exec(t, d, "INSERT INTO users (id, username, password_hash) VALUES ('u', 'u', 'h')")
	dbtest.Exec(t, d, "INSERT INTO instruments (id, kind, symbol, exchange, name, currency) VALUES ('i', 'equity', 'X', 'XETR', 'X', 'EUR')")
	dbtest.Exec(t, d, "INSERT INTO instrument_prices (instrument_id, rev) VALUES ('i', 7)")

	if err := db.Migrate(ctx, d); err != nil {
		t.Fatal(err)
	}
	var asTraded, rev int64
	if err := d.QueryRow(ctx, "SELECT as_traded, rev FROM instrument_prices WHERE instrument_id = 'i'").Scan(&asTraded, &rev); err != nil {
		t.Fatal(err)
	}
	if asTraded != 0 || rev != 7 {
		t.Errorf("the instrument_prices row after 0009 has as_traded %d and rev %d, want 0 and 7", asTraded, rev)
	}

	const insert = `INSERT INTO instrument_splits
		(id, instrument_id, date, new_units, old_units, source, status, created_at, updated_at)
		VALUES ($1, 'i', $2, $3, $4, 'user', $5, '2026-01-01T00:00:00.000000Z', '2026-01-01T00:00:00.000000Z')`
	if _, err := d.Exec(ctx, insert, "bad-status", "2026-01-03", 2, 1, "x"); err == nil {
		t.Error("a split with status 'x' was accepted")
	}
	if _, err := d.Exec(ctx, insert, "bad-new", "2026-01-04", 0, 1, "applied"); err == nil {
		t.Error("a split with new_units 0 was accepted")
	}
	dbtest.Exec(t, d, insert, "s1", "2026-01-02", 2, 1, "applied")
	dbtest.Exec(t, d, "INSERT INTO kept_splits (owner_id, split_id) VALUES ('u', 's1')")
	dbtest.Exec(t, d, "DELETE FROM users WHERE id = 'u'")
	if kept := dbtest.Strings(t, d, "SELECT split_id FROM kept_splits WHERE owner_id = 'u'"); len(kept) != 0 {
		t.Errorf("kept_splits left %v after deleting the user, want none", kept)
	}
}
