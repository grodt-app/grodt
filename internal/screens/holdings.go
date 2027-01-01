package screens

import (
	"slices"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/fx"
)

// HoldingsInput is what Holdings is built from: the holdings a scope's book valued, today, in currency.
type HoldingsInput struct {
	Valued   []figures.Valued
	AsOf     string
	Currency string
}

// Holdings answers the holdings that hold units today, valued: each with its own figures and the rates it
// lacked.
func Holdings(in HoldingsInput) api.Holdings {
	out := api.Holdings{AsOf: in.AsOf, Currency: in.Currency, Items: []api.Holding{}, Incomplete: []api.MissingRate{}}
	for _, v := range in.Valued {
		if !v.Quantity.IsPositive() {
			continue
		}
		h := holdingOf(v, in.Currency)
		out.Items = append(out.Items, h)
		for _, m := range h.Incomplete {
			if !slices.ContainsFunc(out.Incomplete, func(o api.MissingRate) bool { return o.From == m.From && o.To == m.To }) {
				out.Incomplete = append(out.Incomplete, m)
			}
		}
	}
	return out
}

// HoldingDetailInput is what HoldingDetail is built from: one holding valued in currency, today.
type HoldingDetailInput struct {
	Valued   figures.Valued
	AsOf     string
	Currency string
}

// HoldingDetail answers one holding, with its open lots.
func HoldingDetail(in HoldingDetailInput) api.HoldingDetail {
	v := in.Valued
	out := api.HoldingDetail{AsOf: in.AsOf, Currency: in.Currency, Holding: holdingOf(v, in.Currency), Lots: []api.Lot{}}
	for _, lot := range v.Holding.Lots() {
		out.Lots = append(out.Lots, api.Lot{AccountID: lot.Account, PortfolioID: lot.PortfolioID(), Opened: lot.Opened,
			Quantity: lot.Quantity, Price: api.Money{Amount: lot.Price, Currency: v.Instrument.Currency},
			Cost: api.Money{Amount: lot.Cost, Currency: v.Instrument.Currency}.Rounded()})
	}
	return out
}

// holdingOf is v, valued in reporting, as the API sends it, rounded at this edge.
func holdingOf(v figures.Valued, reporting string) api.Holding {
	h := api.Holding{Instrument: v.Instrument, Quantity: v.Quantity, Stale: v.Stale,
		Native: figuresOf(v.Native, v.Instrument.Currency), Reporting: figuresOf(v.Reporting, reporting),
		Incomplete: []api.MissingRate{}}
	if v.Price != nil {
		h.Price = &api.Money{Amount: v.Price.Price, Currency: v.Instrument.Currency}
		h.PriceDate, h.PriceSource = &v.Price.Date, &v.Price.Source
	} else if v.Plugin != "" && v.Unvalued == "" {
		h.PriceSource = new("plugin")
	}
	for _, m := range v.Missing {
		h.Incomplete = append(h.Incomplete, missingRate(m))
	}
	return h
}

func missingRate(m fx.Missing) api.MissingRate {
	return api.MissingRate{From: m.From, To: m.To, Date: m.Date}
}

// figuresOf is a in currency, each amount rounded to the currency's minor unit and the average price to 8 decimals,
// half away from zero; nil for nil.
func figuresOf(a *figures.Amounts, currency string) *api.HoldingFigures {
	if a == nil {
		return nil
	}
	money := func(d decimal.Decimal) api.Money { return api.Money{Amount: d, Currency: currency}.Rounded() }
	f := &api.HoldingFigures{Cost: money(a.Cost), RealisedGain: money(a.RealisedGain), Income: money(a.Income)}
	if a.Value != nil { // nil, as unknown, for a holding with no value
		f.Value, f.Gain = new(money(*a.Value)), new(money(*a.Gain))
	}
	if a.AvgPrice != nil {
		f.AvgPrice = &api.Money{Amount: a.AvgPrice.Round(8), Currency: currency}
	}
	return f
}
