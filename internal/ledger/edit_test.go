package ledger_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// optional is v as an update's optional field, sent.
func optional[T any](v T) api.Optional[T] { return api.Optional[T]{Set: true, Value: ptr(v)} }

// TestAnEditChangesOnlyTheFieldsSent checks that Update changes the fields a request sends, leaves the others, the id
// and the creation instant as they were, and stamps updated_at from the ledger's clock.
func TestAnEditChangesOnlyTheFieldsSent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		edit api.TransactionUpdate
		want func(api.Transaction) api.Transaction
	}{
		{"a date", api.TransactionUpdate{Date: ptr("2026-01-01")},
			func(x api.Transaction) api.Transaction { x.Date = "2026-01-01"; return x }},
		{"an account", api.TransactionUpdate{AccountID: ptr(dbtest.AdamDollars.String())},
			func(x api.Transaction) api.Transaction { x.AccountID = dbtest.AdamDollars; return x }},
		{"a portfolio", api.TransactionUpdate{PortfolioID: optional(dbtest.AdamIncome.String())},
			func(x api.Transaction) api.Transaction { x.PortfolioID = ptr(dbtest.AdamIncome); return x }},
		{"an amount", api.TransactionUpdate{Amount: money("250.5", "USD")},
			func(x api.Transaction) api.Transaction { x.Amount = *money("250.5", "USD"); return x }},
		{"a type", api.TransactionUpdate{Type: ptr(ledger.Income)},
			func(x api.Transaction) api.Transaction { x.Type = ledger.Income; return x }},
		{"a type and its settlement", api.TransactionUpdate{Type: ptr(ledger.Income), Settlement: ptr(ledger.SettlementExternal)},
			func(x api.Transaction) api.Transaction {
				x.Type, x.Settlement = ledger.Income, ledger.SettlementExternal
				return x
			}},
		{"a portfolio cleared", api.TransactionUpdate{PortfolioID: api.Optional[string]{Set: true}},
			func(x api.Transaction) api.Transaction { x.PortfolioID = nil; return x }},
		{"an empty body", api.TransactionUpdate{}, func(x api.Transaction) api.Transaction { return x }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			created := mustCreate(t, l, deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-02", "100", "EUR"))

			want := tt.want(created)
			want.UpdatedAt = clock
			got, err := l.Update(ctx, dbtest.Adam, created.ID, today, tt.edit)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Update %+v = %+v, want %+v", tt.edit, got, want)
			}
			read, err := l.Get(ctx, dbtest.Adam, created.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(read, got) {
				t.Errorf("Get = %+v, want the edit's answer %+v", read, got)
			}
		})
	}
}

// TestADateEditKeepsTheRowsPlaceByCreation checks the row's place in List after an edit of its date: the order is by
// date, then creation, so on a shared day the row created first is still the day's first, newest first.
func TestADateEditKeepsTheRowsPlaceByCreation(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	first := mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-02", "1", "EUR"))
	second := mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-03", "1", "EUR"))
	order := func() []string {
		t.Helper()
		items, _, err := l.List(ctx, dbtest.Adam, ledger.Filter{}, "", 50)
		if err != nil {
			t.Fatal(err)
		}
		return idsOf(items)
	}

	if got, want := order(), []string{second.ID.String(), first.ID.String()}; !slices.Equal(got, want) {
		t.Errorf("List = %v, want %v: the later day first", got, want)
	}
	// Moved to a later day, the row is the list's first.
	if _, err := l.Update(ctx, dbtest.Adam, first.ID, today, api.TransactionUpdate{Date: ptr("2026-01-04")}); err != nil {
		t.Fatal(err)
	}
	if got, want := order(), []string{first.ID.String(), second.ID.String()}; !slices.Equal(got, want) {
		t.Errorf("List after the date edit = %v, want %v: the edited row first", got, want)
	}
	// Back on the other row's day, it keeps its place among the day's by creation: the later one first.
	if _, err := l.Update(ctx, dbtest.Adam, first.ID, today, api.TransactionUpdate{Date: ptr("2026-01-03")}); err != nil {
		t.Fatal(err)
	}
	if got, want := order(), []string{second.ID.String(), first.ID.String()}; !slices.Equal(got, want) {
		t.Errorf("List after the shared day = %v, want %v: the later-created first", got, want)
	}
}

// TestAnEditOrDeleteOfEitherRowOfATransferChangesBoth checks that a transfer's shared fields change on both rows
// whichever row is edited, and that deleting either row deletes both.
func TestAnEditOrDeleteOfEitherRowOfATransferChangesBoth(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		units   bool
		fromOut bool // edit or delete the out row, else the in row
		update  api.TransactionUpdate
		remove  bool
		check   func(t *testing.T, out, in api.Transaction)
	}{
		{
			name: "the cash transfer's amount from its out row", fromOut: true,
			update: api.TransactionUpdate{Amount: money("41", "EUR")},
			check: func(t *testing.T, out, in api.Transaction) {
				both(t, out, in, func(x api.Transaction) bool {
					return x.Amount.Amount.Equal(decimal.RequireFromString("41")) && x.Amount.Currency == "EUR"
				}, "amount EUR 41")
			},
		},
		{
			name:   "the cash transfer's date from its in row",
			update: api.TransactionUpdate{Date: ptr("2026-01-14")},
			check: func(t *testing.T, out, in api.Transaction) {
				both(t, out, in, func(x api.Transaction) bool { return x.Date == "2026-01-14" }, "date 2026-01-14")
			},
		},
		{
			name:   "the cash transfer from its in row",
			remove: true,
		},
		{
			name: "the units transfer's quantity from its out row", units: true, fromOut: true,
			update: api.TransactionUpdate{Quantity: optional(*dec("5"))},
			check: func(t *testing.T, out, in api.Transaction) {
				both(t, out, in, func(x api.Transaction) bool {
					return x.Quantity != nil && x.Quantity.Equal(*dec("5")) &&
						x.Amount.Amount.Equal(decimal.RequireFromString("50")) && x.Amount.Currency == "EUR"
				}, "quantity 5 and amount EUR 50")
			},
		},
		{
			name: "the units transfer's price from its in row", units: true,
			update: api.TransactionUpdate{Price: optional(*dec("12"))},
			check: func(t *testing.T, out, in api.Transaction) {
				both(t, out, in, func(x api.Transaction) bool {
					return x.Price != nil && x.Price.Equal(*dec("12")) &&
						x.Amount.Amount.Equal(decimal.RequireFromString("48")) && x.Amount.Currency == "EUR"
				}, "price 12 and amount EUR 48")
			},
		},
		{
			name: "the units transfer from its out row", units: true, fromOut: true,
			remove: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			var pair api.Transfer
			if tt.units {
				mustCreate(t, l, buy(dbtest.AdamMain, nil, "2026-01-05", dbtest.VWCE, "10", "10", ledger.SettlementExternal))
				pair = mustTransfer(t, l, unitsTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamDollars, nil),
					"2026-01-15", dbtest.VWCE, "4", "10"))
			} else {
				mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR"))
				pair = mustTransfer(t, l, cashTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamDollars, nil),
					"2026-01-15", "40", "EUR"))
			}
			target := pair.In
			if tt.fromOut {
				target = pair.Out
			}

			if tt.remove {
				if err := l.Delete(ctx, dbtest.Adam, target.ID); err != nil {
					t.Fatal(err)
				}
				for _, row := range []api.Transaction{pair.Out, pair.In} {
					if _, err := l.Get(ctx, dbtest.Adam, row.ID); !errors.Is(err, ledger.ErrNotFound) {
						t.Errorf("Get(%s) after the delete = %v, want ErrNotFound", row.ID, err)
					}
				}
				return
			}
			if _, err := l.Update(ctx, dbtest.Adam, target.ID, today, tt.update); err != nil {
				t.Fatal(err)
			}
			out, err := l.Get(ctx, dbtest.Adam, pair.Out.ID)
			if err != nil {
				t.Fatal(err)
			}
			in, err := l.Get(ctx, dbtest.Adam, pair.In.ID)
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, out, in)
			if out.AccountID != pair.Out.AccountID || in.AccountID != pair.In.AccountID {
				t.Errorf("after the edit: out %+v, in %+v, want their own accounts", out, in)
			}
		})
	}
}

// TestAnEditOfAnExchangeRowChangesOnlyItsOwnAmount checks that an edit of one row of an exchange changes only its own
// account, portfolio, amount and currency, the counterpart following only its date; an edited currency equal to the
// counterpart's and an amount above the cash are refused, and deleting either row deletes both.
func TestAnEditOfAnExchangeRowChangesOnlyItsOwnAmount(t *testing.T) {
	t.Parallel()
	newExchange := func(t *testing.T) (*ledger.Ledger, api.Transfer) {
		t.Helper()
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		mustCreate(t, l, deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "150000", "HUF"))
		pair := mustTransfer(t, l, exchangeTransfer(place(dbtest.AdamMain, &dbtest.AdamGrowth),
			place(dbtest.AdamDollars, nil), "2026-01-15", money("100000", "HUF"), money("250", "EUR")))
		return l, pair
	}
	read := func(t *testing.T, l *ledger.Ledger, pair api.Transfer) (api.Transaction, api.Transaction) {
		t.Helper()
		out, err := l.Get(ctx, dbtest.Adam, pair.Out.ID)
		if err != nil {
			t.Fatal(err)
		}
		in, err := l.Get(ctx, dbtest.Adam, pair.In.ID)
		if err != nil {
			t.Fatal(err)
		}
		return out, in
	}

	t.Run("editing the in row's amount keeps the out row", func(t *testing.T) {
		t.Parallel()
		l, pair := newExchange(t)
		if _, err := l.Update(ctx, dbtest.Adam, pair.In.ID, today, api.TransactionUpdate{
			Amount: money("260", "EUR")}); err != nil {
			t.Fatal(err)
		}
		out, in := read(t, l, pair)
		if out.Amount.Currency != "HUF" || !out.Amount.Amount.Equal(decimal.RequireFromString("100000")) ||
			out.Date != "2026-01-15" || out.AccountID != dbtest.AdamMain {
			t.Errorf("out %+v, want 100000 HUF on 2026-01-15 in Main", out)
		}
		if in.Amount.Currency != "EUR" || !in.Amount.Amount.Equal(decimal.RequireFromString("260")) ||
			in.Date != "2026-01-15" || in.AccountID != dbtest.AdamDollars {
			t.Errorf("in %+v, want 260 EUR on 2026-01-15 in Dollars", in)
		}
	})

	t.Run("editing the out row's date moves both rows' date", func(t *testing.T) {
		t.Parallel()
		l, pair := newExchange(t)
		if _, err := l.Update(ctx, dbtest.Adam, pair.Out.ID, today, api.TransactionUpdate{
			Date: ptr("2026-01-14")}); err != nil {
			t.Fatal(err)
		}
		out, in := read(t, l, pair)
		if out.Date != "2026-01-14" || in.Date != "2026-01-14" {
			t.Errorf("dates %q and %q, want both 2026-01-14", out.Date, in.Date)
		}
		if out.Amount.Currency != "HUF" || !out.Amount.Amount.Equal(decimal.RequireFromString("100000")) ||
			in.Amount.Currency != "EUR" || !in.Amount.Amount.Equal(decimal.RequireFromString("250")) {
			t.Errorf("amounts %s and %s, want 100000 HUF and 250 EUR", out.Amount, in.Amount)
		}
		if out.AccountID != dbtest.AdamMain || in.AccountID != dbtest.AdamDollars {
			t.Errorf("out %+v and in %+v, want their own accounts", out, in)
		}
	})

	t.Run("editing the in row's currency to the out row's is refused", func(t *testing.T) {
		t.Parallel()
		l, pair := newExchange(t)
		before := allRows(t, l)
		_, err := l.Update(ctx, dbtest.Adam, pair.In.ID, today, api.TransactionUpdate{
			Amount: money("250", "HUF")})
		var got ledger.Invalid
		if !errors.As(err, &got) {
			t.Fatalf("Update = %v, want Invalid", err)
		}
		want := ledger.Invalid{"amount.currency": "An exchange needs two different currencies."}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Invalid = %v, want %v", got, want)
		}
		if after := allRows(t, l); !reflect.DeepEqual(after, before) {
			t.Errorf("after the refusal:\n%+v\nwant it unchanged:\n%+v", after, before)
		}
	})

	t.Run("editing the out amount above the cash is refused", func(t *testing.T) {
		t.Parallel()
		l, pair := newExchange(t)
		before := allRows(t, l)
		_, err := l.Update(ctx, dbtest.Adam, pair.Out.ID, today, api.TransactionUpdate{
			Amount: money("200000", "HUF")})
		var short *ledger.Shortfall
		if !errors.As(err, &short) {
			t.Fatalf("Update = %v, want a shortfall", err)
		}
		if after := allRows(t, l); !reflect.DeepEqual(after, before) {
			t.Errorf("after the refusal:\n%+v\nwant it unchanged:\n%+v", after, before)
		}
	})

	t.Run("editing the in row's account to the out row's place is accepted", func(t *testing.T) {
		t.Parallel()
		l, pair := newExchange(t)
		if _, err := l.Update(ctx, dbtest.Adam, pair.In.ID, today, api.TransactionUpdate{
			AccountID: ptr(dbtest.AdamMain.String()), PortfolioID: optional(dbtest.AdamGrowth.String())}); err != nil {
			t.Fatal(err)
		}
		out, in := read(t, l, pair)
		if out.AccountID != dbtest.AdamMain || in.AccountID != dbtest.AdamMain ||
			!sameUUID(out.PortfolioID, &dbtest.AdamGrowth) || !sameUUID(in.PortfolioID, &dbtest.AdamGrowth) {
			t.Errorf("out %+v and in %+v, want both in Main in Growth", out, in)
		}
		if out.Amount.Currency != "HUF" || !out.Amount.Amount.Equal(decimal.RequireFromString("100000")) ||
			in.Amount.Currency != "EUR" || !in.Amount.Amount.Equal(decimal.RequireFromString("250")) {
			t.Errorf("amounts %s and %s, want 100000 HUF and 250 EUR", out.Amount, in.Amount)
		}
	})

	for _, tt := range []struct {
		name   string
		target func(api.Transfer) api.Transaction
	}{
		{"the out row", func(p api.Transfer) api.Transaction { return p.Out }},
		{"the in row", func(p api.Transfer) api.Transaction { return p.In }},
	} {
		t.Run("deleting "+tt.name+" deletes both", func(t *testing.T) {
			t.Parallel()
			l, pair := newExchange(t)
			if err := l.Delete(ctx, dbtest.Adam, tt.target(pair).ID); err != nil {
				t.Fatal(err)
			}
			for _, row := range []api.Transaction{pair.Out, pair.In} {
				if _, err := l.Get(ctx, dbtest.Adam, row.ID); !errors.Is(err, ledger.ErrNotFound) {
					t.Errorf("Get(%s) after the delete = %v, want ErrNotFound", row.ID, err)
				}
			}
		})
	}
}

// both checks that rows x and y satisfy ok, each an end of the same transfer.
func both(t *testing.T, x, y api.Transaction, ok func(api.Transaction) bool, want string) {
	t.Helper()
	if !ok(x) || !ok(y) {
		t.Errorf("rows %+v and %+v, want both with %s", x, y, want)
	}
	if x.TransferID == nil || y.TransferID == nil || *x.TransferID != *y.TransferID {
		t.Errorf("rows %+v and %+v, want one transfer", x, y)
	}
}

// TestAnEditOrDeleteTheGuardsRefuseChangesNothing checks that an edit or a delete that would leave a cash or a
// position below zero is refused, naming the group, the day and how short, and that it changes no row.
func TestAnEditOrDeleteTheGuardsRefuseChangesNothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		units  bool
		setup  func(t *testing.T, l *ledger.Ledger) (first, second api.Transaction)
		refuse func(t *testing.T, l *ledger.Ledger, first, second api.Transaction) error
		want   *ledger.Shortfall
	}{
		{
			name: "a deposit lowered",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				return mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR")),
					mustCreate(t, l, withdrawal(dbtest.AdamMain, nil, "2026-01-20", "60", "EUR"))
			},
			refuse: func(t *testing.T, l *ledger.Ledger, first, _ api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, first.ID, today, api.TransactionUpdate{Amount: money("50", "EUR")})
				return err
			},
			want: cash(dbtest.AdamMain, nil, "2026-01-20", "10"),
		},
		{
			name: "a deposit moved later",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				return mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR")),
					mustCreate(t, l, withdrawal(dbtest.AdamMain, nil, "2026-01-20", "60", "EUR"))
			},
			refuse: func(t *testing.T, l *ledger.Ledger, first, _ api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, first.ID, today, api.TransactionUpdate{Date: ptr("2026-01-25")})
				return err
			},
			want: cash(dbtest.AdamMain, nil, "2026-01-20", "60"),
		},
		{
			name: "a deposit moved to another account",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				return mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR")),
					mustCreate(t, l, withdrawal(dbtest.AdamMain, nil, "2026-01-20", "60", "EUR"))
			},
			refuse: func(t *testing.T, l *ledger.Ledger, first, _ api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, first.ID, today,
					api.TransactionUpdate{AccountID: ptr(dbtest.AdamDollars.String())})
				return err
			},
			want: cash(dbtest.AdamMain, nil, "2026-01-20", "60"),
		},
		{
			name: "a deposit deleted",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				return mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR")),
					mustCreate(t, l, withdrawal(dbtest.AdamMain, nil, "2026-01-20", "60", "EUR"))
			},
			refuse: func(t *testing.T, l *ledger.Ledger, first, _ api.Transaction) error {
				return l.Delete(ctx, dbtest.Adam, first.ID)
			},
			want: cash(dbtest.AdamMain, nil, "2026-01-20", "60"),
		},
		{
			name: "a withdrawal raised",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				return mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR")),
					mustCreate(t, l, withdrawal(dbtest.AdamMain, nil, "2026-01-20", "60", "EUR"))
			},
			refuse: func(t *testing.T, l *ledger.Ledger, _, second api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, second.ID, today, api.TransactionUpdate{Amount: money("100.01", "EUR")})
				return err
			},
			want: cash(dbtest.AdamMain, nil, "2026-01-20", "0.01"),
		},
		{
			name: "a withdrawal moved earlier",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				return mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR")),
					mustCreate(t, l, withdrawal(dbtest.AdamMain, nil, "2026-01-20", "60", "EUR"))
			},
			refuse: func(t *testing.T, l *ledger.Ledger, _, second api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, second.ID, today, api.TransactionUpdate{Date: ptr("2026-01-09")})
				return err
			},
			want: cash(dbtest.AdamMain, nil, "2026-01-09", "60"),
		},
		{
			name: "a withdrawal moved to another account",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				return mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR")),
					mustCreate(t, l, withdrawal(dbtest.AdamMain, nil, "2026-01-20", "60", "EUR"))
			},
			refuse: func(t *testing.T, l *ledger.Ledger, _, second api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, second.ID, today,
					api.TransactionUpdate{AccountID: ptr(dbtest.AdamDollars.String())})
				return err
			},
			want: cash(dbtest.AdamDollars, nil, "2026-01-20", "60"),
		},
		{
			name: "a buy lowered", units: true,
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				return mustCreate(t, l, buy(dbtest.AdamMain, nil, "2026-01-10", dbtest.VWCE, "10", "1", ledger.SettlementExternal)),
					mustCreate(t, l, sell(dbtest.AdamMain, nil, "2026-01-20", dbtest.VWCE, "6", "1", ledger.SettlementExternal))
			},
			refuse: func(t *testing.T, l *ledger.Ledger, first, _ api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, first.ID, today, api.TransactionUpdate{Quantity: optional(*dec("5"))})
				return err
			},
			want: units(dbtest.AdamMain, nil, "2026-01-20", "1"),
		},
		{
			name: "a buy deleted", units: true,
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				return mustCreate(t, l, buy(dbtest.AdamMain, nil, "2026-01-10", dbtest.VWCE, "10", "1", ledger.SettlementExternal)),
					mustCreate(t, l, sell(dbtest.AdamMain, nil, "2026-01-20", dbtest.VWCE, "6", "1", ledger.SettlementExternal))
			},
			refuse: func(t *testing.T, l *ledger.Ledger, first, _ api.Transaction) error {
				return l.Delete(ctx, dbtest.Adam, first.ID)
			},
			want: units(dbtest.AdamMain, nil, "2026-01-20", "6"),
		},
		{
			name: "a sell raised", units: true,
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				return mustCreate(t, l, buy(dbtest.AdamMain, nil, "2026-01-10", dbtest.VWCE, "10", "1", ledger.SettlementExternal)),
					mustCreate(t, l, sell(dbtest.AdamMain, nil, "2026-01-20", dbtest.VWCE, "6", "1", ledger.SettlementExternal))
			},
			refuse: func(t *testing.T, l *ledger.Ledger, _, second api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, second.ID, today, api.TransactionUpdate{Quantity: optional(*dec("10.5"))})
				return err
			},
			want: units(dbtest.AdamMain, nil, "2026-01-20", "0.5"),
		},
		{
			name: "a sell moved earlier", units: true,
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				return mustCreate(t, l, buy(dbtest.AdamMain, nil, "2026-01-10", dbtest.VWCE, "10", "1", ledger.SettlementExternal)),
					mustCreate(t, l, sell(dbtest.AdamMain, nil, "2026-01-20", dbtest.VWCE, "6", "1", ledger.SettlementExternal))
			},
			refuse: func(t *testing.T, l *ledger.Ledger, _, second api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, second.ID, today, api.TransactionUpdate{Date: ptr("2026-01-09")})
				return err
			},
			want: units(dbtest.AdamMain, nil, "2026-01-09", "6"),
		},
		{
			name: "the cash transfer's amount raised past what the leaving group holds",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR"))
				pair := mustTransfer(t, l, cashTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamMain, &dbtest.AdamGrowth),
					"2026-01-15", "40", "EUR"))
				mustCreate(t, l, withdrawal(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-20", "40", "EUR"))
				return pair.Out, pair.In
			},
			refuse: func(t *testing.T, l *ledger.Ledger, out, _ api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, out.ID, today, api.TransactionUpdate{Amount: money("100.01", "EUR")})
				return err
			},
			want: cash(dbtest.AdamMain, nil, "2026-01-15", "0.01"),
		},
		{
			name: "the cash transfer's out row moved where there is no cash",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR"))
				pair := mustTransfer(t, l, cashTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamMain, &dbtest.AdamGrowth),
					"2026-01-15", "40", "EUR"))
				mustCreate(t, l, withdrawal(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-20", "40", "EUR"))
				return pair.Out, pair.In
			},
			refuse: func(t *testing.T, l *ledger.Ledger, out, _ api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, out.ID, today,
					api.TransactionUpdate{AccountID: ptr(dbtest.AdamDollars.String())})
				return err
			},
			want: cash(dbtest.AdamDollars, nil, "2026-01-15", "40"),
		},
		{
			name: "the cash transfer's date before the cash came in",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR"))
				pair := mustTransfer(t, l, cashTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamMain, &dbtest.AdamGrowth),
					"2026-01-15", "40", "EUR"))
				mustCreate(t, l, withdrawal(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-20", "40", "EUR"))
				return pair.Out, pair.In
			},
			refuse: func(t *testing.T, l *ledger.Ledger, out, _ api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, out.ID, today, api.TransactionUpdate{Date: ptr("2026-01-09")})
				return err
			},
			want: cash(dbtest.AdamMain, nil, "2026-01-09", "40"),
		},
		{
			name: "the cash transfer's out row deleted after the receiving portfolio spent it",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR"))
				pair := mustTransfer(t, l, cashTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamMain, &dbtest.AdamGrowth),
					"2026-01-15", "40", "EUR"))
				mustCreate(t, l, withdrawal(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-20", "40", "EUR"))
				return pair.Out, pair.In
			},
			refuse: func(t *testing.T, l *ledger.Ledger, out, _ api.Transaction) error {
				return l.Delete(ctx, dbtest.Adam, out.ID)
			},
			want: cash(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-20", "40"),
		},
		{
			name: "the cash transfer's in row deleted after the receiving portfolio spent it",
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR"))
				pair := mustTransfer(t, l, cashTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamMain, &dbtest.AdamGrowth),
					"2026-01-15", "40", "EUR"))
				mustCreate(t, l, withdrawal(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-20", "40", "EUR"))
				return pair.Out, pair.In
			},
			refuse: func(t *testing.T, l *ledger.Ledger, _, in api.Transaction) error {
				return l.Delete(ctx, dbtest.Adam, in.ID)
			},
			want: cash(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-20", "40"),
		},
		{
			name: "the units transfer's quantity raised past what the leaving group holds", units: true,
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				mustCreate(t, l, buy(dbtest.AdamMain, nil, "2026-01-10", dbtest.VWCE, "10", "1", ledger.SettlementExternal))
				pair := mustTransfer(t, l, unitsTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamMain, &dbtest.AdamGrowth),
					"2026-01-15", dbtest.VWCE, "4", "1"))
				return pair.Out, pair.In
			},
			refuse: func(t *testing.T, l *ledger.Ledger, out, _ api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, out.ID, today, api.TransactionUpdate{Quantity: optional(*dec("11"))})
				return err
			},
			want: units(dbtest.AdamMain, nil, "2026-01-15", "1"),
		},
		{
			name: "the units transfer's date before the units came in", units: true,
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				mustCreate(t, l, buy(dbtest.AdamMain, nil, "2026-01-10", dbtest.VWCE, "10", "1", ledger.SettlementExternal))
				pair := mustTransfer(t, l, unitsTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamMain, &dbtest.AdamGrowth),
					"2026-01-15", dbtest.VWCE, "4", "1"))
				return pair.Out, pair.In
			},
			refuse: func(t *testing.T, l *ledger.Ledger, out, _ api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, out.ID, today, api.TransactionUpdate{Date: ptr("2026-01-09")})
				return err
			},
			want: units(dbtest.AdamMain, nil, "2026-01-09", "4"),
		},
		{
			name: "the units transfer's out row moved where there are no units", units: true,
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				mustCreate(t, l, buy(dbtest.AdamMain, nil, "2026-01-10", dbtest.VWCE, "10", "1", ledger.SettlementExternal))
				pair := mustTransfer(t, l, unitsTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamMain, &dbtest.AdamGrowth),
					"2026-01-15", dbtest.VWCE, "4", "1"))
				return pair.Out, pair.In
			},
			refuse: func(t *testing.T, l *ledger.Ledger, out, _ api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, out.ID, today,
					api.TransactionUpdate{AccountID: ptr(dbtest.AdamDollars.String())})
				return err
			},
			want: units(dbtest.AdamDollars, nil, "2026-01-15", "4"),
		},
		{
			name: "the units transfer's instrument changed", units: true,
			setup: func(t *testing.T, l *ledger.Ledger) (api.Transaction, api.Transaction) {
				mustCreate(t, l, buy(dbtest.AdamMain, nil, "2026-01-10", dbtest.VWCE, "10", "1", ledger.SettlementExternal))
				pair := mustTransfer(t, l, unitsTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamMain, &dbtest.AdamGrowth),
					"2026-01-15", dbtest.VWCE, "4", "1"))
				return pair.Out, pair.In
			},
			refuse: func(t *testing.T, l *ledger.Ledger, out, _ api.Transaction) error {
				_, err := l.Update(ctx, dbtest.Adam, out.ID, today, api.TransactionUpdate{
					InstrumentID: optional(dbtest.AAPL.String())})
				return err
			},
			want: unitsOf(dbtest.AdamMain, nil, "2026-01-15", dbtest.AAPL, "4"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			first, second := tt.setup(t, l)
			before := allRows(t, l)

			err := tt.refuse(t, l, first, second)
			var short *ledger.Shortfall
			if !errors.As(err, &short) {
				t.Fatalf("the refusal = %v, want a shortfall", err)
			}
			if tt.units {
				if short.Quantity == nil || !short.Quantity.Equal(*tt.want.Quantity) || short.Amount != nil {
					t.Fatalf("shortfall %+v, want the units %+v", short, tt.want)
				}
			} else if short.Amount == nil || !short.Amount.Amount.Equal(tt.want.Amount.Amount) ||
				short.Amount.Currency != tt.want.Amount.Currency || short.Quantity != nil {
				t.Fatalf("shortfall %+v, want the cash %+v", short, tt.want)
			}
			if short.AccountID != tt.want.AccountID || !sameUUID(short.PortfolioID, tt.want.PortfolioID) ||
				short.Date != tt.want.Date || !sameUUID(short.InstrumentID, tt.want.InstrumentID) {
				t.Errorf("shortfall %+v, want %+v", short, tt.want)
			}
			if after := allRows(t, l); !reflect.DeepEqual(after, before) {
				t.Errorf("after the refusal:\n%+v\nwant it unchanged:\n%+v", after, before)
			}
		})
	}
}

// cash is the cash shortfall of account in portfolio (nil for none) on date, short by amount.
func cash(account uuid.UUID, portfolio *uuid.UUID, date, amount string) *ledger.Shortfall {
	return &ledger.Shortfall{Shortfall: api.Shortfall{AccountID: account, PortfolioID: portfolio, Date: date,
		Amount: money(amount, "EUR")}}
}

// units is the quantity shortfall of account in portfolio (nil for none) on date, short by quantity of VWCE.
func units(account uuid.UUID, portfolio *uuid.UUID, date, quantity string) *ledger.Shortfall {
	return unitsOf(account, portfolio, date, dbtest.VWCE, quantity)
}

// unitsOf is the quantity shortfall of account in portfolio (nil for none) on date, short by quantity of instrument.
func unitsOf(account uuid.UUID, portfolio *uuid.UUID, date string, instrument uuid.UUID, quantity string) *ledger.Shortfall {
	return &ledger.Shortfall{Shortfall: api.Shortfall{AccountID: account, PortfolioID: portfolio, Date: date,
		InstrumentID: ptr(instrument), Quantity: dec(quantity)}}
}

// sameUUID says whether a and b are both nil or the same id.
func sameUUID(a, b *uuid.UUID) bool { return a == b || a != nil && b != nil && *a == *b }
