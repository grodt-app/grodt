package sdktest_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/sdktest"
)

// The plugin notes is the example these tests call: it reads a setting, keeps its notes in a collection, writes a
// transaction, enqueues a job and continues one. serve registers its handlers, as main gives them to sdk.Serve.
func serve(p *sdk.Plugin) {
	p.View("hello", hello)
	p.View("link", link)
	p.View("broken", broken)
	p.Action("save", save)
	p.Action("open", open)
	p.Route("seed", seed)
	p.Route("equal", equal)
	p.Route("range", inRange)
	p.Route("order", byRate)
	p.Route("page", twoPages)
	p.Route("record", record)
	p.Route("create", create)
	p.Route("atomic", atomic)
	p.Route("change", change)
	p.Route("remove", remove)
	p.Route("own", own)
	p.Route("enqueue", enqueue)
	p.Route("zone", zone)
	p.Job("refresh", refresh)
}

// note is a note as the plugin keeps it: its code is indexed as a string, its rate as a decimal, its date as a date.
type note struct {
	Symbol string `json:"symbol"`
	Rate   string `json:"rate"`
	Date   string `json:"date"`
}

// hello is a view that reads the setting name.
func hello(c *sdk.Call, _ sdk.ViewRequest) (sdk.View, error) {
	name, err := c.Settings().Get("name")
	if err != nil {
		return sdk.View{}, err
	}
	return sdk.View{Nodes: []sdk.Element{sdk.Node{Type: "Text", Props: map[string]any{"children": sdk.W("Hello " + name + "!")}}}}, nil
}

// save is an action that says what the user typed.
func save(_ *sdk.Call, req sdk.ActionRequest) (sdk.ActionResult, error) {
	return sdk.MessageResult{Text: "Saved " + req.Values["symbol"] + "."}, nil
}

// link is a view whose button runs the action save, which the plugin registers.
func link(*sdk.Call, sdk.ViewRequest) (sdk.View, error) {
	return sdk.View{Nodes: []sdk.Element{sdk.Node{Type: "Button", Props: map[string]any{"children": sdk.W("Save"), "onPress": sdk.ActionTarget("save", nil)}}}}, nil
}

// broken is a view whose button runs an action the plugin does not register.
func broken(*sdk.Call, sdk.ViewRequest) (sdk.View, error) {
	return sdk.View{Nodes: []sdk.Element{sdk.Node{Type: "Button", Props: map[string]any{"children": sdk.W("Sync"), "onPress": sdk.ActionTarget("sync", nil)}}}}, nil
}

// open answers the view the values name, as an action that opens one does.
func open(_ *sdk.Call, req sdk.ActionRequest) (sdk.ActionResult, error) {
	return sdk.ViewResult{View: req.Values["view"]}, nil
}

// zone answers the owner's time zone as its IANA name, "" while they have none.
func zone(c *sdk.Call, _ json.RawMessage) (any, error) {
	loc, err := c.TimeZone()
	if err != nil || loc == nil {
		return "", err
	}
	return loc.String(), nil
}

// seed puts three notes, and returns how many the collection holds.
func seed(c *sdk.Call, _ json.RawMessage) (any, error) {
	for _, n := range []note{
		{Symbol: "AAA", Rate: "1.5", Date: "2026-01-10"},
		{Symbol: "BBB", Rate: "2.5", Date: "2026-02-10"},
		{Symbol: "CCC", Rate: "10.5", Date: "2026-03-10"},
	} {
		if err := c.Collection("notes").Put(n.Symbol, n); err != nil {
			return nil, err
		}
	}
	return c.Collection("notes").Count()
}

// equal returns the codes of the notes whose symbol is BBB.
func equal(c *sdk.Call, _ json.RawMessage) (any, error) {
	page, err := c.Collection("notes").Query(sdk.Query{Where: []sdk.Filter{sdk.Eq("symbol", "BBB")}})
	if err != nil {
		return nil, err
	}
	return codes(page), nil
}

// inRange returns the codes of the notes whose rate is from 2 to 3, both included.
func inRange(c *sdk.Call, _ json.RawMessage) (any, error) {
	page, err := c.Collection("notes").Query(sdk.Query{Where: []sdk.Filter{sdk.Gte("rate", "2"), sdk.Lte("rate", "3")}})
	if err != nil {
		return nil, err
	}
	return codes(page), nil
}

// byRate returns the codes of the notes by rate, the highest first.
func byRate(c *sdk.Call, _ json.RawMessage) (any, error) {
	page, err := c.Collection("notes").Query(sdk.Query{OrderBy: "rate", Desc: true})
	if err != nil {
		return nil, err
	}
	return codes(page), nil
}

// twoPages returns the codes of the notes by symbol, in two pages of two.
func twoPages(c *sdk.Call, _ json.RawMessage) (any, error) {
	first, err := c.Collection("notes").Query(sdk.Query{OrderBy: "symbol", Limit: 2})
	if err != nil {
		return nil, err
	}
	second, err := c.Collection("notes").Query(sdk.Query{OrderBy: "symbol", Limit: 2, Cursor: first.Next})
	if err != nil {
		return nil, err
	}
	return [][]string{codes(first), codes(second)}, nil
}

// codes returns the codes of the notes of a page.
func codes(page sdk.Page) []string {
	out := []string{}
	for _, d := range page.Documents {
		out = append(out, d.Key)
	}
	return out
}

// recorded is what the batch of record did.
type recorded struct {
	Created   string `json:"created"`
	Duplicate bool   `json:"duplicate"`
	Same      bool   `json:"same"`
}

// record commits a batch creating a transaction, then sends the same batch again: its key is a duplicate.
func record(c *sdk.Call, _ json.RawMessage) (any, error) {
	one := decimal.NewFromInt(1)
	amount := sdk.Money{Amount: decimal.NewFromInt(100), Currency: "EUR"}
	b := &sdk.Batch{}
	b.CreateTransaction("note/AAA/2026-01-10", sdk.NewTransaction{Type: "buy", AccountID: "account-1",
		Date: "2026-01-10", InstrumentID: "instrument-1", Quantity: &one, Price: &one, Amount: &amount,
		//lint:ignore SA1019 the fake core must be shown to keep no note
		Settlement: "cash", Note: "Coupon"})
	first, err := c.Commit(b)
	if err != nil {
		return nil, err
	}
	second, err := c.Commit(b)
	if err != nil {
		return nil, err
	}
	return recorded{
		Created:   first[0].Transaction.ID,
		Duplicate: second[0].Duplicate,
		Same:      second[0].Transaction != nil && second[0].Transaction.ID == first[0].Transaction.ID,
	}, nil
}

// create commits a batch that creates a transaction under the body's key, and returns its id.
func create(c *sdk.Call, body json.RawMessage) (any, error) {
	var in struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, err
	}
	b := &sdk.Batch{}
	b.CreateTransaction(in.Key, buy())
	results, err := c.Commit(b)
	if err != nil {
		return nil, err
	}
	return results[0].Transaction.ID, nil
}

// atomic commits a batch that creates a transaction, then updates one the plugin has no row for, which the core
// refuses whole.
func atomic(c *sdk.Call, _ json.RawMessage) (any, error) {
	b := &sdk.Batch{}
	b.CreateTransaction("atomic/AAA/2026-01-10", buy())
	b.UpdateTransaction("atomic/update", "tx-9", sdk.NewTransaction{Type: "income", AccountID: "account-1",
		Date: "2026-01-10"})
	_, err := c.Commit(b)
	return nil, err
}

// buy is a transaction to write in a test's batch: a buy of one of instrument-1.
func buy() sdk.NewTransaction {
	one := decimal.NewFromInt(1)
	return sdk.NewTransaction{Type: "buy", AccountID: "account-1", Date: "2026-01-10",
		InstrumentID: "instrument-1", Quantity: &one, Price: &one}
}

// changed is what an update of a transaction wrote.
type changed struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Date   string `json:"date"`
	Amount string `json:"amount"`
}

// change commits a batch that updates the transaction id, and returns what it wrote.
func change(c *sdk.Call, body json.RawMessage) (any, error) {
	var in struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, err
	}
	amount := sdk.Money{Amount: decimal.NewFromInt(7), Currency: "EUR"}
	b := &sdk.Batch{}
	b.UpdateTransaction("update/"+in.ID, in.ID, sdk.NewTransaction{Type: "income", AccountID: "account-1",
		Date: "2026-03-10", Amount: &amount, Settlement: "cash"})
	results, err := c.Commit(b)
	if err != nil {
		return nil, err
	}
	t := results[0].Transaction
	return changed{ID: t.ID, Type: t.Type, Date: t.Date, Amount: t.Amount.Amount.String()}, nil
}

// remove commits a batch that deletes the transaction id.
func remove(c *sdk.Call, body json.RawMessage) (any, error) {
	var in struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, err
	}
	b := &sdk.Batch{}
	b.DeleteTransaction("delete/"+in.ID, in.ID)
	_, err := c.Commit(b)
	return nil, err
}

// own returns the ids of the plugin's own transactions that the body's filter finds.
func own(c *sdk.Call, body json.RawMessage) (any, error) {
	var filter sdk.TransactionFilter
	if err := json.Unmarshal(body, &filter); err != nil {
		return nil, err
	}
	rows, err := c.OwnTransactions(filter)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	return ids, nil
}

// enqueue queues a run of the job refresh, and returns its id and whether it is new.
func enqueue(c *sdk.Call, _ json.RawMessage) (any, error) {
	run, created, err := c.Jobs().Enqueue("refresh", map[string]int{"page": 2})
	if err != nil {
		return nil, err
	}
	return []any{run, created}, nil
}

// refresh is a job that continues with the next page, and is done after the second.
func refresh(_ *sdk.Call, cursor, _ json.RawMessage) (sdk.JobResult, error) {
	page := 1
	if len(cursor) > 0 && string(cursor) != "null" {
		if err := json.Unmarshal(cursor, &page); err != nil {
			return sdk.JobResult{}, err
		}
	}
	if page < 2 {
		return sdk.Continue(page+1, 0), nil
	}
	return sdk.Done("Read 2 pages."), nil
}

// A view reads a setting through the in-memory core.
func TestSettings(t *testing.T) {
	p, core := sdktest.New(t, serve)
	core.Settings = map[string]string{"name": "Ada"}
	v, err := p.View("hello", sdk.ViewRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Nodes) != 1 {
		t.Fatalf("the view holds %d nodes, want 1", len(v.Nodes))
	}
	node, ok := v.Nodes[0].(sdk.Node)
	words, isWords := node.Props["children"].(sdk.Words)
	if !ok || node.Type != "Text" || !isWords || len(words) != 1 || words[0].Text == nil || *words[0].Text != "Hello Ada!" {
		t.Errorf("the node = %#v, want the text Hello Ada!", v.Nodes[0])
	}
}

// A view is read as the core reads it, and every target must name a view or an action the plugin registered; an action
// that opens a view must name one too.
func TestViewTargets(t *testing.T) {
	p, _ := sdktest.New(t, serve)
	if _, err := p.View("link", sdk.ViewRequest{}); err != nil {
		t.Errorf("the view whose target is registered: %v", err)
	}
	if _, err := p.View("broken", sdk.ViewRequest{}); err == nil || !strings.Contains(err.Error(), `"sync"`) {
		t.Errorf("the view whose target is not registered = %v, want an error naming sync", err)
	}
	if _, err := p.Action("open", sdk.ActionRequest{Values: map[string]string{"view": "hello"}}); err != nil {
		t.Errorf("the action opening a registered view: %v", err)
	}
	if _, err := p.Action("open", sdk.ActionRequest{Values: map[string]string{"view": "missing"}}); err == nil ||
		!strings.Contains(err.Error(), `"missing"`) {
		t.Errorf("the action opening an unregistered view = %v, want an error naming missing", err)
	}
}

// The owner's time zone is answered as the core answers it: nil while they have none.
func TestTimeZone(t *testing.T) {
	p, core := sdktest.New(t, serve)
	core.TimeZone = "Europe/Budapest"
	got, err := p.Route("zone", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `"Europe/Budapest"` {
		t.Errorf("the time zone = %s, want Europe/Budapest", got)
	}
	core.TimeZone = ""
	if got, err = p.Route("zone", nil); err != nil {
		t.Fatal(err)
	}
	if string(got) != `""` {
		t.Errorf("the time zone without one = %s, want empty", got)
	}
}

// An action's result is read as the core reads it (sdk/ui).
func TestAction(t *testing.T) {
	p, _ := sdktest.New(t, serve)
	r, err := p.Action("save", sdk.ActionRequest{Values: map[string]string{"symbol": "AAA"}})
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := r.(sdk.MessageResult); !ok || m.Text != "Saved AAA." {
		t.Errorf("the result = %#v, want the message Saved AAA.", r)
	}
}

// Documents are stored and queried as the request asks.
func TestDocuments(t *testing.T) {
	p, core := sdktest.New(t, serve)
	got, err := p.Route("seed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "3" {
		t.Errorf("the collection holds %s documents, want 3", got)
	}
	if len(core.Documents["notes"]) != 3 {
		t.Errorf("the core holds %d notes, want 3", len(core.Documents["notes"]))
	}
	for _, c := range []struct{ route, want string }{
		{"equal", `["BBB"]`},                // an equality filter, on a string
		{"range", `["BBB"]`},                // a range, on a decimal: 10.5 is above 3
		{"order", `["CCC","BBB","AAA"]`},    // an order by a decimal, descending: not by its text
		{"page", `[["AAA","BBB"],["CCC"]]`}, // a page of 2, then the next
	} {
		got, err := p.Route(c.route, nil)
		if err != nil {
			t.Errorf("%s: %v", c.route, err)
			continue
		}
		if string(got) != c.want {
			t.Errorf("%s = %s, want %s", c.route, got, c.want)
		}
	}
}

// A batch writes a transaction; the same batch again is a duplicate, and writes nothing.
func TestBatch(t *testing.T) {
	p, core := sdktest.New(t, serve)
	got, err := p.Route("record", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"created":"tx-1","duplicate":true,"same":true}`; string(got) != want {
		t.Errorf("the batches answered %s, want %s", got, want)
	}
	if len(core.Transactions) != 1 {
		t.Fatalf("the core wrote %d transactions, want 1", len(core.Transactions))
	}
	if tx := core.Transactions[0]; tx.ID != "tx-1" || tx.Key != "note/AAA/2026-01-10" || tx.Type != "buy" ||
		tx.Amount.Amount.String() != "100" {
		t.Errorf("the transaction = %#v, want tx-1, a buy of 100 EUR and no note", tx)
	}
	//lint:ignore SA1019 the fake core must be shown to keep no note
	if note := core.Transactions[0].Note; note != "" {
		t.Errorf("the transaction's note = %q, want none", note)
	}
	for _, c := range []struct {
		filter sdk.TransactionFilter
		want   string
	}{
		{sdk.TransactionFilter{InstrumentID: "instrument-1"}, `["tx-1"]`},
		{sdk.TransactionFilter{AccountID: "account-2"}, `[]`},
	} {
		got, err := p.Route("own", c.filter)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("the plugin's own rows for %+v = %s, want %s", c.filter, got, c.want)
		}
	}
}

// refusalCode is the code of a batch's refusal, and "" for another error.
func refusalCode(err error) string {
	var refused *sdk.Refusal
	if errors.As(err, &refused) {
		return refused.Code
	}
	return ""
}

// A batch updates the plugin's row by id; an id it has no row for is refused.
func TestBatchUpdate(t *testing.T) {
	p, core := sdktest.New(t, serve)
	core.Transactions = []sdk.Transaction{{ID: "tx-1", Key: "note/AAA/2026-01-10", Type: "buy",
		AccountID: "account-1", Date: "2026-01-10",
		Amount: sdk.Money{Amount: decimal.NewFromInt(100), Currency: "EUR"}, Settlement: "cash"}}
	got, err := p.Route("change", map[string]string{"id": "tx-1"})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"tx-1","type":"income","date":"2026-03-10","amount":"7"}`; string(got) != want {
		t.Errorf("the update wrote %s, want %s", got, want)
	}
	if tx := core.Transactions[0]; tx.Type != "income" || tx.Date != "2026-03-10" || tx.Key != "note/AAA/2026-01-10" {
		t.Errorf("the row = %#v, want the updated one under its key", tx)
	}
	if _, err := p.Route("change", map[string]string{"id": "tx-9"}); refusalCode(err) != "not_found" {
		t.Errorf("an update of an unknown id = %v, want a not_found refusal", err)
	}
}

// A batch deletes the plugin's row by id; an id it has no row for is refused.
func TestBatchDelete(t *testing.T) {
	p, core := sdktest.New(t, serve)
	core.Transactions = []sdk.Transaction{{ID: "tx-1", Key: "note/AAA/2026-01-10", Type: "buy",
		AccountID: "account-1", Date: "2026-01-10"}}
	if _, err := p.Route("remove", map[string]string{"id": "tx-1"}); err != nil {
		t.Fatal(err)
	}
	if len(core.Transactions) != 0 {
		t.Errorf("the core holds %d rows after the delete, want 0", len(core.Transactions))
	}
	if _, err := p.Route("remove", map[string]string{"id": "tx-1"}); refusalCode(err) != "not_found" {
		t.Errorf("a delete of an unknown id = %v, want a not_found refusal", err)
	}
}

// A batch is all or nothing: a refused operation leaves the ones before it unapplied.
func TestBatchAtomic(t *testing.T) {
	p, core := sdktest.New(t, serve)
	if _, err := p.Route("atomic", nil); refusalCode(err) != "not_found" {
		t.Errorf("the batch = %v, want a not_found refusal", err)
	}
	if len(core.Transactions) != 0 {
		t.Errorf("the core holds %d transactions after the refusal, want 0", len(core.Transactions))
	}
}

// A transaction's id comes from a counter that only grows: a deleted transaction's id is never given again.
func TestTransactionIDs(t *testing.T) {
	p, _ := sdktest.New(t, serve)
	createID := func(key string) string {
		t.Helper()
		got, err := p.Route("create", map[string]string{"key": key})
		if err != nil {
			t.Fatalf("creating %s: %v", key, err)
		}
		var id string
		if err := json.Unmarshal(got, &id); err != nil {
			t.Fatalf("the answer for %s: %v", key, err)
		}
		return id
	}
	if id := createID("note/AAA/2026-01-10"); id != "tx-1" {
		t.Errorf("the first id = %s, want tx-1", id)
	}
	if id := createID("note/BBB/2026-02-10"); id != "tx-2" {
		t.Errorf("the second id = %s, want tx-2", id)
	}
	if _, err := p.Route("remove", map[string]string{"id": "tx-1"}); err != nil {
		t.Fatal(err)
	}
	if id := createID("note/CCC/2026-03-10"); id != "tx-3" {
		t.Errorf("the id after the delete = %s, want tx-3", id)
	}
}

// The ledger answers the plugin's rows newest first by date, whatever order they were written in.
func TestTransactionsByDate(t *testing.T) {
	p, core := sdktest.New(t, serve)
	core.Transactions = []sdk.Transaction{
		{ID: "tx-1", Key: "later", Type: "income", AccountID: "account-1", Date: "2026-02-10"},
		{ID: "tx-2", Key: "earlier", Type: "income", AccountID: "account-1", Date: "2026-01-10"},
	}
	got, err := p.Route("own", sdk.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if want := `["tx-1","tx-2"]`; string(got) != want {
		t.Errorf("the rows = %s, want %s", got, want)
	}
}

// An enqueued job runs, and a call with no cursor continues the run.
func TestJob(t *testing.T) {
	p, core := sdktest.New(t, serve)
	got, err := p.Route("enqueue", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := `["run-1",true]`; string(got) != want {
		t.Errorf("the run = %s, want %s", got, want)
	}
	if len(core.Enqueued) != 1 || core.Enqueued[0].Job != "refresh" || string(core.Enqueued[0].Args) != `{"page":2}` {
		t.Errorf("the core queued %#v, want one run of refresh with page 2", core.Enqueued)
	}
	r, err := p.Job("refresh", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Result != "continue" || string(r.Cursor) != "2" {
		t.Errorf("the first call = %#v, want a continue with page 2", r)
	}
	r, err = p.Job("refresh", 2, core.Enqueued[0].Args)
	if err != nil {
		t.Fatal(err)
	}
	if r.Result != "done" || r.Summary != "Read 2 pages." {
		t.Errorf("the second call = %#v, want done, Read 2 pages.", r)
	}
}

// A market-data provider and a valuation handler answer their calls as the core calls them.
func TestMarketDataAndValuation(t *testing.T) {
	p, _ := sdktest.New(t, func(p *sdk.Plugin) {
		p.MarketData("demo", sdk.MarketData{
			Search: func(*sdk.Call, string) ([]sdk.Candidate, error) {
				return []sdk.Candidate{{Symbol: "VWCE", Exchange: "XETR", Currency: "EUR",
					Name: "Vanguard FTSE All-World", Code: "VWCE.DE"}}, nil
			},
			History: func(_ *sdk.Call, code, from string) ([]sdk.Quote, error) {
				return []sdk.Quote{{Date: from, Price: decimal.NewFromInt(120)}}, nil
			},
		})
		p.InstrumentKind("note", func(_ *sdk.Call, req sdk.ValuationRequest) (sdk.ValuationResult, error) {
			out := req.NewResult()
			out.Set(0, 0, decimal.NewFromInt(2))
			return out, nil
		})
	})
	found, err := p.Search("demo", "VWCE")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Code != "VWCE.DE" {
		t.Errorf("the search = %#v, want one VWCE.DE", found)
	}
	h, err := p.History("demo", "VWCE.DE", "2026-11-29")
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Quotes) != 1 || h.Quotes[0].Date != "2026-11-29" || h.Quotes[0].Price.String() != "120" {
		t.Errorf("the history = %#v, want 120 on 2026-11-29", h.Quotes)
	}
	v, err := p.Value("note", sdk.ValuationRequest{Dates: []string{"2026-11-29"},
		Positions: []sdk.Position{{InstrumentID: "instrument-1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Values) != 1 || len(v.Values[0]) != 1 || v.Values[0][0] == nil || v.Values[0][0].String() != "2" {
		t.Errorf("the valuation = %#v, want 2 on 2026-11-29", v.Values)
	}
}

// A provider that uses Prices answers its splits: an empty list when it reports none, the one it reports, and none
// when it does not report splits; a Throttled error carries RetryAt and no splits.
func TestMarketDataPrices(t *testing.T) {
	wait := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	p, _ := sdktest.New(t, func(p *sdk.Plugin) {
		p.MarketData("empty", sdk.MarketData{
			Prices: func(*sdk.Call, string, string) (sdk.PriceHistory, error) {
				return sdk.PriceHistory{Quotes: []sdk.Quote{{Date: "2026-11-29", Price: decimal.NewFromInt(120)}}}, nil
			},
		})
		p.MarketData("split", sdk.MarketData{
			Prices: func(*sdk.Call, string, string) (sdk.PriceHistory, error) {
				return sdk.PriceHistory{
					Quotes: []sdk.Quote{{Date: "2026-11-29", Price: decimal.NewFromInt(120)}},
					Splits: []sdk.Split{{Date: "2026-11-29", New: decimal.NewFromInt(2), Old: decimal.NewFromInt(1)}},
				}, nil
			},
		})
		p.MarketData("both", sdk.MarketData{
			History: func(*sdk.Call, string, string) ([]sdk.Quote, error) {
				return nil, errors.New("History must not be called when Prices is set")
			},
			Prices: func(*sdk.Call, string, string) (sdk.PriceHistory, error) {
				return sdk.PriceHistory{Quotes: []sdk.Quote{{Date: "2026-11-29", Price: decimal.NewFromInt(121)}}}, nil
			},
		})
		p.MarketData("legacy", sdk.MarketData{
			History: func(*sdk.Call, string, string) ([]sdk.Quote, error) {
				return []sdk.Quote{{Date: "2026-11-29", Price: decimal.NewFromInt(120)}}, nil
			},
		})
		p.MarketData("throttled", sdk.MarketData{
			Prices: func(*sdk.Call, string, string) (sdk.PriceHistory, error) {
				return sdk.PriceHistory{}, sdk.Throttled(wait, "wait")
			},
		})
	})
	h, err := p.History("empty", "X", "2026-11-29")
	if err != nil {
		t.Fatal(err)
	}
	if h.Splits == nil || len(*h.Splits) != 0 {
		t.Errorf("the provider with Prices and no splits = %v, want a non-nil empty list", h.Splits)
	}
	h, err = p.History("split", "X", "2026-11-29")
	if err != nil {
		t.Fatal(err)
	}
	if h.Splits == nil || len(*h.Splits) != 1 || (*h.Splits)[0].Date != "2026-11-29" ||
		(*h.Splits)[0].New.String() != "2" || (*h.Splits)[0].Old.String() != "1" {
		t.Errorf("the provider with one split = %v, want 2:1 on 2026-11-29", h.Splits)
	}
	h, err = p.History("both", "X", "2026-11-29")
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Quotes) != 1 || h.Quotes[0].Price.String() != "121" {
		t.Errorf("the provider with Prices and History = %v, want Prices called", h.Quotes)
	}
	h, err = p.History("legacy", "X", "2026-11-29")
	if err != nil {
		t.Fatal(err)
	}
	if h.Splits != nil {
		t.Errorf("the provider with only History = %v, want Splits nil", h.Splits)
	}
	h, err = p.History("throttled", "X", "2026-11-29")
	if err != nil {
		t.Fatal(err)
	}
	if h.RetryAt == nil || !h.RetryAt.Equal(wait) || h.Splits != nil {
		t.Errorf("the throttled Prices provider = %+v, want RetryAt set and Splits nil", h)
	}
}
