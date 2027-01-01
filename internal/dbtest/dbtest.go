// Package dbtest gives each test its own empty data folder and its database.
package dbtest

import (
	"context"
	"database/sql"
	"regexp"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/db"
)

// New returns a new empty data folder, removed when the test ends.
func New(t testing.TB) string {
	t.Helper()
	return t.TempDir()
}

// Open opens the database of a new data folder, migrates it, and closes it when the test ends.
func Open(t testing.TB) *db.DB {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, New(t))
	if err != nil {
		t.Fatalf("opening the test database: %v", err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Errorf("closing the test database: %v", err)
		}
	})
	if err := db.Migrate(ctx, d); err != nil {
		t.Fatalf("migrating the test database: %v", err)
	}
	return d
}

// CheckList returns the values of the table's CHECK (<column> IN (…)), as the schema quotes them: the list a Go list of
// them must hold (the schema tests). It fails the test when the table or that check is missing.
func CheckList(t testing.TB, d *db.DB, table, column string) []string {
	t.Helper()
	var schema string
	if err := d.QueryRow(context.Background(), "SELECT sql FROM sqlite_schema WHERE type = 'table' AND name = $1",
		table).Scan(&schema); err != nil {
		t.Fatalf("reading the schema of %s: %v", table, err)
	}
	name := regexp.QuoteMeta(column)
	check := regexp.MustCompile(`(?is)\b` + name + `\b[^,()]*?CHECK\s*\(\s*` + name + `\s+IN\s*\(([^)]*)\)`)
	match := check.FindStringSubmatch(schema)
	if match == nil {
		t.Fatalf("the schema of %s has no CHECK (%s IN (…)): %s", table, column, schema)
	}
	var values []string
	for _, quoted := range regexp.MustCompile(`'([^']*)'`).FindAllStringSubmatch(match[1], -1) {
		values = append(values, quoted[1])
	}
	if len(values) == 0 {
		t.Fatalf("the schema of %s checks %s against no value: %s", table, column, schema)
	}
	return values
}

// Exec runs one statement, and fails the test on its error.
func Exec(t testing.TB, q db.Querier, sql string, args ...any) {
	t.Helper()
	if _, err := q.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// Owner inserts a user, their brokerage and their euro account, and returns their ids: the fixture a test writes by
// hand.
func Owner(t testing.TB, q db.Querier) (user, brokerage, account uuid.UUID) {
	t.Helper()
	user, brokerage, account = uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	Exec(t, q, "INSERT INTO users (id, username, password_hash) VALUES ($1, 'owner', 'not-a-real-hash')", user)
	Exec(t, q, "INSERT INTO brokerages (id, owner_id, name, name_key) VALUES ($1, $2, 'Bank', 'bank')", brokerage, user)
	Exec(t, q, "INSERT INTO accounts (id, owner_id, brokerage_id, name, name_key, currency) VALUES ($1, $2, $3, 'Main', 'main', 'EUR')",
		account, user, brokerage)
	return user, brokerage, account
}

// queryer is what a database, a transaction and a database/sql handle share: the query a plan or a list of strings is
// read with.
type queryer interface {
	QueryContext(ctx context.Context, sql string, args ...any) (*sql.Rows, error)
}

// Plan returns the details of SQLite's plan for sql, which it runs as EXPLAIN QUERY PLAN sql, and fails the test on its
// error.
func Plan(t testing.TB, q queryer, sql string, args ...any) []string {
	t.Helper()
	rows, err := q.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+sql, args...)
	if err != nil {
		t.Fatalf("planning %s: %v", sql, err)
	}
	defer rows.Close()
	var details []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatalf("reading the plan of %s: %v", sql, err)
		}
		details = append(details, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading the plan of %s: %v", sql, err)
	}
	return details
}

// Strings returns the first column of sql's rows, and fails the test on its error.
func Strings(t testing.TB, q queryer, sql string, args ...any) []string {
	t.Helper()
	rows, err := q.QueryContext(context.Background(), sql, args...)
	if err != nil {
		t.Fatalf("querying %s: %v", sql, err)
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			t.Fatalf("reading %s: %v", sql, err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading %s: %v", sql, err)
	}
	return values
}
