package splits

import (
	"testing"
	"uuid"

	"github.com/shopspring/decimal"
)

func ptrDec(s string) *decimal.Decimal {
	d := dec(s)
	return &d
}

func quoteDefault(date string) (decimal.Decimal, bool) {
	switch {
	case date == "2024-05-10":
		return dec("1208.88"), true
	case date >= "2024-06-10":
		return dec("121"), true
	}
	return decimal.Zero, false
}

func assertStanding(t *testing.T, d Decision, s Split, want Standing) {
	t.Helper()
	if got := d.Standing[s.ID]; got != want {
		t.Errorf("the standing of the split on %s is %q, want %q", s.Date, got, want)
	}
}

func assertTrades(t *testing.T, got []Trade, want ...Trade) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("Adjusted = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Adjusted[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func assertAdded(t *testing.T, got []uuid.UUID, want ...uuid.UUID) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("Added = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Added[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestDecide(t *testing.T) {
	t.Parallel()
	account, portfolio := uuid.NewV7(), uuid.NewV7()
	split10 := appliedSplit("2024-06-10", 10, 1)
	row := func(date, change, price string) Row {
		return Row{ID: uuid.NewV7(), Account: account, Portfolio: portfolio, Date: date,
			Change: dec(change), Price: ptrDec(price)}
	}

	t.Run("a row at the quote before the split counts", func(t *testing.T) {
		buy := row("2024-05-10", "10", "1200")
		d := Decide([]Split{split10}, []Row{buy}, quoteDefault, nil)
		assertStanding(t, d, split10, Counts)
		assertTrades(t, d.Adjusted)
		assertAdded(t, d.Added)
		if d.Short != nil {
			t.Errorf("Short = %+v, want nil", d.Short)
		}
	})

	t.Run("a row at the post-split price is adjusted", func(t *testing.T) {
		buy := row("2024-05-10", "100", "120.89")
		d := Decide([]Split{split10}, []Row{buy}, quoteDefault, nil)
		assertStanding(t, d, split10, Adjusted)
		assertTrades(t, d.Adjusted, Trade{Row: buy.ID, New: 10, Old: 1})
		if d.Short != nil {
			t.Errorf("Short = %+v, want nil", d.Short)
		}
	})

	t.Run("both rows count and the adjusted row is still listed", func(t *testing.T) {
		first := row("2024-05-10", "10", "1200")
		second := row("2024-05-10", "100", "120.89")
		d := Decide([]Split{split10}, []Row{first, second}, quoteDefault, nil)
		assertStanding(t, d, split10, Counts)
		assertTrades(t, d.Adjusted, Trade{Row: second.ID, New: 10, Old: 1})
	})

	t.Run("a kept split counts but still lists its adjusted row", func(t *testing.T) {
		buy := row("2024-05-10", "100", "120.89")
		d := Decide([]Split{split10}, []Row{buy}, quoteDefault, map[uuid.UUID]bool{split10.ID: true})
		assertStanding(t, d, split10, Counts)
		assertTrades(t, d.Adjusted, Trade{Row: buy.ID, New: 10, Old: 1})
	})

	t.Run("a kept split that leaves a position short still counts and reports the shortfall", func(t *testing.T) {
		reverse := appliedSplit("2024-06-10", 1, 8)
		bought := row("2024-05-10", "10", "960")
		sold := row("2024-07-03", "-10", "960")
		quote := func(date string) (decimal.Decimal, bool) {
			if date == "2024-05-10" {
				return dec("120"), true
			}
			return decimal.Zero, false
		}
		d := Decide([]Split{reverse}, []Row{bought, sold}, quote, map[uuid.UUID]bool{reverse.ID: true})
		assertStanding(t, d, reverse, Counts)
		if d.Short == nil {
			t.Fatal("Short = nil, want the 8.75 units short on 2024-07-03")
		}
		if d.Short.Date != "2024-07-03" || !d.Short.Quantity.Equal(dec("8.75")) {
			t.Errorf("Short = %+v, want 8.75 units short on 2024-07-03", d.Short)
		}
	})

	t.Run("no quote known counts", func(t *testing.T) {
		buy := row("2024-05-10", "100", "120.89")
		d := Decide([]Split{split10}, []Row{buy}, func(string) (decimal.Decimal, bool) { return decimal.Zero, false }, nil)
		assertStanding(t, d, split10, Counts)
		assertTrades(t, d.Adjusted)
	})

	t.Run("a price at neither scale counts", func(t *testing.T) {
		buy := row("2024-05-10", "100", "600")
		d := Decide([]Split{split10}, []Row{buy}, quoteDefault, nil)
		assertStanding(t, d, split10, Counts)
		assertTrades(t, d.Adjusted)
	})

	t.Run("several splits multiply", func(t *testing.T) {
		s4 := appliedSplit("2021-07-20", 4, 1)
		s10 := appliedSplit("2021-07-21", 10, 1)
		quote := func(date string) (decimal.Decimal, bool) {
			if date == "2021-07-19" {
				return dec("751.19"), true
			}
			return decimal.Zero, false
		}
		both := Row{ID: uuid.NewV7(), Account: account, Portfolio: portfolio, Date: "2021-07-19",
			Change: dec("40"), Price: ptrDec("18.78")}
		d := Decide([]Split{s4, s10}, []Row{both}, quote, nil)
		assertStanding(t, d, s4, Adjusted)
		assertStanding(t, d, s10, Adjusted)
		assertTrades(t, d.Adjusted, Trade{Row: both.ID, New: 40, Old: 1})

		onlyFirst := Row{ID: uuid.NewV7(), Account: account, Portfolio: portfolio, Date: "2021-07-19",
			Change: dec("4"), Price: ptrDec("187.8")}
		d = Decide([]Split{s4, s10}, []Row{onlyFirst}, quote, nil)
		assertStanding(t, d, s4, Adjusted)
		assertStanding(t, d, s10, Counts)
		assertTrades(t, d.Adjusted, Trade{Row: onlyFirst.ID, New: 4, Old: 1})
	})

	t.Run("a ratio below 1.3 is not flagged", func(t *testing.T) {
		s54 := appliedSplit("2024-06-10", 5, 4)
		buy := row("2024-05-10", "80", "967.104")
		d := Decide([]Split{s54}, []Row{buy}, quoteDefault, nil)
		assertStanding(t, d, s54, Counts)
		assertTrades(t, d.Adjusted)

		s32 := appliedSplit("2024-06-10", 3, 2)
		buy = row("2024-05-10", "80", "805.92")
		d = Decide([]Split{s32}, []Row{buy}, quoteDefault, nil)
		assertStanding(t, d, s32, Adjusted)
		assertTrades(t, d.Adjusted, Trade{Row: buy.ID, New: 3, Old: 2})
	})

	t.Run("added shares", func(t *testing.T) {
		bought := row("2024-05-10", "10", "1200")
		added := row("2024-06-10", "90", "0")
		d := Decide([]Split{split10}, []Row{bought, added}, quoteDefault, nil)
		assertStanding(t, d, split10, Added)
		assertTrades(t, d.Adjusted)
		assertAdded(t, d.Added, added.ID)
		if d.Short != nil {
			t.Errorf("Short = %+v, want nil", d.Short)
		}

		late := row("2024-08-01", "90", "0")
		d = Decide([]Split{split10}, []Row{bought, late}, quoteDefault, nil)
		assertStanding(t, d, split10, Counts)
		assertAdded(t, d.Added)

		small := row("2024-06-10", "50", "0")
		d = Decide([]Split{split10}, []Row{bought, small}, quoteDefault, nil)
		assertStanding(t, d, split10, Counts)
		assertAdded(t, d.Added)
	})

	t.Run("added shares after a counting split", func(t *testing.T) {
		s4 := appliedSplit("2021-07-20", 4, 1)
		s10 := appliedSplit("2021-08-20", 10, 1)
		quote := func(date string) (decimal.Decimal, bool) {
			if date == "2021-07-19" {
				return dec("751.19"), true
			}
			return decimal.Zero, false
		}
		bought := Row{ID: uuid.NewV7(), Account: account, Portfolio: portfolio, Date: "2021-07-19",
			Change: dec("10"), Price: ptrDec("740")}
		added := Row{ID: uuid.NewV7(), Account: account, Portfolio: portfolio, Date: "2021-08-20",
			Change: dec("360"), Price: ptrDec("0")}
		splits := []Split{s4, s10}
		rows := []Row{bought, added}
		d := Decide(splits, rows, quote, nil)
		assertStanding(t, d, s4, Counts)
		assertStanding(t, d, s10, Added)
		assertAdded(t, d.Added, added.ID)
		if got, want := Total(splits, rows, d, ""), dec("400"); !got.Equal(want) {
			t.Errorf("Total = %s, want %s", got, want)
		}
	})

	t.Run("a reverse split recorded as a sale at zero is added", func(t *testing.T) {
		reverse := appliedSplit("2024-06-10", 1, 8)
		bought := row("2024-05-10", "80", "1200")
		sale := row("2024-06-10", "-70", "0")
		rows := []Row{bought, sale}
		d := Decide([]Split{reverse}, rows, quoteDefault, nil)
		assertStanding(t, d, reverse, Added)
		assertAdded(t, d.Added, sale.ID)
		if d.Short != nil {
			t.Errorf("Short = %+v, want nil", d.Short)
		}
		if got, want := Total([]Split{reverse}, rows, d, ""), dec("10"); !got.Equal(want) {
			t.Errorf("Total = %s, want %s", got, want)
		}
	})

	t.Run("a transfer does not vote", func(t *testing.T) {
		transferred := Row{ID: uuid.NewV7(), Account: account, Portfolio: portfolio, Date: "2024-05-10",
			Change: dec("10"), Price: ptrDec("120"), Transfer: true}
		d := Decide([]Split{split10}, []Row{transferred}, quoteDefault, nil)
		assertStanding(t, d, split10, Counts)
		assertTrades(t, d.Adjusted)
	})

	t.Run("transfers follow an adjusted split", func(t *testing.T) {
		other := uuid.NewV7()
		bought := row("2024-05-10", "100", "120.89")
		out := Row{ID: uuid.NewV7(), Account: account, Portfolio: portfolio, Date: "2024-05-10",
			Change: dec("-40"), Price: ptrDec("50"), Transfer: true}
		in := Row{ID: uuid.NewV7(), Account: other, Portfolio: portfolio, Date: "2024-05-10",
			Change: dec("40"), Price: ptrDec("50"), Transfer: true}
		d := Decide([]Split{split10}, []Row{bought, out, in}, quoteDefault, nil)
		assertStanding(t, d, split10, Adjusted)
		assertTrades(t, d.Adjusted,
			Trade{Row: bought.ID, New: 10, Old: 1},
			Trade{Row: out.ID, New: 10, Old: 1},
			Trade{Row: in.ID, New: 10, Old: 1})
	})

	t.Run("a reverse split conflicts when the sale would go short", func(t *testing.T) {
		reverse := appliedSplit("2024-06-10", 1, 8)
		bought := row("2024-05-10", "80", "1200")
		sold := row("2024-07-03", "-80", "121")
		d := Decide([]Split{reverse}, []Row{bought, sold}, quoteDefault, nil)
		assertStanding(t, d, reverse, Conflict)
		if d.Short != nil {
			t.Errorf("Short = %+v, want nil", d.Short)
		}

		sold = row("2024-07-03", "-10", "121")
		d = Decide([]Split{reverse}, []Row{bought, sold}, quoteDefault, nil)
		assertStanding(t, d, reverse, Counts)
		if d.Short != nil {
			t.Errorf("Short after the smaller sale = %+v, want nil", d.Short)
		}
	})

	t.Run("a split counts only so the position is not short", func(t *testing.T) {
		buy := row("2024-05-10", "100", "120.89")
		sold := row("2024-07-03", "-500", "121")
		d := Decide([]Split{split10}, []Row{buy, sold}, quoteDefault, nil)
		assertStanding(t, d, split10, Counts)
		assertTrades(t, d.Adjusted, Trade{Row: buy.ID, New: 10, Old: 1})
		if d.Short != nil {
			t.Errorf("Short = %+v, want nil", d.Short)
		}
	})
}

func appliedSplit(date string, new, old int64) Split {
	return Split{ID: uuid.NewV7(), InstrumentID: uuid.NewV7(), Date: date, New: new, Old: old,
		Source: UserSource, Status: Applied}
}

func TestCheckWrite(t *testing.T) {
	t.Parallel()
	account, portfolio := uuid.NewV7(), uuid.NewV7()
	row := func(date, change, price string) Row {
		return Row{ID: uuid.NewV7(), Account: account, Portfolio: portfolio, Date: date,
			Change: dec(change), Price: ptrDec(price)}
	}

	t.Run("a counted reverse split is never turned into Conflict", func(t *testing.T) {
		reverse := appliedSplit("2024-06-10", 1, 8)
		bought := row("2024-05-10", "80", "1200")
		sold := row("2024-07-03", "-20", "121")
		got := CheckWrite([]Split{reverse}, []Row{bought}, []Row{bought, sold}, quoteDefault, nil)
		if got == nil {
			t.Fatal("CheckWrite = nil, want a shortfall of 10")
		}
		if got.Account != account || got.Portfolio != portfolio || got.Date != "2024-07-03" || !got.Quantity.Equal(dec("10")) {
			t.Errorf("CheckWrite = %+v, want 10 short on 2024-07-03", got)
		}
	})

	t.Run("a counted forward split covers the sale", func(t *testing.T) {
		forward := appliedSplit("2024-06-10", 10, 1)
		bought := row("2024-05-10", "10", "1200")
		sold := row("2024-07-03", "-50", "121")
		if got := CheckWrite([]Split{forward}, []Row{bought}, []Row{bought, sold}, quoteDefault, nil); got != nil {
			t.Errorf("CheckWrite = %+v, want nil", got)
		}
	})

	t.Run("the after rows stray the same sale", func(t *testing.T) {
		forward := appliedSplit("2024-06-10", 10, 1)
		beforeBuy := row("2024-05-10", "100", "120.89")
		afterBuy := row("2024-05-10", "10", "1208.9")
		beforeSale := row("2024-07-03", "-50", "121")
		afterSale := row("2024-07-03", "-50", "121")
		got := CheckWrite([]Split{forward}, []Row{beforeBuy, beforeSale}, []Row{afterBuy, afterSale}, quoteDefault, nil)
		if got != nil {
			t.Errorf("CheckWrite = %+v, want nil", got)
		}
	})

	t.Run("overselling by one", func(t *testing.T) {
		bought := row("2024-05-10", "100", "1200")
		sold := row("2024-07-03", "-101", "121")
		got := CheckWrite(nil, []Row{bought}, []Row{bought, sold}, quoteDefault, nil)
		if got == nil {
			t.Fatal("CheckWrite = nil, want a shortfall of 1")
		}
		if got.Date != "2024-07-03" || !got.Quantity.Equal(dec("1")) {
			t.Errorf("CheckWrite = %+v, want 1 short on 2024-07-03", got)
		}
	})
}

func TestTotal(t *testing.T) {
	t.Parallel()
	account, portfolio, other := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	forward := appliedSplit("2024-06-10", 10, 1)
	rows := []Row{
		{ID: uuid.NewV7(), Account: account, Portfolio: portfolio, Date: "2024-01-02", Change: dec("10")},
		{ID: uuid.NewV7(), Account: account, Portfolio: portfolio, Date: "2024-07-03", Change: dec("-50")},
		{ID: uuid.NewV7(), Account: account, Portfolio: other, Date: "2024-01-02", Change: dec("5")},
	}
	for _, tt := range []struct {
		name     string
		standing Standing
		before   string
		want     string
	}{
		{"before the split", Counts, "2024-06-01", "15"},
		{"on the split's day", Counts, "2024-06-10", "15"},
		{"after the split", Counts, "2024-06-11", "150"},
		{"before the sale", Counts, "2024-07-03", "150"},
		{"all rows", Counts, "", "100"},
		{"a conflict does not multiply", Conflict, "", "-35"},
		{"an adjusted split does not multiply", Adjusted, "", "-35"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := Decision{Standing: map[uuid.UUID]Standing{forward.ID: tt.standing}}
			if got, want := Total([]Split{forward}, rows, d, tt.before), dec(tt.want); !got.Equal(want) {
				t.Errorf("Total(before %q) = %s, want %s", tt.before, got, want)
			}
		})
	}
}
