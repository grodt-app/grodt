package figures

import (
	"cmp"
	"slices"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/sdk"
)

// Slice is a part of a scope's value in its allocation: an instrument, the cash, an asset class, or Other.
type Slice struct {
	Key        string          // "instrument", "cash" or "other" by instrument; "stocks", "bonds", "cash" or "other" by class
	Instrument *api.Instrument // for "instrument"
	Value      decimal.Decimal // in the reporting currency
	Share      decimal.Decimal // of the scope's value, exact to 16 decimals
}

// By instrument, an instrument below foldBelow of the value, or past the foldAfter largest, folds into Other; the cash
// never folds. As the current app does (checked), but 7 rather than 8 kept, so that with the
// cash and Other a donut needs at most 9 colours.
var foldBelow = decimal.RequireFromString("0.03")

const foldAfter = 7

// Allocation returns the allocation of the scope in, valued in reporting: by instrument, the largest first with the
// cash among them and Other last; and by asset class, in the order stocks, bonds, cash, other. An equity counts as
// stocks by its stock share as its owner sees it and as bonds for the rest; a plugin's kind counts wholly in
// the asset class its plugin's manifest gives it (Reader.AssetClass), and any other kind as other. A holding with no value in reporting (no price, or no rate) is left out, as from fig, the
// scope's figures, which name what is missing. Slices of no value are left out.
func (b *Book) Allocation(in Scope, reporting string) (byInstrument, byClass []Slice, fig Figures) {
	fig = b.Figures(in, reporting)
	slice := func(key string, i *api.Instrument, v decimal.Decimal) Slice {
		return Slice{Key: key, Instrument: i, Value: v, Share: Ratio(v, fig.Value)}
	}
	class := map[string]decimal.Decimal{"cash": fig.Cash}
	var instruments []Slice
	for _, v := range b.Holdings(in, reporting) {
		if v.Reporting == nil || v.Reporting.Value == nil || !v.Reporting.Value.IsPositive() {
			continue
		}
		value := *v.Reporting.Value
		instruments = append(instruments, slice("instrument", &v.Instrument, value))
		if v.Instrument.Kind == "equity" {
			stocks := value.Mul(v.Instrument.StockShare)
			class["stocks"], class["bonds"] = class["stocks"].Add(stocks), class["bonds"].Add(value.Sub(stocks))
		} else {
			key := b.assetClass(v.Instrument.Kind)
			class[key] = class[key].Add(value)
		}
	}
	for _, key := range sdk.AssetClasses {
		if class[key].IsPositive() {
			byClass = append(byClass, slice(key, nil, class[key]))
		}
	}
	largest := func(a, b Slice) int { return cmp.Or(b.Value.Cmp(a.Value), cmp.Compare(a.Key, b.Key)) }
	slices.SortStableFunc(instruments, largest) // Holdings are by name, so a tie stays by name
	other := decimal.Zero
	for i, s := range instruments {
		if i < foldAfter && s.Share.GreaterThanOrEqual(foldBelow) {
			byInstrument = append(byInstrument, s)
		} else {
			other = other.Add(s.Value)
		}
	}
	if fig.Cash.IsPositive() {
		byInstrument = append(byInstrument, slice("cash", nil, fig.Cash))
		slices.SortStableFunc(byInstrument, largest)
	}
	if other.IsPositive() {
		byInstrument = append(byInstrument, slice("other", nil, other))
	}
	return byInstrument, byClass, fig
}

// ClassesOf are the asset classes the holding v counts in, in sdk.AssetClasses' order: an equity as stocks by its stock
// share and as bonds for the rest of its value, as Allocation splits it; any other kind wholly in the asset class its
// plugin's manifest gives it.
func (b *Book) ClassesOf(v Valued) []string {
	var out []string
	if v.Instrument.Kind == "equity" {
		if v.Instrument.StockShare.IsPositive() {
			out = append(out, "stocks")
		}
		if v.Instrument.StockShare.LessThan(decimal.NewFromInt(1)) {
			out = append(out, "bonds")
		}
	} else {
		out = append(out, b.assetClass(v.Instrument.Kind))
	}
	return out
}

// assetClass is the asset class of the kind kind, not equity: the one its plugin's manifest gives it, or other for a
// kind no plugin owns, or whose plugin gives it none.
func (b *Book) assetClass(kind string) string {
	plugin, ok := b.kinds[kind]
	if !ok || b.class == nil {
		return "other"
	}
	if c := b.class(plugin, kind); slices.Contains(sdk.AssetClasses, c) {
		return c
	}
	return "other"
}
