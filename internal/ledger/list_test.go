package ledger_test

import (
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// TestPagingNeitherSkipsNorRepeatsARow checks keyset paging: pages of List with its cursor neither skip nor repeat a
// row, while rows are added and deleted before and after the position reached.
func TestPagingNeitherSkipsNorRepeatsARow(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)

	// 60 deposits over 7 days, so that many share a date and creation orders them within it. want is the list's order,
	// newest first: by date, then by creation.
	byDate := map[string][]uuid.UUID{}
	for i := range 60 {
		date := fmt.Sprintf("2026-01-%02d", 2+i%7)
		byDate[date] = append(byDate[date], mustCreate(t, l, deposit(dbtest.AdamMain, nil, date, "1", "EUR")).ID)
	}
	var want []uuid.UUID
	for _, date := range slices.Sorted(maps.Keys(byDate)) {
		want = append(want, byDate[date]...)
	}
	slices.Reverse(want)
	if len(byDate) != 7 {
		t.Fatalf("the deposits fell on %d days, want 7", len(byDate))
	}

	// Page by 8, and between pages add a row before the position reached and one after it, delete a row already seen
	// and one not yet seen, and edit one not yet seen.
	seen := map[uuid.UUID]int{}
	gone := map[uuid.UUID]bool{}
	var order []uuid.UUID
	cursor := ""
	for n := 0; ; n++ {
		items, next, err := l.List(ctx, dbtest.Adam, ledger.Filter{}, cursor, 8)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) > 8 {
			t.Fatalf("page %d holds %d rows, want at most 8", n, len(items))
		}
		for _, x := range items {
			seen[x.ID]++
			order = append(order, x.ID)
		}
		if next == nil {
			break
		}
		cursor = *next
		if n == 1 {
			mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-09", "1", "EUR")) // newer than every row: before the position
			mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-01", "1", "EUR")) // older than every row: after it
			for _, id := range []uuid.UUID{items[0].ID, want[40]} {
				if err := l.Delete(ctx, dbtest.Adam, id); err != nil {
					t.Fatal(err)
				}
				gone[id] = true
			}
			if _, err := l.Update(ctx, dbtest.Adam, want[30], today, api.TransactionUpdate{Amount: money("2", "EUR")}); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Every row there throughout is listed once, in its order, whatever came and went around it.
	var throughout []uuid.UUID
	for _, id := range want {
		if !gone[id] {
			throughout = append(throughout, id)
		}
	}
	var listed []uuid.UUID
	for _, id := range order {
		if seen[id] > 1 {
			t.Errorf("row %s listed %d times", id, seen[id])
		}
		if slices.Contains(throughout, id) {
			listed = append(listed, id)
		}
	}
	if !slices.Equal(listed, throughout) {
		t.Errorf("paging listed the rows there throughout as\n%v\nwant\n%v", listed, throughout)
	}
	if seen[want[40]] != 0 {
		t.Errorf("a row deleted before its page was reached was listed")
	}
	if len(order) != 60 { // 60, less the unseen deletion, plus the row added after the position
		t.Errorf("paging listed %d rows, want 60", len(order))
	}
	if items, _, err := l.List(ctx, dbtest.Adam, ledger.Filter{}, "", 200); err != nil || len(items) != 60 {
		t.Errorf("limit 200 listed %d rows, %v; want all 60", len(items), err)
	}

	// A cursor the list did not make is refused.
	if _, _, err := l.List(ctx, dbtest.Adam, ledger.Filter{}, "x", 8); !errors.Is(err, ledger.ErrBadCursor) {
		t.Errorf("List with a bad cursor = %v, want ErrBadCursor", err)
	}
}

// TestListRefusesAMalformedCursor checks each part of a cursor that List did not make: its base64, its date, its
// instant, its id and its three parts.
func TestListRefusesAMalformedCursor(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-02", "1", "EUR"))
	mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-03", "1", "EUR"))
	_, next, err := l.List(ctx, dbtest.Adam, ledger.Filter{}, "", 1)
	if err != nil || next == nil {
		t.Fatalf("List = %v, %v; want a next cursor", next, err)
	}
	encode := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	raw, err := base64.RawURLEncoding.DecodeString(*next)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(raw), " ")
	if len(parts) != 3 {
		t.Fatalf("a cursor the list made = %q, want three parts", *next)
	}
	for _, c := range []struct{ name, cursor string }{
		{"not base64", "x"},
		{"not base64 either", "!!!"},
		{"one part", encode("hello")},
		{"a date that is not one", encode("2026-02-30 " + parts[1] + " " + parts[2])},
		{"an instant that is not one", encode(parts[0] + " yesterday " + parts[2])},
		{"an id that is not one", encode(parts[0] + " " + parts[1] + " not-an-id")},
		{"a fourth part", encode(parts[0] + " " + parts[1] + " " + parts[2] + " more")},
		{"a truncated cursor", (*next)[:len(*next)-2]},
		{"characters after it", *next + "A"},
		{"a SQL statement", encode("'; DROP TABLE transactions; -- " + parts[1] + " " + parts[2])},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if _, _, err := l.List(ctx, dbtest.Adam, ledger.Filter{}, c.cursor, 8); !errors.Is(err, ledger.ErrBadCursor) {
				t.Errorf("List with %q = %v, want ErrBadCursor", c.cursor, err)
			}
		})
	}
}

// filtered is the rows the filter cases pick, by name.
type filtered struct {
	d1, d2, d3, w1, f1, i1, i2 api.Transaction
	main, far, growth, income  uuid.UUID
	otp                        uuid.UUID
}

// filterRows writes the rows the filter cases pick, and returns them by name.
func filterRows(t *testing.T, d *db.DB, l *ledger.Ledger) filtered {
	t.Helper()
	f := filtered{main: dbtest.AdamMain, growth: dbtest.AdamGrowth, income: dbtest.AdamIncome}
	f.otp = newBrokerage(t, d, "OTP")
	f.far = newAccount(t, d, f.otp, "Far", "HUF")
	f.d1 = mustCreate(t, l, deposit(f.main, &f.growth, "2026-01-02", "100", "EUR"))
	f.d2 = mustCreate(t, l, deposit(f.main, nil, "2026-01-01", "50", "EUR"))
	f.d3 = mustCreate(t, l, deposit(f.far, &f.growth, "2026-01-10", "1000", "HUF"))
	f.w1 = mustCreate(t, l, withdrawal(f.main, &f.growth, "2026-01-10", "30", "EUR"))
	f.f1 = mustCreate(t, l, fee(f.main, nil, "2026-01-20", "5", "EUR"))
	f.i1 = mustCreate(t, l, income(f.main, &f.income, "2026-01-25", "7", "EUR", ledger.SettlementCash))
	f.i2 = mustCreate(t, l, income(f.far, nil, "2026-01-30", "70", "HUF", ledger.SettlementExternal))
	return f
}

// TestListAndCashAreFilteredByScopeTypeAndPeriod checks List and Cash with each filter alone and combined: one row of
// the table per case, each on its own seed.
func TestListAndCashAreFilteredByScopeTypeAndPeriod(t *testing.T) {
	t.Parallel()
	// The list cases: the rows each filter picks, newest first.
	listTests := []struct {
		name   string
		filter func(f filtered) ledger.Filter
		want   func(f filtered) []api.Transaction
	}{
		{"no filter", func(filtered) ledger.Filter { return ledger.Filter{} },
			func(f filtered) []api.Transaction { return []api.Transaction{f.i2, f.i1, f.f1, f.w1, f.d3, f.d1, f.d2} }},
		{"an account", func(f filtered) ledger.Filter { return ledger.Filter{Scope: ledger.Scope{AccountID: &f.main}} },
			func(f filtered) []api.Transaction { return []api.Transaction{f.i1, f.f1, f.w1, f.d1, f.d2} }},
		{"a brokerage", func(f filtered) ledger.Filter {
			return ledger.Filter{Scope: ledger.Scope{BrokerageID: &dbtest.AdamErste}}
		},
			func(f filtered) []api.Transaction { return []api.Transaction{f.i1, f.f1, f.w1, f.d1, f.d2} }},
		{"another brokerage", func(f filtered) ledger.Filter { return ledger.Filter{Scope: ledger.Scope{BrokerageID: &f.otp}} },
			func(f filtered) []api.Transaction { return []api.Transaction{f.i2, f.d3} }},
		{"a portfolio", func(f filtered) ledger.Filter { return ledger.Filter{Scope: ledger.Scope{PortfolioID: &f.growth}} },
			func(f filtered) []api.Transaction { return []api.Transaction{f.w1, f.d3, f.d1} }},
		{"a type", func(filtered) ledger.Filter { return ledger.Filter{Types: []string{ledger.Income}} },
			func(f filtered) []api.Transaction { return []api.Transaction{f.i2, f.i1} }},
		{"several types", func(filtered) ledger.Filter {
			return ledger.Filter{Types: []string{ledger.Deposit, ledger.Fee}}
		}, func(f filtered) []api.Transaction { return []api.Transaction{f.f1, f.d3, f.d1, f.d2} }},
		{"types with none recorded", func(filtered) ledger.Filter {
			return ledger.Filter{Types: []string{ledger.TransferIn, ledger.TransferOut}}
		}, func(filtered) []api.Transaction { return nil }},
		{"a period from", func(filtered) ledger.Filter { return ledger.Filter{From: "2026-01-10"} },
			func(f filtered) []api.Transaction { return []api.Transaction{f.i2, f.i1, f.f1, f.w1, f.d3} }},
		{"a period to", func(filtered) ledger.Filter { return ledger.Filter{To: "2026-01-01"} },
			func(f filtered) []api.Transaction { return []api.Transaction{f.d2} }},
		{"a period of one day", func(filtered) ledger.Filter {
			return ledger.Filter{From: "2026-01-25", To: "2026-01-25"}
		}, func(f filtered) []api.Transaction { return []api.Transaction{f.i1} }},
		{"an account and a type", func(f filtered) ledger.Filter {
			return ledger.Filter{Scope: ledger.Scope{AccountID: &f.main}, Types: []string{ledger.Income}}
		}, func(f filtered) []api.Transaction { return []api.Transaction{f.i1} }},
		{"a portfolio and a period", func(f filtered) ledger.Filter {
			return ledger.Filter{Scope: ledger.Scope{PortfolioID: &f.growth}, From: "2026-01-01"}
		}, func(f filtered) []api.Transaction { return []api.Transaction{f.w1, f.d3, f.d1} }},
		{"an account of another brokerage", func(f filtered) ledger.Filter {
			return ledger.Filter{Scope: ledger.Scope{BrokerageID: &dbtest.AdamErste, AccountID: &f.far}}
		}, func(filtered) []api.Transaction { return nil }},
		{"a brokerage, a portfolio, two types and a period", func(f filtered) ledger.Filter {
			return ledger.Filter{Scope: ledger.Scope{BrokerageID: &dbtest.AdamErste, PortfolioID: &f.growth},
				Types: []string{ledger.Deposit, ledger.Withdrawal}, From: "2026-01-01", To: "2026-12-31"}
		}, func(f filtered) []api.Transaction { return []api.Transaction{f.w1, f.d1} }},
	}
	for _, tt := range listTests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			f := filterRows(t, d, l)
			items, next, err := l.List(ctx, dbtest.Adam, tt.filter(f), "", 50)
			if err != nil {
				t.Fatal(err)
			}
			if next != nil {
				t.Errorf("next = %q, want nil on the last page", *next)
			}
			if got, want := idsOf(items), idsOf(tt.want(f)); !slices.Equal(got, want) {
				t.Errorf("List = %v, want %v", got, want)
			}
		})
	}

	// The cash cases: each account and currency the scope has cash in, by account and currency.
	cashTests := []struct {
		name  string
		scope func(f filtered) ledger.Scope
		want  func(f filtered) []string
	}{
		{"a brokerage", func(f filtered) ledger.Scope { return ledger.Scope{BrokerageID: &dbtest.AdamErste} },
			func(f filtered) []string { return []string{cashLine(f.main, "EUR", "122")} }},
		{"a portfolio", func(f filtered) ledger.Scope { return ledger.Scope{PortfolioID: &f.growth} },
			func(f filtered) []string {
				return []string{cashLine(f.main, "EUR", "70"), cashLine(f.far, "HUF", "1000")}
			}},
		{"a portfolio of one currency", func(f filtered) ledger.Scope { return ledger.Scope{PortfolioID: &f.income} },
			func(f filtered) []string { return []string{cashLine(f.main, "EUR", "7")} }},
		{"a brokerage and a portfolio", func(f filtered) ledger.Scope {
			return ledger.Scope{BrokerageID: &f.otp, PortfolioID: &f.growth}
		}, func(f filtered) []string { return []string{cashLine(f.far, "HUF", "1000")} }},
		{"an account and a portfolio", func(f filtered) ledger.Scope {
			return ledger.Scope{AccountID: &f.main, PortfolioID: &f.growth}
		}, func(f filtered) []string { return []string{cashLine(f.main, "EUR", "70")} }},
		{"an account of another brokerage", func(f filtered) ledger.Scope {
			return ledger.Scope{AccountID: &f.main, BrokerageID: &f.otp}
		}, func(filtered) []string { return nil }},
	}
	for _, tt := range cashTests {
		t.Run("cash of "+tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			f := filterRows(t, d, l)
			got, err := l.Cash(ctx, dbtest.Adam, tt.scope(f))
			if err != nil {
				t.Fatal(err)
			}
			lines := make([]string, len(got))
			for i, c := range got {
				lines[i] = cashLine(c.AccountID, c.Amount.Currency, c.Amount.Amount.String())
			}
			if want := tt.want(f); !slices.Equal(lines, want) {
				t.Errorf("Cash = %v, want %v", lines, want)
			}
		})
	}
}

// TestListFiltersByInstrument checks that List names only the rows of the instrument a filter names, and no other's.
func TestListFiltersByInstrument(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name       string
		instrument uuid.UUID
	}{
		{"VWCE", dbtest.VWCE},
		{"AAPL", dbtest.AAPL},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			want := mustCreate(t, l, buy(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-05", dbtest.VWCE, "10", "50",
				ledger.SettlementExternal))
			other := mustCreate(t, l, buy(dbtest.AdamDollars, nil, "2026-01-06", dbtest.AAPL, "5", "200",
				ledger.SettlementExternal))
			if c.instrument == dbtest.AAPL {
				want, other = other, want
			}
			items, _, err := l.List(ctx, dbtest.Adam, ledger.Filter{InstrumentID: &c.instrument}, "", 50)
			if err != nil {
				t.Fatal(err)
			}
			if got, wantIDs := idsOf(items), []string{want.ID.String()}; !slices.Equal(got, wantIDs) {
				t.Errorf("List of %s = %v, want %v and not %s", c.name, got, wantIDs, other.ID)
			}
		})
	}
}

// TestCashSumsEachAccountPortfolioAndCurrencyExactly checks that Cash sums the rows of each group as exact decimals,
// with the values binary floating point cannot add.
func TestCashSumsEachAccountPortfolioAndCurrencyExactly(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(t *testing.T, l *ledger.Ledger)
		scope ledger.Scope
		want  []string
	}{
		{
			name: "each account and currency",
			setup: func(t *testing.T, l *ledger.Ledger) {
				for _, req := range []api.TransactionCreate{
					deposit(dbtest.AdamMain, nil, "2026-01-02", "0.10", "EUR"),
					deposit(dbtest.AdamMain, nil, "2026-01-02", "0.20", "EUR"),
					deposit(dbtest.AdamMain, nil, "2026-01-02", "0.00000001", "USD"),
					deposit(dbtest.AdamDollars, nil, "2026-01-02", "100.5", "USD"),
				} {
					mustCreate(t, l, req)
				}
			},
			scope: ledger.Scope{},
			want: []string{
				cashLine(dbtest.AdamMain, "EUR", "0.3"),
				cashLine(dbtest.AdamMain, "USD", "0.00000001"),
				cashLine(dbtest.AdamDollars, "USD", "100.5"),
			},
		},
		{
			name: "an account",
			setup: func(t *testing.T, l *ledger.Ledger) {
				mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-02", "0.10", "EUR"))
				mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-02", "0.20", "EUR"))
				mustCreate(t, l, deposit(dbtest.AdamDollars, nil, "2026-01-02", "100.5", "USD"))
			},
			scope: ledger.Scope{AccountID: &dbtest.AdamMain},
			want:  []string{cashLine(dbtest.AdamMain, "EUR", "0.3")},
		},
		{
			name: "a portfolio",
			setup: func(t *testing.T, l *ledger.Ledger) {
				mustCreate(t, l, deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-02", "0.10", "USD"))
				mustCreate(t, l, deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-02", "0.20", "USD"))
			},
			scope: ledger.Scope{PortfolioID: &dbtest.AdamGrowth},
			want:  []string{cashLine(dbtest.AdamMain, "USD", "0.3")},
		},
		{
			name: "a sum of twenty significant digits",
			setup: func(t *testing.T, l *ledger.Ledger) {
				for _, amount := range []string{"0.10", "0.20", "99999999999999999999.12345678", "0.87654322", "0.00000001"} {
					mustCreate(t, l, deposit(dbtest.AdamDollars, nil, "2026-01-02", amount, "USD"))
				}
			},
			scope: ledger.Scope{},
			want:  []string{cashLine(dbtest.AdamDollars, "USD", "100000000000000000000.30000001")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			tt.setup(t, l)
			if got := cashLines(t, l, tt.scope); !slices.Equal(got, tt.want) {
				t.Errorf("Cash = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestCashOutsideEveryPortfolio checks Scope.NoPortfolio: two portfolios and no portfolio in one account each have
// their exact sum, NoPortfolio combines with an account or a brokerage, and it is empty when no row has no portfolio.
func TestCashOutsideEveryPortfolio(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	for _, req := range []api.TransactionCreate{
		deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-02", "100.10", "EUR"),
		deposit(dbtest.AdamMain, &dbtest.AdamIncome, "2026-01-02", "80.20", "EUR"),
		deposit(dbtest.AdamMain, nil, "2026-01-02", "0.10", "EUR"),
		deposit(dbtest.AdamMain, nil, "2026-01-03", "0.20", "EUR"),
	} {
		mustCreate(t, l, req)
	}
	tests := []struct {
		name  string
		scope ledger.Scope
		want  []string
	}{
		{"a portfolio", ledger.Scope{PortfolioID: &dbtest.AdamGrowth},
			[]string{cashLine(dbtest.AdamMain, "EUR", "100.1")}},
		{"another portfolio", ledger.Scope{PortfolioID: &dbtest.AdamIncome},
			[]string{cashLine(dbtest.AdamMain, "EUR", "80.2")}},
		{"no portfolio", ledger.Scope{NoPortfolio: true},
			[]string{cashLine(dbtest.AdamMain, "EUR", "0.3")}},
		{"no portfolio in an account", ledger.Scope{AccountID: &dbtest.AdamMain, NoPortfolio: true},
			[]string{cashLine(dbtest.AdamMain, "EUR", "0.3")}},
		{"no portfolio at a brokerage", ledger.Scope{BrokerageID: &dbtest.AdamErste, NoPortfolio: true},
			[]string{cashLine(dbtest.AdamMain, "EUR", "0.3")}},
		{"no portfolio in an account without one", ledger.Scope{AccountID: &dbtest.AdamDollars, NoPortfolio: true},
			nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := l.Cash(ctx, dbtest.Adam, tt.scope)
			if err != nil {
				t.Fatal(err)
			}
			lines := make([]string, len(got))
			for i, c := range got {
				lines[i] = cashLine(c.AccountID, c.Amount.Currency, c.Amount.Amount.String())
			}
			if !slices.Equal(lines, tt.want) {
				t.Errorf("Cash = %v, want %v", lines, tt.want)
			}
		})
	}
}

// cashLine is one line of cashLines: an account, a currency and an exact amount.
func cashLine(account uuid.UUID, currency, amount string) string {
	return account.String() + " " + currency + " " + amount
}
