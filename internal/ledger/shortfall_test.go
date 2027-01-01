package ledger

import (
	"testing"
	"uuid"

	"github.com/shopspring/decimal"
)

// TestFirstShortfall checks the guard's choice of the group and the day that first falls below zero.
func TestFirstShortfall(t *testing.T) {
	a := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	b := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	p := uuid.MustParse("cccccccc-cccc-cccc-cccc-cccccccccccc")
	day1, day2, day3 := "2026-01-01", "2026-01-02", "2026-01-03"
	eur := "EUR"

	// row is one row of a group: its delta is already signed, as CashChange or QuantityChange signs it.
	row := func(account uuid.UUID, portfolio *uuid.UUID, key, date, delta string) change {
		return change{Account: account, Portfolio: portfolio, Key: key, Date: date,
			Delta: decimal.RequireFromString(delta)}
	}

	tests := []struct {
		name    string
		rows    []change
		from    string
		found   bool
		account uuid.UUID
		port    *uuid.UUID
		key     string
		date    string
		short   string
	}{
		{
			name: "a withdrawal takes the cash below zero the next day",
			rows: []change{
				row(a, nil, eur, day1, "100"),
				row(a, nil, eur, day2, "-150"),
			},
			from: day1, found: true, account: a, key: eur, date: day2, short: "50",
		},
		{
			name: "a day counts at its end",
			rows: []change{
				row(a, nil, eur, day1, "-30"),
				row(a, nil, eur, day1, "30"),
			},
			from: day1, found: false,
		},
		{
			name: "a day before from counts towards the total but is not a shortfall",
			rows: []change{
				row(a, nil, eur, day1, "-10"),
				row(a, nil, eur, day3, "20"),
			},
			from: day2, found: false,
		},
		{
			name: "the same rows from the first day are short",
			rows: []change{
				row(a, nil, eur, day1, "-10"),
				row(a, nil, eur, day3, "20"),
			},
			from: day1, found: true, account: a, key: eur, date: day1, short: "10",
		},
		{
			name: "exactly zero is not short",
			rows: []change{
				row(a, nil, eur, day1, "10.00"),
				row(a, nil, eur, day1, "0.10"),
				row(a, nil, eur, day1, "-10.1"),
			},
			from: day1, found: false,
		},
		{
			name: "the shortfall is exact",
			rows: []change{
				row(a, nil, eur, day1, "0.01"),
				row(a, nil, eur, day1, "-0.02"),
			},
			from: day1, found: true, account: a, key: eur, date: day1, short: "0.01",
		},
		{
			name: "the smaller account id wins on the same day",
			rows: []change{
				row(b, nil, eur, day1, "-5"),
				row(a, nil, eur, day1, "-1"),
			},
			from: day1, found: true, account: a, key: eur, date: day1, short: "1",
		},
		{
			name: "the group without a portfolio wins on the same day",
			rows: []change{
				row(a, &p, eur, day1, "-7"),
				row(a, nil, eur, day1, "-2"),
			},
			from: day1, found: true, account: a, key: eur, date: day1, short: "2",
		},
		{
			name:  "no rows",
			rows:  nil,
			from:  day1,
			found: false,
		},
		{
			name: "the first day below zero after from wins",
			rows: []change{
				row(a, nil, eur, day1, "5"),
				row(a, nil, eur, day2, "-3"),
				row(a, nil, eur, day3, "-3"),
			},
			from: day2, found: true, account: a, key: eur, date: day3, short: "1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found, at, short := firstShortfall(tt.rows, tt.from)
			if found != tt.found {
				t.Fatalf("found %v, want %v", found, tt.found)
			}
			if !found {
				return
			}
			if at.Account != tt.account || !sameID(at.Portfolio, tt.port) || at.Key != tt.key || at.Date != tt.date {
				t.Errorf("shortfall at %s in %s of %s for %s, want %s in %s of %s for %s",
					at.Date, at.Account, at.Key, at.Portfolio, tt.date, tt.account, tt.key, tt.port)
			}
			if !short.Equal(decimal.RequireFromString(tt.short)) {
				t.Errorf("short %s, want %s", short, tt.short)
			}
		})
	}
}
