// Package fx is the core's exchange rates: ECB reference rates, fetched by the fx job from Frankfurter and stored
// per currency and day against EUR, and the rate of a pair on a date. It is the only writer of fx_rates and
// fx_currencies.
package fx

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/fx/q"
)

// Rate is a stored rate: how many units of its currency one euro was worth on Date (YYYY-MM-DD).
type Rate struct {
	Date string
	Rate decimal.Decimal
}

// Rates are stored rates by currency, each ascending by date. EUR has none: it is always 1.
type Rates map[string][]Rate

// maxAge is how old a rate may be for a date: a rate within ten days before it.
const maxAge = 10 * 24 * time.Hour

// Missing is the answer when no rate within ten days before Date exists for the pair From/To.
type Missing struct{ From, To, Date string }

func (m Missing) Error() string {
	return fmt.Sprintf("No %s/%s rate within ten days before %s.", m.From, m.To, m.Date)
}

// AddOnce appends m to list unless list already names the same pair, so that the missing rates of a figure name each
// pair once, the first met.
func AddOnce(list []Missing, m Missing) []Missing {
	for _, have := range list {
		if have.From == m.From && have.To == m.To {
			return list
		}
	}
	return append(list, m)
}

// Rate returns how many units of to one unit of from is worth on date (YYYY-MM-DD), through EUR, and the date of the
// older of the two rates used (date itself for EUR/EUR). Each leg is the latest stored rate on or before date, at most
// ten days old; otherwise the answer is Missing. A cross rate is rounded to 16 decimals, as a quotient of two rates has
// no exact decimal.
func (r Rates) Rate(from, to, date string) (decimal.Decimal, string, error) {
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return decimal.Decimal{}, "", err
	}
	leg := func(c string) (decimal.Decimal, string, bool) {
		if c == "EUR" {
			return decimal.NewFromInt(1), date, true
		}
		s := r[c]
		i := sort.Search(len(s), func(i int) bool { return s[i].Date > date }) - 1
		if i < 0 {
			return decimal.Decimal{}, "", false
		}
		at, err := time.Parse(time.DateOnly, s[i].Date)
		if err != nil || day.Sub(at) > maxAge {
			return decimal.Decimal{}, "", false
		}
		return s[i].Rate, s[i].Date, true
	}
	f, fDate, ok1 := leg(from)
	t, tDate, ok2 := leg(to)
	if !ok1 || !ok2 {
		return decimal.Decimal{}, "", Missing{from, to, date}
	}
	return t.DivRound(f, 16), min(fDate, tDate), nil
}

// Load returns the stored rates of currencies, each ascending by date; EUR, and a currency without rates, have none.
// figures.Memo holds them, keyed by fxRev.
func Load(ctx context.Context, d *db.DB, currencies []string) (Rates, error) {
	r := Rates{}
	rows, err := q.New().LoadRates(ctx, d, currencies)
	if err != nil {
		return r, err
	}
	for _, row := range rows {
		r[row.Currency] = append(r[row.Currency], Rate{Date: row.Date, Rate: row.Rate.Decimal})
	}
	return r, nil
}

// Latest returns the latest date (YYYY-MM-DD) with a stored rate, or nil when none is stored.
func Latest(ctx context.Context, d *db.DB) (*string, error) {
	// The date aggregate is "" when no rate is stored, the day's text otherwise.
	day, err := q.New().LatestDate(ctx, d)
	if err != nil {
		return nil, err
	}
	if day == "" {
		return nil, nil
	}
	return &day, nil
}
