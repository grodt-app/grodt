package acceptance

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// Plugin storage: documents in the collections a plugin's manifest declares, kept through
// the core for the calling plugin and owner. The probe's route storage calls the SDK as its body says (see
// testdata/probe/main.go).

// purchases is the collection the storage tests declare: one indexed field of each type.
var purchases = map[string]any{"indexed": map[string]any{"series": "string", "amount": "decimal", "settled": "date"}}

// probeWithCollections installs the probe as the plugin id in the plugin folder dir, with the collections as its
// manifest declares them, and returns its folder.
func probeWithCollections(t *testing.T, dir, id string, collections map[string]any) string {
	t.Helper()
	folder := filepath.Join(dir, id)
	if err := os.Rename(installProbe(t, t.TempDir(), "probe"), folder); err != nil {
		t.Fatal(err)
	}
	editManifest(t, folder, func(m map[string]any) {
		m["id"] = id
		m["collections"] = collections
	})
	return folder
}

// store calls the probe's route storage of the plugin id as c's user with req, such as {"op": "get", ...}, and
// decodes its answer into out. It returns the status and, unless it is 200, the error.
func store(t *testing.T, c *client, id string, req map[string]any, out any) (int, apitest.ErrorBody) {
	t.Helper()
	status, raw, _, err := c.Send("POST", "/api/v1/plugins/"+id+"/routes/storage", req)
	if err != nil {
		t.Fatal(err)
	}
	var e apitest.ErrorBody
	if status != http.StatusOK {
		json.Unmarshal(raw, &e)
		return status, e
	}
	if out != nil {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if err := d.Decode(out); err != nil {
			t.Fatalf("the storage route answered %s: %v", raw, err)
		}
	}
	return status, e
}

// mustStore is store, failing the test unless it answers 200.
func mustStore(t *testing.T, c *client, id string, req map[string]any, out any) {
	t.Helper()
	if status, e := store(t, c, id, req, out); status != http.StatusOK {
		t.Fatalf("storage %v of %s = %d %+v, want 200", req, id, status, e)
	}
}

// got is the answer of the probe's storage op get.
type got struct {
	Found    bool            `json:"found"`
	Document json.RawMessage `json:"document"`
}

// getDocument gets the document key of collection from the plugin id as c's user.
func getDocument(t *testing.T, c *client, id, collection, key string) got {
	t.Helper()
	var g got
	mustStore(t, c, id, map[string]any{"op": "get", "collection": collection, "key": key}, &g)
	return g
}

// putDocument puts doc, as JSON text, under key in collection of the plugin id as c's user.
func putDocument(t *testing.T, c *client, id, collection, key, doc string) {
	t.Helper()
	mustStore(t, c, id, map[string]any{"op": "put", "collection": collection, "key": key, "document": json.RawMessage(doc)}, nil)
}

// sameJSON says whether the JSON texts a and b hold the same value, numbers compared as their text.
func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	decode := func(b []byte) any {
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		var v any
		if err := d.Decode(&v); err != nil {
			t.Fatalf("%s is not JSON: %v", b, err)
		}
		return v
	}
	x, _ := json.Marshal(decode(a))
	y, _ := json.Marshal(decode(b))
	return bytes.Equal(x, y)
}

// query runs the probe's storage op query of the plugin id as c's user, with the rest of req, and returns the keys
// found and the next cursor.
func query(t *testing.T, c *client, id string, req map[string]any) (keys []string, next string) {
	t.Helper()
	req["op"] = "query"
	var page struct {
		Documents []struct{ Key string } `json:"documents"`
		Next      string                 `json:"next"`
	}
	mustStore(t, c, id, req, &page)
	keys = []string{}
	for _, d := range page.Documents {
		keys = append(keys, d.Key)
	}
	return keys, page.Next
}

// count runs the probe's storage op count of the plugin id as c's user with the filters where.
func count(t *testing.T, c *client, id, collection string, where ...map[string]any) int {
	t.Helper()
	var n struct{ Count int }
	mustStore(t, c, id, map[string]any{"op": "count", "collection": collection, "where": where}, &n)
	return n.Count
}

// filter is a filter of a query.
func filter(field, op string, value any) map[string]any {
	return map[string]any{"field": field, "op": op, "value": value}
}

func TestAPluginPutsGetsAndDeletesItsOwnersDocumentsWithExactDecimals(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	probeWithCollections(t, dir, "probe", map[string]any{"purchases": purchases})
	_, c := start(t)
	enable(t, c, "probe")

	if g := getDocument(t, c, "probe", "purchases", "t1"); g.Found {
		t.Fatalf("a document never put = %+v, want not found", g)
	}
	// Decimals as strings and as numbers, past what a float holds, come back exactly.
	doc := `{"series": "2030/I", "amount": "123456789012345678.123456789012345678", "settled": "2026-11-20",
		"accrued": 0.1000000000000000000000000001, "price": "100.50", "notes": {"lots": [1, 2]}}`
	putDocument(t, c, "probe", "purchases", "t1", doc)
	if g := getDocument(t, c, "probe", "purchases", "t1"); !g.Found || !sameJSON(t, g.Document, []byte(doc)) {
		t.Fatalf("got %s, want %s", g.Document, doc)
	}

	// A put under the same key replaces the document.
	replaced := `{"series": "2030/I", "amount": "1.10", "settled": "2026-11-21"}`
	putDocument(t, c, "probe", "purchases", "t1", replaced)
	if g := getDocument(t, c, "probe", "purchases", "t1"); !g.Found || !sameJSON(t, g.Document, []byte(replaced)) {
		t.Fatalf("after replacing, got %s, want %s", g.Document, replaced)
	}

	var deleted struct{ Deleted bool }
	mustStore(t, c, "probe", map[string]any{"op": "delete", "collection": "purchases", "key": "t1"}, &deleted)
	if !deleted.Deleted {
		t.Error("deleting the document said it was not there")
	}
	if g := getDocument(t, c, "probe", "purchases", "t1"); g.Found {
		t.Errorf("a deleted document = %+v, want not found", g)
	}
	mustStore(t, c, "probe", map[string]any{"op": "delete", "collection": "purchases", "key": "t1"}, &deleted)
	if deleted.Deleted {
		t.Error("deleting a document that is not there said it deleted one")
	}
}

// A document that does not hold its collection's indexed fields as their types is refused, and so is a query by a
// field that is not indexed: the route answers them 502 for the plugin's author. The rules and their messages are the
// table tests of internal/storage; these two prove that the route carries them.
func TestADocumentOrQueryThatDoesNotMatchTheIndexedFieldsIsRefused(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	probeWithCollections(t, dir, "probe", map[string]any{"purchases": purchases})
	_, c := start(t)
	enable(t, c, "probe")

	if status, e := store(t, c, "probe", map[string]any{"op": "put", "collection": "purchases", "key": "t1",
		"document": json.RawMessage(`{"series": "2030/I", "amount": "1"}`)}, nil); status != http.StatusBadGateway ||
		!strings.Contains(e.Error.Message, "document.settled: is required") {
		t.Errorf("a document without an indexed field = %d %+v, want 502 with ...document.settled: is required...", status, e)
	}
	if status, e := store(t, c, "probe", map[string]any{"op": "query", "collection": "purchases",
		"where": []any{filter("price", "eq", "1")}}, nil); status != http.StatusBadGateway ||
		!strings.Contains(e.Error.Message, `where.0.field: must be an indexed field of purchases, not "price"`) {
		t.Errorf("a filter on a field that is not indexed = %d %+v, want 502 naming price", status, e)
	}
}

// A query finds documents by an indexed field's value, in the order of another, and goes on from a page's cursor. The
// rules, orders and counts are the table tests' of internal/storage; this proves the route's page and its cursor
// across two pages.
func TestAQueryFiltersOrdersAndPagesByIndexedFields(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	probeWithCollections(t, dir, "probe", map[string]any{"purchases": purchases})
	_, c := start(t)
	enable(t, c, "probe")

	for _, d := range []struct{ key, series, amount, settled string }{
		{"a", "2030/I", "9", "2026-11-05"},
		{"b", "2030/I", "10", "2026-11-02"},
		{"c", "2031/J", "0.10000000000000000001", "2026-11-04"},
		{"d", "2030/I", "0.1", "2026-11-03"},
		{"e", "2030/I", "100.5", "2026-11-03"},
		{"f", "2032/K", "-3", "2025-12-31"},
	} {
		putDocument(t, c, "probe", "purchases", d.key,
			`{"series": "`+d.series+`", "amount": "`+d.amount+`", "settled": "`+d.settled+`"}`)
	}
	first, next := query(t, c, "probe", map[string]any{"collection": "purchases", "orderBy": "settled", "desc": true, "limit": 2,
		"where": []any{filter("series", "eq", "2030/I")}})
	if !slices.Equal(first, []string{"a", "e"}) || next == "" {
		t.Errorf("the first page by date, descending = %v (next %q), want a, e and a next", first, next)
	}
	rest, next := query(t, c, "probe", map[string]any{"collection": "purchases", "orderBy": "settled", "desc": true, "limit": 2,
		"where": []any{filter("series", "eq", "2030/I")}, "cursor": next})
	if !slices.Equal(rest, []string{"d", "b"}) || next != "" {
		t.Errorf("the second page = %v (next %q), want d, b and no next", rest, next)
	}
}

// A collection added by an update is a new permission: the plugin waits until it is confirmed. A manifest
// whose collection is not valid makes the plugin invalid, with the reader's message.
func TestACollectionAddedByAnUpdateWaitsUntilItIsConfirmed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "probe")
	_, c := start(t)
	enable(t, c, "probe")
	before := callWhoami(t, c, "probe", nil)
	if status, e := store(t, c, "probe", map[string]any{"op": "count", "collection": "purchases"}, nil); status != http.StatusBadGateway ||
		!strings.Contains(e.Error.Message, `the manifest declares no collection "purchases"`) {
		t.Errorf("counting a collection the manifest does not declare = %d %+v, want 502", status, e)
	}

	editManifest(t, folder, func(m map[string]any) {
		m["collections"] = map[string]any{"purchases": map[string]any{"indexed": map[string]any{"amount": "number"}}}
	})
	p := waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "invalid" })
	if want := `collections.purchases.indexed.amount: must be "string", "decimal" or "date", not "number"`; p.Error == nil || *p.Error != want {
		t.Errorf("probe with a collection of a bad type = %+v, want invalid with %q", p.Error, want)
	}

	editManifest(t, folder, func(m map[string]any) {
		m["version"] = "1.1.0"
		m["collections"] = map[string]any{"purchases": purchases}
	})
	p = waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "unconfirmed" })
	if p.Added == nil || !slices.Equal(p.Added.Collections, []string{"purchases"}) || len(p.Added.Jobs)+len(p.Added.Settings) != 0 {
		t.Errorf("the update asks for %+v, want the collection purchases only", p.Added)
	}
	if p.Asks == nil || !slices.Equal(p.Asks.Collections, []string{"purchases"}) {
		t.Errorf("the updated probe asks for %+v, want the collection purchases among it", p.Asks)
	}
	waitUntilGone(t, before.PID, "its update asked for more")
	routeUnavailable(t, c, "probe", "before its new collection was confirmed")

	if p := enable(t, c, "probe"); p.Status != "running" || p.Added != nil {
		t.Fatalf("confirming the update answered %+v, want running", p)
	}
	putDocument(t, c, "probe", "purchases", "t1", `{"series": "2030/I", "amount": "1", "settled": "2026-11-20"}`)
	apitest.Equal(t, "the documents in the new collection", count(t, c, "probe", "purchases"), 1)
}

// When an update declares other indexed fields of a collection, the documents already kept are found by them, as
// their bodies hold them; adding or changing an indexed field asks for no confirmation, as it is no new permission.
func TestDocumentsAreFoundByTheIndexedFieldsAnUpdateDeclares(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := probeWithCollections(t, dir, "probe", map[string]any{"purchases": map[string]any{"indexed": map[string]any{"series": "string"}}})
	_, c := start(t)
	enable(t, c, "probe")
	putDocument(t, c, "probe", "purchases", "t1", `{"series": "C", "amount": "5", "settled": "2026-11-03"}`)
	putDocument(t, c, "probe", "purchases", "t2", `{"series": "A", "amount": 50, "settled": "2026-11-02"}`)
	putDocument(t, c, "probe", "purchases", "t3", `{"series": "B", "amount": "x"}`)
	before := callWhoami(t, c, "probe", nil)

	update := func(version string, indexed map[string]any) {
		t.Helper()
		editManifest(t, folder, func(m map[string]any) {
			m["version"] = version
			m["collections"] = map[string]any{"purchases": map[string]any{"indexed": indexed}}
		})
		before = waitForNewProcess(t, c, "probe", before.PID)
		if p := pluginStatus(t, c, "probe"); p.Status != "running" {
			t.Fatalf("after the update to %s, probe = %+v, want running", version, p)
		}
	}
	// Two fields more: a document that holds one as its type is found by it, one that does not is left out.
	update("1.1.0", map[string]any{"series": "string", "amount": "decimal", "settled": "date"})
	keys, _ := query(t, c, "probe", map[string]any{"collection": "purchases", "orderBy": "amount"})
	apitest.Equal(t, "the documents by the new decimal amount", keys, []string{"t1", "t2"})
	apitest.Equal(t, "the documents from 2026-11-03 by the new date settled",
		count(t, c, "probe", "purchases", filter("settled", "gte", "2026-11-03")), 1)
	if status, e := store(t, c, "probe", map[string]any{"op": "put", "collection": "purchases", "key": "t4",
		"document": json.RawMessage(`{"series": "D"}`)}, nil); status != http.StatusBadGateway || !strings.Contains(e.Error.Message, "document.amount: is required") {
		t.Errorf("a new document without the new fields = %d %+v, want 502 refused", status, e)
	}

	// A field changes its type, and one is gone: each is found as the manifest declares it now.
	update("1.2.0", map[string]any{"series": "string", "amount": "string"})
	keys, _ = query(t, c, "probe", map[string]any{"collection": "purchases", "orderBy": "amount"})
	apitest.Equal(t, "the documents by amount as a string", keys, []string{"t1", "t3"})
	keys, _ = query(t, c, "probe", map[string]any{"collection": "purchases", "where": []any{filter("series", "eq", "A")}})
	apitest.Equal(t, "the documents by series A", keys, []string{"t2"})
	if status, e := store(t, c, "probe", map[string]any{"op": "query", "collection": "purchases", "orderBy": "settled"}, nil); status != http.StatusBadGateway ||
		!strings.Contains(e.Error.Message, `orderBy: must be an indexed field of purchases, not "settled"`) {
		t.Errorf("ordering by a field no longer indexed = %d %+v, want 502", status, e)
	}
}

// Two users who enabled the same plugin each see only their own documents, under the same keys; two plugins that
// declare a collection of the same name never see each other's; and a call for no owner has no documents.
func TestEachOwnerAndEachPluginSeesOnlyItsOwnDocuments(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	probeWithCollections(t, dir, "probe", map[string]any{"purchases": purchases})
	probeWithCollections(t, dir, "other", map[string]any{"purchases": purchases})
	prices := installProbe(t, dir, "prices")
	editManifest(t, prices, func(m map[string]any) { m["collections"] = map[string]any{"purchases": purchases} })
	srv, adam := start(t)
	createUser(t, srv.DataDir, "Eve", "eve-password-for-tests")
	eve := apitest.NewClient(t, srv.URL)
	if status, _ := apitest.Login(eve, "Eve", "eve-password-for-tests"); status != http.StatusCreated {
		t.Fatalf("login as Eve = %d", status)
	}
	for _, id := range []string{"probe", "other"} {
		enable(t, adam, id)
		enable(t, eve, id)
	}

	adams := `{"series": "2030/I", "amount": "1000", "settled": "2026-11-02"}`
	eves := `{"series": "2031/J", "amount": "5", "settled": "2026-11-03"}`
	putDocument(t, adam, "probe", "purchases", "t1", adams)
	putDocument(t, adam, "probe", "purchases", "t2", adams)
	// Eve does not see Adam's documents, by key, by query or by count, and cannot delete them.
	if g := getDocument(t, eve, "probe", "purchases", "t1"); g.Found {
		t.Errorf("Eve got Adam's document: %s", g.Document)
	}
	keys, _ := query(t, eve, "probe", map[string]any{"collection": "purchases"})
	apitest.Equal(t, "Eve's query's documents", len(keys), 0)
	keys, _ = query(t, eve, "probe", map[string]any{"collection": "purchases",
		"where": []any{filter("series", "eq", "2030/I")}, "orderBy": "settled"})
	apitest.Equal(t, "Eve's query's documents by Adam's series", len(keys), 0)
	apitest.Equal(t, "Eve's count of Adam's documents", count(t, eve, "probe", "purchases"), 0)
	var deleted struct{ Deleted bool }
	mustStore(t, eve, "probe", map[string]any{"op": "delete", "collection": "purchases", "key": "t1"}, &deleted)
	if deleted.Deleted {
		t.Error("Eve deleted Adam's document")
	}
	// Under the same key, Eve keeps her own document, and Adam's stays his.
	putDocument(t, eve, "probe", "purchases", "t1", eves)
	if g := getDocument(t, adam, "probe", "purchases", "t1"); !g.Found || !sameJSON(t, g.Document, []byte(adams)) {
		t.Errorf("Adam's t1 after Eve put hers = %s, want his own %s", g.Document, adams)
	}
	if g := getDocument(t, eve, "probe", "purchases", "t1"); !g.Found || !sameJSON(t, g.Document, []byte(eves)) {
		t.Errorf("Eve's t1 = %s, want hers %s", g.Document, eves)
	}
	keys, _ = query(t, adam, "probe", map[string]any{"collection": "purchases"})
	apitest.Equal(t, "Adam's query's documents", keys, []string{"t1", "t2"})
	apitest.Equal(t, "Eve's count of her documents", count(t, eve, "probe", "purchases"), 1)

	// Another plugin with a collection of the same name sees none of probe's documents, for either user.
	for _, c := range []*client{adam, eve} {
		if g := getDocument(t, c, "other", "purchases", "t1"); g.Found {
			t.Errorf("the plugin other got probe's document: %s", g.Document)
		}
		apitest.Equal(t, "the plugin other's count of probe's documents", count(t, c, "other", "purchases"), 0)
	}
	putDocument(t, adam, "other", "purchases", "t1", eves)
	if g := getDocument(t, adam, "probe", "purchases", "t1"); !sameJSON(t, g.Document, []byte(adams)) {
		t.Errorf("probe's t1 after other put its own = %s, want Adam's %s", g.Document, adams)
	}

	// A collection the manifest does not declare is refused, so is one of another plugin's.
	if status, e := store(t, adam, "probe", map[string]any{"op": "get", "collection": "secrets", "key": "t1"}, nil); status != http.StatusBadGateway ||
		!strings.Contains(e.Error.Message, `the manifest declares no collection "secrets"`) {
		t.Errorf("getting from an undeclared collection = %d %+v, want 502 naming it", status, e)
	}

	// An installation plugin's calls are for no owner: it has no owner's documents to read or write.
	enable(t, adam, "prices")
	for _, op := range []map[string]any{
		{"op": "put", "collection": "purchases", "key": "t1", "document": json.RawMessage(adams)},
		{"op": "get", "collection": "purchases", "key": "t1"},
		{"op": "count", "collection": "purchases"},
	} {
		if status, e := store(t, adam, "prices", op, nil); status != http.StatusBadGateway ||
			!strings.Contains(e.Error.Message, "this call is for the whole installation, not for an owner") {
			t.Errorf("an installation plugin's %s = %d %+v, want 502 saying it has no owner", op["op"], status, e)
		}
	}
}
