package main

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk"
)

// The probe's flow in Add transaction (see flows_test.go): its manifest's entry opens the view flow-search, a live
// search of a fixed catalogue of series of the kind probe-bond, whose rows open flow-buy, a live form whose total is
// units × price, and whose submit runs the action flow-buy, which buys the series through the batch.
//
// Both views say the parameters and the values they were called with in Text nodes, "Params: a=1, b=2" and
// "Values: c=3" (or "none"). A file view-<name> switches a view, as for the panel (see view); a file action-flow-buy
// switches the action: "result <json>" answers that result as it is written, whatever it holds; "fail <message>"
// fails.

// The probe's flow in a Holding panel (see web/browser/panel-flows.spec.ts): the view flow-holding, a kind's panel
// when its manifest names it, says how many units the screen's scope holds today, "Held: 10", with a button Sell that
// opens flow-sell, a live form of a sale, whose submit runs the action flow-sell, which sells through the batch and
// answers close. A file view-flow-holding or view-flow-sell switches its view as for the panel.

// series is a series of the probe's catalogue, with its price and its currency's minor unit.
type series struct {
	Code, Name, Currency string
	Price                decimal.Decimal
	Minor                int32
}

var catalog = []series{
	{"PB2030", "Probe Bond 2030", "EUR", decimal.RequireFromString("100"), 2},
	{"PB2035", "Probe Bond 2035", "EUR", decimal.RequireFromString("95.5"), 2},
	{"PBHUF", "Probe Forint Bond", "HUF", decimal.RequireFromString("101.25"), 0},
}

// flow registers the views and the action of the probe's flow; dir is its folder.
func flow(p *sdk.Plugin, dir string) {
	for _, name := range []string{"flow-search", "flow-buy", "flow-holding", "flow-sell"} {
		p.View(name, func(c *sdk.Call, req sdk.ViewRequest) (sdk.View, error) {
			if b, _ := os.ReadFile(filepath.Join(dir, "view-"+name)); strings.TrimSpace(string(b)) != "" {
				return view(c, dir, name, req)
			}
			switch name {
			case "flow-search":
				return flowSearch(req), nil
			case "flow-holding":
				return flowHolding(c, req)
			case "flow-sell":
				return flowSell(c, req)
			}
			return flowBuy(req)
		})
	}
	p.Action("flow-sell", sell)
	p.Action("flow-buy", func(c *sdk.Call, req sdk.ActionRequest) (sdk.ActionResult, error) {
		switch verb, rest := mode(dir, "action-flow-buy"); verb {
		case "result":
			return rawResult(rest), nil
		case "fail":
			return nil, errors.New(rest)
		}
		return buy(c, req)
	})
}

// said is "<what>: a=1, b=2" for m, or "<what>: none".
func said(what string, m map[string]string) string {
	var pairs []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		pairs = append(pairs, k+"="+m[k])
	}
	if len(pairs) == 0 {
		return what + ": none"
	}
	return what + ": " + strings.Join(pairs, ", ")
}

// flowSearch is the catalogue: the series whose code or name holds the value query, without regard to capitals, each
// a row that opens flow-buy with the series and the account and portfolio the flow was opened with.
func flowSearch(req sdk.ViewRequest) sdk.View {
	nodes := []sdk.Element{
		heading("Probe bonds"),
		textNode(sdk.W(said("Params", req.Params))),
		textNode(sdk.W(said("Values", req.Values))),
		formNode(true, "", nil, field("TextField", "query", "Search", nil)),
	}
	var items []map[string]any
	query := strings.ToLower(req.Values["query"])
	for _, s := range catalog {
		if !strings.Contains(strings.ToLower(s.Code+" "+s.Name), query) {
			continue
		}
		params := map[string]string{"series": s.Code, "accountId": req.Params["accountId"]}
		if p := req.Params["portfolioId"]; p != "" {
			params["portfolioId"] = p
		}
		items = append(items, rowItem(sdk.TextValue(s.Code), new(sdk.TextValue(s.Name)),
			new(sdk.MoneyValue(s.Price, s.Currency)), nil, nil, new(sdk.ViewTarget("flow-buy", params))))
	}
	if len(items) == 0 {
		return sdk.View{Nodes: append(nodes, textNode(sdk.W("No series matches.")))}
	}
	return sdk.View{Nodes: append(nodes, sdk.Node{Type: "List", Props: map[string]any{"items": items}})}
}

// field is a field node of type typ: name, label as words, and extra's props (required, defaultValue, options).
func field(typ, name, label string, extra map[string]any) sdk.Node {
	props := map[string]any{"name": name, "label": sdk.W(label)}
	for k, v := range extra {
		props[k] = v
	}
	return sdk.Node{Type: typ, Props: props}
}

// formNode is a Form node: live when live, submitting to target with a Submit of submitLabel when target is given,
// over fields.
func formNode(live bool, submitLabel string, target *sdk.Target, fields ...sdk.Node) sdk.Node {
	props := map[string]any{}
	if live {
		props["onChange"] = true
	}
	children := append([]sdk.Node{}, fields...)
	if target != nil {
		props["onSubmit"] = *target
		children = append(children, sdk.Node{Type: "Submit", Props: map[string]any{"children": sdk.W(submitLabel)}})
	}
	props["children"] = children
	return sdk.Node{Type: "Form", Props: props}
}

// find is the catalogue's series code.
func find(code string) (series, error) {
	i := slices.IndexFunc(catalog, func(s series) bool { return s.Code == code })
	if i < 0 {
		return series{}, errors.New("no series " + code)
	}
	return catalog[i], nil
}

// total is units × price of s, rounded half away from zero to its currency's minor unit, when both values are
// decimals.
func total(s series, values map[string]string) (decimal.Decimal, bool) {
	units, err1 := decimal.NewFromString(values["units"])
	price, err2 := decimal.NewFromString(values["price"])
	if err1 != nil || err2 != nil {
		return decimal.Decimal{}, false
	}
	return units.Mul(price).Round(s.Minor), true
}

// flowBuy is the purchase form of the parameter series: the account and the portfolio (the core's fields, starting on
// the flow's), units, price (starting at the catalogue's), date (starting empty), settlement and note, live, under the
// total once units and price are given, and a submit that runs flow-buy with the view's parameters.
func flowBuy(req sdk.ViewRequest) (sdk.View, error) {
	s, err := find(req.Params["series"])
	if err != nil {
		return sdk.View{}, err
	}
	nodes := []sdk.Element{
		heading(s.Name),
		textNode(sdk.W(said("Params", req.Params))),
		textNode(sdk.W(said("Values", req.Values))),
	}
	// The total comes over the form once it can be worked out, as a quote would, so the form moves down as it does.
	if t, ok := total(s, req.Values); ok {
		nodes = append(nodes, stat("Total", sdk.MoneyValue(t, s.Currency), nil))
	}
	nodes = append(nodes, formNode(true, "Buy", new(sdk.ActionTarget("flow-buy", req.Params)),
		field("AccountField", "accountId", "Account", nil),
		field("PortfolioField", "portfolioId", "Portfolio", nil),
		field("MoneyField", "units", "Units", map[string]any{"required": true}),
		field("MoneyField", "price", "Price", map[string]any{
			"required": true, "defaultValue": s.Price.String()}),
		field("DateField", "date", "Date", map[string]any{"required": true}),
		field("SelectField", "settlement", "Paid from", map[string]any{"options": []sdk.Option{
			{Value: "cash", Label: "The account's cash"}, {Value: "external", Label: "Outside Grodt"}}}),
		field("TextField", "note", "Note", nil),
	))
	return sdk.View{Nodes: nodes}, nil
}

// buy buys the parameter series for the account (and portfolio) the values name, as they say, through the batch: the
// instrument of the kind probe-bond, created when new, and a buy whose amount is the total, which a kind valued by its
// plugin must give. Units that are not more than zero are a field error; a batch the core refuses, a message. Its key
// is the flow's, so the same buy sent twice in one flow is bought once, and in two flows twice; an action without a
// flow key fails.
func buy(c *sdk.Call, req sdk.ActionRequest) (sdk.ActionResult, error) {
	s, err := find(req.Params["series"])
	if err != nil {
		return nil, err
	}
	units, err := decimal.NewFromString(req.Values["units"])
	if err != nil || !units.IsPositive() {
		return sdk.FieldErrorsResult{Fields: map[string]string{"units": "Must be more than zero."}}, nil
	}
	if req.FlowKey == nil {
		return nil, errors.New("the action has no flow key")
	}
	amount, _ := total(s, req.Values)
	price, _ := decimal.NewFromString(req.Values["price"])
	id, err := c.CreateInstrument(sdk.NewInstrument{Kind: "probe-bond", Symbol: s.Code, Currency: s.Currency, Name: s.Name})
	if err != nil {
		return nil, err
	}
	b := &sdk.Batch{}
	b.CreateTransaction("flow-buy/"+*req.FlowKey, sdk.NewTransaction{
		Type: "buy", AccountID: req.Values["accountId"], PortfolioID: req.Values["portfolioId"], Date: req.Values["date"],
		InstrumentID: id, Quantity: &units, Price: &price, Amount: &sdk.Money{Amount: amount, Currency: s.Currency},
		Settlement: req.Values["settlement"],
	})
	var refusal *sdk.Refusal
	if _, err := c.Commit(b); errors.As(err, &refusal) {
		return sdk.MessageResult{Text: "Not bought: " + refusal.Reason}, nil
	} else if err != nil {
		return nil, err
	}
	return sdk.CloseResult{}, nil
}

// held is the owner's positions today of the parameter instrumentId in the parameters' accountId and portfolioId, when
// given: the scope of the Holding screen the panel is drawn in.
func held(c *sdk.Call, params map[string]string) ([]sdk.OpenPosition, error) {
	today, err := c.Today()
	if err != nil {
		return nil, err
	}
	positions, err := c.Positions(today)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(positions, func(p sdk.OpenPosition) bool {
		return p.InstrumentID != params["instrumentId"] ||
			params["accountId"] != "" && p.AccountID != params["accountId"] ||
			params["portfolioId"] != "" && p.PortfolioID != params["portfolioId"]
	}), nil
}

// flowHolding is a Holding panel: the units held in its scope today, and a button Sell that opens flow-sell with the
// panel's parameters.
func flowHolding(c *sdk.Call, req sdk.ViewRequest) (sdk.View, error) {
	positions, err := held(c, req.Params)
	if err != nil {
		return sdk.View{}, err
	}
	units := decimal.Zero
	for _, p := range positions {
		units = units.Add(p.Quantity)
	}
	return sdk.View{Nodes: []sdk.Element{
		heading("Probe holding"),
		textNode(sdk.W("Held: " + units.String())),
		button("Sell", sdk.ViewTarget("flow-sell", req.Params)),
	}}, nil
}

// flowSell is the sale form of the parameter instrumentId: the account and the portfolio, starting on the position of
// the scope that holds the most units, as the plugin's default, units, price, date (starting empty) and settlement,
// live, under the proceeds once units and price are given, and a submit that runs flow-sell with the view's
// parameters.
func flowSell(c *sdk.Call, req sdk.ViewRequest) (sdk.View, error) {
	positions, err := held(c, req.Params)
	if err != nil {
		return sdk.View{}, err
	}
	if len(positions) == 0 {
		return sdk.View{Nodes: []sdk.Element{textNode(sdk.W("Nothing held."))}}, nil
	}
	most := slices.MaxFunc(positions, func(a, b sdk.OpenPosition) int { return a.Quantity.Cmp(b.Quantity) })
	nodes := []sdk.Element{
		heading("Sell " + most.Symbol),
		textNode(sdk.W(said("Params", req.Params))),
		textNode(sdk.W(said("Values", req.Values))),
	}
	if t, ok := proceeds(most.Currency, req.Values); ok {
		nodes = append(nodes, stat("Proceeds", sdk.MoneyValue(t, most.Currency), nil))
	}
	var portfolioExtra map[string]any
	if most.PortfolioID != "" {
		portfolioExtra = map[string]any{"defaultValue": most.PortfolioID}
	}
	nodes = append(nodes, formNode(true, "Sell", new(sdk.ActionTarget("flow-sell", req.Params)),
		field("AccountField", "accountId", "Account", map[string]any{"defaultValue": most.AccountID}),
		field("PortfolioField", "portfolioId", "Portfolio", portfolioExtra),
		field("MoneyField", "units", "Units", map[string]any{"required": true}),
		field("MoneyField", "price", "Price", map[string]any{"required": true}),
		field("DateField", "date", "Date", nil),
		field("SelectField", "settlement", "Paid into", map[string]any{"options": []sdk.Option{
			{Value: "cash", Label: "The account's cash"}, {Value: "external", Label: "Outside Grodt"}}}),
	))
	return sdk.View{Nodes: nodes}, nil
}

// proceeds is units × price in currency, rounded half away from zero to the cent, when both values are decimals.
func proceeds(currency string, values map[string]string) (decimal.Decimal, bool) {
	return total(series{Currency: currency, Minor: 2}, values)
}

// sell sells units of the parameter instrumentId from the account (and portfolio) the values name, as they say,
// through the batch: a sell whose amount is the proceeds, which a kind valued by its plugin must give. Units that are
// not more than zero are a field error; a batch the core refuses, a message. Its key is the flow's, flow-sell/<key>,
// so the same sale sent twice in one flow is sold once, and in two flows twice; an action without a flow key fails.
func sell(c *sdk.Call, req sdk.ActionRequest) (sdk.ActionResult, error) {
	units, err := decimal.NewFromString(req.Values["units"])
	if err != nil || !units.IsPositive() {
		return sdk.FieldErrorsResult{Fields: map[string]string{"units": "Must be more than zero."}}, nil
	}
	if req.FlowKey == nil {
		return nil, errors.New("the action has no flow key")
	}
	positions, err := held(c, map[string]string{"instrumentId": req.Params["instrumentId"]})
	if err != nil {
		return nil, err
	}
	if len(positions) == 0 {
		return sdk.MessageResult{Text: "Not sold: nothing is held"}, nil
	}
	currency := positions[0].Currency
	amount, _ := proceeds(currency, req.Values)
	price, _ := decimal.NewFromString(req.Values["price"])
	b := &sdk.Batch{}
	b.CreateTransaction("flow-sell/"+*req.FlowKey, sdk.NewTransaction{
		Type: "sell", AccountID: req.Values["accountId"], PortfolioID: req.Values["portfolioId"], Date: req.Values["date"],
		InstrumentID: req.Params["instrumentId"], Quantity: &units, Price: &price,
		Amount: &sdk.Money{Amount: amount, Currency: currency}, Settlement: req.Values["settlement"],
	})
	var refusal *sdk.Refusal
	if _, err := c.Commit(b); errors.As(err, &refusal) {
		return sdk.MessageResult{Text: "Not sold: " + refusal.Reason}, nil
	} else if err != nil {
		return nil, err
	}
	return sdk.CloseResult{}, nil
}

// rawResult is an action result written as it is, for results the core must refuse.
type rawResult json.RawMessage

func (rawResult) ResultType() string             { return "raw" }
func (r rawResult) MarshalJSON() ([]byte, error) { return r, nil }
