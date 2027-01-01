package sdk_test

import (
	"testing"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk"
)

// RoundCash rounds to the currency's minor unit, half away from zero, and refuses a currency Grodt does not support.
func TestRoundCash(t *testing.T) {
	for _, c := range []struct {
		amount   string
		currency string
		want     string
		ok       bool
	}{
		{"1.005", "EUR", "1.01", true},
		{"1688.6", "HUF", "1689", true},
		{"100.4", "JPY", "100", true},
		{"1.5", "BTC", "", false},
	} {
		got, ok := sdk.RoundCash(decimal.RequireFromString(c.amount), c.currency)
		if ok != c.ok {
			t.Errorf("RoundCash(%s, %s) ok = %v, want %v", c.amount, c.currency, ok, c.ok)
			continue
		}
		if ok && !got.Equal(decimal.RequireFromString(c.want)) {
			t.Errorf("RoundCash(%s, %s) = %s, want %s", c.amount, c.currency, got, c.want)
		}
	}
}

// MoneyValue rounds its amount to the currency's minor unit, or to 8 decimals in a currency Grodt does not support.
func TestMoneyValueRounds(t *testing.T) {
	for _, c := range []struct {
		amount   string
		currency string
		want     string
	}{
		{"1234.565", "EUR", "1234.57"},
		{"-1234.565", "EUR", "-1234.57"},
		{"1500000.123456789012", "HUF", "1500000"},
		{"0.5", "HUF", "1"},
		{"-0.5", "HUF", "-1"},
		{"12.5", "JPY", "13"},
		{"1.5", "EUR", "1.5"},
		{"0", "EUR", "0"},
		{"1.123456785", "BTC", "1.12345679"},
		{"2", "BTC", "2"},
	} {
		v := sdk.MoneyValue(decimal.RequireFromString(c.amount), c.currency)
		if !v.Amount.Equal(decimal.RequireFromString(c.want)) {
			t.Errorf("MoneyValue(%s, %s) amount = %s, want %s", c.amount, c.currency, v.Amount, c.want)
		}
		if *v.Currency != c.currency {
			t.Errorf("MoneyValue(%s, %s) currency = %s", c.amount, c.currency, *v.Currency)
		}
	}
}
