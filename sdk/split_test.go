package sdk_test

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk"
)

func TestAsTraded(t *testing.T) {
	forward := []sdk.Split{
		{Date: "2021-07-20", New: decimal.NewFromInt(4), Old: decimal.NewFromInt(1)},
		{Date: "2024-06-10", New: decimal.NewFromInt(10), Old: decimal.NewFromInt(1)},
	}
	for _, c := range []struct {
		date, price, want string
	}{
		{"2021-07-19", "18.77975", "751.19"},
		{"2021-07-20", "18.612", "186.12"},
		{"2024-06-07", "120.888", "1208.88"},
		{"2024-06-10", "121.79", "121.79"},
	} {
		got := sdk.AsTraded([]sdk.Quote{{Date: c.date, Price: decimal.RequireFromString(c.price)}}, forward)
		if len(got) != 1 || got[0].Date != c.date || !got[0].Price.Equal(decimal.RequireFromString(c.want)) {
			t.Errorf("AsTraded(%s, %s) = %v, want %s", c.date, c.price, got, c.want)
		}
	}

	reverse := []sdk.Split{
		{Date: "2021-08-02", New: decimal.NewFromInt(1), Old: decimal.NewFromInt(8)},
		{Date: "2023-01-04", New: decimal.RequireFromString("1281"), Old: decimal.RequireFromString("1000")},
		{Date: "2024-04-02", New: decimal.RequireFromString("1253"), Old: decimal.RequireFromString("1000")},
	}
	got := sdk.AsTraded([]sdk.Quote{{Date: "2021-07-30", Price: decimal.RequireFromString("64.5445")}}, reverse)
	if len(got) != 1 || got[0].Price.Round(2).String() != "12.95" {
		t.Errorf("the reverse split price = %v, want 12.95 rounded to 2 decimals", got)
	}

	quotes := []sdk.Quote{
		{Date: "2024-06-10", Price: decimal.RequireFromString("12.340")},
		{Date: "2025-01-02", Price: decimal.RequireFromString("5.500")},
	}
	for _, c := range []struct {
		name   string
		splits []sdk.Split
	}{
		{"no splits", nil},
		{"an empty list of splits", []sdk.Split{}},
		{"splits before the quotes", forward},
		{"splits after the quotes not positive", []sdk.Split{
			{Date: "2025-06-10", New: decimal.Zero, Old: decimal.NewFromInt(2)},
			{Date: "2025-06-10", New: decimal.NewFromInt(2), Old: decimal.Zero},
			{Date: "2025-06-10", New: decimal.NewFromInt(-2), Old: decimal.NewFromInt(1)},
			{Date: "2025-06-10", New: decimal.NewFromInt(2), Old: decimal.NewFromInt(-1)},
		}},
	} {
		got := sdk.AsTraded(quotes, c.splits)
		if len(got) != len(quotes) {
			t.Fatalf("%s: AsTraded returned %d quotes, want %d", c.name, len(got), len(quotes))
		}
		for i := range quotes {
			if got[i].Date != quotes[i].Date || got[i].Price.String() != quotes[i].Price.String() ||
				got[i].Price.Exponent() != quotes[i].Price.Exponent() || !got[i].Price.Equal(quotes[i].Price) {
				t.Errorf("%s: quote %d = %v, want unchanged %v bit for bit", c.name, i, got[i], quotes[i])
			}
		}
	}

	original := []string{"18.77975", "120.888"}
	quotes = []sdk.Quote{
		{Date: "2021-07-19", Price: decimal.RequireFromString(original[0])},
		{Date: "2024-06-07", Price: decimal.RequireFromString(original[1])},
	}
	_ = sdk.AsTraded(quotes, forward)
	for i := range quotes {
		if quotes[i].Price.String() != original[i] {
			t.Errorf("AsTraded changed its input quote %d to %s, want %s", i, quotes[i].Price, original[i])
		}
	}
}

func TestSplitFactor(t *testing.T) {
	for _, c := range []struct {
		factor, wantNew, wantOld string
	}{
		{"10.0000", "10", "1"},
		{"0.3333", "1", "3"},
		{"0.1250", "1", "8"},
		{"1.5000", "3", "2"},
		{"1.3333", "4", "3"},
		{"0.7895", "15", "19"},
		{"1.1", "11", "10"},
		{"1.0460", "1.046", "1"},
		{"50", "50", "1"},
		{"1", "1", "1"},
		{"0", "0", "0"},
	} {
		newUnits, oldUnits := sdk.SplitFactor(decimal.RequireFromString(c.factor))
		if newUnits.String() != c.wantNew || oldUnits.String() != c.wantOld {
			t.Errorf("SplitFactor(%s) = %s, %s; want %s, %s", c.factor, newUnits, oldUnits, c.wantNew, c.wantOld)
		}
	}
}
