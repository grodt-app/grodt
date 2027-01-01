package figures_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/ledger"
)

// The ledger sums cash in its own Go code and the figures in theirs: one row of every type, settlement and with or
// without an instrument (a transfer with one moves units, without one cash), each in its own account, must leave the
// same cash in both. Rows are inserted directly, so that combinations the ledger refuses are checked too.
func TestCashIsTheSameInTheLedgerAndTheFigures(t *testing.T) {
	ctx := context.Background()
	d := dbtest.Open(t)
	owner, brokerage, instrument := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	dbtest.Exec(t, d, "INSERT INTO users (id, username, password_hash) VALUES ($1, 'tester', 'not-a-real-hash')", owner)
	dbtest.Exec(t, d, "INSERT INTO brokerages (id, owner_id, name, name_key) VALUES ($1, $2, 'Bank', 'bank')", brokerage, owner)
	dbtest.Exec(t, d, "INSERT INTO instruments (id, kind, symbol, name, currency) VALUES ($1, 'bond', 'B', 'Bond', 'EUR')", instrument)
	rows := map[uuid.UUID]string{} // each account's one row, described
	for _, typ := range ledger.Types {
		for _, settlement := range []string{"cash", "external"} {
			for _, with := range []*uuid.UUID{nil, &instrument} {
				account := uuid.NewV7()
				rows[account] = fmt.Sprintf("%s settled %s with instrument %v", typ, settlement, with != nil)
				dbtest.Exec(t, d, "INSERT INTO accounts (id, owner_id, brokerage_id, name, name_key, currency) VALUES ($1, $2, $3, $4, $5, 'EUR')",
					account, owner, brokerage, rows[account], strings.ToLower(rows[account]))
				var quantity, price *string
				if with != nil {
					quantity, price = new("1"), new("7")
				}
				dbtest.Exec(t, d, `INSERT INTO transactions (id, owner_id, account_id, type, date, instrument_id, quantity, price, amount,
					currency, settlement, source) VALUES ($1, $2, $3, $4, '2026-01-02', $5, $6, $7, 7, 'EUR', $8, 'user')`,
					uuid.NewV7(), owner, account, typ, with, quantity, price, settlement)
			}
		}
	}

	l := ledger.New(d)
	sums, err := l.Cash(ctx, owner, ledger.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	sql := map[uuid.UUID]decimal.Decimal{}
	for _, c := range sums {
		sql[c.AccountID] = c.Amount.Amount
	}
	book, err := figures.Reader{DB: d, Ledger: l, Memo: &figures.Memo{}}.Read(ctx, owner, ledger.Scope{}, nil, "2026-01-02", "EUR")
	if err != nil {
		t.Fatal(err)
	}
	moved := 0
	for account, row := range rows {
		got := book.Figures(func(k figures.Key) bool { return k.Account == account }, "EUR").Cash
		if !got.Equal(sql[account]) {
			t.Errorf("%s: the figures' cash is %s, the ledger's %s", row, got, sql[account])
		}
		if !got.IsZero() {
			moved++
		}
	}
	// Every type settled in cash moves it, but a transfer of units; nothing settled outside does.
	if want := len(ledger.Types)*2 - 2; moved != want {
		t.Errorf("%d rows moved cash, want %d", moved, want)
	}
}
