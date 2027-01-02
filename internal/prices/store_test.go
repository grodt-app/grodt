package prices

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/dbtest"
)

// TestStoreWritesQuotesAndRaisesRevOnce: Store writes the quotes of the provider demo and raises rev once when they
// are new, and leaves it as it is when the same quotes are stored again.
func TestStoreWritesQuotesAndRaisesRevOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	job := &Job{DB: d}
	dates := []string{"2026-02-02", "2026-02-03"}
	prices := []decimal.Decimal{decimal.RequireFromString("10.5"), decimal.RequireFromString("11")}
	if err := job.Store(ctx, dbtest.VWCE, "demo", dates, prices); err != nil {
		t.Fatalf("Store: %v", err)
	}
	for i, date := range dates {
		price, provider := quoteAt(t, d, dbtest.VWCE, date)
		if price != prices[i].String() || provider != "demo" {
			t.Errorf("the quote on %s = %s from %s, want %s from demo", date, price, provider, prices[i])
		}
	}
	rev, _, _, _ := instrumentPrices(t, d, dbtest.VWCE)
	if rev != 1 {
		t.Errorf("rev after Store = %d, want 1", rev)
	}
	if err := job.Store(ctx, dbtest.VWCE, "demo", dates, prices); err != nil {
		t.Fatalf("Store again: %v", err)
	}
	if rev, _, _, _ := instrumentPrices(t, d, dbtest.VWCE); rev != 1 {
		t.Errorf("rev after storing the same quotes again = %d, want 1", rev)
	}
}
