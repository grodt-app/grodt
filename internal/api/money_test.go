package api

import (
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"
)

func TestMoneyIsSentWithTheMinorUnitAndEveryStoredDigit(t *testing.T) {
	for _, c := range []struct{ amount, currency, want string }{
		{"1234.5", "EUR", "1234.50"},
		{"1234.50", "EUR", "1234.50"},
		{"1234.500", "EUR", "1234.50"},
		{"1234", "EUR", "1234.00"},
		{"0.1", "EUR", "0.10"},
		{"0", "EUR", "0.00"},
		{"0.12345678", "EUR", "0.12345678"},
		{"12345678901234567890.12345678", "USD", "12345678901234567890.12345678"},
		{"1000", "HUF", "1000"},
		{"1000.00", "HUF", "1000"},
		{"1000.5", "HUF", "1000.5"},
		{"-12.3", "EUR", "-12.30"},
	} {
		b, err := json.Marshal(Money{Amount: decimal.RequireFromString(c.amount), Currency: c.currency})
		want := `{"amount":"` + c.want + `","currency":"` + c.currency + `"}`
		if err != nil || string(b) != want {
			t.Errorf("%s %s = %s, %v; want %s", c.amount, c.currency, b, err, want)
		}
	}
}

func TestAFigureIsRoundedToTheMinorUnitHalfAwayFromZero(t *testing.T) {
	for _, c := range []struct{ amount, currency, want string }{
		{"0.125", "EUR", "0.13"},
		{"0.124999", "EUR", "0.12"},
		{"-0.125", "EUR", "-0.13"},
		{"2.5", "HUF", "3"},
		{"-2.5", "HUF", "-3"},
		{"1999.49999999", "HUF", "1999"},
		{"0.30", "EUR", "0.30"},
		{"12345678901234567890.995", "USD", "12345678901234567891.00"},
		{"2.5", "XYZ", "3"}, // a currency the table does not know: whole units
	} {
		b, _ := json.Marshal(Money{Amount: decimal.RequireFromString(c.amount), Currency: c.currency}.Rounded())
		if want := `{"amount":"` + c.want + `","currency":"` + c.currency + `"}`; string(b) != want {
			t.Errorf("%s %s rounded = %s, want %s", c.amount, c.currency, b, want)
		}
	}
}
