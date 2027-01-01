package sdk

import (
	"encoding/json"

	"github.com/shopspring/decimal"
)

// Views: a plugin describes what it shows in a place of the web app as a tree of
// PiggyBank component nodes (View, Node), and the core draws them with its own components, inside a frame that
// names the plugin. A view is a handler the plugin registers with Plugin.View, which the web app calls with
// POST /api/v1/plugins/{id}/views/{name}, its parameters in the body. The core reads every view a plugin returns
// strictly (sdk/ui): exact keys, no unknown keys, and the name pattern; a view it refuses is shown as an error
// in the frame, naming the key.
//
// Amounts, dates and ratios in a view are not text: a plugin gives them as values (MoneyValue, DateValue,
// RatioValue, NumberValue), and the core writes them in the user's number and date format, as it
// writes its own screens. TextValue is for words.

// The caps of a view's requests and results, which the core refuses past.
const (
	MaxText   = 2000 // characters of a message result
	MaxLabel  = 200  // characters of any other text: a label, a text value, a currency
	MaxParams = 20   // parameters of a view or an action, and values of its fields
	MaxParam  = 500  // characters of a parameter's value, a field's value or an option's
)

// ViewRequest is what a view is called with: Params, the parameters its place or the target that opened it gave,
// each a key matching ^[a-z][a-zA-Z0-9]{0,47}$ with a text value. A Holding panel is given instrumentId, and the
// Holding screen's scope when it has one: accountId, portfolioId or brokerageId. An Account panel is given accountId;
// a navigation entry's view, none. An Add-transaction entry's first view is given accountId, the account the user
// opened Add transaction from, its default account, and portfolioId when Add transaction was opened for a portfolio.
//
// Values, nil for none, are the values of the view's fields when a live form calls its view again as the user types
// (a Form node), as they are sent to an action (ActionRequest).
type ViewRequest struct {
	Params map[string]string `json:"params"`
	Values map[string]string `json:"values"`
}

// Target is where a button, a row or a form's submit leads, exactly one of: the plugin's view View, which opens in the
// same frame, which can then go back (or in a sheet, with Sheet set); or its action Action (Plugin.Action), whose
// result the frame follows (ActionResult), asked first when Confirmation is set. Either is a name matching
// ^[a-z][a-z0-9-]{0,47}$, called with Params, as ViewRequest's. An action is called with the values of the fields
// of the view it was run from too, and so is a view a form's submit opens. Build one with ViewTarget or
// ActionTarget, then InSheet or Confirm.
type Target struct {
	View         *string           `json:"view,omitempty"`
	Action       *string           `json:"action,omitempty"`
	Params       map[string]string `json:"params,omitempty"`
	Sheet        *string           `json:"sheet,omitempty"`
	Confirmation *Confirmation     `json:"confirm,omitempty"`
}

// ViewTarget opens the plugin's view, called with params.
func ViewTarget(view string, params map[string]string) Target {
	return Target{View: &view, Params: params}
}

// ActionTarget runs the plugin's action, called with params.
func ActionTarget(action string, params map[string]string) Target {
	return Target{Action: &action, Params: params}
}

// Value is one part of words, exactly one of: Text, words as they are; Amount with Currency, money, written to the
// currency's minor unit; Date, a calendar date as YYYY-MM-DD; Ratio, written as a percentage to 2 decimals (0.065 is
// "6.50%"); Number, written with every decimal it has. Build one with TextValue, MoneyValue, DateValue, RatioValue or
// NumberValue. The core answers the web app with Text set to what it shows, in the user's format, beside the value it
// was given.
type Value struct {
	Text     *string          `json:"text,omitempty"`
	Amount   *decimal.Decimal `json:"amount,omitempty"`
	Currency *string          `json:"currency,omitempty"`
	Date     *string          `json:"date,omitempty"`
	Ratio    *decimal.Decimal `json:"ratio,omitempty"`
	Number   *decimal.Decimal `json:"number,omitempty"`
}

// TextValue is words, shown as they are.
func TextValue(s string) Value { return Value{Text: &s} }

// MoneyValue is amount in currency, an ISO 4217 code that Grodt supports, rounded to the
// currency's minor unit as RoundCash rounds it, or to 8 decimals in a currency Grodt does not support.
func MoneyValue(amount decimal.Decimal, currency string) Value {
	if rounded, ok := RoundCash(amount, currency); ok {
		amount = rounded
	} else {
		amount = amount.Round(8)
	}
	return Value{Amount: &amount, Currency: &currency}
}

// DateValue is a calendar date, YYYY-MM-DD.
func DateValue(date string) Value { return Value{Date: &date} }

// RatioValue is a ratio, shown as a percentage: 0.065 is "6.50%".
func RatioValue(r decimal.Decimal) Value { return Value{Ratio: &r} }

// NumberValue is a number, such as a count of units.
func NumberValue(n decimal.Decimal) Value { return Value{Number: &n} }

// View registers view as the plugin's view name, a name matching ^[a-z][a-z0-9-]{0,47}$, which the core calls for
// the user who opened it and waits 5 s at most. An error is shown in the view's frame. A view with no nodes, such
// as View{}, is an Account panel's way to show nothing: the core does not draw it, frame included.
func (p *Plugin) View(name string, view func(c *Call, req ViewRequest) (View, error)) {
	p.handlers["views/"+name] = handle(func(c *Call, req ViewRequest) (any, error) {
		v, err := view(c, req)
		if err == nil && v.Nodes == nil {
			v.Nodes = []Element{} // a view with no nodes, such as View{}, is sent as none, not as null
		}
		return v, err
	})
}

// withType is the JSON object of fields, a variant of a union (strict.Union), with its type typ first.
func withType(typ string, fields any) ([]byte, error) {
	out, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	head, _ := json.Marshal(map[string]string{"type": typ})
	if string(out) == "{}" {
		return head, nil
	}
	return append(head[:len(head)-1], append([]byte{','}, out[1:]...)...), nil
}
