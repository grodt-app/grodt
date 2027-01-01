package splits

import (
	"sort"
	"testing"
	"uuid"
)

func TestFraction(t *testing.T) {
	t.Parallel()
	account, portfolio, otherPortfolio, thirdPortfolio := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	reverse := appliedSplit("2024-06-10", 1, 8)
	forward := appliedSplit("2024-06-10", 10, 1)
	third := appliedSplit("2024-06-10", 1, 3)
	row := func(a, p uuid.UUID, date, change string) Row {
		return Row{ID: uuid.NewV7(), Account: a, Portfolio: p, Date: date, Change: dec(change)}
	}
	history := func(s Split) History {
		return History{Splits: []Split{s}, Decision: Decision{Standing: map[uuid.UUID]Standing{s.ID: Counts}}}
	}
	for _, tt := range []struct {
		name        string
		history     History
		rows        []Row
		wantOK      bool
		wantAccount uuid.UUID
		wantSplit   uuid.UUID
		wantPortfol uuid.UUID
		wantQty     string
	}{
		{
			name:    "100 in one account, 1:8: 12.5, fraction 0.5",
			history: history(reverse),
			rows:    []Row{row(account, portfolio, "2024-01-02", "100")},
			wantOK:  true, wantAccount: account, wantSplit: reverse.ID, wantPortfol: portfolio, wantQty: "0.5",
		},
		{
			name:    "80: none",
			history: history(reverse),
			rows:    []Row{row(account, portfolio, "2024-01-02", "80")},
		},
		{
			name:    "100.5 held before: none",
			history: history(reverse),
			rows:    []Row{row(account, portfolio, "2024-01-02", "100.5")},
		},
		{
			name:    "after a sale of 0.5: none",
			history: history(reverse),
			rows: []Row{
				row(account, portfolio, "2024-01-02", "100"),
				row(account, portfolio, "2024-06-11", "-0.5"),
			},
		},
		{
			name:    "after a buy of 1: still 0.5",
			history: history(reverse),
			rows: []Row{
				row(account, portfolio, "2024-01-02", "100"),
				row(account, portfolio, "2024-06-11", "1"),
			},
			wantOK: true, wantAccount: account, wantSplit: reverse.ID, wantPortfol: portfolio, wantQty: "0.5",
		},
		{
			name:    "10:1: none",
			history: history(forward),
			rows:    []Row{row(account, portfolio, "2024-01-02", "100")},
		},
		{
			name:    "portfolios 60 and 40 of one account: 7.5 and 5, portfolio the one with 7.5",
			history: history(reverse),
			rows: []Row{
				row(account, portfolio, "2024-01-02", "60"),
				row(account, otherPortfolio, "2024-01-02", "40"),
			},
			wantOK: true, wantAccount: account, wantSplit: reverse.ID, wantPortfol: portfolio, wantQty: "0.5",
		},
		{
			name:    "kept: none",
			history: History{Splits: []Split{reverse}, Decision: Decision{Standing: map[uuid.UUID]Standing{reverse.ID: Counts}}, Kept: map[uuid.UUID]bool{reverse.ID: true}},
			rows:    []Row{row(account, portfolio, "2024-01-02", "100")},
		},
		{
			name:    "a sale and a buy back of the fraction: none",
			history: history(reverse),
			rows: []Row{
				row(account, portfolio, "2024-01-02", "100"),
				row(account, portfolio, "2024-06-11", "-0.5"),
				row(account, portfolio, "2024-06-12", "0.5"),
			},
		},
		{
			name:    "equal largest positions: none first",
			history: history(reverse),
			rows: []Row{
				row(account, portfolio, "2024-01-02", "50"),
				row(account, uuid.UUID{}, "2024-01-02", "50"),
			},
			wantOK: true, wantAccount: account, wantSplit: reverse.ID, wantPortfol: uuid.UUID{}, wantQty: "0.5",
		},
		{
			name:    "three portfolios of 1 share each at 1:3: none, the account's 3 shares make 1 at once",
			history: history(third),
			rows: []Row{
				row(account, portfolio, "2024-01-02", "1"),
				row(account, otherPortfolio, "2024-01-02", "1"),
				row(account, thirdPortfolio, "2024-01-02", "1"),
			},
		},
		{
			name:    "three portfolios of 1 share each at 1:8: none, no portfolio holds the 0.375",
			history: history(reverse),
			rows: []Row{
				row(account, portfolio, "2024-01-02", "1"),
				row(account, otherPortfolio, "2024-01-02", "1"),
				row(account, thirdPortfolio, "2024-01-02", "1"),
			},
		},
		{
			name:    "a transfer of 0.5 within the account keeps 0.5 in the portfolio with the most",
			history: history(reverse),
			rows: []Row{
				row(account, portfolio, "2024-01-02", "100"),
				row(account, portfolio, "2024-06-11", "-0.5"),
				row(account, otherPortfolio, "2024-06-11", "0.5"),
			},
			wantOK: true, wantAccount: account, wantSplit: reverse.ID, wantPortfol: portfolio, wantQty: "0.5",
		},
		{
			name:    "a transfer of 12.5 within the account offers it in the other portfolio",
			history: history(reverse),
			rows: []Row{
				row(account, portfolio, "2024-01-02", "100"),
				row(account, portfolio, "2024-06-11", "-12.5"),
				row(account, otherPortfolio, "2024-06-11", "12.5"),
			},
			wantOK: true, wantAccount: account, wantSplit: reverse.ID, wantPortfol: otherPortfolio, wantQty: "0.5",
		},
		{
			name:    "a transfer of 0.5 to another account ends the offer",
			history: history(reverse),
			rows: []Row{
				row(account, portfolio, "2024-01-02", "100"),
				row(account, portfolio, "2024-06-11", "-0.5"),
				row(uuid.NewV7(), portfolio, "2024-06-11", "0.5"),
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gotSplit, gotAccount, gotPortfolio, gotQty, ok := Fraction(tt.history, tt.rows)
			if ok != tt.wantOK {
				t.Fatalf("Fraction() ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if gotSplit != tt.wantSplit || gotAccount != tt.wantAccount || gotPortfolio != tt.wantPortfol ||
				!gotQty.Equal(dec(tt.wantQty)) {
				t.Errorf("Fraction() = %s %s %s %s, want %s %s %s %s", gotSplit, gotAccount, gotPortfolio, gotQty,
					tt.wantSplit, tt.wantAccount, tt.wantPortfol, tt.wantQty)
			}
		})
	}

	t.Run("several accounts: the first by id, and after its sale the next shows", func(t *testing.T) {
		first, second := uuid.NewV7(), uuid.NewV7()
		if first.String() > second.String() {
			first, second = second, first
		}
		rows := []Row{
			row(first, portfolio, "2024-01-02", "100"),
			row(second, portfolio, "2024-01-02", "100"),
		}
		h := history(reverse)
		split, account, _, qty, ok := Fraction(h, rows)
		if !ok || split != reverse.ID || account != first || !qty.Equal(dec("0.5")) {
			t.Fatalf("Fraction() = %s %s %s %v, want %s %s 0.5 true", split, account, qty, ok, reverse.ID, first)
		}
		rows = append(rows, row(first, portfolio, "2024-06-11", "-0.5"))
		split, account, _, qty, ok = Fraction(h, rows)
		if !ok || split != reverse.ID || account != second || !qty.Equal(dec("0.5")) {
			t.Errorf("after the sale Fraction() = %s %s %s %v, want %s %s 0.5 true", split, account, qty, ok, reverse.ID, second)
		}
	})

	t.Run("a fraction larger than the largest portfolio goes on to the next account", func(t *testing.T) {
		first, second := uuid.NewV7(), uuid.NewV7()
		if first.String() > second.String() {
			first, second = second, first
		}
		rows := []Row{
			row(first, portfolio, "2024-01-02", "1"),
			row(first, otherPortfolio, "2024-01-02", "1"),
			row(first, thirdPortfolio, "2024-01-02", "1"),
			row(second, portfolio, "2024-01-02", "100"),
		}
		split, account, gotPortfolio, qty, ok := Fraction(history(reverse), rows)
		if !ok || split != reverse.ID || account != second || gotPortfolio != portfolio || !qty.Equal(dec("0.5")) {
			t.Errorf("Fraction() = %s %s %s %s %v, want %s %s %s 0.5 true", split, account, gotPortfolio, qty, ok,
				reverse.ID, second, portfolio)
		}
	})

	t.Run("accounts are tried in id order whatever the rows' order", func(t *testing.T) {
		first, second := uuid.NewV7(), uuid.NewV7()
		if first.String() > second.String() {
			first, second = second, first
		}
		rows := []Row{
			row(second, portfolio, "2024-01-02", "100"),
			row(first, portfolio, "2024-01-02", "100"),
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Account.String() > rows[j].Account.String() })
		_, account, _, _, ok := Fraction(history(reverse), rows)
		if !ok || account != first {
			t.Errorf("Fraction() account = %s, %v; want %s, true", account, ok, first)
		}
	})
}
