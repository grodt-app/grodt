package prices

import (
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk/wire"
)

func TestCheckQuotes(t *testing.T) {
	now := time.Date(2026, 11, 20, 23, 0, 0, 0, time.UTC)
	q := func(date, price string) wire.Quote {
		return wire.Quote{Date: date, Price: decimal.RequireFromString(price)}
	}
	for _, c := range []struct {
		name, from string
		quotes     []wire.Quote
		want       string // "date=price ..." or "error"
	}{
		{"all, rounded to 8 decimals", "", []wire.Quote{q("2026-11-19", "10.123456789"), q("2026-11-20", "11")}, "2026-11-19=10.12345679 2026-11-20=11"},
		{"days before from are dropped", "2026-11-20", []wire.Quote{q("2026-11-19", "10"), q("2026-11-20", "11")}, "2026-11-20=11"},
		{"tomorrow is a day ahead of UTC", "", []wire.Quote{q("2026-11-21", "1")}, "2026-11-21=1"},
		{"the day after is not", "", []wire.Quote{q("2026-11-22", "1")}, "error"},
		{"not a day", "", []wire.Quote{q("2026-11-31", "1")}, "error"},
		{"not as YYYY-MM-DD", "", []wire.Quote{q("2026-11-2", "1")}, "error"},
		{"a day twice", "", []wire.Quote{q("2026-11-20", "1"), q("2026-11-20", "2")}, "error"},
		{"zero", "", []wire.Quote{q("2026-11-20", "0")}, "error"},
		{"rounds to zero", "", []wire.Quote{q("2026-11-20", "0.000000004")}, "error"},
		{"negative", "", []wire.Quote{q("2026-11-20", "-1")}, "error"},
		{"20 digits", "", []wire.Quote{q("2026-11-20", "99999999999999999999")}, "2026-11-20=99999999999999999999"},
		{"21 digits", "", []wire.Quote{q("2026-11-20", "100000000000000000000")}, "error"},
		{"21 digits in exponent form", "", []wire.Quote{q("2026-11-20", "1e20")}, "error"},
		{"21 digits before the point", "", []wire.Quote{q("2026-11-20", "100000000000000000000.5")}, "error"},
		{"20 digits and a fraction", "", []wire.Quote{q("2026-11-20", "99999999999999999999.123456789")}, "2026-11-20=99999999999999999999.12345679"},
		{"a small price", "", []wire.Quote{q("2026-11-20", "0.00000001")}, "2026-11-20=0.00000001"},
		{"none", "2026-11-21", nil, ""},
	} {
		dates, prices, err := checkQuotes(c.quotes, c.from, now)
		var got []string
		for i := range dates {
			got = append(got, dates[i]+"="+prices[i].String())
		}
		if err != nil {
			got = []string{"error"}
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v %v, want %s", c.name, got, err, c.want)
		}
	}
}
