package db_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

func openDB(t *testing.T) *db.DB {
	t.Helper()
	d, err := db.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	return d
}

func TestPlaceholdersBindByNumber(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	var s string
	if err := d.QueryRow(ctx, "SELECT $2 || $1", "a", "b").Scan(&s); err != nil {
		t.Fatal(err)
	}
	if s != "ba" {
		t.Fatalf("got %q, want %q", s, "ba")
	}
	if err := d.QueryRow(ctx, "SELECT '$1'").Scan(&s); err != nil {
		t.Fatal(err)
	}
	if s != "$1" {
		t.Fatalf("got %q, want %q: a quoted placeholder changed", s, "$1")
	}
}

func TestSavepoints(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	dbtest.Exec(t, d, "CREATE TABLE t (id TEXT PRIMARY KEY) STRICT")

	tx, err := d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	dbtest.Exec(t, tx, "INSERT INTO t (id) VALUES ($1)", "A")
	nested, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	dbtest.Exec(t, nested, "INSERT INTO t (id) VALUES ($1)", "B")
	if err := nested.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	dbtest.Exec(t, tx, "INSERT INTO t (id) VALUES ($1)", "C")
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	rows, _ := d.Query(ctx, "SELECT id FROM t ORDER BY id")
	got, err := db.CollectRows(rows, db.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "A" || got[1] != "C" {
		t.Fatalf("got %v, want [A C]", got)
	}

	dbtest.Exec(t, d, "CREATE TABLE u (id TEXT PRIMARY KEY) STRICT")
	boom := errors.New("boom")
	err = db.BeginFunc(ctx, d, func(tx *db.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO u (id) VALUES ($1)", "x"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("BeginFunc returned %v, want %v", err, boom)
	}
	var n int
	if err := d.QueryRow(ctx, "SELECT count(*) FROM u").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d rows left by the rolled back BeginFunc", n)
	}

	tx, err = d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); !errors.Is(err, db.ErrTxClosed) {
		t.Fatalf("second Rollback returned %v, want ErrTxClosed", err)
	}
}

func TestBeginFuncGivesTheWriteConnectionBackAfterAPanic(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	dbtest.Exec(t, d, "CREATE TABLE t (id TEXT PRIMARY KEY) STRICT")

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("BeginFunc did not pass the panic on")
			}
		}()
		_ = db.BeginFunc(ctx, d, func(tx *db.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO t (id) VALUES ('first')"); err != nil {
				return err
			}
			panic("boom")
		})
	}()

	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.BeginFunc(writeCtx, d, func(tx *db.Tx) error {
		_, err := tx.Exec(writeCtx, "INSERT INTO t (id) VALUES ('second')")
		return err
	}); err != nil {
		t.Fatalf("the write after the panic gave %v", err)
	}

	var first, second int
	if err := d.QueryRow(ctx, "SELECT count(*) FROM t WHERE id = 'first'").Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(ctx, "SELECT count(*) FROM t WHERE id = 'second'").Scan(&second); err != nil {
		t.Fatal(err)
	}
	if first != 0 || second != 1 {
		t.Fatalf("after the panic %d first and %d second rows, want 0 and 1", first, second)
	}
}

func TestQueryErrorReachesCollectRows(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	rows, _ := d.Query(ctx, "SELECT nope FROM missing")
	if _, err := db.CollectRows(rows, db.RowTo[string]); err == nil {
		t.Fatal("CollectRows saw no error")
	}
}

func TestCollectRowsOfNoRowIsEmpty(t *testing.T) {
	d := openDB(t)
	rows, err := d.Query(context.Background(), "SELECT 1 WHERE 0")
	if err != nil {
		t.Fatal(err)
	}
	got, err := db.CollectRows(rows, db.RowTo[int])
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("CollectRows returned nil, want an empty slice")
	}
	if len(got) != 0 {
		t.Fatalf("got %v, want no rows", got)
	}
}

func TestDecimalCollation(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	dbtest.Exec(t, d, "CREATE TABLE t (k TEXT PRIMARY KEY, n TEXT COLLATE decimal) STRICT")
	dbtest.Exec(t, d, "CREATE INDEX t_n ON t (n)")
	for i, n := range []string{"10", "9", "1.00", "-3.5", "100.000000001", "abc"} {
		dbtest.Exec(t, d, "INSERT INTO t (k, n) VALUES ($1, $2)", string(rune('a'+i)), n)
	}

	query := func(sql string, args ...any) []string {
		t.Helper()
		rows, _ := d.Query(ctx, sql, args...)
		got, err := db.CollectRows(rows, db.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	got := query("SELECT n FROM t ORDER BY n")
	want := []string{"-3.5", "1.00", "9", "10", "100.000000001", "abc"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	got = query("SELECT n FROM t WHERE n = '1'")
	if len(got) != 1 || got[0] != "1.00" {
		t.Fatalf("n = '1' found %v, want [1.00]", got)
	}

	got = query("SELECT n FROM t WHERE n > '1' ORDER BY n")
	want = []string{"9", "10", "100.000000001", "abc"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	plan := strings.Join(dbtest.Plan(t, d, "SELECT n FROM t WHERE n > '1' ORDER BY n"), "\n")
	if !strings.Contains(plan, "t_n") {
		t.Fatalf("the plan does not name the index:\n%s", plan)
	}
}

func TestDecimalsStayText(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	dbtest.Exec(t, d, "CREATE TABLE t (n TEXT COLLATE decimal) STRICT")
	const want = "123456789012345678901234.12345678"
	dbtest.Exec(t, d, "INSERT INTO t (n) VALUES ($1)", decimal.RequireFromString(want))

	var typ string
	if err := d.QueryRow(ctx, "SELECT typeof(n) FROM t").Scan(&typ); err != nil {
		t.Fatal(err)
	}
	if typ != "text" {
		t.Fatalf("stored as %s, want text", typ)
	}

	var out decimal.Decimal
	if err := d.QueryRow(ctx, "SELECT n FROM t").Scan(&out); err != nil {
		t.Fatal(err)
	}
	if out.String() != want {
		t.Fatalf("wrote %s, read %s", want, out)
	}

	var bad decimal.Decimal
	err := d.QueryRow(ctx, "SELECT 1.5").Scan(&bad)
	if err == nil || !strings.Contains(err.Error(), "decimal column holds a number, not text") {
		t.Fatalf("scanning a number gave %v", err)
	}
}

func TestTimesUseOneFormat(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	dbtest.Exec(t, d, "CREATE TABLE t (at TEXT) STRICT")
	in := time.Date(2026, 11, 28, 10, 0, 5, 123456789, time.FixedZone("x", 3600))
	dbtest.Exec(t, d, "INSERT INTO t (at) VALUES ($1)", in)

	var text string
	if err := d.QueryRow(ctx, "SELECT at FROM t").Scan(&text); err != nil {
		t.Fatal(err)
	}
	if text != "2026-11-28T09:00:05.123456Z" {
		t.Fatalf("stored %q", text)
	}

	var out time.Time
	if err := d.QueryRow(ctx, "SELECT at FROM t").Scan(&out); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 11, 28, 9, 0, 5, 123456000, time.UTC)
	if !out.Equal(want) || out.Location() != time.UTC {
		t.Fatalf("read %v, want %v", out, want)
	}

	dbtest.Exec(t, d, "CREATE TABLE d (at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z')) STRICT")
	dbtest.Exec(t, d, "INSERT INTO d DEFAULT VALUES")
	var now string
	if err := d.QueryRow(ctx, "SELECT at FROM d").Scan(&now); err != nil {
		t.Fatal(err)
	}
	if len(now) != 27 || !regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}000Z$`).MatchString(now) {
		t.Fatalf("default made %q", now)
	}

	var day time.Time
	if err := d.QueryRow(ctx, "SELECT '2026-11-28'").Scan(&day); err != nil {
		t.Fatal(err)
	}
	if !day.Equal(time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)) || day.Location() != time.UTC {
		t.Fatalf("YYYY-MM-DD read as %v", day)
	}
}

func TestListsAsJSON(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	rows, err := d.Query(ctx, "SELECT value FROM json_each($1)", []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := db.CollectRows(rows, db.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("got %v, want [a b]", got)
	}

	u1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	u2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	rows, err = d.Query(ctx, "SELECT value FROM json_each($1)", []uuid.UUID{u1, u2})
	if err != nil {
		t.Fatal(err)
	}
	got, err = db.CollectRows(rows, db.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != u1.String() || got[1] != u2.String() {
		t.Fatalf("got %v, want [%s %s]", got, u1, u2)
	}

	var back []string
	if err := d.QueryRow(ctx, "SELECT json_group_array(value) FROM json_each($1)", []string{"a", "b"}).Scan(&back); err != nil {
		t.Fatal(err)
	}
	if len(back) != 2 || back[0] != "a" || back[1] != "b" {
		t.Fatalf("read %v, want [a b]", back)
	}

	var backUUIDs []uuid.UUID
	if err := d.QueryRow(ctx, "SELECT json_group_array(value) FROM json_each($1)", []uuid.UUID{u1, u2}).Scan(&backUUIDs); err != nil {
		t.Fatal(err)
	}
	if len(backUUIDs) != 2 || backUUIDs[0] != u1 || backUUIDs[1] != u2 {
		t.Fatalf("read %v, want [%s %s]", backUUIDs, u1, u2)
	}
}

func TestReadsAndWritesPickTheirPool(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	dbtest.Exec(t, d, "CREATE TABLE t (id TEXT PRIMARY KEY) STRICT")

	var id string
	if err := d.QueryRow(ctx, "INSERT INTO t (id) VALUES ($1) RETURNING id", "a").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id != "a" {
		t.Fatalf("RETURNING gave %q", id)
	}

	rows, err := d.Query(ctx, "INSERT INTO t (id) VALUES ($1)", "b")
	if err != nil {
		t.Fatal(err)
	}
	rows.Close()

	rows, _ = d.Query(ctx, "SELECT id FROM t ORDER BY id")
	got, err := db.CollectRows(rows, db.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("got %v, want [a b]", got)
	}
}

func TestASqlcWriteBesideAnOpenTransactionFailsAfterTheWait(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	defer db.SetWriteWait(200 * time.Millisecond)()
	dbtest.Exec(t, d, "CREATE TABLE t (id TEXT PRIMARY KEY) STRICT")

	tx, err := d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Error(err)
		}
	}()

	const want = "waited 30s for the write connection: is a write running outside the open transaction?"
	ctx5, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	start := time.Now()
	if _, err := d.ExecContext(ctx5, "INSERT INTO t (id) VALUES ($1)", "a"); err == nil || err.Error() != want {
		t.Fatalf("ExecContext beside an open transaction gave %v", err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("ExecContext gave its error after %v", took)
	}

	start = time.Now()
	if _, err := d.QueryContext(ctx5, "INSERT INTO t (id) VALUES ($1) RETURNING id", "b"); err == nil || err.Error() != want {
		t.Fatalf("QueryContext beside an open transaction gave %v", err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("QueryContext gave its error after %v", took)
	}
}

func TestContextMethodsOnDB(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	if _, err := d.ExecContext(ctx, "CREATE TABLE t (id TEXT PRIMARY KEY, at TEXT NOT NULL) STRICT"); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	if _, err := d.ExecContext(ctx, "INSERT INTO t (id, at) VALUES ($1, $2)", "a", at); err != nil {
		t.Fatal(err)
	}

	stmt, err := d.PrepareContext(ctx, "SELECT at FROM t WHERE id = $1")
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	var got string
	if err := stmt.QueryRowContext(ctx, "a").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "2026-11-28T10:00:00.000000Z" {
		t.Fatalf("the prepared SELECT gave %q", got)
	}

	ids := dbtest.Strings(t, d, "SELECT id FROM t WHERE at = $1 ORDER BY id", at)
	if len(ids) != 1 || ids[0] != "a" {
		t.Fatalf("QueryContext found %v, want [a]", ids)
	}

	var back string
	if err := d.QueryRowContext(ctx, "INSERT INTO t (id, at) VALUES ($1, $2) RETURNING id", "b", at).Scan(&back); err != nil {
		t.Fatal(err)
	}
	if back != "b" {
		t.Fatalf("RETURNING gave %q, want b", back)
	}
}

func TestContextMethodsOnTx(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	if _, err := d.ExecContext(ctx, "CREATE TABLE t (id TEXT PRIMARY KEY, n TEXT COLLATE decimal NOT NULL) STRICT"); err != nil {
		t.Fatal(err)
	}
	tx, err := d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO t (id, n) VALUES ($1, $2)", "a", decimal.RequireFromString("1.50")); err != nil {
		t.Fatal(err)
	}

	stmt, err := tx.PrepareContext(ctx, "SELECT n FROM t WHERE id = $1")
	if err != nil {
		t.Fatal(err)
	}
	var got string
	if err := stmt.QueryRowContext(ctx, "a").Scan(&got); err != nil {
		t.Fatal(err)
	}
	stmt.Close()
	if got != "1.5" {
		t.Fatalf("the prepared SELECT gave %q", got)
	}

	ids := dbtest.Strings(t, tx, "SELECT id FROM t ORDER BY id")
	if len(ids) != 1 || ids[0] != "a" {
		t.Fatalf("QueryContext found %v, want [a]", ids)
	}

	var back string
	if err := tx.QueryRowContext(ctx, "INSERT INTO t (id, n) VALUES ($1, $2) RETURNING id", "b", decimal.RequireFromString("2")).Scan(&back); err != nil {
		t.Fatal(err)
	}
	if back != "b" {
		t.Fatalf("RETURNING gave %q, want b", back)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	var n int
	if err := d.QueryRow(ctx, "SELECT count(*) FROM t").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("the transaction wrote %d rows, want 2", n)
	}
}

func TestCopyToDoesNotWaitForTheWriter(t *testing.T) {
	ctx := context.Background()
	d := dbtest.Open(t)
	if _, err := d.Exec(ctx, "INSERT INTO users (id, username, password_hash) VALUES ($1, $2, $3)", uuid.NewV7(), "before", "scrypt"); err != nil {
		t.Fatal(err)
	}
	tx, err := d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO users (id, username, password_hash) VALUES ($1, $2, $3)", uuid.NewV7(), "inside", "scrypt"); err != nil {
		t.Fatal(err)
	}
	ctx5, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	copyPath := filepath.Join(t.TempDir(), "copy.db")
	if err := d.CopyTo(ctx5, copyPath); err != nil {
		t.Fatalf("CopyTo while a write transaction is open: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	sqlDB, err := sql.Open("sqlite", "file:"+copyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	got := dbtest.Strings(t, sqlDB, "SELECT username FROM users ORDER BY username")
	if len(got) != 1 || got[0] != "before" {
		t.Fatalf("the copy holds %v, want [before]", got)
	}
}

func TestLockDir(t *testing.T) {
	dir := t.TempDir()
	release, err := db.LockDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.LockDir(dir); !errors.Is(err, db.ErrLocked) {
		t.Fatalf("second LockDir returned %v, want ErrLocked", err)
	}
	release()
	release, err = db.LockDir(dir)
	if err != nil {
		t.Fatalf("LockDir after release: %v", err)
	}
	release()
}
