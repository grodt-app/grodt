package screens

import (
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/sdk"
)

// DateFigures are d, a scope's figures in reporting on one date, as a plugin's read answers them: its value and cash in
// total, the cash by currency, and each holding with units, its value and cost in reporting, and what they leave out,
// each named once, a sentence in the owner's locale.
func DateFigures(d figures.Breakdown, reporting string, f format.Formatter) sdk.DateFigures {
	out := sdk.DateFigures{Date: d.Date, Value: d.Value, Cash: d.Cash, CashByCurrency: []sdk.CurrencyCash{},
		Holdings: []sdk.HoldingFigures{}, LeftOut: []string{}}
	for _, c := range d.CashByCurrency {
		out.CashByCurrency = append(out.CashByCurrency, sdk.CurrencyCash{Currency: c.Currency, Amount: c.Amount, Value: c.Value})
		if c.Value == nil {
			Leave(&out.LeftOut, NoRate(f, fx.Missing{From: c.Currency, To: reporting, Date: d.Date}))
		}
	}
	for _, v := range d.Holdings {
		i := v.Instrument
		h := sdk.HoldingFigures{InstrumentID: i.ID.String(), Kind: i.Kind, Symbol: i.Symbol, Name: i.Name, Currency: i.Currency,
			Quantity: v.Quantity, Unvalued: v.Unvalued}
		switch {
		case v.Unvalued != "" && v.Plugin != "": // why its kind's plugin gave it no value
			Leave(&out.LeftOut, "no value for "+i.Name+": "+v.Unvalued)
		case v.Unvalued != "":
			Leave(&out.LeftOut, "no price for "+i.Name)
		}
		switch a := v.Reporting; {
		case a == nil: // a rate of one of its rows' days is missing: left out whole, as the figures leave it
			why := "no rate"
			if m := v.Unconverted; m != nil {
				why = NoRate(f, *m)
			}
			if h.Unvalued == "" {
				h.Unvalued = why
			}
			Leave(&out.LeftOut, i.Name+" left out: "+why)
		default:
			h.Cost = new(a.Cost)
			if a.Value != nil {
				h.Value = a.Value
			} else if h.Unvalued == "" { // its value has no rate on the date
				h.Unvalued = Leave(&out.LeftOut, NoRate(f, fx.Missing{From: i.Currency, To: reporting, Date: d.Date}))
			}
		}
		out.Holdings = append(out.Holdings, h)
	}
	out.Partial = len(out.LeftOut) > 0
	return out
}

// Leave adds why to the sentences leftOut, each once, and returns it.
func Leave(leftOut *[]string, why string) string {
	for _, have := range *leftOut {
		if have == why {
			return why
		}
	}
	*leftOut = append(*leftOut, why)
	return why
}
