package screens

import (
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/fx"
)

// dec is a decimal a test writes.
func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// decOrZero is s as a decimal, or zero for "".
func decOrZero(s string) decimal.Decimal {
	if s == "" {
		return decimal.Zero
	}
	return dec(s)
}

// ptr is a pointer to v, for an amount a test sets only when it has one.
func ptr[T any](v T) *T { return &v }

// amounts are a holding's figures in one currency: value, cost, gain, average price, realised gain and income,
// each left nil for "" and zero for an empty cost, realised gain or income.
func amounts(value, cost, gain, avg, realised, income string) *figures.Amounts {
	a := &figures.Amounts{Cost: decOrZero(cost), RealisedGain: decOrZero(realised), Income: decOrZero(income)}
	if value != "" {
		a.Value = ptr(dec(value))
		if gain != "" {
			a.Gain = ptr(dec(gain))
		} else {
			a.Gain = ptr(decimal.Zero)
		}
	}
	if avg != "" {
		a.AvgPrice = ptr(dec(avg))
	}
	if a.Value != nil {
		a.Return = ptr(dec("0"))
	}
	return a
}

// instrument is an equity as a test names it.
func instrument(id uuid.UUID, symbol, name, currency string) api.Instrument {
	return api.Instrument{ID: id, Kind: "equity", Symbol: symbol, Name: name, Currency: currency}
}

// valued is a holding of instrument i with units, valued in its own currency and in reporting, and what it lacked.
func valued(i api.Instrument, units string, native, reporting *figures.Amounts, missing ...fx.Missing) figures.Valued {
	return figures.Valued{Instrument: i,
		Valuation: figures.Valuation{Quantity: dec(units), Native: native, Reporting: reporting, Missing: missing}}
}

// priced is a valued holding with a quote of price on date.
func priced(i api.Instrument, units, price, date, native, reporting string) figures.Valued {
	v := valued(i, units, amounts(native, "0", "0", "", "0", "0"), amounts(reporting, "0", "0", "", "0", "0"))
	v.Price = &figures.Price{Date: date, Price: dec(price), Source: "quote"}
	return v
}

// fig are a scope's figures: value, paid in, withdrawn and profit, and the rest zero.
func fig(value, paidIn, withdrawn, profit string) figures.Figures {
	return figures.Figures{Value: dec(value), PaidIn: dec(paidIn), Withdrawn: dec(withdrawn), Profit: dec(profit),
		Return: figures.Ratio(dec(profit), dec(paidIn))}
}
