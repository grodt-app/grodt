package acceptance

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// A plugin's flow in Add transaction: an entry its manifest declares opens its first view,
// whose forms send their fields' values to the plugin's views and actions, and an action answers a result the frame
// follows. The probe's entry opens flow-search, whose rows open flow-buy, whose submit runs the action flow-buy
// (testdata/probe/flow.go).

// probeEntry is the probe's entry in Add transaction in these tests.
var probeEntry = map[string]any{"probe-bond": map[string]any{"label": "Probe bond", "view": "flow-search"}}

// viewAnswer is a view's answer these tests read: its nodes, each as JSON.
type viewAnswer struct{ Nodes []json.RawMessage }

// actionMode writes the first line of the probe's file action-<name> in folder, which switches what the action answers.
func actionMode(t *testing.T, folder, name, line string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder, "action-"+name), []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// runAction runs the action of the plugin id in the flow flowKey ("" for none) with params and values, and returns the
// status and the raw answer.
func runAction(c *client, id, action, flowKey string, params, values map[string]string) (int, json.RawMessage) {
	var out json.RawMessage
	body := map[string]any{"params": params, "values": values}
	if flowKey != "" {
		body["flowKey"] = flowKey
	}
	return c.Do("POST", "/api/v1/plugins/"+id+"/actions/"+action, body, &out), out
}

// flowSetUp starts a server with the probe, its kind probe-bond and its entry, and Adam with €1,000 in the account
// Bonds; unless enabled is false, the probe is enabled for him. It returns his client, the server, the probe's folder,
// the account and his today.
func flowSetUp(t *testing.T, enabled bool) (*client, *server, string, api.Account, string) {
	t.Helper()
	folder := probeWithKinds(t, probeBond)
	editManifest(t, folder, func(m map[string]any) { m["transactionEntries"] = probeEntry })
	srv, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	a := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Treasury"), "Bonds", "EUR")
	apitest.PostTransaction(t, c, apitest.DepositBody(a, today, "1000", "EUR"))
	if enabled {
		enable(t, c, "probe")
	}
	return c, srv, folder, a, today
}

// A live form's view is called with the values of its fields beside its parameters, and answers from them: the
// search finds by its query, and the purchase form shows its total, exact, without anything being bought.
func TestAFlowsViewIsCalledWithTheValuesOfItsFields(t *testing.T) {
	t.Parallel()
	c, _, _, a, _ := flowSetUp(t, true)
	search := apitest.Must[viewAnswer](c, "POST", "/api/v1/plugins/probe/views/flow-search", map[string]any{
		"params": map[string]string{"accountId": a.ID.String()}, "values": map[string]string{"query": "2035"}}, http.StatusOK)
	if len(search.Nodes) != 5 || !strings.Contains(string(search.Nodes[2]), "Values: query=2035") ||
		!sameJSON(t, search.Nodes[3], []byte(`{"type":"Form","props":{"onChange":true,"children":[{"type":"TextField","props":{"name":"query","label":[{"text":"Search"}]}}]}}`)) ||
		strings.Count(string(search.Nodes[4]), `"title"`) != 1 || !strings.Contains(string(search.Nodes[4]), `"text":"PB2035"`) ||
		!strings.Contains(string(search.Nodes[4]), `"onPress":{"view":"flow-buy","params":{"accountId":"`+a.ID.String()+`","series":"PB2035"}}`) {
		t.Errorf("the search for 2035 answered %s", search.Nodes)
	}

	params := map[string]string{"series": "PB2030", "accountId": a.ID.String()}
	buy := apitest.Must[viewAnswer](c, "POST", "/api/v1/plugins/probe/views/flow-buy", map[string]any{"params": params,
		"values": map[string]string{"units": "2.5", "price": "99.995"}}, http.StatusOK)
	if len(buy.Nodes) != 5 {
		t.Fatalf("the purchase form = %s", buy.Nodes)
	}
	if !strings.Contains(string(buy.Nodes[2]), "Values: price=99.995, units=2.5") {
		t.Errorf("the purchase form was called with %s", buy.Nodes[2])
	}
	wantFields := []struct{ kind, name, label, defaultValue, required string }{
		{"AccountField", "accountId", "Account", "", ""},
		{"PortfolioField", "portfolioId", "Portfolio", "", ""},
		{"MoneyField", "units", "Units", "", "true"},
		{"MoneyField", "price", "Price", "100", "true"},
		{"DateField", "date", "Date", "", "true"},
		{"SelectField", "settlement", "Paid from", "", ""},
		{"TextField", "note", "Note", "", ""},
	}
	var form struct {
		Type  string `json:"type"`
		Props struct {
			OnChange bool        `json:"onChange"`
			OnSubmit *viewTarget `json:"onSubmit"`
			Children []struct {
				Type  string `json:"type"`
				Props struct {
					Name         string      `json:"name"`
					Label        []viewValue `json:"label"`
					DefaultValue string      `json:"defaultValue"`
					Required     *bool       `json:"required"`
					Children     []viewValue `json:"children"`
				} `json:"props"`
			} `json:"children"`
		} `json:"props"`
	}
	if err := json.Unmarshal(buy.Nodes[4], &form); err != nil {
		t.Fatalf("the purchase form %s: %v", buy.Nodes[4], err)
	}
	if form.Type != "Form" || !form.Props.OnChange || len(form.Props.Children) != len(wantFields)+1 {
		t.Fatalf("the purchase form is %+v", form)
	}
	for i, w := range wantFields {
		f := form.Props.Children[i]
		label, required := "", ""
		if len(f.Props.Label) == 1 {
			label = f.Props.Label[0].Text
		}
		if f.Props.Required != nil {
			required = strconv.FormatBool(*f.Props.Required)
		}
		if f.Type != w.kind || f.Props.Name != w.name || label != w.label ||
			f.Props.DefaultValue != w.defaultValue || required != w.required {
			t.Errorf("the purchase form's field %d is %+v, want %s %s %q", i, f, w.kind, w.name, w.label)
		}
	}
	if submit := form.Props.Children[len(wantFields)]; submit.Type != "Submit" || len(submit.Props.Children) != 1 ||
		submit.Props.Children[0].Text != "Buy" {
		t.Errorf("the purchase form's submit is %+v", submit)
	}
	if target := form.Props.OnSubmit; target == nil || apitest.Text(target.Action) != "flow-buy" ||
		target.View != nil || len(target.Params) != 2 || target.Params["accountId"] != a.ID.String() || target.Params["series"] != "PB2030" {
		t.Errorf("the purchase form's onSubmit is %+v", form.Props.OnSubmit)
	}
	// 2.5 × 99.995 = 249.9875, rounded half away from zero.
	if !strings.Contains(string(buy.Nodes[3]), `"text":"Total"`) ||
		!strings.Contains(string(buy.Nodes[3]), `"text":"€249.99","amount":"249.99","currency":"EUR"`) {
		t.Errorf("the total is %s", buy.Nodes[3])
	}
	rows := apitest.Transactions(t, c, "/api/v1/transactions")
	apitest.Equal(t, "the transactions after the live form", len(rows), 1)

	c.WantInvalid(t, "POST", "/api/v1/plugins/probe/views/flow-buy", map[string]any{"params": params,
		"values": map[string]string{"face-amount": "1"}}, "values.face-amount")
	c.WantError(t, "POST", "/api/v1/plugins/probe/views/flow-buy", json.RawMessage(`{"values":{"units":2.5}}`),
		http.StatusBadRequest, "bad_request", "values.units")
}

// The purchase's action runs with its parameters and the fields' values: units of zero answer a field error, a buy
// the cash guard refuses answers a message, and neither writes anything; a good one is bought through the batch, with
// the amount and price exactly as sent, and answers close; the same one again in the same flow buys nothing more.
func TestAnActionRunsWithTheValuesAndAnswersItsResult(t *testing.T) {
	t.Parallel()
	c, _, _, a, today := flowSetUp(t, true)
	params := map[string]string{"series": "PB2030"}
	values := func(units string) map[string]string {
		return map[string]string{"accountId": a.ID.String(), "units": units, "price": "99.995", "date": today,
			"settlement": "cash", "note": "From the flow"}
	}
	for _, step := range []struct{ name, units, want string }{
		{"units of zero", "0", `{"type":"fieldErrors","fields":{"units":"Must be more than zero."}}`},
		{"no units", "", `{"type":"fieldErrors","fields":{"units":"Must be more than zero."}}`},
	} {
		if status, out := runAction(c, "probe", "flow-buy", "flow-1", params, values(step.units)); status != http.StatusOK || !sameJSON(t, out, []byte(step.want)) {
			t.Errorf("%s: %d %s, want %s", step.name, status, out, step.want)
		}
	}
	message := apitest.Must[struct{ Type, Text string }](c, "POST", "/api/v1/plugins/probe/actions/flow-buy", map[string]any{"params": params, "values": values("20"),
		"flowKey": "flow-1"}, http.StatusOK)
	if message.Type != "message" || !strings.HasPrefix(message.Text, "Not bought: ") {
		t.Errorf("a buy beyond the cash = %+v, want a message", message)
	}
	apitest.Equal(t, "the transactions after the refused actions", len(apitest.Transactions(t, c, "/api/v1/transactions")), 1)

	for range 2 { // the second is a duplicate of the first
		if status, out := runAction(c, "probe", "flow-buy", "flow-1", params, values("2.5")); status != http.StatusOK || !sameJSON(t, out, []byte(`{"type":"close"}`)) {
			t.Fatalf("the buy = %d %s, want close", status, out)
		}
	}
	rows := apitest.Transactions(t, c, "/api/v1/transactions?type=buy")
	if len(rows) != 1 {
		t.Fatalf("the buys are %+v, want one", rows)
	}
	if b := rows[0]; b.Source != "probe" || b.AccountID != a.ID.String() || b.Date != today || *b.Quantity != "2.5" ||
		*b.Price != "99.995" || b.Amount != (apitest.Money{Amount: "249.99", Currency: "EUR"}) || b.Settlement != "cash" {
		t.Errorf("the buy is %+v", b)
	}
	apitest.WantCash(t, c, "/api/v1/cash?accountId="+a.ID.String(), a.ID.String()+" EUR 750.01")
}

// A form's account and portfolio fields offer only the user's own, and the plugin receives the ids chosen: the core
// refuses, before the plugin is called, an id under an account's or a portfolio's name that is not one of the user's
// own, whether another user's, an unknown one or not an id, in an action and in a live view alike; and the parameters
// a flow is opened with are checked as its values are, on params.<name>, so that the plugin is never handed another
// user's.
func TestAFlowsValuesAndParamsAreTheUsersOwn(t *testing.T) {
	t.Parallel()
	c, srv, _, a, today := flowSetUp(t, true)
	savings := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Savings", "EUR")
	pension := apitest.AddPortfolio(t, c, "Pension", "EUR")
	eve := user(t, srv, "Eve")
	evesAccount := apitest.AddAccount(t, eve, apitest.AddBrokerage(t, eve, "Eve's broker"), "Eve's", "EUR")
	evesPortfolio := apitest.AddPortfolio(t, eve, "Eve's plans", "EUR")
	const unknown = "6f1c2d3e-4b5a-4c6d-8e7f-0a1b2c3d4e5f"

	params := map[string]string{"series": "PB2030", "accountId": a.ID.String()}
	values := map[string]string{"accountId": savings.ID.String(), "units": "2", "price": "100", "date": today, "settlement": "external"}
	over := func(base, more map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range base {
			out[k] = v
		}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	for i, step := range []struct {
		name, where string // where a field goes: a value of the form, or the flow's parameters
		own         map[string]string
		field, want string
	}{
		// A value: the account or portfolio field of the form.
		{"another user's account", "values", map[string]string{"accountId": evesAccount.ID.String()},
			"values.accountId", "must be one of your accounts"},
		{"an unknown account", "values", map[string]string{"accountId": unknown}, "values.accountId", "must be one of your accounts"},
		{"an account that is not an id", "values", map[string]string{"accountId": "Savings"}, "values.accountId", "must be one of your accounts"},
		{"a portfolio as the account", "values", map[string]string{"accountId": pension.ID.String()}, "values.accountId", "must be one of your accounts"},
		{"another user's account under another account's name", "values", map[string]string{"toAccountId": evesAccount.ID.String()},
			"values.toAccountId", "must be one of your accounts"},
		{"another user's portfolio", "values", map[string]string{"portfolioId": evesPortfolio.ID.String()},
			"values.portfolioId", "must be one of your portfolios"},
		{"an unknown portfolio", "values", map[string]string{"portfolioId": unknown}, "values.portfolioId", "must be one of your portfolios"},
		{"an account as the portfolio", "values", map[string]string{"portfolioId": savings.ID.String()},
			"values.portfolioId", "must be one of your portfolios"},
		// A parameter: what the flow was opened with.
		{"another user's account, as a parameter", "params", map[string]string{"accountId": evesAccount.ID.String()},
			"params.accountId", "must be one of your accounts"},
		{"another user's account under another account's name, as a parameter", "params", map[string]string{"fromAccountId": evesAccount.ID.String()},
			"params.fromAccountId", "must be one of your accounts"},
		{"an account that is not an id, as a parameter", "params", map[string]string{"accountId": "Savings"},
			"params.accountId", "must be one of your accounts"},
		{"another user's portfolio, as a parameter", "params", map[string]string{"portfolioId": evesPortfolio.ID.String()},
			"params.portfolioId", "must be one of your portfolios"},
		{"an account as the portfolio, as a parameter", "params", map[string]string{"portfolioId": a.ID.String()},
			"params.portfolioId", "must be one of your portfolios"},
	} {
		for _, at := range []struct{ path, flowKey string }{{"actions/flow-buy", "flow-" + strconv.Itoa(i)}, {"views/flow-buy", ""}} {
			body := map[string]any{"params": params, "values": values}
			if step.where == "values" {
				body["values"] = over(values, step.own)
			} else {
				body["params"] = over(params, step.own)
			}
			if at.flowKey != "" {
				body["flowKey"] = at.flowKey
			}
			status, _, e := apitest.Call[api.ErrorDetail](c, "POST", "/api/v1/plugins/probe/"+at.path, body)
			if status != http.StatusUnprocessableEntity || e.Code != "validation_failed" || len(e.Fields) != 1 || e.Fields[step.field] != step.want {
				t.Errorf("%s, %s: POST = %d %+v, want 422 on %s: %s", step.name, at.path, status, e, step.field, step.want)
			}
		}
	}
	if rows := apitest.Transactions(t, c, "/api/v1/transactions"); len(rows) != 1 {
		t.Fatalf("refused calls wrote %d transactions", len(rows)-1)
	}

	// The user's own: the live view is called with them, and the buy is made in the account and portfolio chosen, not
	// those the flow was opened from; the parameters pass too, and the buy is made from the values.
	own := over(values, map[string]string{"portfolioId": pension.ID.String()})
	view := apitest.Must[viewAnswer](c, "POST", "/api/v1/plugins/probe/views/flow-buy", map[string]any{"params": params, "values": own}, http.StatusOK)
	if len(view.Nodes) < 3 || !strings.Contains(string(view.Nodes[2]), "Values: accountId="+savings.ID.String()+", date="+today+
		", portfolioId="+pension.ID.String()+", price=100, settlement=external, units=2") {
		t.Errorf("the live view with the user's own = %s", view.Nodes)
	}
	if status, out := runAction(c, "probe", "flow-buy", "flow-own", params, own); status != http.StatusOK || !sameJSON(t, out, []byte(`{"type":"close"}`)) {
		t.Fatalf("the buy with the user's own = %d %s, want close", status, out)
	}
	if status, out := runAction(c, "probe", "flow-buy", "flow-own-params", over(params, map[string]string{"portfolioId": pension.ID.String()}),
		over(values, map[string]string{"accountId": a.ID.String()})); status != http.StatusOK || !sameJSON(t, out, []byte(`{"type":"close"}`)) {
		t.Fatalf("the buy with the user's own params = %d %s, want close", status, out)
	}
	rows := apitest.Transactions(t, c, "/api/v1/transactions?type=buy")
	for _, want := range []struct {
		account   string
		portfolio *string
	}{
		{savings.ID.String(), new(pension.ID.String())},
		{a.ID.String(), nil},
	} {
		i := slices.IndexFunc(rows, func(x apitest.Txn) bool { return x.AccountID == want.account })
		if i < 0 || (rows[i].PortfolioID == nil) != (want.portfolio == nil) ||
			(want.portfolio != nil && *rows[i].PortfolioID != *want.portfolio) || rows[i].Amount != (apitest.Money{Amount: "200.00", Currency: "EUR"}) {
			t.Errorf("the buys are %+v, want one of €200.00 in %s %v", rows, want.account, want.portfolio)
		}
	}
}

// One key per flow: the same buy sent twice in one flow, as by a repeated click or a retry, buys once, and sent in
// another flow buys again. A flow key past its rule is refused before the plugin is called.
func TestAFlowsKeyMakesOneBuyPerFlow(t *testing.T) {
	t.Parallel()
	c, _, _, a, today := flowSetUp(t, true)
	params := map[string]string{"series": "PB2030", "accountId": a.ID.String()}
	values := map[string]string{"accountId": a.ID.String(), "units": "2.5", "price": "99.995", "date": today, "settlement": "cash"}
	for _, flow := range []string{"first-flow", "first-flow", "second-flow", "second-flow"} {
		if status, out := runAction(c, "probe", "flow-buy", flow, params, values); status != http.StatusOK || !sameJSON(t, out, []byte(`{"type":"close"}`)) {
			t.Fatalf("the buy in %s = %d %s, want close", flow, status, out)
		}
	}
	rows := apitest.Transactions(t, c, "/api/v1/transactions?type=buy")
	apitest.Equal(t, "the buys of the same buy in two flows", len(rows), 2)
	apitest.WantCash(t, c, "/api/v1/cash?accountId="+a.ID.String(), a.ID.String()+" EUR 500.02")

	for _, key := range []string{"", strings.Repeat("k", 65), "a flow", "flöw", "flow/1"} {
		c.WantInvalid(t, "POST", "/api/v1/plugins/probe/actions/flow-buy", map[string]any{"params": params, "values": values, "flowKey": key}, "flowKey")
	}
	if status, out := runAction(c, "probe", "flow-buy", strings.Repeat("k", 62)+"-_", params, values); status != http.StatusOK || !sameJSON(t, out, []byte(`{"type":"close"}`)) {
		t.Errorf("a flow key of 64 characters = %d %s, want close", status, out)
	}
}

// An action's result is read strictly: one that breaks the schema is refused, naming the plugin and the key; the other
// results are sdk/ui's tables.
func TestAnActionResultThatBreaksTheSchemaIsRefusedNamingTheKey(t *testing.T) {
	t.Parallel()
	c, _, folder, _, _ := flowSetUp(t, true)
	actionMode(t, folder, "flow-buy", `result {"type":"redirect","to":"/"}`)
	wantPluginError(t, c, "POST", "/api/v1/plugins/probe/actions/flow-buy", nil, http.StatusBadGateway, "plugin_failed", "probe",
		`The plugin's action result is not valid: type: must be one of "close", "fieldErrors", "message", "refresh", "view".`)
}

// A form in a view is read as strictly as any node, naming the key of what is wrong; the other keys are sdk/ui's.
func TestAFormThatBreaksTheSchemaIsRefusedNamingTheKey(t *testing.T) {
	t.Parallel()
	c, _, folder, _, _ := flowSetUp(t, true)
	viewMode(t, folder, "flow-buy", `nodes [{"type":"TextField","props":{"name":"a","label":[{"text":"A"}]}}]`)
	c.WantError(t, "POST", "/api/v1/plugins/probe/views/flow-buy", nil, http.StatusBadGateway, "plugin_failed", "",
		`The plugin's view is not valid: nodes.0: must be inside a Form.`)
}

// An action that fails is said so, naming the plugin; one the plugin does not have, or of a plugin the user has not
// enabled, is not found; values that break the rules are refused before the plugin is called.
func TestAnActionThatCannotRunIsSaidSo(t *testing.T) {
	t.Parallel()
	c, _, folder, _, _ := flowSetUp(t, true)
	actionMode(t, folder, "flow-buy", "fail the catalogue is closed")
	wantPluginError(t, c, "POST", "/api/v1/plugins/probe/actions/flow-buy", nil, http.StatusBadGateway, "plugin_failed", "probe",
		"The plugin failed: the catalogue is closed")
	for _, path := range []string{"/api/v1/plugins/probe/actions/missing", "/api/v1/plugins/probe/actions/Flow-buy",
		"/api/v1/plugins/nobody/actions/flow-buy", "/api/v1/plugins/probe/actions/flow-search"} {
		c.Want("POST", path, nil, http.StatusNotFound)
	}
	c.WantError(t, "POST", "/api/v1/plugins/probe/actions/flow-buy", map[string]any{"value": map[string]string{}},
		http.StatusBadRequest, "bad_request", "value")
	values := map[string]string{"note": strings.Repeat("x", 501)}
	c.WantInvalid(t, "POST", "/api/v1/plugins/probe/actions/flow-buy", map[string]any{"values": values}, "values.note",
		"must be at most 500 characters")
	c.Want("POST", "/api/v1/plugins/probe/disable", nil, http.StatusOK)
	actionMode(t, folder, "flow-buy", `result {"type":"close"}`)
	c.Want("POST", "/api/v1/plugins/probe/actions/flow-buy", nil, http.StatusNotFound)
}
