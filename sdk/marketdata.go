package sdk

import (
	"errors"
	"time"

	"github.com/grodt-app/grodt/sdk/wire"
)

// Candidate is a listing a market-data provider found: an equity as its exchange lists it (Symbol, its ticker such
// as "VWCE"; Exchange, the exchange's MIC code such as "XETR"; Currency, the code of the currency it trades in, in its
// main unit, so GBP and not GBp; Name), and Code, the provider's own name for it, such as "VWCE.DE". The core
// identifies the equity by ticker, exchange and currency, never by Code.
type Candidate struct {
	Symbol   string `json:"symbol"`
	Exchange string `json:"exchange"`
	Currency string `json:"currency"`
	Name     string `json:"name"`
	Code     string `json:"code"`
}

// Instrument is an equity as the core identifies it, which a market-data provider turns into its own code.
type Instrument struct {
	Symbol   string `json:"symbol"`
	Exchange string `json:"exchange"`
	Currency string `json:"currency"`
	Name     string `json:"name"`
}

// MarketData is what a market-data provider does: the protocol of each provider a manifest declares. Its
// calls are for no owner, as a plugin that declares market-data providers serves the whole installation. A provider
// takes from its own limits (Call.Limit) before each request to an outside service; the core does not count for it.
type MarketData struct {
	// Search returns the listings that query, as a user typed it, finds by ticker or name: none is an empty list. An
	// error, such as a limit reached, makes the core ask the next provider.
	Search func(c *Call, query string) ([]Candidate, error)
	// Code returns the provider's code for the equity i, or ok false when the provider cannot serve it.
	Code func(c *Call, i Instrument) (code string, ok bool, err error)
	// History returns the daily prices of the instrument the provider calls code, from the day from (YYYY-MM-DD) on,
	// or all it has when from is "", oldest first or in any order, each in the instrument's currency and main unit (a
	// listing quoted in pence is divided by 100 into pounds). The core's prices job calls it after the markets close,
	// for one instrument per call. When a limit is reached, or the outside service throttles, return Throttled: the
	// job waits and asks again for the same instrument. Any other error makes the core ask the next provider. New
	// providers use Prices; prices without splits reported still work, but the core then cannot count a split by
	// itself.
	History func(c *Call, code, from string) ([]Quote, error)
	// Prices returns the daily prices of the instrument the provider calls code, from the day from (YYYY-MM-DD) on,
	// or all it has when from is "", and the splits it knows from that day on: each price in the instrument's currency
	// and main unit, oldest first or in any order (as History returns its quotes). Every price is the close as traded
	// that day, never adjusted for later splits; a service that adjusts its past prices for later splits has to be
	// converted back, with AsTraded. Splits are the splits from the day asked on, each once. When set, Prices is
	// called instead of History: a successful answer always carries splits (an empty list when there are none), and a
	// Throttled error is handled as from History, its answer having RetryAt and Reason and no splits key. So nil
	// splits mean the provider does not report splits only when RetryAt is not set. New providers use Prices.
	Prices func(c *Call, code, from string) (PriceHistory, error)
}

// PriceHistory is what MarketData.Prices answers: the daily prices, and the splits from the day asked on, each once.
type PriceHistory struct {
	Quotes []Quote
	Splits []Split
}

// Quote is the price of one unit of an instrument on one day (Date, YYYY-MM-DD), in its currency and main unit: the
// close as traded that day, never adjusted for later splits. Price is exact: build it with decimal.NewFromString from
// the text a service sent, never from a float.
type Quote = wire.Quote

// Split is one stock split: from the start of Date (YYYY-MM-DD, the first day it trades at the new price), each Old
// units are New units (10:1 is New 10, Old 1).
type Split = wire.Split

// throttled is the error Throttled returns.
type throttled struct {
	retryAt time.Time
	reason  string
}

func (t *throttled) Error() string {
	return t.reason + " (until " + t.retryAt.Format(time.RFC3339) + ")"
}

// Throttled is the error History returns when a limit is reached (Limit.Take was refused) or the outside service
// answered that it is throttling: the core's prices job waits until retryAt, showing reason, and does not move on to
// the next instrument or provider.
func Throttled(retryAt time.Time, reason string) error { return &throttled{retryAt, reason} }

// MarketData registers m as the market-data provider id, which the manifest must declare under marketDataProviders.
func (p *Plugin) MarketData(id string, m MarketData) {
	p.handlers["market-data/"+id+"/search"] = handle(func(c *Call, query string) (any, error) {
		found, err := m.Search(c, query)
		if found == nil {
			found = []Candidate{}
		}
		return found, err
	})
	// Answered with the code, or null for "cannot serve".
	p.handlers["market-data/"+id+"/code"] = handle(func(c *Call, i Instrument) (any, error) {
		code, ok, err := m.Code(c, i)
		if err != nil || !ok {
			return nil, err
		}
		return code, nil
	})
	p.handlers["market-data/"+id+"/history"] = handle(func(c *Call, req wire.HistoryRequest) (any, error) {
		if m.Prices != nil {
			h, err := m.Prices(c, req.Code, req.From)
			if t := (*throttled)(nil); errors.As(err, &t) {
				return wire.History{Quotes: []Quote{}, RetryAt: &t.retryAt, Reason: t.reason}, nil
			} else if err != nil {
				return nil, err
			}
			quotes := h.Quotes
			if quotes == nil {
				quotes = []Quote{}
			}
			splits := h.Splits
			if len(splits) == 0 {
				splits = []Split{}
			}
			return wire.History{Quotes: quotes, Splits: &splits}, nil
		}
		quotes, err := m.History(c, req.Code, req.From)
		if t := (*throttled)(nil); errors.As(err, &t) {
			return wire.History{Quotes: []Quote{}, RetryAt: &t.retryAt, Reason: t.reason}, nil
		} else if err != nil {
			return nil, err
		}
		if quotes == nil {
			quotes = []Quote{}
		}
		return wire.History{Quotes: quotes}, nil
	})
}
