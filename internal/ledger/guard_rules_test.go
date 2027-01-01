package ledger

import (
	"testing"

	"github.com/shopspring/decimal"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
)

// chg is one row's change in one group, as the guards' read signs it: the group's account, portfolio label (nil for
// none) and key (a currency or an instrument's id), its date (YYYY-MM-DD) and delta.
func chg(account uuid.UUID, portfolio *uuid.UUID, key, date, delta string) change {
	return change{Account: account, Portfolio: portfolio, Key: key, Date: date, Delta: decimal.RequireFromString(delta)}
}

// cashShort is the shortfall of account account (named accountName at Brokerage) in currency, in portfolio (nil for
// none, named portfolioName) on date, short by amount.
func cashShort(account uuid.UUID, accountName string, portfolio *uuid.UUID, portfolioName *string, date, amount, currency string) *Shortfall {
	return &Shortfall{
		Shortfall: api.Shortfall{AccountID: account, PortfolioID: portfolio, Date: date,
			Amount: &api.Money{Amount: decimal.RequireFromString(amount), Currency: currency}},
		Account: accountName, Brokerage: "Erste", Portfolio: portfolioName,
	}
}

// unitsShort is the shortfall of account account (named accountName at Brokerage) in portfolio (nil for none, named
// portfolioName) on date, short by quantity units of instrument (named instrumentName).
func unitsShort(account uuid.UUID, accountName string, portfolio *uuid.UUID, portfolioName *string, date, quantity string,
	instrument uuid.UUID, instrumentName string) *Shortfall {
	return &Shortfall{
		Shortfall: api.Shortfall{AccountID: account, PortfolioID: portfolio, Date: date, Quantity: dec(quantity),
			InstrumentID: &instrument},
		Account: accountName, Brokerage: "Erste", Portfolio: portfolioName, Instrument: instrumentName,
	}
}

// sameShortfall says whether a and b are the same shortfall: the group, the day and how short, not the names.
func sameShortfall(a, b *Shortfall) bool {
	if a.AccountID != b.AccountID || !sameID(a.PortfolioID, b.PortfolioID) || a.Date != b.Date ||
		!sameID(a.InstrumentID, b.InstrumentID) || (a.Amount == nil) != (b.Amount == nil) || (a.Quantity == nil) != (b.Quantity == nil) {
		return false
	}
	if a.Amount != nil && (!a.Amount.Amount.Equal(b.Amount.Amount) || a.Amount.Currency != b.Amount.Currency) {
		return false
	}
	return a.Quantity == nil || a.Quantity.Equal(*b.Quantity)
}

// TestShortfallOf checks the guards' decision over the changes their read loaded, a function of values: the group, the
// day and how short the cash or the position is, and the words of the refusal, written out as the in-process tests of
// the guards expect them. The rows are the numbers of those tests: the cash guard's groups and days, the quantity
// guard's positions and days, and the two together.
func TestShortfallOf(t *testing.T) {
	t.Parallel()
	a := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	b := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	savings := uuid.MustParse("cccccccc-cccc-cccc-cccc-cccccccccccc")
	fun := uuid.MustParse("dddddddd-dddd-dddd-dddd-dddddddddddd")
	asml := uuid.MustParse("019a0000-0000-7000-8000-000000000003")
	besi := uuid.MustParse("019a0000-0000-7000-8000-000000000004")
	day1, day2, day3 := "2026-01-05", "2026-01-10", "2026-01-15"
	eur, usd := "EUR", "USD"

	tests := []struct {
		name     string
		changes  []change
		from     string
		quantity bool
		want     *Shortfall
		message  string
	}{
		// The cash guard sums per account, portfolio label and currency.
		{
			name:    "a withdrawal without a portfolio is short of cash",
			changes: []change{chg(a, nil, eur, day1, "-50")},
			from:    day1,
			want:    cashShort(a, "Main", nil, nil, day1, "50", eur),
			message: "Not enough cash: account Main at Erste would be EUR 50.00 short in its cash without a portfolio at the end of 2026-01-05. " +
				"Record a deposit by that day first.",
		},
		{
			name:    "a withdrawal in a portfolio is short in it",
			changes: []change{chg(a, &savings, eur, day1, "-50")},
			from:    day1,
			want:    cashShort(a, "Main", &savings, ptr("Savings"), day1, "50", eur),
			message: "Not enough cash: account Main at Erste would be EUR 50.00 short in portfolio Savings at the end of 2026-01-05. " +
				"Record a deposit by that day first.",
		},
		{
			name:    "another account's cash is its own",
			changes: []change{chg(b, &savings, eur, day1, "-50")},
			from:    day1,
			want:    cashShort(b, "Other", &savings, ptr("Savings"), day1, "50", eur),
			message: "Not enough cash: account Other at Erste would be EUR 50.00 short in portfolio Savings at the end of 2026-01-05. " +
				"Record a deposit by that day first.",
		},
		{
			name:    "another currency's cash is its own",
			changes: []change{chg(a, &savings, usd, day1, "-50")},
			from:    day1,
			want:    cashShort(a, "Main", &savings, ptr("Savings"), day1, "50", usd),
			message: "Not enough cash: account Main at Erste would be USD 50.00 short in portfolio Savings at the end of 2026-01-05. " +
				"Record a deposit by that day first.",
		},
		{
			name:    "the cash shortfall is exact",
			changes: []change{chg(a, &savings, eur, day1, "100"), chg(a, &savings, eur, day1, "-100.00000001")},
			from:    day1,
			want:    cashShort(a, "Main", &savings, ptr("Savings"), day1, "0.00000001", eur),
			message: "Not enough cash: account Main at Erste would be EUR 0.00000001 short in portfolio Savings at the end of 2026-01-05. " +
				"Record a deposit by that day first.",
		},
		{
			name: "the cash without a portfolio is a group of its own",
			changes: []change{
				chg(a, nil, eur, day1, "20"), chg(a, nil, eur, day1, "5"), chg(a, nil, eur, day1, "-25.01"),
			},
			from: day1,
			want: cashShort(a, "Main", nil, nil, day1, "0.01", eur),
			message: "Not enough cash: account Main at Erste would be EUR 0.01 short in its cash without a portfolio at the end of 2026-01-05. " +
				"Record a deposit by that day first.",
		},

		// The cash guard looks at the end of every day from the entry on.
		{
			name: "the end of the entry's day is short",
			changes: []change{
				chg(a, nil, eur, day2, "100"), chg(a, nil, eur, day3, "-150"), chg(a, nil, eur, "2026-01-20", "100"),
			},
			from: day3,
			want: cashShort(a, "Main", nil, nil, day3, "50", eur),
			message: "Not enough cash: account Main at Erste would be EUR 50.00 short in its cash without a portfolio at the end of 2026-01-15. " +
				"Record a deposit by that day first.",
		},
		{
			name:    "the day before anything was deposited is short",
			changes: []change{chg(a, nil, eur, day1, "-150")},
			from:    day1,
			want:    cashShort(a, "Main", nil, nil, day1, "150", eur),
			message: "Not enough cash: account Main at Erste would be EUR 150.00 short in its cash without a portfolio at the end of 2026-01-05. " +
				"Record a deposit by that day first.",
		},
		{
			name: "the later day the write leaves short is the one named",
			changes: []change{
				chg(a, nil, eur, "2026-01-10", "100"), chg(a, nil, eur, "2026-01-20", "100"),
				chg(a, nil, eur, "2026-01-25", "-150"), chg(a, nil, eur, "2026-01-12", "-60"),
			},
			from: "2026-01-12",
			want: cashShort(a, "Main", nil, nil, "2026-01-25", "10", eur),
			message: "Not enough cash: account Main at Erste would be EUR 10.00 short in its cash without a portfolio at the end of 2026-01-25. " +
				"Record a deposit by that day first.",
		},
		{
			name: "a deposit then a withdrawal on one day leave the day at zero",
			changes: []change{
				chg(a, nil, usd, "2026-02-01", "100"), chg(a, nil, usd, "2026-02-01", "-100"),
			},
			from: "2026-02-01",
		},
		{
			name: "a withdrawal then a deposit on one day leave the day at zero",
			changes: []change{
				chg(a, nil, "GBP", "2026-03-02", "-100"), chg(a, nil, "GBP", "2026-03-02", "100"),
			},
			from: "2026-03-02",
		},
		{
			name: "the days before from count towards the total",
			changes: []change{
				chg(a, nil, eur, "2026-01-10", "100"), chg(a, nil, eur, "2026-01-12", "-60"),
			},
			from: "2026-01-12",
		},

		// The quantity guard sums per position, at the end of every day.
		{
			name:     "a sale is short of the units another portfolio holds",
			changes:  []change{chg(a, nil, asml.String(), day1, "-10")},
			from:     day1,
			quantity: true,
			want:     unitsShort(a, "Main", nil, nil, day1, "10", asml, "ASML (ASML Holding)"),
			message: "Not enough units: account Main at Erste would be 10 units of ASML (ASML Holding) short in its position without a portfolio " +
				"at the end of 2026-01-05. Record a buy by that day first.",
		},
		{
			name:     "a sale is short in the portfolio it left",
			changes:  []change{chg(a, &fun, asml.String(), day1, "-1")},
			from:     day1,
			quantity: true,
			want:     unitsShort(a, "Main", &fun, ptr("Fun"), day1, "1", asml, "ASML (ASML Holding)"),
			message: "Not enough units: account Main at Erste would be 1 unit of ASML (ASML Holding) short in portfolio Fun at the end of " +
				"2026-01-05. Record a buy by that day first.",
		},
		{
			name:     "another account's position is its own",
			changes:  []change{chg(b, &savings, asml.String(), day1, "-4")},
			from:     day1,
			quantity: true,
			want:     unitsShort(b, "Other", &savings, ptr("Savings"), day1, "4", asml, "ASML (ASML Holding)"),
			message: "Not enough units: account Other at Erste would be 4 units of ASML (ASML Holding) short in portfolio Savings at the end of " +
				"2026-01-05. Record a buy by that day first.",
		},
		{
			name:     "another instrument's position is its own",
			changes:  []change{chg(a, &savings, besi.String(), day1, "-4")},
			from:     day1,
			quantity: true,
			want:     unitsShort(a, "Main", &savings, ptr("Savings"), day1, "4", besi, "BESI (BE Semiconductor)"),
			message: "Not enough units: account Main at Erste would be 4 units of BESI (BE Semiconductor) short in portfolio Savings at the end of " +
				"2026-01-05. Record a buy by that day first.",
		},
		{
			name: "units are exact to the last decimal",
			changes: []change{
				chg(a, &savings, asml.String(), day1, "10"), chg(a, &savings, asml.String(), day1, "-10.00000001"),
			},
			from:     day1,
			quantity: true,
			want:     unitsShort(a, "Main", &savings, ptr("Savings"), day1, "0.00000001", asml, "ASML (ASML Holding)"),
			message: "Not enough units: account Main at Erste would be 0.00000001 units of ASML (ASML Holding) short in portfolio Savings at the end " +
				"of 2026-01-05. Record a buy by that day first.",
		},
		{
			name: "a sale's settlement does not matter",
			changes: []change{
				chg(a, &savings, asml.String(), day1, "10"), chg(a, &savings, asml.String(), day1, "-11"),
			},
			from:     day1,
			quantity: true,
			want:     unitsShort(a, "Main", &savings, ptr("Savings"), day1, "1", asml, "ASML (ASML Holding)"),
			message: "Not enough units: account Main at Erste would be 1 unit of ASML (ASML Holding) short in portfolio Savings at the end of " +
				"2026-01-05. Record a buy by that day first.",
		},
		{
			name: "the position without a portfolio is its own",
			changes: []change{
				chg(a, nil, asml.String(), day1, "2"), chg(a, nil, asml.String(), day1, "-2.5"),
			},
			from:     day1,
			quantity: true,
			want:     unitsShort(a, "Main", nil, nil, day1, "0.5", asml, "ASML (ASML Holding)"),
			message: "Not enough units: account Main at Erste would be 0.5 units of ASML (ASML Holding) short in its position without a portfolio " +
				"at the end of 2026-01-05. Record a buy by that day first.",
		},
		{
			name: "a back-dated sale is short on a later day",
			changes: []change{
				chg(a, nil, besi.String(), "2026-02-10", "10"), chg(a, nil, besi.String(), "2026-02-20", "-5"),
				chg(a, nil, besi.String(), "2026-02-15", "-6"),
			},
			from:     "2026-02-15",
			quantity: true,
			want:     unitsShort(a, "Main", nil, nil, "2026-02-20", "1", besi, "BESI (BE Semiconductor)"),
			message: "Not enough units: account Main at Erste would be 1 unit of BESI (BE Semiconductor) short in its position without a portfolio " +
				"at the end of 2026-02-20. Record a buy by that day first.",
		},
		{
			name:     "a sale before anything was bought is short on its own day",
			changes:  []change{chg(a, nil, besi.String(), "2026-02-05", "-3")},
			from:     "2026-02-05",
			quantity: true,
			want:     unitsShort(a, "Main", nil, nil, "2026-02-05", "3", besi, "BESI (BE Semiconductor)"),
			message: "Not enough units: account Main at Erste would be 3 units of BESI (BE Semiconductor) short in its position without a portfolio " +
				"at the end of 2026-02-05. Record a buy by that day first.",
		},
		{
			name: "rows of one day count at its end, whatever the order",
			changes: []change{
				chg(a, &fun, besi.String(), "2026-03-01", "5"), chg(a, &fun, besi.String(), "2026-03-02", "-5"),
				chg(a, &fun, besi.String(), "2026-03-02", "5"), chg(a, &fun, besi.String(), "2026-03-01", "-5"),
			},
			from:     "2026-03-01",
			quantity: true,
		},
		{
			name: "a sale of exactly what is held is not short",
			changes: []change{
				chg(a, nil, asml.String(), day1, "10"), chg(a, nil, asml.String(), day1, "-10"),
			},
			from:     day1,
			quantity: true,
		},
		{
			name: "a sale of one decimal more than is held is short",
			changes: []change{
				chg(a, nil, asml.String(), day1, "10"), chg(a, nil, asml.String(), day1, "-10"),
				chg(a, nil, asml.String(), day1, "-0.00000001"),
			},
			from:     day1,
			quantity: true,
			want:     unitsShort(a, "Main", nil, nil, day1, "0.00000001", asml, "ASML (ASML Holding)"),
			message: "Not enough units: account Main at Erste would be 0.00000001 units of ASML (ASML Holding) short in its position without a " +
				"portfolio at the end of 2026-01-05. Record a buy by that day first.",
		},

		// The two guards together: the cash one first, then the units one.
		{
			name:    "a buy paid from cash is short of cash",
			changes: []change{chg(a, nil, eur, day1, "100"), chg(a, nil, eur, day1, "-100.01")},
			from:    day1,
			want:    cashShort(a, "Main", nil, nil, day1, "0.01", eur),
			message: "Not enough cash: account Main at Erste would be EUR 0.01 short in its cash without a portfolio at the end of 2026-01-05. " +
				"Record a deposit by that day first.",
		},
		{
			name:     "a buy paid from cash is not short of units",
			changes:  []change{chg(a, nil, asml.String(), day1, "1")},
			from:     day1,
			quantity: true,
		},
		{
			name: "a sale a withdrawal depends on leaves the cash short when it goes",
			changes: []change{
				chg(a, nil, eur, day1, "100"), chg(a, nil, eur, day1, "-100"), chg(a, nil, eur, "2026-01-07", "-150"),
			},
			from: "2026-01-07",
			want: cashShort(a, "Main", nil, nil, "2026-01-07", "150", eur),
			message: "Not enough cash: account Main at Erste would be EUR 150.00 short in its cash without a portfolio at the end of 2026-01-07. " +
				"Record a deposit by that day first.",
		},
		{
			name:     "a sale without units is short of units though there is cash for it",
			changes:  []change{chg(a, nil, asml.String(), day1, "-1")},
			from:     day1,
			quantity: true,
			want:     unitsShort(a, "Main", nil, nil, day1, "1", asml, "ASML (ASML Holding)"),
			message: "Not enough units: account Main at Erste would be 1 unit of ASML (ASML Holding) short in its position without a portfolio at the " +
				"end of 2026-01-05. Record a buy by that day first.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := shortfallOf(tt.changes, tt.from, tt.quantity)
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == nil {
				if got != nil {
					t.Fatalf("shortfallOf = %+v, want none", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("shortfallOf = nil, want %s", tt.message)
			}
			// The place's names and the instrument's are the read's, not this rule's.
			got.Account, got.Brokerage, got.Portfolio, got.Instrument = tt.want.Account, tt.want.Brokerage, tt.want.Portfolio, tt.want.Instrument
			if !sameShortfall(got, tt.want) {
				t.Errorf("shortfallOf = %+v, want %+v", got, tt.want)
			}
			if got.Error() != tt.message {
				t.Errorf("message %q, want %q", got.Error(), tt.message)
			}
		})
	}
}
