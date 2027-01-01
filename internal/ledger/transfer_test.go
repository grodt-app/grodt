package ledger_test

import (
	"errors"
	"reflect"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// TestACashTransferWritesThePair checks that a transfer writes two rows joined by one transfer id, each naming the
// other, with the same date, amount and settlement, between accounts and between portfolios.
func TestACashTransferWritesThePair(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		from api.Place
		to   api.Place
		cash []string
	}{
		{
			name: "between two accounts",
			from: place(dbtest.AdamMain, &dbtest.AdamGrowth), to: place(dbtest.AdamDollars, nil),
			cash: []string{dbtest.AdamMain.String() + " EUR 70", dbtest.AdamDollars.String() + " EUR 30"},
		},
		{
			name: "between two portfolios of one account",
			from: place(dbtest.AdamMain, &dbtest.AdamGrowth), to: place(dbtest.AdamMain, &dbtest.AdamIncome),
			cash: []string{dbtest.AdamMain.String() + " EUR 100"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			mustCreate(t, l, deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "100", "EUR"))

			body := cashTransfer(tt.from, tt.to, "2026-01-15", "30", "EUR")
			pair := mustTransfer(t, l, body)

			out, in := pair.Out, pair.In
			if out.Type != ledger.TransferOut || in.Type != ledger.TransferIn || out.ID == in.ID {
				t.Fatalf("rows %+v and %+v, want a transfer out and a transfer in", out, in)
			}
			if out.TransferID == nil || in.TransferID == nil || *out.TransferID != *in.TransferID || *out.TransferID == out.ID {
				t.Fatalf("transfer ids %v and %v, want one new id", out.TransferID, in.TransferID)
			}
			if out.Counterpart == nil || out.Counterpart.ID != in.ID || out.Counterpart.AccountID != in.AccountID ||
				!sameUUID(out.Counterpart.PortfolioID, in.PortfolioID) {
				t.Errorf("out's counterpart %+v, want the in row %+v", out.Counterpart, in)
			}
			if in.Counterpart == nil || in.Counterpart.ID != out.ID || in.Counterpart.AccountID != out.AccountID ||
				!sameUUID(in.Counterpart.PortfolioID, out.PortfolioID) {
				t.Errorf("in's counterpart %+v, want the out row %+v", in.Counterpart, out)
			}
			for _, row := range []api.Transaction{out, in} {
				if row.Date != "2026-01-15" || !row.Amount.Amount.Equal(decimal.RequireFromString("30")) ||
					row.Amount.Currency != "EUR" || row.Settlement != ledger.SettlementCash || row.Source != ledger.User ||
					row.InstrumentID != nil || row.Quantity != nil {
					t.Errorf("row %+v, want 30 EUR on 2026-01-15", row)
				}
				got, err := l.Get(ctx, dbtest.Adam, row.ID)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, row) {
					t.Errorf("Get = %+v, want the pair's row %+v", got, row)
				}
			}
			if out.AccountID.String() != tt.from.AccountID || !sameUUID(out.PortfolioID, portfolioOf(tt.from)) {
				t.Errorf("out %+v, want it from %+v", out, tt.from)
			}
			if in.AccountID.String() != tt.to.AccountID || !sameUUID(in.PortfolioID, portfolioOf(tt.to)) {
				t.Errorf("in %+v, want it to %+v", in, tt.to)
			}

			// The account's cash is where it was for a portfolio's transfer, and moves between two accounts.
			if got := cashLines(t, l, ledger.Scope{}); !reflect.DeepEqual(got, tt.cash) {
				t.Errorf("cash after the transfer = %v, want %v", got, tt.cash)
			}
		})
	}
}

// TestACashExchangeWritesTwoRowsInTheirCurrencies checks that an exchange writes a transferOut in one currency and a
// transferIn in another, joined by one transfer id, in one place or between two accounts, each amount stored as sent.
func TestACashExchangeWritesTwoRowsInTheirCurrencies(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                   string
		from, to               api.Place
		outAmount, outCurrency string
		inAmount, inCurrency   string
		deposits               []api.TransactionCreate
		cash                   []string
	}{
		{
			name: "in one place",
			from: place(dbtest.AdamMain, &dbtest.AdamGrowth), to: place(dbtest.AdamMain, &dbtest.AdamGrowth),
			outAmount: "100000", outCurrency: "HUF", inAmount: "250", inCurrency: "EUR",
			deposits: []api.TransactionCreate{deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "150000", "HUF")},
			cash:     []string{dbtest.AdamMain.String() + " EUR 250", dbtest.AdamMain.String() + " HUF 50000"},
		},
		{
			name: "between two accounts",
			from: place(dbtest.AdamMain, &dbtest.AdamGrowth), to: place(dbtest.AdamDollars, nil),
			outAmount: "100000", outCurrency: "HUF", inAmount: "250", inCurrency: "EUR",
			deposits: []api.TransactionCreate{deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "100000", "HUF")},
			cash:     []string{dbtest.AdamMain.String() + " HUF 0", dbtest.AdamDollars.String() + " EUR 250"},
		},
		{
			name: "an amount arriving with two decimals",
			from: place(dbtest.AdamMain, &dbtest.AdamGrowth), to: place(dbtest.AdamDollars, nil),
			outAmount: "100000", outCurrency: "HUF", inAmount: "250.50", inCurrency: "EUR",
			deposits: []api.TransactionCreate{deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "100000", "HUF")},
		},
		{
			name: "the smallest amount arriving",
			from: place(dbtest.AdamMain, &dbtest.AdamGrowth), to: place(dbtest.AdamDollars, nil),
			outAmount: "100000", outCurrency: "HUF", inAmount: "0.01", inCurrency: "EUR",
			deposits: []api.TransactionCreate{deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "100000", "HUF")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			for _, dep := range tt.deposits {
				mustCreate(t, l, dep)
			}

			pair := mustTransfer(t, l, exchangeTransfer(tt.from, tt.to, "2026-01-15",
				money(tt.outAmount, tt.outCurrency), money(tt.inAmount, tt.inCurrency)))

			out, in := pair.Out, pair.In
			if out.Type != ledger.TransferOut || in.Type != ledger.TransferIn || out.ID == in.ID {
				t.Fatalf("rows %+v and %+v, want a transfer out and a transfer in", out, in)
			}
			if out.TransferID == nil || in.TransferID == nil || *out.TransferID != *in.TransferID || *out.TransferID == out.ID {
				t.Fatalf("transfer ids %v and %v, want one new id", out.TransferID, in.TransferID)
			}
			if out.Counterpart == nil || out.Counterpart.ID != in.ID || out.Counterpart.AccountID != in.AccountID ||
				!sameUUID(out.Counterpart.PortfolioID, in.PortfolioID) {
				t.Errorf("out's counterpart %+v, want the in row %+v", out.Counterpart, in)
			}
			if in.Counterpart == nil || in.Counterpart.ID != out.ID || in.Counterpart.AccountID != out.AccountID ||
				!sameUUID(in.Counterpart.PortfolioID, out.PortfolioID) {
				t.Errorf("in's counterpart %+v, want the out row %+v", in.Counterpart, out)
			}
			for _, row := range []api.Transaction{out, in} {
				if row.Date != "2026-01-15" || row.Settlement != ledger.SettlementCash || row.Source != ledger.User ||
					row.InstrumentID != nil || row.Quantity != nil || row.Price != nil || row.Fees != nil {
					t.Errorf("row %+v, want cash on 2026-01-15", row)
				}
				got, err := l.Get(ctx, dbtest.Adam, row.ID)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, row) {
					t.Errorf("Get = %+v, want the pair's row %+v", got, row)
				}
			}
			if out.Amount.Currency != tt.outCurrency ||
				!out.Amount.Amount.Equal(decimal.RequireFromString(tt.outAmount)) {
				t.Errorf("out amount %s, want %s %s", out.Amount, tt.outAmount, tt.outCurrency)
			}
			if in.Amount.Currency != tt.inCurrency ||
				!in.Amount.Amount.Equal(decimal.RequireFromString(tt.inAmount)) {
				t.Errorf("in amount %s, want %s %s", in.Amount, tt.inAmount, tt.inCurrency)
			}
			gotIn, err := l.Get(ctx, dbtest.Adam, in.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !gotIn.Amount.Amount.Equal(decimal.RequireFromString(tt.inAmount)) {
				t.Errorf("stored in amount %s, want %s", gotIn.Amount.Amount, tt.inAmount)
			}
			if out.Counterpart == nil || out.Counterpart.Amount.Currency != tt.inCurrency ||
				!out.Counterpart.Amount.Amount.Equal(decimal.RequireFromString(tt.inAmount)) {
				t.Errorf("out's counterpart amount %+v, want %s %s", out.Counterpart, tt.inAmount, tt.inCurrency)
			}
			if in.Counterpart == nil || in.Counterpart.Amount.Currency != tt.outCurrency ||
				!in.Counterpart.Amount.Amount.Equal(decimal.RequireFromString(tt.outAmount)) {
				t.Errorf("in's counterpart amount %+v, want %s %s", in.Counterpart, tt.outAmount, tt.outCurrency)
			}
			if out.AccountID.String() != tt.from.AccountID || !sameUUID(out.PortfolioID, portfolioOf(tt.from)) {
				t.Errorf("out %+v, want it from %+v", out, tt.from)
			}
			if in.AccountID.String() != tt.to.AccountID || !sameUUID(in.PortfolioID, portfolioOf(tt.to)) {
				t.Errorf("in %+v, want it to %+v", in, tt.to)
			}
			if tt.cash != nil {
				if got := cashLines(t, l, ledger.Scope{}); !reflect.DeepEqual(got, tt.cash) {
					t.Errorf("cash after the exchange = %v, want %v", got, tt.cash)
				}
			}
		})
	}
}

// TestAnExchangeIsRefused checks that an exchange with an invalid amount, an unknown or same currency, an instrument
// or units, or one that would leave cash below zero is refused and writes no row.
func TestAnExchangeIsRefused(t *testing.T) {
	t.Parallel()
	one := place(dbtest.AdamMain, &dbtest.AdamGrowth)
	funded := []api.TransactionCreate{deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "100000", "HUF")}
	tests := []struct {
		name     string
		deposits []api.TransactionCreate
		req      func() api.TransferCreate
		want     ledger.Invalid
		short    bool
	}{
		{
			name: "a zero amount arriving", deposits: funded,
			req: func() api.TransferCreate {
				return exchangeTransfer(one, one, "2026-01-15", money("100000", "HUF"), money("0", "EUR"))
			},
			want: ledger.Invalid{"toAmount.amount": "Must be greater than zero."},
		},
		{
			name: "a negative amount arriving", deposits: funded,
			req: func() api.TransferCreate {
				return exchangeTransfer(one, one, "2026-01-15", money("100000", "HUF"), money("-1", "EUR"))
			},
			want: ledger.Invalid{"toAmount.amount": "Must be greater than zero."},
		},
		{
			name: "an unknown currency arriving", deposits: funded,
			req: func() api.TransferCreate {
				return exchangeTransfer(one, one, "2026-01-15", money("100000", "HUF"), money("250", "XXX"))
			},
			want: ledger.Invalid{"toAmount.currency": api.CurrencyRule},
		},
		{
			name: "the same currency on both sides", deposits: funded,
			req: func() api.TransferCreate {
				return exchangeTransfer(one, one, "2026-01-15", money("100000", "HUF"), money("250", "HUF"))
			},
			want: ledger.Invalid{"toAmount.currency": "An exchange needs two different currencies."},
		},
		{
			name: "an instrument with an exchange", deposits: funded,
			req: func() api.TransferCreate {
				req := exchangeTransfer(one, one, "2026-01-15", money("100000", "HUF"), money("250", "EUR"))
				req.InstrumentID = ptr(dbtest.VWCE.String())
				return req
			},
			want: ledger.Invalid{"instrumentId": "An exchange moves cash: it has no instrument, quantity or price."},
		},
		{
			name: "a quantity with an exchange", deposits: funded,
			req: func() api.TransferCreate {
				req := exchangeTransfer(one, one, "2026-01-15", money("100000", "HUF"), money("250", "EUR"))
				req.Quantity = dec("1")
				return req
			},
			want: ledger.Invalid{"quantity": "An exchange moves cash: it has no instrument, quantity or price."},
		},
		{
			name: "a price with an exchange", deposits: funded,
			req: func() api.TransferCreate {
				req := exchangeTransfer(one, one, "2026-01-15", money("100000", "HUF"), money("250", "EUR"))
				req.Price = dec("1")
				return req
			},
			want: ledger.Invalid{"price": "An exchange moves cash: it has no instrument, quantity or price."},
		},
		{
			name:     "out amount above the cash",
			deposits: []api.TransactionCreate{deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "50000", "HUF")},
			req: func() api.TransferCreate {
				return exchangeTransfer(one, one, "2026-01-15", money("100000", "HUF"), money("250", "EUR"))
			},
			short: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			for _, dep := range tt.deposits {
				mustCreate(t, l, dep)
			}
			before := allRows(t, l)

			_, err := l.Transfer(ctx, dbtest.Adam, today, "", tt.req())
			if tt.short {
				var short *ledger.Shortfall
				if !errors.As(err, &short) {
					t.Fatalf("Transfer = %v, want a shortfall", err)
				}
			} else {
				var got ledger.Invalid
				if !errors.As(err, &got) {
					t.Fatalf("Transfer = %v, want Invalid", err)
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("Invalid = %v, want %v", got, tt.want)
				}
			}
			if after := allRows(t, l); !reflect.DeepEqual(after, before) {
				t.Errorf("after the refusal:\n%+v\nwant it unchanged:\n%+v", after, before)
			}
		})
	}
}

// TestATransferOfUnitsWritesUnitsAndNoCash checks that a transfer of units writes both rows with the instrument,
// quantity, price and computed amount, and moves no cash.
func TestATransferOfUnitsWritesUnitsAndNoCash(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		to       api.Place
		quantity string
		price    string
		amount   string
	}{
		{"between two portfolios", place(dbtest.AdamMain, &dbtest.AdamIncome), "3", "33.335", "100.01"},
		{"between two accounts at a price of zero", place(dbtest.AdamDollars, nil), "2", "0", "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			mustCreate(t, l, buy(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-05", dbtest.VWCE, "10", "50",
				ledger.SettlementExternal))
			before := cashLines(t, l, ledger.Scope{})

			pair := mustTransfer(t, l, unitsTransfer(place(dbtest.AdamMain, &dbtest.AdamGrowth), tt.to,
				"2026-01-10", dbtest.VWCE, tt.quantity, tt.price))

			for _, row := range []api.Transaction{pair.Out, pair.In} {
				if row.TransferID == nil || pair.Out.TransferID == nil || *row.TransferID != *pair.Out.TransferID {
					t.Errorf("row %+v, want the pair's transfer id", row)
				}
				if row.InstrumentID == nil || *row.InstrumentID != dbtest.VWCE || row.Quantity == nil ||
					row.Quantity.String() != decimal.RequireFromString(tt.quantity).String() || row.Price == nil ||
					row.Price.String() != decimal.RequireFromString(tt.price).String() || row.Fees != nil ||
					!row.Amount.Amount.Equal(decimal.RequireFromString(tt.amount)) || row.Amount.Currency != "EUR" ||
					row.Settlement != ledger.SettlementCash || row.Date != "2026-01-10" {
					t.Errorf("row %+v, want %s VWCE at %s, EUR %s, on 2026-01-10", row, tt.quantity, tt.price, tt.amount)
				}
				got, err := l.Get(ctx, dbtest.Adam, row.ID)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, row) {
					t.Errorf("Get = %+v, want the pair's row %+v", got, row)
				}
			}
			// A transfer of units moves no cash, in any scope.
			if after := cashLines(t, l, ledger.Scope{}); !reflect.DeepEqual(after, before) {
				t.Errorf("cash after the transfer of units = %v, want it unchanged: %v", after, before)
			}
		})
	}
}

// exchangeTransfer is a transfer of amount out in one currency and toAmount in in another, from one place to another
// on date.
func exchangeTransfer(from, to api.Place, date string, amount, toAmount *api.Money) api.TransferCreate {
	return api.TransferCreate{From: from, To: to, Date: date, Amount: amount, ToAmount: toAmount}
}

// portfolioOf is p's portfolio parsed, nil for none.
func portfolioOf(p api.Place) *uuid.UUID {
	if p.PortfolioID == nil {
		return nil
	}
	id, err := uuid.Parse(*p.PortfolioID)
	if err != nil {
		panic(err) // the tests build these places themselves
	}
	return &id
}
