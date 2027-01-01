package dbtest

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/db"
)

// TestSeedHoldsTheFixtures counts the rows of each seeded table and reads a few by their id, so that a migration that
// breaks fixtures.sql fails here first.
func TestSeedHoldsTheFixtures(t *testing.T) {
	d := Seed(t)
	ctx := context.Background()
	for _, tt := range []struct {
		table string
		want  int
	}{
		{"users", 2},
		{"brokerages", 2},
		{"accounts", 3},
		{"portfolios", 3},
		{"instruments", 2},
		{"fx_currencies", 2},
		{"fx_rates", 62},
		{"quotes", 44},
	} {
		var got int
		if err := d.QueryRow(ctx, "SELECT count(*) FROM "+tt.table).Scan(&got); err != nil {
			t.Fatalf("counting %s: %v", tt.table, err)
		}
		if got != tt.want {
			t.Errorf("%s holds %d rows, want %d", tt.table, got, tt.want)
		}
	}
	for _, tt := range []struct {
		id     uuid.UUID
		table  string
		column string
		want   string
	}{
		{Adam, "users", "username", "Adam"},
		{Eve, "users", "username", "Eve"},
		{AdamMain, "accounts", "name", "Main"},
		{AdamDollars, "accounts", "name", "Dollars"},
		{EveEveryday, "accounts", "name", "Everyday"},
		{AdamGrowth, "portfolios", "name", "Growth"},
		{AdamIncome, "portfolios", "name", "Income"},
		{EveSavings, "portfolios", "name", "Savings"},
	} {
		var got string
		if err := d.QueryRow(ctx, "SELECT "+tt.column+" FROM "+tt.table+" WHERE id = $1", tt.id).Scan(&got); err != nil {
			t.Fatalf("reading %s.%s of %s: %v", tt.table, tt.column, tt.id, err)
		}
		if got != tt.want {
			t.Errorf("%s.%s of %s = %q, want %q", tt.table, tt.column, tt.id, got, tt.want)
		}
	}
	var rate string
	if err := d.QueryRow(ctx, "SELECT rate FROM fx_rates WHERE currency = 'USD' AND date = '2026-01-01'").Scan(&rate); err != nil {
		t.Fatalf("reading the USD rate of 2026-01-01: %v", err)
	}
	if rate != "1.1" {
		t.Errorf("the USD rate of 2026-01-01 = %q, want %q", rate, "1.1")
	}
	var price string
	if err := d.QueryRow(ctx, "SELECT price FROM quotes WHERE instrument_id = $1 AND date = '2026-01-02'", VWCE).Scan(&price); err != nil {
		t.Fatalf("reading VWCE's quote of 2026-01-02: %v", err)
	}
	if price != "100.00" {
		t.Errorf("VWCE's quote of 2026-01-02 = %q, want %q", price, "100.00")
	}
	// A quote's time is read back as a Time column writes it: the format of db.TimeFormat, to the microsecond.
	var fetched db.Time
	if err := d.QueryRow(ctx, "SELECT fetched_at FROM quotes WHERE instrument_id = $1 AND date = '2026-01-02'", VWCE).
		Scan(&fetched); err != nil {
		t.Fatalf("reading VWCE's fetched_at of 2026-01-02: %v", err)
	}
	if want := time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC); !fetched.Time.Equal(want) {
		t.Errorf("VWCE's quote of 2026-01-02 was fetched at %s, want %s", fetched.Time, want)
	}
}
