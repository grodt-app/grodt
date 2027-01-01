package sdk

import (
	"errors"

	"github.com/grodt-app/grodt/sdk/strict"
)

// Forms and actions: a view may hold a Form node, whose fields the user types into,
// and targets may run the plugin's actions, which the web app calls with POST
// /api/v1/plugins/{id}/actions/{name}, the target's parameters and the fields' values in the body, and whose result
// says what the frame does next: close, show a message, show errors beside the fields, show another view, or refresh.
//
// Values are exact: the web app reads what the user typed in their number and date format, and sends a
// decimal field's value as a decimal string, such as "1234.5", and a date field's as YYYY-MM-DD. A field left empty,
// or whose value is not one, is not in the values.

// ActionRequest is what an action is called with: Params, its target's parameters, as ViewRequest's; Values, the
// values of the fields of the view it was run from, by field name, nil for none: exact, as above; and FlowKey, the key
// of the flow it was run in, 1 to 64 letters, digits, - or _, nil when the caller sent none.
//
// The web app makes a new random flow key each time the user opens a flow, such as an Add-transaction entry's, and
// sends it with every action of that flow; and a new one after an action answers close or refresh in a frame that
// stays open, such as a Holding panel's, as the flow then starts afresh. A plugin builds the keys of the batch an
// action commits from it (Batch), so that a repeated click or a retry in one flow writes once, and the same purchase
// made in two flows writes twice. It fits in a batch's key (at most 255 bytes) with room for the plugin's own prefix.
type ActionRequest struct {
	Params  map[string]string `json:"params"`
	Values  map[string]string `json:"values"`
	FlowKey *string           `json:"flowKey"`
}

// ActionResult is what an action answers, which the frame follows: CloseResult, MessageResult, FieldErrorsResult,
// ViewResult or RefreshResult. In JSON, its key "type" says which (ResultType).
type ActionResult interface {
	ResultType() string
}

// CloseResult closes the flow: the dialog it is in, such as Add transaction's, or a panel back to its first view. The
// screens behind it refresh, as after the core's own forms, so that what the action wrote to the ledger shows.
type CloseResult struct{}

// MessageResult shows Text, at most MaxText characters, in the frame over the view, which stays as it is.
type MessageResult struct {
	Text string `json:"text"`
}

// FieldErrorsResult shows each error of Fields beside the field it names, at least one, each at most MaxLabel
// characters; the view stays, with what the user typed.
type FieldErrorsResult struct {
	Fields map[string]string `json:"fields"`
}

// ViewResult shows the plugin's view View, called with Params, in the same frame, which can go back.
type ViewResult struct {
	View   string            `json:"view"`
	Params map[string]string `json:"params"`
}

// RefreshResult shows the view again as the plugin now answers it, with its fields as they start, and refreshes the
// screens behind it, as CloseResult does.
type RefreshResult struct{}

func (CloseResult) ResultType() string       { return "close" }
func (MessageResult) ResultType() string     { return "message" }
func (FieldErrorsResult) ResultType() string { return "fieldErrors" }
func (ViewResult) ResultType() string        { return "view" }
func (RefreshResult) ResultType() string     { return "refresh" }

func (r CloseResult) MarshalJSON() ([]byte, error) { return withType(r.ResultType(), struct{}{}) }

func (r MessageResult) MarshalJSON() ([]byte, error) {
	type plain MessageResult
	return withType(r.ResultType(), plain(r))
}

func (r FieldErrorsResult) MarshalJSON() ([]byte, error) {
	type plain FieldErrorsResult
	return withType(r.ResultType(), plain(r))
}

func (r ViewResult) MarshalJSON() ([]byte, error) {
	type plain ViewResult
	return withType(r.ResultType(), plain(r))
}

func (r RefreshResult) MarshalJSON() ([]byte, error) { return withType(r.ResultType(), struct{}{}) }

// Action registers action as the plugin's action name, a name matching ^[a-z][a-z0-9-]{0,47}$, which the core calls
// for the user who ran it and waits 10 s at most, as a route. An error is shown in the frame, as a view's is; a
// refusal the user can mend is better answered as a MessageResult or a FieldErrorsResult.
func (p *Plugin) Action(name string, action func(c *Call, req ActionRequest) (ActionResult, error)) {
	p.handlers["actions/"+name] = handle(func(c *Call, req ActionRequest) (any, error) {
		r, err := action(c, req)
		if err == nil && r == nil {
			err = errors.New("the action answered no result")
		}
		return r, err
	})
}

func init() {
	results := map[string]ActionResult{}
	for _, r := range []ActionResult{CloseResult{}, MessageResult{}, FieldErrorsResult{}, ViewResult{}, RefreshResult{}} {
		results[r.ResultType()] = r
	}
	strict.Union(results)
}
