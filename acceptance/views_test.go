package acceptance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// Views: a plugin describes what it shows as nodes, which the core reads strictly, writes
// the values of in the user's format, and the web app draws. The probe's views are panel, the Holding panel of its
// kind, and detail, which the panel's button opens (testdata/probe/main.go).

// probePanel is the kind the probe declares in these tests, with its view panel as the kind's Holding panel.
var probePanel = map[string]any{"probe-bond": map[string]any{"valuation": "plugin", "panel": "panel"}}

// viewMode writes the first line of the probe's file view-<name> in folder, which switches what the view answers.
func viewMode(t *testing.T, folder, name, line string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder, "view-"+name), []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// callView calls the view of the plugin id with params, and returns the status and the raw answer.
func callView(c *client, id, view string, params map[string]string) (int, json.RawMessage) {
	var out json.RawMessage
	return c.Do("POST", "/api/v1/plugins/"+id+"/views/"+view, map[string]any{"params": params}, &out), out
}

// viewsSetUp starts a server with the probe enabled, its kind's Holding panel its view panel, and returns its folder.
func viewsSetUp(t *testing.T) (*server, *client, string) {
	t.Helper()
	folder := probeWithKinds(t, probePanel)
	srv, c := start(t)
	enable(t, c, "probe")
	return srv, c, folder
}

// viewValue is a value as a view writes it: its text in the user's format, beside the plugin's raw value.
type viewValue struct {
	Text     string  `json:"text"`
	Amount   *string `json:"amount"`
	Currency *string `json:"currency"`
	Date     *string `json:"date"`
	Ratio    *string `json:"ratio"`
	Number   *string `json:"number"`
}

// viewTarget is where a view's button or row goes: a view, or an action, with its parameters.
type viewTarget struct {
	View   *string           `json:"view"`
	Action *string           `json:"action"`
	Params map[string]string `json:"params"`
}

// viewNode is a node of a view's answer these tests read: its type and the props they check. Children is raw
// because a node's children are words on some nodes and nodes on others.
type viewNode struct {
	Type  string    `json:"type"`
	Props viewProps `json:"props"`
}

type viewProps struct {
	Level    *int            `json:"level"`
	Justify  string          `json:"justify"`
	Variant  string          `json:"variant"`
	Tone     string          `json:"tone"`
	Gap      string          `json:"gap"`
	Align    string          `json:"align"`
	Size     string          `json:"size"`
	Figure   *viewFigure     `json:"figure"`
	Items    []viewItem      `json:"items"`
	OnPress  *viewTarget     `json:"onPress"`
	Children json.RawMessage `json:"children"`
}

type viewFigure struct {
	Text      []viewValue `json:"text"`
	Direction string      `json:"direction"`
}

type viewItem struct {
	Title   []viewValue `json:"title"`
	Detail  []viewValue `json:"detail"`
	Value   *viewNode   `json:"value"`
	OnPress *viewTarget `json:"onPress"`
}

// viewWords is n's children as words.
func viewWords(t *testing.T, n viewNode) []viewValue {
	t.Helper()
	var w []viewValue
	if err := json.Unmarshal(n.Props.Children, &w); err != nil {
		t.Fatalf("the children of %+v as words: %v", n, err)
	}
	return w
}

// viewChildren is n's children as nodes.
func viewChildren(t *testing.T, n viewNode) []viewNode {
	t.Helper()
	var nodes []viewNode
	if err := json.Unmarshal(n.Props.Children, &nodes); err != nil {
		t.Fatalf("the children of %+v as nodes: %v", n, err)
	}
	return nodes
}

// The panel is called with its parameters in the body, and answered as its nodes, each value written in the user's
// format beside the value the plugin gave; its button's target, called the same way, opens the other view.
func TestAViewIsCalledWithItsParamsAndAnsweredWithItsValuesWritten(t *testing.T) {
	t.Parallel()
	_, c, _ := viewsSetUp(t)
	out := apitest.Must[json.RawMessage](c, "POST", "/api/v1/plugins/probe/views/panel",
		map[string]any{"params": map[string]string{"instrumentId": "i-1", "series": "s-1"}}, http.StatusOK)
	var panel struct{ Nodes []viewNode }
	if err := json.Unmarshal(out, &panel); err != nil {
		t.Fatalf("the panel %s: %v", out, err)
	}
	if len(panel.Nodes) != 5 {
		t.Fatalf("the panel's nodes are %+v", panel.Nodes)
	}
	if heading := panel.Nodes[0]; heading.Type != "Heading" || heading.Props.Level == nil || *heading.Props.Level != 3 ||
		len(viewWords(t, heading)) != 1 || viewWords(t, heading)[0].Text != "Probe terms" {
		t.Errorf("the panel's heading is %+v", heading)
	}
	if text := panel.Nodes[1]; text.Type != "Text" || len(viewWords(t, text)) != 1 ||
		viewWords(t, text)[0].Text != "Params: instrumentId=i-1, series=s-1" {
		t.Errorf("the panel's text is %+v", text)
	}
	if stat := panel.Nodes[2]; stat.Type != "Inline" || stat.Props.Justify != "between" || len(viewChildren(t, stat)) != 2 {
		t.Fatalf("the panel's stat is %+v", stat)
	} else {
		children := viewChildren(t, stat)
		figure := children[1].Props.Figure
		if children[0].Type != "Text" || len(viewWords(t, children[0])) != 1 || viewWords(t, children[0])[0].Text != "Buy-back today" ||
			children[1].Type != "Figure" || figure == nil || len(figure.Text) != 1 || figure.Direction != "up" ||
			figure.Text[0].Text != "€1,234.50" || apitest.Text(figure.Text[0].Amount) != "1234.5" ||
			apitest.Text(figure.Text[0].Currency) != "EUR" {
			t.Errorf("the panel's stat is %+v (figure %+v)", stat, figure)
		}
	}
	list := panel.Nodes[3]
	if list.Type != "List" || len(list.Props.Items) != 2 {
		t.Fatalf("the panel's list is %+v", list)
	}
	if item := list.Props.Items[0]; len(item.Title) != 1 || item.Title[0].Text != "1 Dec 2026" ||
		apitest.Text(item.Title[0].Date) != "2026-12-01" || len(item.Detail) != 1 || item.Detail[0].Text != "Coupon" ||
		item.OnPress != nil || item.Value == nil || item.Value.Type != "Stack" || item.Value.Props.Gap != "hair" ||
		item.Value.Props.Align != "end" || len(viewChildren(t, *item.Value)) != 2 {
		t.Errorf("the panel's first item is %+v (value %+v)", item, item.Value)
	} else {
		stack := viewChildren(t, *item.Value)
		money := viewWords(t, stack[0])
		second := stack[1].Props.Figure
		if stack[0].Type != "Text" || len(money) != 1 || money[0].Text != "€30.00" ||
			apitest.Text(money[0].Amount) != "30" || apitest.Text(money[0].Currency) != "EUR" ||
			stack[1].Type != "Figure" || stack[1].Props.Size != "small" || second == nil ||
			len(second.Text) != 1 || second.Direction != "up" || second.Text[0].Text != "6.50%" ||
			apitest.Text(second.Text[0].Ratio) != "0.065" {
			t.Errorf("the panel's first item's value is %+v (money %+v, second %+v)", item.Value, money, stack[1])
		}
	}
	if item := list.Props.Items[1]; len(item.Title) != 1 || item.Title[0].Text != "Redemption" ||
		len(item.Detail) != 1 || item.Detail[0].Text != "15 Jan 2030" || apitest.Text(item.Detail[0].Date) != "2030-01-15" ||
		item.Value == nil || item.Value.Type != "Figure" || item.Value.Props.Figure == nil ||
		len(item.Value.Props.Figure.Text) != 1 || item.Value.Props.Figure.Direction != "down" ||
		item.Value.Props.Figure.Text[0].Text != "1,000.5" || apitest.Text(item.Value.Props.Figure.Text[0].Number) != "1000.5" ||
		item.OnPress == nil || apitest.Text(item.OnPress.View) != "detail" || len(item.OnPress.Params) != 1 ||
		item.OnPress.Params["part"] != "redemption" {
		t.Errorf("the panel's second item is %+v (value %+v)", item, item.Value)
	}
	if button := panel.Nodes[4]; button.Type != "Button" || button.Props.Variant != "secondary" ||
		len(viewWords(t, button)) != 1 || viewWords(t, button)[0].Text != "Details" || button.Props.OnPress == nil ||
		apitest.Text(button.Props.OnPress.View) != "detail" || len(button.Props.OnPress.Params) != 2 ||
		button.Props.OnPress.Params["instrumentId"] != "i-1" || button.Props.OnPress.Params["part"] != "terms" {
		t.Errorf("the panel's button is %+v (target %+v)", button, button.Props.OnPress)
	}

	// In another user's format.
	locale := "de-DE"
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{Locale: &locale}, http.StatusOK)
	out = apitest.Must[json.RawMessage](c, "POST", "/api/v1/plugins/probe/views/panel",
		map[string]any{"params": nil}, http.StatusOK)
	for _, text := range []string{`"text":"1.234,50` + " " + `€"`, `"text":"01.12.2026"`, `"text":"6,50` + " " + `%"`, `"text":"Params: none"`} {
		if !strings.Contains(string(out), text) {
			t.Errorf("in de-DE the panel holds no %s: %s", text, out)
		}
	}

	// The button's target, as the web app calls it.
	detail := apitest.Must[struct{ Nodes []viewNode }](c, "POST", "/api/v1/plugins/probe/views/detail",
		map[string]any{"params": map[string]string{"instrumentId": "i-1", "part": "terms"}}, http.StatusOK)
	if len(detail.Nodes) != 2 || len(viewWords(t, detail.Nodes[1])) != 1 ||
		viewWords(t, detail.Nodes[1])[0].Text != "Params: instrumentId=i-1, part=terms" {
		t.Errorf("the detail view = %+v", detail)
	}
	// Without a body, it has no parameters.
	detail = apitest.Must[struct{ Nodes []viewNode }](c, "POST", "/api/v1/plugins/probe/views/detail", nil, http.StatusOK)
	apitest.Equal(t, "the detail view without a body's text", viewWords(t, detail.Nodes[1])[0].Text, "Params: none")
}

// A view that breaks the schema is refused naming the key: the answer is 502 plugin_failed naming the plugin and
// the key, and the next good view is answered.
func TestAViewThatBreaksTheSchemaIsRefusedNamingTheKey(t *testing.T) {
	t.Parallel()
	_, c, folder := viewsSetUp(t)
	viewMode(t, folder, "panel", `nodes [{"type":"Pill","props":{}}]`)
	wantPluginError(t, c, "POST", "/api/v1/plugins/probe/views/panel", nil, http.StatusBadGateway, "plugin_failed", "probe",
		`The plugin's view is not valid: nodes.0.type: unknown component "Pill".`)
	viewMode(t, folder, "panel", `nodes [{"type":"Heading","props":{"level":3,"children":[{"text":"Fixed"}]}}]`)
	out := apitest.Must[json.RawMessage](c, "POST", "/api/v1/plugins/probe/views/panel", map[string]any{"params": nil}, http.StatusOK)
	if !sameJSON(t, out, []byte(`{"nodes":[{"type":"Heading","props":{"level":3,"children":[{"text":"Fixed"}]}}]}`)) {
		t.Errorf("a good view again = %s", out)
	}
}

// A view that fails, does not answer within 5 s, or whose plugin is down is said so, naming the plugin; a view the
// plugin does not have, or of a plugin the user has not enabled, is not found; a body that is not valid is refused.
// measures time: it asserts a 5 s timeout takes 5-8 s
func TestAViewThatCannotBeShownIsSaidSo(t *testing.T) {
	_, c, folder := viewsSetUp(t)
	pluginError := func(name string, wantStatus int, code, message string) {
		t.Helper()
		wantPluginError(t, c, "POST", "/api/v1/plugins/probe/views/panel", nil, wantStatus, code, "probe", message)
	}
	viewMode(t, folder, "panel", "fail no terms for this series")
	pluginError("a view that fails", http.StatusBadGateway, "plugin_failed", "The plugin failed: no terms for this series")

	viewMode(t, folder, "panel", "hang")
	began := time.Now()
	pluginError("a view that does not answer", http.StatusBadGateway, "plugin_failed", "The plugin failed: probe did not answer within 5s")
	if took := time.Since(began); took < 5*time.Second || took > 8*time.Second {
		t.Errorf("a view that does not answer took %v, want about 5s", took)
	}

	for _, path := range []string{"/api/v1/plugins/probe/views/missing", "/api/v1/plugins/probe/views/Panel",
		"/api/v1/plugins/nobody/views/panel"} {
		c.Want("POST", path, nil, http.StatusNotFound)
	}
	for body, field := range map[string]string{`{"params":{"instrumentId":1}}`: "params.instrumentId", `{"param":{}}`: "param"} {
		c.WantError(t, "POST", "/api/v1/plugins/probe/views/detail", json.RawMessage(body), http.StatusBadRequest, "bad_request", field)
	}
	c.WantInvalid(t, "POST", "/api/v1/plugins/probe/views/detail", map[string]any{"params": map[string]string{"instrument-id": "x"}},
		"params.instrument-id", "must be a key matching ^[a-z][a-zA-Z0-9]{0,47}$")

	// Down: its process cannot start again.
	viewMode(t, folder, "panel", "")
	if err := os.WriteFile(filepath.Join(folder, "misbehave"), []byte("api-3"), 0o644); err != nil {
		t.Fatal(err)
	}
	c.Want("POST", "/api/v1/plugins/probe/routes/crash", nil, http.StatusOK)
	waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "failed" })
	pluginError("a plugin that is down", http.StatusServiceUnavailable, "plugin_unavailable", "This plugin is enabled but not running.")

	// Not enabled for the user: as if it did not exist.
	c.Want("POST", "/api/v1/plugins/probe/disable", nil, http.StatusOK)
	c.Want("POST", "/api/v1/plugins/probe/views/panel", nil, http.StatusNotFound)
}

// The Holding screen of an instrument of the probe's kind names the panel to draw; one of a kind without a panel, or of
// a plugin the user has not enabled, and an equity's, name none.
func TestTheHoldingScreenNamesItsKindsPanel(t *testing.T) {
	t.Parallel()
	srv, c, folder := viewsSetUp(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	bond := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	xyz := addInstrument(t, srv, "equity", "XYZ", "XETR", "EUR", "XYZ Corp")
	main := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Main", "EUR")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, nil, today, "10000", "EUR", ""))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, nil, today, bond, "10", "100", "cash"),
		map[string]any{"amount": map[string]any{"amount": "1000", "currency": "EUR"}}))
	apitest.PostTransaction(t, c, apitest.Trade("buy", main, nil, today, xyz, "1", "50", "cash"))

	panel := func(instrument string) *api.Panel {
		t.Helper()
		var h api.HoldingScreen
		c.Do("GET", "/api/v1/screens/holding/"+instrument+"?accountId="+main.ID.String(), nil, &h)
		return h.Panel
	}
	if p := panel(bond); p == nil || *p != (api.Panel{PluginID: "probe", Plugin: "Probe", View: "panel"}) {
		t.Errorf("the bond's panel is %+v", p)
	}
	if p := panel(xyz); p != nil {
		t.Errorf("the equity's panel is %+v, want none", p)
	}

	editManifest(t, folder, func(m map[string]any) {
		m["instrumentKinds"] = map[string]any{"probe-bond": map[string]any{"valuation": "plugin"}}
	})
	apitest.Eventually(t, 10*time.Second, "the bond's panel to be gone once its kind names none", func() (bool, string) {
		p := panel(bond)
		return p == nil, fmt.Sprintf("%+v", p)
	})
}
