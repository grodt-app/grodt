package sdk

import (
	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk/wire"
)

// A plugin-valued instrument kind: the plugin declares it
// in its manifest under instrumentKinds with valuation "plugin", creates its instruments with Call.CreateInstrument,
// and values every holding of it with the handler it registers with Plugin.InstrumentKind. Users buy and sell them
// with the core's plain transactions, giving the amount paid.

// ValuationRequest is what the core asks a kind's valuation handler to value: every position of the kind in a figure
// request, each on every one of Dates. Dates are ascending, YYYY-MM-DD, at most 401: the 400 of a chart and the day of
// the request's other figures.
type ValuationRequest struct {
	Dates     []string   `json:"dates"`
	Positions []Position `json:"positions"`
}

// Position is one instrument in one account under one portfolio label (wire.Position), with every lot it has held up
// to the last date, the oldest first.
type Position = wire.Position

// Lot is the units one buy or transfer in opened, as they came into a position (wire.Lot).
type Lot = wire.Lot

// LotClose is the units of a lot that a sale or a transfer out took on a date (wire.LotClose).
type LotClose = wire.LotClose

// ValuationResult is a valuation handler's answer. Values[i][j] is the value of Positions[i] on Dates[j] at the end of
// the day, in the instrument's currency, exact: build it from decimals, never from a float. A null value is "cannot
// value": the figures then leave the holding out and say so, with Errors[i] as the reason when it is not "". A
// position with no units on a date is not counted, whatever its value.
type ValuationResult struct {
	Values [][]*decimal.Decimal `json:"values"`
	Errors []string             `json:"errors"`
}

// NewResult returns the answer to r with every value null and no error: set each value, or say why a position
// cannot be valued.
func (r ValuationRequest) NewResult() ValuationResult {
	out := ValuationResult{Values: make([][]*decimal.Decimal, len(r.Positions)), Errors: make([]string, len(r.Positions))}
	for i := range out.Values {
		out.Values[i] = make([]*decimal.Decimal, len(r.Dates))
	}
	return out
}

// Set sets the value of position i on date j.
func (v ValuationResult) Set(i, j int, value decimal.Decimal) { v.Values[i][j] = &value }

// CannotValue makes position i "cannot value" on every date, for why.
func (v ValuationResult) CannotValue(i int, why string) {
	clear(v.Values[i])
	v.Errors[i] = why
}

// InstrumentKind registers value as the valuation handler of kind, which the manifest must declare under
// instrumentKinds with valuation "plugin". The core calls it once per figure request, for the request's owner, with
// every position of the kind and every date the request needs, and waits 5 s at most: a plugin that does not answer in
// time leaves its holdings out of the figures, as an error does. It must not call the network: value from the lots and
// from what the plugin has stored.
func (p *Plugin) InstrumentKind(kind string, value func(c *Call, req ValuationRequest) (ValuationResult, error)) {
	p.handlers["kinds/"+kind+"/value"] = handle(func(c *Call, req ValuationRequest) (any, error) {
		return value(c, req)
	})
}

// NewInstrument is an instrument of a kind the plugin owns: Symbol, such as a bond series' code; Exchange, a MIC code
// such as "XETR", or "" for none; Currency, a currency's code; and Name, as users see it until they rename it. Kind,
// symbol, exchange and currency identify it.
type NewInstrument struct {
	Kind, Symbol, Exchange, Currency, Name string
}

// CreateInstrument creates i through the core's ledger, the only writer of instruments, and returns its id; or, when
// an instrument of the same kind, symbol, exchange and currency exists, returns that one's, keeping its name.
// Instruments are shared by every user; in a call for an owner, that owner sees it from then on, as one
// who added an equity does. The plugin must own i.Kind: be the first plugin enabled for it.
func (c *Call) CreateInstrument(i NewInstrument) (string, error) {
	var out wire.Instrument
	err := c.callCore("instrument", wire.InstrumentRequest{Kind: i.Kind, Symbol: i.Symbol, Exchange: i.Exchange,
		Currency: i.Currency, Name: i.Name}, &out)
	return out.ID, err
}
