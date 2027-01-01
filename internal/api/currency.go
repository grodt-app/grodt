package api

import "github.com/grodt-app/grodt/sdk"

// Currencies are the currencies Grodt supports, each with its minor unit: the decimals an amount in it is rounded
// to at the API's edge. They are the currencies of the ECB's euro foreign exchange reference rates
// (https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml, read 2026-11-20, rates of 2026-11-19), and EUR.
// Minor units are ISO 4217's, except HUF, which has 0 because forints are shown without decimals.
// The table is sdk.Currencies, which a plugin rounds with too, so there is one list; `make types` writes it into the
// web app's TypeScript.
var Currencies = sdk.Currencies

// CurrencyRule is the rule of a currency code, as told to a client whose code is not one of Currencies.
const CurrencyRule = "Choose a currency of the list."

// Minor is the minor unit of currency, as Currencies holds it: 0 for a code the core does not know.
func Minor(currency string) int32 { return int32(Currencies[currency]) }
