package api

import (
	"encoding/json"
	"strings"
)

// MarshalJSON sends m as {"amount": "1234.50", "currency": "EUR"}. The one rule for every amount the API sends: at
// least the currency's minor unit of decimals, padded with zeros, and more only when the amount has more digits that
// are not trailing zeros, so no stored digit is ever dropped. EUR 1234.5 is "1234.50", HUF 1000 is "1000", EUR
// 0.12345678 is "0.12345678". A figure is rounded with Rounded first, so it has exactly the minor unit.
func (m Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Amount   string `json:"amount"`
		Currency string `json:"currency"`
	}{m.amount(), m.Currency})
}

// String is m as a person reads it in a message, by the rule of MarshalJSON: EUR 1234.5 is "EUR 1234.50".
func (m Money) String() string { return m.Currency + " " + m.amount() }

func (m Money) amount() string {
	places := int32(Currencies[m.Currency])
	if _, decimals, ok := strings.Cut(m.Amount.String(), "."); ok { // String drops trailing zeros
		places = max(places, int32(len(decimals)))
	}
	return m.Amount.StringFixed(places)
}

// Rounded is m rounded to its currency's minor unit, half away from zero: how a figure, such as cash, is sent. A
// currency the table does not know (which the API refuses elsewhere) keeps whole units, as it did before.
func (m Money) Rounded() Money {
	return Money{Amount: m.Amount.Round(int32(Currencies[m.Currency])), Currency: m.Currency}
}
