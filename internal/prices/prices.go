package prices

import (
	"context"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/prices/q"
	"github.com/grodt-app/grodt/sdk/wire"
)

// checkQuotes checks the quotes a provider answered when asked from the day from ("" for all), at now: each date is a
// day as YYYY-MM-DD, once, no later than tomorrow (a market ahead of UTC), each price has at most 20 digits before the
// decimal point and is positive; prices are rounded to 8 decimals. Days before from are dropped, so that a provider
// that answers more never replaces the price another delivered. It returns the dates, and the prices rounded to 8
// decimals.
func checkQuotes(quotes []wire.Quote, from string, now time.Time) (dates []string, prices []decimal.Decimal, err error) {
	latest := now.UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	seen := map[string]bool{}
	for _, q := range quotes {
		if !api.IsDate(q.Date) || q.Date > latest {
			return nil, nil, fmt.Errorf("%q is not a day up to tomorrow", q.Date)
		}
		if seen[q.Date] {
			return nil, nil, fmt.Errorf("it sent %s twice", q.Date)
		}
		seen[q.Date] = true
		if q.Price.NumDigits()+int(q.Price.Exponent()) > 20 {
			return nil, nil, fmt.Errorf("the price on %s has more than 20 digits before the decimal point", q.Date)
		}
		price := q.Price.Round(8)
		if !price.IsPositive() {
			return nil, nil, fmt.Errorf("the price on %s is %s, not a price", q.Date, q.Price)
		}
		if q.Date >= from {
			dates = append(dates, q.Date)
			prices = append(prices, price)
		}
	}
	return dates, prices, nil
}

// Quotes returns the stored quotes of the instrument id, in currency, from from to to (YYYY-MM-DD, both included; ""
// for no bound), oldest first.
func Quotes(ctx context.Context, d *db.DB, id uuid.UUID, currency, from, to string) ([]api.Quote, error) {
	rows, err := q.New().Quotes(ctx, d, q.QuotesParams{InstrumentID: id, FromDate: from, ToDate: to})
	if err != nil {
		return nil, err
	}
	out := make([]api.Quote, 0, len(rows))
	for _, row := range rows {
		out = append(out, api.Quote{Date: row.Date, Price: api.Money{Amount: row.Price.Decimal, Currency: currency},
			ProviderID: row.ProviderID, FetchedAt: row.FetchedAt.Time})
	}
	return out, nil
}

// Freshness is how fresh an instrument's quotes are for its owner: its last quote date (nil without one), whether it
// needs a symbol, and whether the owner holds it.
type Freshness struct {
	Last        *string
	NeedsSymbol bool
	Held        bool
}

// Status returns the Freshness of each instrument owner's ledger names or owner added, by id.
func Status(ctx context.Context, d *db.DB, owner uuid.UUID) (map[uuid.UUID]Freshness, error) {
	// Which instruments owner sees, as package ledger decides it, and which of them they hold, as ledger.Held sums
	// their units without replaying the ledger.
	fresh, err := q.New().InstrumentFreshness(ctx, d, owner)
	if err != nil {
		return nil, err
	}
	held, err := ledger.Held(ctx, d, owner)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]Freshness{}
	for _, row := range fresh {
		f := Freshness{NeedsSymbol: row.NeedsSymbol, Held: held[row.ID].IsPositive()}
		// The date aggregate is "" without a quote, the day's text otherwise.
		if row.Latest != "" {
			day := row.Latest
			f.Last = &day
		}
		out[row.ID] = f
	}
	return out, nil
}

// Codes returns the held equities that need a symbol and the equities with a code a user set, by
// symbol, exchange and currency, each with its codes.
func Codes(ctx context.Context, d *db.DB) ([]api.InstrumentCodes, error) {
	rows, _ := d.Query(ctx, `
		SELECT i.id, i.symbol, i.exchange, i.currency, i.name, coalesce(p.needs_symbol AND `+held+`, false),
			coalesce((SELECT json_group_array(c.provider_id || ' ' || c.code ORDER BY c.provider_id) FROM provider_codes c WHERE c.instrument_id = i.id), '[]')
		FROM instruments i LEFT JOIN instrument_prices p ON p.instrument_id = i.id
		WHERE i.kind = 'equity' AND (p.needs_symbol AND `+held+` OR EXISTS (SELECT 1 FROM provider_codes c WHERE c.instrument_id = i.id))
		ORDER BY i.symbol, i.exchange, i.currency`)
	return db.CollectRows(rows, func(row db.CollectableRow) (c api.InstrumentCodes, err error) {
		var codes []string
		if err = row.Scan(&c.InstrumentID, &c.Symbol, &c.Exchange, &c.Currency, &c.Name, &c.NeedsSymbol, &codes); err != nil {
			return c, err
		}
		c.Codes = []api.ProviderCode{}
		for _, pc := range codes {
			provider, code, _ := strings.Cut(pc, " ") // a provider id has no space
			c.Codes = append(c.Codes, api.ProviderCode{ProviderID: provider, Code: code})
		}
		return c, nil
	})
}

// SetCode sets the code of the provider for the instrument id, or removes it when code is "", and makes the
// instrument due in the next run of the prices job, NewOnly runs included.
func SetCode(ctx context.Context, d *db.DB, id uuid.UUID, provider, code string) error {
	return db.BeginFunc(ctx, d, func(tx *db.Tx) error {
		var err error
		if code == "" {
			err = q.New().DeleteCode(ctx, tx, q.DeleteCodeParams{InstrumentID: id, ProviderID: provider})
		} else {
			err = q.New().SetCode(ctx, tx, q.SetCodeParams{InstrumentID: id, ProviderID: provider, Code: code})
		}
		if err != nil {
			return err
		}
		return q.New().CheckInstrument(ctx, tx, id)
	})
}
