package dbtest

import (
	"context"
	_ "embed"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/db"
)

// The ids of the fixtures' rows, one per row of fixtures.sql.
var (
	// Adam is the user Adam, the first user.
	Adam = uuid.MustParse("00000000-0000-7000-8000-000000000001")
	// Eve is the user Eve, another user.
	Eve = uuid.MustParse("00000000-0000-7000-8000-000000000002")
	// AdamErste is Adam's brokerage Erste.
	AdamErste = uuid.MustParse("00000000-0000-7000-8000-000000000003")
	// AdamMain is Adam's account Main, in Erste.
	AdamMain = uuid.MustParse("00000000-0000-7000-8000-000000000004")
	// AdamDollars is Adam's account Dollars, in Erste.
	AdamDollars = uuid.MustParse("00000000-0000-7000-8000-000000000005")
	// AdamGrowth is Adam's portfolio Growth, first in his order.
	AdamGrowth = uuid.MustParse("00000000-0000-7000-8000-000000000006")
	// AdamIncome is Adam's portfolio Income, second in his order.
	AdamIncome = uuid.MustParse("00000000-0000-7000-8000-000000000007")
	// EveRevolut is Eve's brokerage Revolut.
	EveRevolut = uuid.MustParse("00000000-0000-7000-8000-000000000008")
	// EveEveryday is Eve's account Everyday, in Revolut.
	EveEveryday = uuid.MustParse("00000000-0000-7000-8000-000000000009")
	// EveSavings is Eve's portfolio Savings.
	EveSavings = uuid.MustParse("00000000-0000-7000-8000-000000000010")
	// VWCE is the equity VWCE, on XETR, priced in EUR.
	VWCE = uuid.MustParse("00000000-0000-7000-8000-000000000011")
	// AAPL is the equity AAPL, on XNAS, priced in USD.
	AAPL = uuid.MustParse("00000000-0000-7000-8000-000000000012")
)

//go:embed fixtures.sql
var fixtures string

// Seed returns a new migrated database holding the fixtures (fixtures.sql): two users with their places, two equities,
// and January 2026's rates and quotes. Each test gets its own copy, so it may change anything.
func Seed(t testing.TB) *db.DB {
	t.Helper()
	ctx := context.Background()
	d := Open(t)
	if err := db.BeginFunc(ctx, d, func(tx *db.Tx) error {
		_, err := tx.Exec(ctx, fixtures)
		return err
	}); err != nil {
		t.Fatalf("seeding the test database: %v", err)
	}
	return d
}
