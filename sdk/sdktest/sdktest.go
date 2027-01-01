// Package sdktest tests a plugin's handlers against a core in memory: New returns the plugin, whose handler a test
// calls as the core calls it, and the Core answering their SDK calls. Nothing runs beside the test, and nothing is
// stored beyond it (sdk.Run).
//
// The core it fakes approximates Grodt's: it keeps what it is given, and checks none of the rules of the ledger, its
// cash and its guards. A view and an action's result are read as the core reads them, caps included, and every target
// must name a view or an action the plugin registered. A batch is atomic and a transaction's id is never reused, as
// they are in the core. The acceptance tests pin the core's rules, so a test that depends on them tests the core, not
// the plugin.
package sdktest

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/ui"
	"github.com/grodt-app/grodt/sdk/wire"
)

// Core is an in-memory core: it answers the SDK calls of the plugin's handlers, and records what they write. Set its
// fields before the calls. It approximates the core, which the acceptance tests pin; see the package's doc. In
// particular, the amount of a buy or a sell is the one it is given, never computed; a transaction's createdAt and
// updatedAt are zero; and no cash or quantity guard decides a write.
type Core struct {
	// Owner is the id of the owner the calls are for, "" for an installation call.
	Owner string
	// Today is the owner's today, YYYY-MM-DD, which "ledger.today" answers.
	Today string
	// TimeZone is the owner's time zone, an IANA name such as "Europe/Budapest", which "ledger.timeZone" answers; ""
	// while they have none.
	TimeZone string
	// Settings are the plugin's settings by key, which "setting" answers: "" for a key that is not here.
	Settings map[string]string
	// Positions, Held, AccountFigures and PaidInAndWithdrawn are what "ledger.positions",
	// "ledger.heldInstruments", "ledger.accountFigures" and "ledger.paidInAndWithdrawn" answer.
	Positions          []sdk.OpenPosition
	Held               []sdk.HeldInstrument
	AccountFigures     sdk.AccountFigures
	PaidInAndWithdrawn sdk.PaidInAndWithdrawn
	// Taken is whether "take" counts a request: true after New; set it false to say that the provider's limit is
	// reached.
	Taken bool

	// Enqueued are the runs "enqueue" was asked for, in order.
	Enqueued []wire.EnqueueRequest
	// Instruments are the requests that created instruments, in order: the first was answered with the id instrument-1,
	// the second with instrument-2, and so on.
	Instruments []wire.InstrumentRequest
	// Transactions are the transactions a batch created, in order, with the ids tx-1, tx-2, …; a create whose key is
	// one of theirs is a duplicate, and writes nothing. Their userModified is false.
	Transactions []sdk.Transaction
	// Documents are the documents of each collection, by key: the owner's, or the shared ones when Owner is "".
	Documents map[string]map[string]json.RawMessage

	// next is the number of the last transaction a batch created: it only grows, so a deleted transaction's id is never
	// given again.
	next int
}

// New returns the plugin that register sets up, as main gives it to sdk.Serve, and the in-memory core answering the
// SDK calls of its handlers. It fails the test, as Serve refuses to start, when the manifest in the test's folder (the
// plugin's, which is how the SDK finds it) names a handler the plugin does not register; a test whose folder holds no
// manifest skips that check.
func New(t testing.TB, register func(*sdk.Plugin)) (*Plugin, *Core) {
	t.Helper()
	core := &Core{Taken: true, Documents: map[string]map[string]json.RawMessage{}}
	runner := sdk.Run(register, core.answer)
	if dir, err := os.Getwd(); err == nil {
		if err := runner.CheckManifest(dir); err != nil {
			t.Fatal(err)
		}
	}
	return &Plugin{runner: runner}, core
}

// Plugin is a plugin whose handlers a test calls, answered by the Core of New.
type Plugin struct{ runner *sdk.Runner }

// View calls the plugin's view name with req, and returns the view it answers as the core reads it (sdk/ui):
// every target names a view or an action the plugin registered.
func (p *Plugin) View(name string, req sdk.ViewRequest) (sdk.View, error) {
	out, err := p.runner.Call(context.Background(), "views/"+name, req)
	if err != nil {
		return sdk.View{}, err
	}
	tree, err := ui.ReadView(out)
	if err != nil {
		return sdk.View{}, err
	}
	if err := p.checkTargets(tree); err != nil {
		return sdk.View{}, err
	}
	view := sdk.View{Nodes: make([]sdk.Element, len(tree.Nodes))}
	for i, node := range tree.Nodes {
		view.Nodes[i] = node
	}
	return view, nil
}

// Action calls the plugin's action name with req, and returns its result as the core reads it (sdk/ui): a result that
// opens a view names one the plugin registered.
func (p *Plugin) Action(name string, req sdk.ActionRequest) (sdk.ActionResult, error) {
	out, err := p.runner.Call(context.Background(), "actions/"+name, req)
	if err != nil {
		return nil, err
	}
	r, err := ui.ReadActionResult(out)
	if err != nil {
		return nil, err
	}
	if v, ok := r.(sdk.ViewResult); ok && !p.registered("views/"+v.View) {
		return nil, fmt.Errorf("sdktest: the action opens the view %q, which the plugin does not register", v.View)
	}
	return r, nil
}

// registered says whether the plugin registered the handler name, such as "views/home".
func (p *Plugin) registered(name string) bool {
	return slices.Contains(p.runner.Handlers(), name)
}

// checkTargets returns the first target of tree, a view the core read, that names a view or an action the plugin
// did not register, as the core would find only when the user opened it. It walks every prop of kind target, at
// any depth, including in items and item shapes.
func (p *Plugin) checkTargets(tree *ui.ReadTree) error {
	return ui.Walk(tree, func(_ string, ps ui.PropSpec, v any) error {
		if ps.Kind != "target" {
			return nil
		}
		if t, ok := v.(sdk.Target); ok {
			return p.checkTarget(t)
		}
		return nil
	})
}

func (p *Plugin) checkTarget(t sdk.Target) error {
	switch {
	case t.View != nil && !p.registered("views/"+*t.View):
		return fmt.Errorf("sdktest: the target opens the view %q, which the plugin does not register", *t.View)
	case t.Action != nil && !p.registered("actions/"+*t.Action):
		return fmt.Errorf("sdktest: the target runs the action %q, which the plugin does not register", *t.Action)
	}
	return nil
}

// JobResult is what a call of a job answered: its Result ("done", "continue" or "notready"), the Summary of a done
// run, the Cursor and the After of a continue, and the RetryAt and the Reason of a notready.
type JobResult struct {
	Result  string          `json:"result"`
	Summary string          `json:"summary"`
	Cursor  json.RawMessage `json:"cursor"`
	After   time.Duration   `json:"after"`
	RetryAt time.Time       `json:"retryAt"`
	Reason  string          `json:"reason"`
}

// Job calls the plugin's job key with the cursor and the arguments of a run, both as JSON (nil for none), and returns
// what the call answered.
func (p *Plugin) Job(key string, cursor, args any) (JobResult, error) {
	c, err := json.Marshal(cursor)
	if err != nil {
		return JobResult{}, err
	}
	a, err := json.Marshal(args)
	if err != nil {
		return JobResult{}, err
	}
	var r JobResult
	if err := p.call("jobs/"+key, wire.JobRequest{Cursor: c, Args: a}, &r); err != nil {
		return JobResult{}, err
	}
	return r, nil
}

// Search calls the market-data provider id's search with query, as the core's search does.
func (p *Plugin) Search(id, query string) ([]sdk.Candidate, error) {
	found := []sdk.Candidate{}
	err := p.call("market-data/"+id+"/search", query, &found)
	return found, err
}

// History calls the market-data provider id's history for code from the day from on, "" for all of them, as the core's
// prices job does.
func (p *Plugin) History(id, code, from string) (wire.History, error) {
	var h wire.History
	err := p.call("market-data/"+id+"/history", wire.HistoryRequest{Code: code, From: from}, &h)
	return h, err
}

// Value calls the valuation handler of kind with req, as the core's figures call it.
func (p *Plugin) Value(kind string, req sdk.ValuationRequest) (sdk.ValuationResult, error) {
	var v sdk.ValuationResult
	err := p.call("kinds/"+kind+"/value", req, &v)
	return v, err
}

// Route calls the plugin's route name with body, as the core calls it, and returns its answer as JSON.
func (p *Plugin) Route(name string, body any) (json.RawMessage, error) {
	return p.runner.Call(context.Background(), "routes/"+name, body)
}

// call calls the handler with body and reads its answer into out through JSON.
func (p *Plugin) call(handler string, body, out any) error {
	answer, err := p.runner.Call(context.Background(), handler, body)
	if err != nil {
		return err
	}
	return json.Unmarshal(answer, out)
}

// answer answers the SDK call method with body, as the core does.
func (c *Core) answer(_ context.Context, method string, body json.RawMessage) (any, error) {
	switch method {
	case "owner":
		var owner *string
		if c.Owner != "" {
			owner = &c.Owner
		}
		return wire.Owner{Owner: owner}, nil
	case "setting":
		var r wire.SettingRequest
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, err
		}
		return wire.Setting{Value: c.Settings[r.Key]}, nil
	case "take":
		return wire.Take{OK: c.Taken}, nil
	case "enqueue":
		var r wire.EnqueueRequest
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, err
		}
		c.Enqueued = append(c.Enqueued, r)
		return wire.Enqueued{Run: fmt.Sprintf("run-%d", len(c.Enqueued)), Created: true}, nil
	case "instrument":
		var r wire.InstrumentRequest
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, err
		}
		c.Instruments = append(c.Instruments, r)
		return wire.Instrument{ID: fmt.Sprintf("instrument-%d", len(c.Instruments))}, nil
	case "storage.put":
		var r wire.StoragePut
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, err
		}
		c.put(r.Collection, r.Key, r.Document)
		return struct{}{}, nil
	case "storage.get":
		var r wire.StorageKey
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, err
		}
		doc, found := c.Documents[r.Collection][r.Key]
		return wire.StorageGot{Found: found, Document: doc}, nil
	case "storage.delete":
		var r wire.StorageKey
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, err
		}
		return wire.StorageDeleted{Deleted: c.delete(r.Collection, r.Key)}, nil
	case "storage.query":
		var r wire.StorageQuery
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, err
		}
		return c.query(r)
	case "storage.count":
		var r wire.StorageQuery
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, err
		}
		found, err := c.find(r)
		return wire.StorageCount{Count: len(found)}, err
	case "batch":
		var r wire.BatchRequest
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, err
		}
		return c.batch(r)
	case "ledger.transactions":
		var r wire.TransactionsRequest
		if err := json.Unmarshal(body, &r); err != nil {
			return nil, err
		}
		return c.transactions(r), nil
	case "ledger.positions":
		return wire.PositionsAnswer{Positions: c.Positions}, nil
	case "ledger.heldInstruments":
		return wire.HeldInstrumentsAnswer{Instruments: c.Held}, nil
	case "ledger.accountFigures":
		return wire.AccountFiguresAnswer{Figures: &c.AccountFigures}, nil
	case "ledger.paidInAndWithdrawn":
		return wire.PaidInAndWithdrawnAnswer{Rows: &c.PaidInAndWithdrawn}, nil
	case "ledger.today":
		return wire.TodayAnswer{Today: c.Today}, nil
	case "ledger.timeZone":
		return wire.TimeZoneAnswer{TimeZone: c.TimeZone}, nil
	}
	return nil, fmt.Errorf("sdktest: the in-memory core has no method %q", method)
}

// batch writes the operations of r, in their order, as the core writes a batch: a create whose key a transaction
// already has is a duplicate and writes nothing, an update or a delete of an id the plugin has no row for is refused,
// and a document write has no key and is last-writer-wins. The operations apply to a copy of the state, which is kept
// only when every one of them succeeds: a refusal leaves the state as it was.
func (c *Core) batch(r wire.BatchRequest) (wire.BatchAnswer, error) {
	work := c.clone()
	var a wire.BatchAnswer
	for i, op := range r.Operations {
		if (op.Op == "putDocument" || op.Op == "deleteDocument") && op.Key != "" {
			return wire.BatchAnswer{Refused: &sdk.Refusal{Operation: i, Key: op.Key, Code: "invalid",
				Reason: "A document operation takes no key."}}, nil
		}
		switch op.Op {
		case "createTransaction":
			if t := work.transaction(op.Key); t != nil {
				a.Results = append(a.Results, sdk.Result{Duplicate: true, Transaction: t})
				continue
			}
			t := work.add(op.Key, *op.Transaction)
			a.Results = append(a.Results, sdk.Result{Transaction: &t})
		case "updateTransaction":
			at := work.index(op.ID)
			if at < 0 {
				return notFound(i, op), nil
			}
			set(&work.Transactions[at], *op.Transaction)
			t := work.Transactions[at]
			a.Results = append(a.Results, sdk.Result{Transaction: &t})
		case "deleteTransaction":
			at := work.index(op.ID)
			if at < 0 {
				return notFound(i, op), nil
			}
			work.Transactions = slices.Delete(work.Transactions, at, at+1)
			a.Results = append(a.Results, sdk.Result{})
		case "putDocument":
			work.put(op.Collection, op.DocumentKey, op.Document)
			a.Results = append(a.Results, sdk.Result{})
		case "deleteDocument":
			work.delete(op.Collection, op.DocumentKey)
			a.Results = append(a.Results, sdk.Result{})
		default:
			return wire.BatchAnswer{}, fmt.Errorf("sdktest: the in-memory core writes no %s", op.Op)
		}
	}
	*c = *work
	return a, nil
}

// clone returns a copy of c's state, which a batch writes and keeps only when every operation of it succeeds.
func (c *Core) clone() *Core {
	out := *c
	out.Transactions = slices.Clone(c.Transactions)
	out.Documents = maps.Clone(c.Documents)
	for collection, docs := range out.Documents {
		out.Documents[collection] = maps.Clone(docs)
	}
	return &out
}

// notFound is the answer that refuses the batch at operation n, op, which names a transaction the plugin has no row
// for.
func notFound(n int, op wire.BatchOperation) wire.BatchAnswer {
	return wire.BatchAnswer{Refused: &sdk.Refusal{Operation: n, Key: op.Key, Code: "not_found",
		Reason: "the plugin has no transaction " + op.ID}}
}

// index returns the position of the plugin's transaction id, -1 for none.
func (c *Core) index(id string) int {
	return slices.IndexFunc(c.Transactions, func(t sdk.Transaction) bool { return t.ID == id })
}

// transaction returns the plugin's transaction under the creation key, nil for none.
func (c *Core) transaction(key string) *sdk.Transaction {
	for i, t := range c.Transactions {
		if t.Key == key {
			return &c.Transactions[i]
		}
	}
	return nil
}

// add writes t, created under key, as the next transaction, and returns it. Its id comes from a counter that only
// grows, so a deleted transaction's id is never given again.
func (c *Core) add(key string, t sdk.NewTransaction) sdk.Transaction {
	c.next++
	out := sdk.Transaction{ID: fmt.Sprintf("tx-%d", c.next), Key: key}
	set(&out, t)
	c.Transactions = append(c.Transactions, out)
	return out
}

// set replaces t's fields with those of n, as a write does: its amount is the one given, never computed, and a
// settlement n leaves out stays as it was.
func set(t *sdk.Transaction, n sdk.NewTransaction) {
	t.Type = n.Type
	t.AccountID = n.AccountID
	t.PortfolioID = n.PortfolioID
	t.Date = n.Date
	t.InstrumentID = n.InstrumentID
	t.Quantity = n.Quantity
	t.Price = n.Price
	t.Fees = n.Fees
	if n.Amount != nil {
		t.Amount = *n.Amount
	}
	if n.Settlement != "" {
		t.Settlement = n.Settlement
	}
}

// transactions answers the transactions the batch wrote, as r asks: its filter's, newest first by date and then by id,
// a page at a time. The cursor is the id of the last transaction of the page before.
func (c *Core) transactions(r wire.TransactionsRequest) wire.TransactionsPage {
	rows := slices.Clone(c.Transactions)
	slices.SortFunc(rows, func(a, b sdk.Transaction) int {
		if n := strings.Compare(b.Date, a.Date); n != 0 {
			return n
		}
		return strings.Compare(b.ID, a.ID)
	})
	var found []sdk.Transaction
	for _, t := range rows {
		if r.AccountID != "" && t.AccountID != r.AccountID ||
			r.InstrumentID != "" && t.InstrumentID != r.InstrumentID ||
			r.From != "" && t.Date < r.From || r.To != "" && t.Date > r.To {
			continue
		}
		found = append(found, t)
	}
	start := 0
	if r.Cursor != "" {
		start = len(found)
		for i, t := range found {
			if t.ID == r.Cursor {
				start = i + 1
				break
			}
		}
	}
	limit := r.Limit
	if limit < 1 || limit > 1000 {
		limit = 100
	}
	page := wire.TransactionsPage{Transactions: []sdk.Transaction{}}
	end := min(start+limit, len(found))
	page.Transactions = append(page.Transactions, found[start:end]...)
	if end < len(found) {
		page.Next = found[end-1].ID
	}
	return page
}

// put keeps doc under key in the collection.
func (c *Core) put(collection, key string, doc json.RawMessage) {
	if c.Documents[collection] == nil {
		c.Documents[collection] = map[string]json.RawMessage{}
	}
	c.Documents[collection][key] = doc
}

// delete deletes the document under key in the collection, and says whether there was one.
func (c *Core) delete(collection, key string) bool {
	if _, ok := c.Documents[collection][key]; !ok {
		return false
	}
	delete(c.Documents[collection], key)
	return true
}

// field is what a query compares and orders by: the decimal of a value that looks like one, its text otherwise.
type field struct {
	text string
	num  *decimal.Decimal
}

// value returns the field of raw, a document's value or a filter's.
func value(raw json.RawMessage) field {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if d, err := decimal.NewFromString(s); err == nil {
			return field{text: s, num: &d}
		}
		return field{text: s}
	}
	s = strings.TrimSpace(string(raw))
	if d, err := decimal.NewFromString(s); err == nil {
		return field{text: s, num: &d}
	}
	return field{text: s}
}

// compare orders a and b as decimals when both are, and by their text otherwise.
func compare(a, b field) int {
	if a.num != nil && b.num != nil {
		return a.num.Cmp(*b.num)
	}
	return strings.Compare(a.text, b.text)
}

// matches says whether f finds v.
func matches(v field, f wire.StorageFilter) (bool, error) {
	n := compare(v, value(f.Value))
	switch f.Op {
	case "eq":
		return n == 0, nil
	case "lt":
		return n < 0, nil
	case "lte":
		return n <= 0, nil
	case "gt":
		return n > 0, nil
	case "gte":
		return n >= 0, nil
	}
	return false, fmt.Errorf("sdktest: the in-memory core has no filter %q", f.Op)
}

// document is a document a query found, with the field it is ordered by.
type document struct {
	key string
	doc json.RawMessage
	by  field
}

// find returns the documents of the query's collection that every filter of it finds, in its order: by its field
// OrderBy, then by key, descending when Desc. A document that does not hold a field it filters or orders by is left
// out.
func (c *Core) find(q wire.StorageQuery) ([]document, error) {
	var found []document
	for _, key := range slices.Sorted(maps.Keys(c.Documents[q.Collection])) {
		raw := c.Documents[q.Collection][key]
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, fmt.Errorf("sdktest: the document %s of %s: %w", key, q.Collection, err)
		}
		ok := true
		for _, f := range q.Where {
			held, has := fields[f.Field]
			if !has {
				ok = false
				break
			}
			if m, err := matches(value(held), f); err != nil {
				return nil, err
			} else if !m {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		d := document{key: key, doc: raw}
		if q.OrderBy != "" {
			held, has := fields[q.OrderBy]
			if !has {
				continue
			}
			d.by = value(held)
		}
		found = append(found, d)
	}
	slices.SortFunc(found, func(a, b document) int {
		if q.OrderBy != "" {
			if n := compare(a.by, b.by); n != 0 {
				return n
			}
		}
		return strings.Compare(a.key, b.key)
	})
	if q.Desc {
		slices.Reverse(found)
	}
	return found, nil
}

// cursor is where a page of a query ended: its order, and its last document's key and value of the field it was
// ordered by ("" by key).
type cursor struct {
	By    string `json:"by"`
	Desc  bool   `json:"desc"`
	Key   string `json:"key"`
	Value string `json:"value,omitempty"`
}

// field is the cursor's value of the field the query was ordered by.
func (cur cursor) field() field {
	f := field{text: cur.Value}
	if d, err := decimal.NewFromString(cur.Value); err == nil {
		f.num = &d
	}
	return f
}

// after says whether d comes after the cursor in the order of its query.
func after(d document, cur cursor, desc bool) bool {
	n := 0
	if cur.By != "" {
		n = compare(d.by, cur.field())
	}
	if n == 0 {
		n = strings.Compare(d.key, cur.Key)
	}
	if desc {
		n = -n
	}
	return n > 0
}

// query answers "storage.query". It approximates the core's storage: a value that looks like a decimal is compared
// as a decimal and any other as text, where the core compares each indexed field as its declared type, and a document
// that does not hold the field it filters or orders by is left out, where the core indexes only what it declares.
// The acceptance tests pin the core's storage.
func (c *Core) query(q wire.StorageQuery) (wire.StoragePage, error) {
	limit := q.Limit
	if limit == 0 {
		limit = 100
	}
	if limit < 1 || limit > 1000 {
		return wire.StoragePage{}, fmt.Errorf("sdktest: the in-memory core takes a limit of 1 to 1000, not %d", q.Limit)
	}
	docs, err := c.find(q)
	if err != nil {
		return wire.StoragePage{}, err
	}
	if q.Cursor != "" {
		var cur cursor
		b, err := base64.RawURLEncoding.DecodeString(q.Cursor)
		if err == nil {
			err = json.Unmarshal(b, &cur)
		}
		if err != nil || cur.By != q.OrderBy || cur.Desc != q.Desc {
			return wire.StoragePage{}, fmt.Errorf("sdktest: a cursor is the next of a page of a query in the same order")
		}
		from := len(docs)
		for i, d := range docs {
			if after(d, cur, q.Desc) {
				from = i
				break
			}
		}
		docs = docs[from:]
	}
	page := wire.StoragePage{Documents: []wire.StorageDocument{}}
	n := min(limit, len(docs))
	for _, d := range docs[:n] {
		page.Documents = append(page.Documents, wire.StorageDocument{Key: d.key, Document: d.doc})
	}
	if len(docs) > n {
		b, _ := json.Marshal(cursor{By: q.OrderBy, Desc: q.Desc, Key: docs[n-1].key, Value: docs[n-1].by.text})
		page.Next = base64.RawURLEncoding.EncodeToString(b)
	}
	return page, nil
}
