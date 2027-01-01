package sdk

import "github.com/shopspring/decimal"

// Currencies are the currencies Grodt supports, each with its minor unit: the decimals an amount in it is rounded to
// at the core's edge. They are the currencies of the ECB's euro foreign exchange reference rates
// (https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml, read 2026-11-20, rates of 2026-11-19), and EUR.
// Minor units are ISO 4217's, except HUF, which has 0 because forints are shown without decimals.
var Currencies = map[string]int{
	"AUD": 2, "BRL": 2, "CAD": 2, "CHF": 2, "CNY": 2, "CZK": 2, "DKK": 2, "EUR": 2, "GBP": 2, "HKD": 2,
	"HUF": 0, "IDR": 2, "ILS": 2, "INR": 2, "ISK": 0, "JPY": 0, "KRW": 0, "MXN": 2, "MYR": 2, "NOK": 2,
	"NZD": 2, "PHP": 2, "PLN": 2, "RON": 2, "SEK": 2, "SGD": 2, "THB": 2, "TRY": 2, "USD": 2, "ZAR": 2,
}

// RoundCash rounds d to the minor unit of currency, half away from zero, as the core rounds an amount at its edge. It
// returns false for a currency that is not in Currencies.
func RoundCash(d decimal.Decimal, currency string) (decimal.Decimal, bool) {
	minor, ok := Currencies[currency]
	if !ok {
		return decimal.Decimal{}, false
	}
	return d.Round(int32(minor)), true
}
