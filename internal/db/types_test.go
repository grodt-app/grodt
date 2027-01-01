package db_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestTimeRoundTrips(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	dbtest.Exec(t, d, "CREATE TABLE t (id TEXT PRIMARY KEY, at TEXT NOT NULL) STRICT")

	in := db.Time{Time: time.Date(2026, 11, 28, 10, 0, 5, 0, time.FixedZone("x", 3600))}
	if _, err := d.Exec(ctx, "INSERT INTO t (id, at) VALUES ($1, $2)", "a", in); err != nil {
		t.Fatal(err)
	}

	var text string
	if err := d.QueryRow(ctx, "SELECT at FROM t").Scan(&text); err != nil {
		t.Fatal(err)
	}
	if text != "2026-11-28T09:00:05.000000Z" {
		t.Fatalf("stored %q", text)
	}

	var out db.Time
	if err := d.QueryRow(ctx, "SELECT at FROM t").Scan(&out); err != nil {
		t.Fatal(err)
	}
	if !out.Equal(in.Time) || out.Location() != time.UTC {
		t.Fatalf("read %v, want %v", out.Time, in.Time)
	}

	var day db.Time
	if err := d.QueryRow(ctx, "SELECT '2026-11-28'").Scan(&day); err != nil {
		t.Fatal(err)
	}
	if !day.Equal(time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)) || day.Location() != time.UTC {
		t.Fatalf("YYYY-MM-DD read as %v", day.Time)
	}
}

func TestDecimalRoundTrips(t *testing.T) {
	d := openDB(t)
	ctx := context.Background()
	dbtest.Exec(t, d, "CREATE TABLE t (id TEXT PRIMARY KEY, n TEXT COLLATE decimal NOT NULL) STRICT")

	in := db.Decimal{Decimal: decimal.RequireFromString("123456789012345678901234.12345678")}
	if _, err := d.Exec(ctx, "INSERT INTO t (id, n) VALUES ($1, $2)", "a", in); err != nil {
		t.Fatal(err)
	}

	var typ string
	if err := d.QueryRow(ctx, "SELECT typeof(n) FROM t").Scan(&typ); err != nil {
		t.Fatal(err)
	}
	if typ != "text" {
		t.Fatalf("stored as %s, want text", typ)
	}

	var out db.Decimal
	if err := d.QueryRow(ctx, "SELECT n FROM t").Scan(&out); err != nil {
		t.Fatal(err)
	}
	if out.String() != in.String() {
		t.Fatalf("wrote %s, read %s", in.String(), out.String())
	}
}

func TestDecimalRefusesANumber(t *testing.T) {
	d := openDB(t)
	var out db.Decimal
	err := d.QueryRow(context.Background(), "SELECT 1.5").Scan(&out)
	if err == nil || !strings.Contains(err.Error(), "decimal column holds a number, not text") {
		t.Fatalf("scanning a number gave %v", err)
	}
}
