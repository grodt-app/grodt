package figures_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/splits"
)

// heldByReplay is Reader.Held as it was: the quantity of each instrument owner holds after their last ledger row,
// summed over the positions of the replay of their whole ledger, only the positive sums.
func heldByReplay(t *testing.T, ctx context.Context, r figures.Reader, owner uuid.UUID) map[uuid.UUID]decimal.Decimal {
	t.Helper()
	held := map[uuid.UUID]decimal.Decimal{}
	rows, _, err := r.Ledger.Replayed(ctx, owner, ledger.Scope{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		return held
	}
	histories, err := splits.Decided(ctx, r.DB, owner, ledger.SplitRows(rows))
	if err != nil {
		t.Fatal(err)
	}
	state := figures.Replay(rows, []string{rows[len(rows)-1].Date}, histories)[0]
	for _, p := range state.Positions {
		held[p.Instrument] = held[p.Instrument].Add(p.Quantity())
	}
	for id, quantity := range held {
		if !quantity.IsPositive() {
			delete(held, id)
		}
	}
	return held
}

// sameHeld fails t unless got and want hold the same quantity of the same instruments.
func sameHeld(t *testing.T, got, want map[uuid.UUID]decimal.Decimal) {
	t.Helper()
	for id, quantity := range got {
		w, ok := want[id]
		if !ok {
			t.Errorf("holds %s of %s, an instrument it does not hold", quantity, id)
		} else if !quantity.Equal(w) {
			t.Errorf("holds %s of %s, want %s", quantity, id, w)
		}
	}
	for id, quantity := range want {
		if _, ok := got[id]; !ok {
			t.Errorf("does not hold %s of %s", quantity, id)
		}
	}
}

// ledger.Held sums the units of an owner's unit rows against the figures' replay of them: the two must agree on a
// ledger with buys, a partial and a full sale, a transfer of units between the owner's accounts and portfolios, a
// transfer out of their accounts, an instrument of a plugin's kind, and a split instrument whose split is between its
// buy and its sale. An instrument fully sold is held by neither.
func TestHeldIsTheSameInTheLedgerAndTheFigures(t *testing.T) {
	ctx := context.Background()
	d := dbtest.Open(t)
	owner, brokerage := uuid.NewV7(), uuid.NewV7()
	accountA, accountB, portfolio := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	share, bond, coin, fund := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec("INSERT INTO users (id, username, password_hash) VALUES ($1, 'tester', 'not-a-real-hash')", owner)
	exec("INSERT INTO brokerages (id, owner_id, name, name_key) VALUES ($1, $2, 'Bank', 'bank')", brokerage, owner)
	exec("INSERT INTO accounts (id, owner_id, brokerage_id, name, name_key, currency) VALUES ($1, $2, $3, 'Main', 'main', 'EUR')",
		accountA, owner, brokerage)
	exec("INSERT INTO accounts (id, owner_id, brokerage_id, name, name_key, currency) VALUES ($1, $2, $3, 'Second', 'second', 'EUR')",
		accountB, owner, brokerage)
	exec("INSERT INTO portfolios (id, owner_id, name, name_key, currency, position) VALUES ($1, $2, 'Retire', 'retire', 'EUR', 1)",
		portfolio, owner)
	exec("INSERT INTO instruments (id, kind, symbol, exchange, name, currency) VALUES ($1, 'equity', 'S', 'XETR', 'Share', 'EUR')", share)
	exec("INSERT INTO instrument_kinds (kind, plugin_id) VALUES ('bond', 'coins')")
	exec("INSERT INTO instruments (id, kind, symbol, name, currency) VALUES ($1, 'bond', 'B', 'Bond', 'EUR')", bond)
	exec("INSERT INTO instruments (id, kind, symbol, name, currency) VALUES ($1, 'bond', 'C', 'Coin', 'EUR')", coin)
	exec("INSERT INTO instruments (id, kind, symbol, exchange, name, currency) VALUES ($1, 'equity', 'F', 'XETR', 'Fund', 'EUR')", fund)
	insert := func(typ, date string, account uuid.UUID, portfolio *uuid.UUID, instrument uuid.UUID, quantity, price, amount string, transfer *uuid.UUID) {
		t.Helper()
		exec(`INSERT INTO transactions (id, owner_id, account_id, portfolio_id, type, date, instrument_id, quantity, price,
			amount, currency, settlement, source, transfer_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'EUR', 'external', 'user', $11)`,
			uuid.NewV7(), owner, account, portfolio, typ, date, instrument, quantity, price, amount, transfer)
	}
	insert("buy", "2026-01-01", accountA, nil, share, "10", "100", "1000", nil)
	insert("buy", "2026-01-02", accountA, nil, share, "5", "110", "550", nil)
	insert("sell", "2026-01-03", accountA, nil, share, "4", "120", "480", nil)
	insert("sell", "2026-01-04", accountA, nil, share, "6", "130", "780", nil)
	transferred := uuid.NewV7()
	insert("transferOut", "2026-01-05", accountA, nil, share, "2", "115", "230", &transferred)
	insert("transferIn", "2026-01-05", accountB, &portfolio, share, "2", "115", "230", &transferred)
	insert("transferOut", "2026-01-06", accountB, &portfolio, share, "1", "115", "115", nil)
	insert("buy", "2026-01-01", accountA, nil, bond, "3", "10", "30", nil)
	insert("sell", "2026-01-07", accountA, nil, bond, "1", "12", "12", nil)
	insert("buy", "2026-01-01", accountA, nil, coin, "2", "50", "100", nil)
	insert("sell", "2026-01-08", accountA, nil, coin, "2", "60", "120", nil)
	if _, err := splits.Add(ctx, d, fund, "2026-01-03", 2, 1, time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	insert("buy", "2026-01-02", accountA, nil, fund, "10", "100", "1000", nil)
	insert("sell", "2026-01-04", accountA, nil, fund, "4", "120", "480", nil)

	l := ledger.New(d)
	// 15 units of the equity bought, 10 sold and 1 transferred out of the owner's accounts (the transfer between two of
	// them moves none), 2 of the bond bought net; the coin is fully sold, so it is held by neither; the fund's 10
	// bought double to 20 in its 2:1 split, and 4 sold leave 16.
	want := map[uuid.UUID]decimal.Decimal{share: decimal.NewFromInt(4), bond: decimal.NewFromInt(2),
		fund: decimal.NewFromInt(16)}
	held, err := ledger.Held(ctx, d, owner)
	if err != nil {
		t.Fatal(err)
	}
	sameHeld(t, held, want)
	sameHeld(t, heldByReplay(t, ctx, figures.Reader{DB: d, Ledger: l}, owner), want)
}
