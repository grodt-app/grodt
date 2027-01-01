package sdk_test

// The plugin guide's examples (GUIDE.md): three plugins, which together register one handler of every kind the SDK
// has. `go vet` and `go test` build this file, and TestGuideQuotesItsExamples checks that every Go block of the guide
// is a piece of it, so that what the guide shows compiles.
//
//   - fixed, a per-user plugin with a plugin-valued kind: views, a live form, an action that commits a batch, a
//     Holding panel, an Account panel, an owner job that converges, a system job that fills a shared collection, a
//     route and the valuation handler;
//   - demo-quotes, an installation plugin: a market-data provider;
//   - folder, an installation plugin: a backup destination.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/sdktest"
)

// The plugin fixed: fixed-rate notes, bought at par, paying a yearly interest each 31 December.

// ExampleServe is the plugin's main.
func ExampleServe() {
	sdk.Serve(func(p *sdk.Plugin) {
		p.View("home", home)
		p.View("buy", buyView)
		p.Action("buy", buy)
		p.View("panel", holdingPanel)
		p.View("account", accountPanel)
		p.Job("interest", interest)
		p.Job("rates", fetchRates)
		p.InstrumentKind("fixed-rate", valueNotes)
		p.Route("summary", summary)
	})
}

// home is the view of the navigation entry: the notes held today, and a button that opens the purchase.
func home(c *sdk.Call, _ sdk.ViewRequest) (sdk.View, error) {
	today, err := c.Today()
	if err != nil {
		return sdk.View{}, err
	}
	if today == "" { // the owner has not chosen a time zone yet
		return sdk.View{Nodes: []sdk.Element{sdk.Node{Type: "Text", Props: map[string]any{"children": sdk.W("Choose your time zone in Settings first.")}}}}, nil
	}
	positions, err := c.Positions(today)
	if err != nil {
		return sdk.View{}, err
	}
	nodes := []sdk.Element{sdk.Node{Type: "Heading", Props: map[string]any{"level": 2, "children": sdk.W("Fixed-rate notes")}}}
	if len(positions) > 0 {
		items := []map[string]any{}
		for _, p := range positions {
			held := sdk.MoneyValue(p.Quantity, p.Currency)
			items = append(items, map[string]any{"title": sdk.W(p.Symbol),
				"value": sdk.Node{Type: "Text", Props: map[string]any{"children": sdk.Words{held}}}})
		}
		nodes = append(nodes, sdk.Node{Type: "List", Props: map[string]any{"items": items}})
	}
	nodes = append(nodes, sdk.Node{Type: "Button", Props: map[string]any{"children": sdk.W("Buy a note"), "onPress": sdk.ViewTarget("buy", nil)}})
	return sdk.View{Nodes: nodes}, nil
}

// overview is the plugin's tab: a header whose button opens the purchase in a sheet, and a section listing a note held.
func overview(_ *sdk.Call, _ sdk.ViewRequest) (sdk.View, error) {
	tax := decimal.NewFromInt(48364)
	return sdk.View{Nodes: []sdk.Element{
		sdk.PageHeader{Title: sdk.W("Fixed-rate notes"), Action: sdk.IconButton{Icon: "plus", Label: sdk.W("Buy a note"), OnPress: sdk.ViewTarget("buy", nil).InSheet("Buy a note")}},
		sdk.Section{Title: sdk.W("Held"), Badge: sdk.Badge{Children: sdk.W("Today")}, Children: []sdk.Element{
			sdk.List{Items: []sdk.ListItem{{
				Title: sdk.W("Note 2026"),
				Value: sdk.Stack{Children: []sdk.Element{
					sdk.Text{Children: sdk.W("At par")},
					sdk.Text{Children: sdk.Words{sdk.TextValue("Tax "), sdk.MoneyValue(tax, "HUF")}},
				}},
			}}},
		}},
	}}, nil
}

// buyView is the purchase: a live form, which shows the yearly interest as the user types.
func buyView(_ *sdk.Call, req sdk.ViewRequest) (sdk.View, error) {
	form := sdk.Form{
		OnChange: true,
		OnSubmit: sdk.ActionTarget("buy", nil),
		Children: []sdk.Element{
			sdk.AccountField{Name: "accountId", Label: sdk.W("Account")},
			sdk.PortfolioField{Name: "portfolioId", Label: sdk.W("Portfolio")},
			sdk.TextField{Name: "symbol", Label: sdk.W("Note's code"), Required: true},
			sdk.SelectField{Name: "currency", Label: sdk.W("Currency"),
				Options: []sdk.Option{{Value: "EUR", Label: "Euro"}, {Value: "HUF", Label: "Forint"}}},
			sdk.MoneyField{Name: "amount", Label: sdk.W("Amount paid"), Required: true},
			sdk.MoneyField{Name: "rate", Label: sdk.W("Yearly rate, %"), Required: true},
			sdk.DateField{Name: "date", Label: sdk.W("Bought on")},
			sdk.Submit{Children: sdk.W("Buy")},
		},
	}
	nodes := []sdk.Element{sdk.Heading{Level: 2, Children: sdk.W("Buy a note")}}
	if amount, rate, ok := amountAndRate(req.Values); ok {
		yearly := amount.Mul(rate).Div(decimal.NewFromInt(100)).Round(2)
		nodes = append(nodes, sdk.Total{Label: sdk.W("Interest a year"),
			Value: sdk.Words{sdk.MoneyValue(yearly, req.Values["currency"])}})
	}
	return sdk.View{Nodes: append(nodes, form)}, nil
}

// amountAndRate reads the form's amount and rate, which the web app sends as exact decimal strings, and says whether
// both are there and above zero. A field left empty is not in the values at all.
func amountAndRate(values map[string]string) (amount, rate decimal.Decimal, ok bool) {
	amount, err1 := decimal.NewFromString(values["amount"])
	rate, err2 := decimal.NewFromString(values["rate"])
	ok = err1 == nil && err2 == nil && amount.IsPositive() && rate.IsPositive() && values["currency"] != ""
	return amount, rate, ok
}

// purchase is what the plugin keeps about a buy, in its collection purchases, under the buy's creation key, where
// each lot of the buy finds it (Lot.Key).
type purchase struct {
	Rate decimal.Decimal `json:"rate"` // yearly, in percent
	Date string          `json:"date"` // an indexed field of the collection: YYYY-MM-DD
}

// buy commits the purchase: the instrument, then one batch with the buy and its purchase document.
func buy(c *sdk.Call, req sdk.ActionRequest) (sdk.ActionResult, error) {
	v := req.Values
	amount, rate, ok := amountAndRate(v)
	switch {
	case !ok:
		return sdk.FieldErrorsResult{Fields: map[string]string{"amount": "Enter an amount and a rate above zero."}}, nil
	case v["symbol"] == "" || v["date"] == "":
		return sdk.FieldErrorsResult{Fields: map[string]string{"symbol": "Enter the note's code and the date."}}, nil
	case req.FlowKey == nil:
		return sdk.MessageResult{Text: "Open the purchase again from its entry."}, nil
	}
	id, err := c.CreateInstrument(sdk.NewInstrument{Kind: "fixed-rate", Symbol: v["symbol"],
		Currency: v["currency"], Name: "Fixed-rate note " + v["symbol"]})
	if err != nil {
		return nil, err
	}
	key := "buy/" + *req.FlowKey // a second click in this flow is a duplicate; another flow buys again
	price := decimal.NewFromInt(1)
	b := &sdk.Batch{}
	b.CreateTransaction(key, sdk.NewTransaction{
		Type: "buy", AccountID: v["accountId"], PortfolioID: v["portfolioId"], Date: v["date"],
		InstrumentID: id, Quantity: &amount, Price: &price,
		Amount:     &sdk.Money{Amount: amount, Currency: v["currency"]}, // a plugin-valued kind gives its amount
		Settlement: "cash",
	})
	b.PutDocument("purchases", key, purchase{Rate: rate, Date: v["date"]})
	if _, err := c.Commit(b); err != nil {
		var refused *sdk.Refusal
		if errors.As(err, &refused) && refused.Code == "insufficient_cash" {
			return sdk.FieldErrorsResult{Fields: map[string]string{"amount": "The account's cash is too low on that day."}}, nil
		} else if errors.As(err, &refused) {
			return sdk.MessageResult{Text: refused.Reason}, nil
		}
		return nil, err
	}
	if _, _, err := c.Jobs().Enqueue("interest", nil); err != nil { // post a back-dated note's interest now
		return nil, err
	}
	return sdk.CloseResult{}, nil
}

// purchases returns every purchase document of the owner, by its key.
func purchases(c *sdk.Call) (map[string]purchase, error) {
	out := map[string]purchase{}
	q := sdk.Query{Limit: 1000}
	for {
		page, err := c.Collection("purchases").Query(q)
		if err != nil {
			return nil, err
		}
		for _, d := range page.Documents {
			var p purchase
			if err := d.Decode(&p); err != nil {
				return nil, err
			}
			out[d.Key] = p
		}
		if page.Next == "" {
			return out, nil
		}
		q.Cursor = page.Next
	}
}

// holdingPanel is the Holding panel of a note: each lot held today with its rate.
func holdingPanel(c *sdk.Call, req sdk.ViewRequest) (sdk.View, error) {
	today, err := c.Today()
	if err != nil || today == "" {
		return sdk.View{}, err
	}
	positions, err := c.Positions(today)
	if err != nil {
		return sdk.View{}, err
	}
	terms, err := purchases(c)
	if err != nil {
		return sdk.View{}, err
	}
	items := []map[string]any{}
	for _, p := range positions {
		if p.InstrumentID != req.Params["instrumentId"] {
			continue
		}
		for _, lot := range p.Lots {
			held := sdk.MoneyValue(lot.QuantityAt(today), p.Currency)
			item := map[string]any{"title": sdk.Words{sdk.DateValue(lot.Opened)},
				"value": sdk.Node{Type: "Text", Props: map[string]any{"children": sdk.Words{held}}}}
			if t, ok := terms[lot.Key]; ok { // "" for a buy the owner recorded in the core's form
				item["detail"] = sdk.Words{sdk.RatioValue(t.Rate.Div(decimal.NewFromInt(100)).Round(6))}
			}
			items = append(items, item)
		}
	}
	if len(items) == 0 {
		return sdk.View{Nodes: []sdk.Element{sdk.Node{Type: "Text", Props: map[string]any{"children": sdk.W("None held today.")}}}}, nil
	}
	return sdk.View{Nodes: []sdk.Element{sdk.Node{Type: "List", Props: map[string]any{"items": items}}}}, nil
}

// accountPanel is the Account panel: what the account holds of notes, and nothing at all on any other account.
func accountPanel(c *sdk.Call, req sdk.ViewRequest) (sdk.View, error) {
	today, err := c.Today()
	if err != nil || today == "" {
		return sdk.View{}, err
	}
	positions, err := c.Positions(today)
	if err != nil {
		return sdk.View{}, err
	}
	total := map[string]decimal.Decimal{} // by currency
	for _, p := range positions {
		if p.AccountID == req.Params["accountId"] {
			total[p.Currency] = total[p.Currency].Add(p.Quantity)
		}
	}
	if len(total) == 0 {
		return sdk.View{}, nil // no nodes: the core draws nothing, not even the frame
	}
	var nodes []sdk.Element
	for _, currency := range slices.Sorted(maps.Keys(total)) {
		nodes = append(nodes, sdk.Total{Label: sdk.W("Notes at par"),
			Value: sdk.Words{sdk.MoneyValue(total[currency], currency)}})
	}
	return sdk.View{Nodes: nodes}, nil
}

// interest is an owner job: it converges the interest rows, one income per position and year end.
func interest(c *sdk.Call, _, _ json.RawMessage) (sdk.JobResult, error) {
	today, err := c.Today()
	if err != nil {
		return sdk.JobResult{}, err
	}
	if today == "" {
		return sdk.NotReady(time.Now().Add(24*time.Hour), "The owner has no time zone yet."), nil
	}
	held, err := c.HeldInstruments() // sold ones too, so that their past interest stays
	if err != nil {
		return sdk.JobResult{}, err
	}
	terms, err := purchases(c)
	if err != nil {
		return sdk.JobResult{}, err
	}
	var expected []sdk.Expected
	asked := map[string][]sdk.OpenPosition{} // Call.Positions by date
	for _, h := range held {
		last := today
		if h.LastHeld != "" {
			last = min(h.LastHeld, today)
		}
		for year := h.FirstHeld[:4]; year <= last[:4]; year = next(year) {
			if err := c.Err(); err != nil { // the call timed out: stop, and fail it
				return sdk.JobResult{}, err
			}
			end := year + "-12-31"
			if end > last {
				break
			}
			if _, ok := asked[end]; !ok {
				if asked[end], err = c.Positions(end); err != nil {
					return sdk.JobResult{}, err
				}
			}
			for _, p := range asked[end] {
				if p.InstrumentID != h.InstrumentID {
					continue
				}
				due := decimal.Zero
				for _, lot := range p.Lots {
					if t, ok := terms[lot.Key]; ok { // the year's interest, from the day it was bought in that year
						due = due.Add(lot.QuantityAt(end).Mul(accrued(t.Rate, lot.Opened, end)))
					}
				}
				if due = due.Round(2); due.IsPositive() {
					expected = append(expected, sdk.Expected{
						Key: "interest/" + p.AccountID + "/" + p.InstrumentID + "/" + end + "/" + p.PortfolioID,
						Transaction: sdk.NewTransaction{Type: "income", AccountID: p.AccountID,
							PortfolioID: p.PortfolioID, Date: end, InstrumentID: p.InstrumentID,
							Amount: &sdk.Money{Amount: due, Currency: p.Currency}, Settlement: "cash"},
					})
				}
			}
		}
	}
	done, err := c.Converge("interest/", expected)
	if err != nil {
		return sdk.JobResult{}, err
	}
	return sdk.Done(done.Summary()), nil
}

// next is the year after year, both YYYY.
func next(year string) string {
	t, _ := time.Parse("2006", year)
	return t.AddDate(1, 0, 0).Format("2006")
}

// rate is a published rate of a note, as the shared collection rates keeps it, under the note's code.
type rate struct {
	Symbol string          `json:"symbol"`
	Rate   decimal.Decimal `json:"rate"`
	Date   string          `json:"date"`
}

// fetchRates is a system job: it reads the published rates one page per call, into the shared collection rates.
func fetchRates(c *sdk.Call, cursor, _ json.RawMessage) (sdk.JobResult, error) {
	page := 1
	if len(cursor) > 0 && string(cursor) != "null" { // null on the run's first call
		if err := json.Unmarshal(cursor, &page); err != nil {
			return sdk.JobResult{}, err
		}
	}
	feed, err := c.Settings().Get("feedUrl")
	if err != nil {
		return sdk.JobResult{}, err
	}
	ok, retryAt, err := c.Limit("feed").Take()
	if err != nil {
		return sdk.JobResult{}, err
	}
	if !ok {
		return sdk.NotReady(retryAt, "The feed's limit is reached."), nil
	}
	req, err := http.NewRequestWithContext(c, http.MethodGet, fmt.Sprintf("%s?page=%d", feed, page), nil)
	if err != nil {
		return sdk.JobResult{}, err
	}
	res, err := sdk.HTTPClient().Do(req)
	if err != nil {
		return sdk.JobResult{}, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return sdk.NotReady(time.Now().Add(time.Hour), "The feed asks us to wait."), nil
	} else if res.StatusCode != http.StatusOK {
		return sdk.JobResult{}, fmt.Errorf("the feed answered %s", res.Status)
	}
	var body struct {
		Rates []rate `json:"rates"` // decimal.Decimal reads a JSON number's text exactly, never through a float
		More  bool   `json:"more"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return sdk.JobResult{}, err
	}
	for _, r := range body.Rates {
		if err := c.Collection("rates").Put(r.Symbol, r); err != nil {
			return sdk.JobResult{}, err
		}
	}
	if body.More {
		return sdk.Continue(page+1, 0), nil
	}
	return sdk.Done(fmt.Sprintf("Read %d pages of rates.", page)), nil
}

// valueNotes values every position of the kind fixed-rate on every date asked: the units held, at par, plus the
// interest accrued since the lot opened or the last year end. It reads only what the plugin stored, never the network.
func valueNotes(c *sdk.Call, req sdk.ValuationRequest) (sdk.ValuationResult, error) {
	terms, err := purchases(c)
	if err != nil {
		return sdk.ValuationResult{}, err
	}
	out := req.NewResult() // every value null, "cannot value", until set
	for i, p := range req.Positions {
		if err := c.Err(); err != nil {
			return sdk.ValuationResult{}, err
		}
		for j, date := range req.Dates {
			value := decimal.Zero
			for _, lot := range p.Lots {
				t, ok := terms[lot.Key]
				if !ok && lot.QuantityAt(date).IsPositive() {
					out.CannotValue(i, "no rate for a note bought outside the plugin")
					break
				}
				value = value.Add(lot.QuantityAt(date).Mul(decimal.NewFromInt(1).Add(accrued(t.Rate, lot.Opened, date))))
			}
			if out.Errors[i] != "" {
				break
			}
			out.Set(i, j, value.Round(2))
		}
	}
	return out, nil
}

// accrued is the share of a unit's par that interest at rate (percent a year) has added from the later of opened and
// the last year end before date, to date.
func accrued(rate decimal.Decimal, opened, date string) decimal.Decimal {
	from, _ := time.Parse(time.DateOnly, max(opened, date[:4]+"-01-01"))
	to, _ := time.Parse(time.DateOnly, date)
	days := decimal.NewFromInt(int64(max(0, to.Sub(from)/(24*time.Hour))))
	return rate.Div(decimal.NewFromInt(100)).Mul(days).Div(decimal.NewFromInt(365))
}

// summary is a route: POST /api/v1/plugins/fixed/routes/summary with {"since": "2026-01-01"} counts the purchases
// made since then.
func summary(c *sdk.Call, body json.RawMessage) (any, error) {
	var in struct {
		Since string `json:"since"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, err
	}
	n, err := c.Collection("purchases").Count(sdk.Gte("date", in.Since))
	return map[string]int{"purchases": n}, err
}

// TestRates is the plugin's own test: sdktest calls the job's handler with a core in memory answering its SDK calls,
// so the test needs no core, no database and no network.
func TestRates(t *testing.T) {
	p, core := sdktest.New(t, func(p *sdk.Plugin) { p.Job("rates", fetchRates) })
	core.Settings = map[string]string{"feedUrl": "https://rates.example.com"}
	core.Taken = false // the provider's limit is reached: the job says so, and asks for nothing
	r, err := p.Job("rates", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Result != "notready" || r.Reason != "The feed's limit is reached." {
		t.Errorf("the run is %q, %q; want notready, The feed's limit is reached.", r.Result, r.Reason)
	}
}

// The plugin demo-quotes: a market-data provider for an imagined quote service, which needs a key.

// ExamplePlugin_MarketData is the plugin's main.
func ExamplePlugin_MarketData() {
	sdk.Serve(func(p *sdk.Plugin) {
		p.MarketData("demo", sdk.MarketData{Search: search, Code: code, Prices: prices})
	})
}

// suffixes are the exchanges the service lists, by MIC, with the suffix of its symbols there.
var suffixes = map[string]string{"XETR": ".DE", "XLON": ".L", "XNYS": ""}

// search finds listings by ticker or name. An error makes the core ask the next provider.
func search(c *sdk.Call, query string) ([]sdk.Candidate, error) {
	var found []struct {
		Symbol, Mic, Currency, Name, Code string
	}
	if err := ask(c, "search?q="+url.QueryEscape(query), &found); err != nil {
		return nil, err
	}
	var out []sdk.Candidate
	for _, f := range found {
		if _, ok := suffixes[f.Mic]; ok {
			out = append(out, sdk.Candidate{Symbol: f.Symbol, Exchange: f.Mic, Currency: f.Currency, Name: f.Name, Code: f.Code})
		}
	}
	return out, nil
}

// code is the service's symbol for an equity, or ok false when the service does not list its exchange.
func code(_ *sdk.Call, i sdk.Instrument) (string, bool, error) {
	suffix, ok := suffixes[i.Exchange]
	return i.Symbol + suffix, ok, nil
}

// prices returns the daily closes of the symbol code from the day from on, or all of them when from is "", as traded,
// and the splits from that day on.
func prices(c *sdk.Call, code, from string) (sdk.PriceHistory, error) {
	var body struct {
		Days []struct {
			Date  string          `json:"date"`
			Close decimal.Decimal `json:"close"`
		} `json:"days"`
		Splits []struct {
			Date  string `json:"date"`
			Ratio string `json:"ratio"` // one number: "10.0000" is 10:1, "0.3333" is 1:3
		} `json:"splits"`
	}
	// Ask up to today, so that a split after the last close is not missed.
	to := time.Now().UTC().Format(time.DateOnly)
	err := ask(c, "history?symbol="+url.QueryEscape(code)+"&from="+from+"&to="+to, &body)
	var wait *throttled
	if errors.As(err, &wait) {
		return sdk.PriceHistory{}, sdk.Throttled(wait.until, "The quote service's limit is reached.")
	} else if err != nil {
		return sdk.PriceHistory{}, err
	}
	history := sdk.PriceHistory{Quotes: make([]sdk.Quote, 0, len(body.Days)), Splits: make([]sdk.Split, 0, len(body.Splits))}
	for _, d := range body.Days {
		history.Quotes = append(history.Quotes, sdk.Quote{Date: d.Date, Price: d.Close})
	}
	for _, s := range body.Splits {
		ratio, err := decimal.NewFromString(s.Ratio)
		if err != nil {
			return sdk.PriceHistory{}, err
		}
		newUnits, oldUnits := sdk.SplitFactor(ratio)
		history.Splits = append(history.Splits, sdk.Split{Date: s.Date, New: newUnits, Old: oldUnits})
	}
	// The service's closes are adjusted for later splits; turn them back into the prices as traded that day.
	history.Quotes = sdk.AsTraded(history.Quotes, history.Splits)
	return history, nil
}

// throttled is ask's error when the limit or the service says to wait until until.
type throttled struct{ until time.Time }

func (t *throttled) Error() string { return "throttled until " + t.until.Format(time.RFC3339) }

// ask takes a token of the provider's limit, then GETs path from the service into out.
func ask(c *sdk.Call, path string, out any) error {
	ok, retryAt, err := c.Limit("demo").Take()
	if err != nil {
		return err
	} else if !ok {
		return &throttled{retryAt}
	}
	key, err := c.Settings().Get("apiKey")
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(c, http.MethodGet, "https://quotes.example.com/"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := sdk.HTTPClient().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(res.Body).Decode(out)
	case http.StatusTooManyRequests:
		return &throttled{time.Now().Add(time.Hour)}
	}
	return fmt.Errorf("the quote service answered %s", res.Status) // never the key
}

// The plugin folder: a backup destination that keeps backups in a folder, such as a mounted network share.

// ExamplePlugin_BackupDestination is the plugin's main.
func ExamplePlugin_BackupDestination() {
	sdk.Serve(func(p *sdk.Plugin) {
		p.BackupDestination("folder", sdk.BackupDestination{Put: put, List: list, Get: get, Delete: remove})
	})
}

// folder is the folder the user set, in the setting dir.
func folder(c *sdk.Call) (string, error) {
	dir, err := c.Settings().Get("dir")
	if err == nil && !filepath.IsAbs(dir) {
		err = fmt.Errorf("the folder %q is not an absolute path", dir)
	}
	return dir, err
}

// put copies the file at path into the folder as name, through a temporary name, so that a half-written file is
// never one of the backups.
func put(c *sdk.Call, name, path string) error {
	dir, err := folder(c)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "."+name+".part")
	if err := copyFile(c, path, tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, name))
}

// list returns every file in the folder; the core keeps only Grodt's names, and never touches the others.
func list(c *sdk.Call) ([]sdk.BackupFile, error) {
	dir, err := folder(c)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []sdk.BackupFile
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		files = append(files, sdk.BackupFile{Name: e.Name(), Size: info.Size(), Time: info.ModTime()})
	}
	return files, nil
}

// get copies the file name back to path.
func get(c *sdk.Call, name, path string) error {
	dir, err := folder(c)
	if err != nil {
		return err
	}
	return copyFile(c, filepath.Join(dir, name), path)
}

// remove deletes the file name.
func remove(c *sdk.Call, name string) error {
	dir, err := folder(c)
	if err != nil {
		return err
	}
	return os.Remove(filepath.Join(dir, name))
}

// copyFile copies from to to, stopping when the call is cancelled.
func copyFile(c *sdk.Call, from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, readerWithContext{c, in}); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// readerWithContext reads from r until the call is done.
type readerWithContext struct {
	c *sdk.Call
	r io.Reader
}

func (r readerWithContext) Read(b []byte) (int, error) {
	if err := r.c.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(b)
}
