package ledger_test

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// today is the latest day the test's requests may name: January 2026, the seed's month of quotes and rates.
const today = "2026-01-31"

// clock is the ledger's clock in the tests: a fixed instant of the seed's month.
var clock = time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)

// ctx is the context of every store call.
var ctx = context.Background()

// ptr is a pointer to v, for a request's nullable fields.
func ptr[T any](v T) *T { return &v }

// dec is s as a decimal, for a request's exact fields.
func dec(s string) *decimal.Decimal { return ptr(decimal.RequireFromString(s)) }

// money is an amount of currency.
func money(amount, currency string) *api.Money {
	return &api.Money{Amount: decimal.RequireFromString(amount), Currency: currency}
}

// ledgerOf is Adam's ledger on d, its clock at clock.
func ledgerOf(t *testing.T, d *db.DB) *ledger.Ledger {
	t.Helper()
	l := ledger.New(d)
	l.Now = func() time.Time { return clock }
	return l
}

// deposit is a deposit of amount currency in account on date, in portfolio when it is not nil.
func deposit(account uuid.UUID, portfolio *uuid.UUID, date, amount, currency string) api.TransactionCreate {
	req := api.TransactionCreate{Type: ledger.Deposit, AccountID: account.String(), Date: date, Amount: money(amount, currency)}
	if portfolio != nil {
		req.PortfolioID = ptr(portfolio.String())
	}
	return req
}

// withdrawal is a withdrawal of amount currency in account on date, in portfolio when it is not nil.
func withdrawal(account uuid.UUID, portfolio *uuid.UUID, date, amount, currency string) api.TransactionCreate {
	req := deposit(account, portfolio, date, amount, currency)
	req.Type = ledger.Withdrawal
	return req
}

// fee is a fee of amount currency in account on date, in portfolio when it is not nil.
func fee(account uuid.UUID, portfolio *uuid.UUID, date, amount, currency string) api.TransactionCreate {
	req := deposit(account, portfolio, date, amount, currency)
	req.Type = ledger.Fee
	return req
}

// income is an income of amount currency in account on date, settled settlement, in portfolio when it is not nil.
func income(account uuid.UUID, portfolio *uuid.UUID, date, amount, currency, settlement string) api.TransactionCreate {
	req := deposit(account, portfolio, date, amount, currency)
	req.Type, req.Settlement = ledger.Income, ptr(settlement)
	return req
}

// buy is a buy of quantity units of instrument at price, settled settlement, in account on date, in portfolio when it
// is not nil.
func buy(account uuid.UUID, portfolio *uuid.UUID, date string, instrument uuid.UUID, quantity, price, settlement string) api.TransactionCreate {
	req := api.TransactionCreate{Type: ledger.Buy, AccountID: account.String(), Date: date,
		InstrumentID: ptr(instrument.String()), Quantity: dec(quantity), Price: dec(price), Settlement: ptr(settlement)}
	if portfolio != nil {
		req.PortfolioID = ptr(portfolio.String())
	}
	return req
}

// sell is a sell of quantity units of instrument at price, settled settlement, in account on date, in portfolio when it
// is not nil.
func sell(account uuid.UUID, portfolio *uuid.UUID, date string, instrument uuid.UUID, quantity, price, settlement string) api.TransactionCreate {
	req := buy(account, portfolio, date, instrument, quantity, price, settlement)
	req.Type = ledger.Sell
	return req
}

// place is one side of a transfer.
func place(account uuid.UUID, portfolio *uuid.UUID) api.Place {
	p := api.Place{AccountID: account.String()}
	if portfolio != nil {
		p.PortfolioID = ptr(portfolio.String())
	}
	return p
}

// cashTransfer is a transfer of amount currency from one place to another on date.
func cashTransfer(from, to api.Place, date, amount, currency string) api.TransferCreate {
	return api.TransferCreate{From: from, To: to, Date: date, Amount: money(amount, currency)}
}

// unitsTransfer is a transfer of quantity units of instrument at price from one place to another on date.
func unitsTransfer(from, to api.Place, date string, instrument uuid.UUID, quantity, price string) api.TransferCreate {
	return api.TransferCreate{From: from, To: to, Date: date, InstrumentID: ptr(instrument.String()),
		Quantity: dec(quantity), Price: dec(price)}
}

// mustCreate creates req in Adam's ledger, and fails the test on its error.
func mustCreate(t *testing.T, l *ledger.Ledger, req api.TransactionCreate) api.Transaction {
	t.Helper()
	return mustCreateAs(t, l, "", req)
}

// mustCreateAs creates req in Adam's ledger under the idempotency key key, and fails the test on its error.
func mustCreateAs(t *testing.T, l *ledger.Ledger, key string, req api.TransactionCreate) api.Transaction {
	t.Helper()
	created, err := l.Create(ctx, dbtest.Adam, today, key, req)
	if err != nil {
		t.Fatalf("creating %+v: %v", req, err)
	}
	return created
}

// mustTransfer creates req in Adam's ledger, and fails the test on its error.
func mustTransfer(t *testing.T, l *ledger.Ledger, req api.TransferCreate) api.Transfer {
	t.Helper()
	made, err := l.Transfer(ctx, dbtest.Adam, today, "", req)
	if err != nil {
		t.Fatalf("transferring %+v: %v", req, err)
	}
	return made
}

// allRows is every transaction of Adam's, newest first.
func allRows(t *testing.T, l *ledger.Ledger) []api.Transaction {
	t.Helper()
	items, _, err := l.List(ctx, dbtest.Adam, ledger.Filter{}, "", 200)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// idsOf is the ids of rows, in order, as text.
func idsOf(rows []api.Transaction) []string {
	var ids []string
	for _, row := range rows {
		ids = append(ids, row.ID.String())
	}
	return ids
}

// countRows is how many transactions the database holds.
func countRows(t *testing.T, d *db.DB) string {
	t.Helper()
	return dbtest.Strings(t, d, "SELECT count(*) FROM transactions")[0]
}

// cashLines is the cash of s as "accountId currency amount" lines, in the ledger's order.
func cashLines(t *testing.T, l *ledger.Ledger, s ledger.Scope) []string {
	t.Helper()
	cash, err := l.Cash(ctx, dbtest.Adam, s)
	if err != nil {
		t.Fatal(err)
	}
	lines := make([]string, len(cash))
	for i, c := range cash {
		lines[i] = c.AccountID.String() + " " + c.Amount.Currency + " " + c.Amount.Amount.String()
	}
	return lines
}

// newBrokerage inserts a brokerage of Adam's named name, and returns its id.
func newBrokerage(t *testing.T, d *db.DB, name string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	dbtest.Exec(t, d, "INSERT INTO brokerages (id, owner_id, name, name_key) VALUES ($1, $2, $3, $4)",
		id, dbtest.Adam, name, strings.ToLower(name))
	return id
}

// newAccount inserts an account of Adam's at brokerage, named name in currency, and returns its id.
func newAccount(t *testing.T, d *db.DB, brokerage uuid.UUID, name, currency string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	dbtest.Exec(t, d, "INSERT INTO accounts (id, owner_id, brokerage_id, name, name_key, currency) VALUES ($1, $2, $3, $4, $5, $6)",
		id, dbtest.Adam, brokerage, name, strings.ToLower(name), currency)
	return id
}

// newPortfolio inserts a portfolio of Adam's named name in currency, and returns its id.
func newPortfolio(t *testing.T, d *db.DB, name, currency string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	dbtest.Exec(t, d, `INSERT INTO portfolios (id, owner_id, name, name_key, currency, position)
		VALUES ($1, $2, $3, $4, $5, (SELECT coalesce(max(position), 0) + 1 FROM portfolios WHERE owner_id = $2))`,
		id, dbtest.Adam, name, strings.ToLower(name), currency)
	return id
}
