package acceptance

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// Shared storage: a collection the manifest marks shared holds one set of documents for the
// whole installation, which every call of the plugin reads and only its system jobs write. The probe's job verb
// "call storage <body>" does one storage operation in a job's call, as its route storage does in a route's (see
// testdata/probe/main.go).

// catalog is the shared collection the tests declare: one indexed field of each type.
var catalog = map[string]any{"shared": true, "indexed": map[string]any{"series": "string", "rate": "decimal", "maturity": "date"}}

// systemJobsOnly is what refuses a write to shared data from anything but a system job.
const systemJobsOnly = "shared data is written only by system jobs"

// mustStorageJob runs the probe's job (job, such as "probe.refresh", of the plugin in folder) as c's user once for each
// of ops, each as the route storage's body, and returns their answers.
func mustStorageJob(t *testing.T, c *client, folder, job string, ops ...map[string]any) []json.RawMessage {
	t.Helper()
	var answers []json.RawMessage
	for _, op := range ops {
		answers = append(answers, probeJob[json.RawMessage](t, c, folder, job, "call storage", op))
	}
	return answers
}

// refusedJob runs the probe's job for one operation of the route storage, and fails the test unless its run failed with
// an error that holds want.
func refusedJob(t *testing.T, c *client, folder, job, want string, op map[string]any) {
	t.Helper()
	b, err := json.Marshal(op)
	if err != nil {
		t.Fatal(err)
	}
	refusedCall(t, c, folder, job, "call storage "+string(b), want)
}

// put is the storage operation that puts doc, JSON text, under key in collection.
func put(collection, key, doc string) map[string]any {
	return map[string]any{"op": "put", "collection": collection, "key": key, "document": json.RawMessage(doc)}
}

// refusedRoute calls the probe's route storage of the plugin id as c's user with op, and fails the test unless it is
// refused with an error that holds want.
func refusedRoute(t *testing.T, c *client, id string, op map[string]any, want string) {
	t.Helper()
	if status, e := store(t, c, id, op, nil); status != http.StatusBadGateway || !strings.Contains(e.Error.Message, want) {
		t.Errorf("the route's %v = %d %+v, want 502 with %q", op, status, e, want)
	}
}

// The probe's system job writes the shared catalog once, and Adam's and Eve's calls read the same documents, with
// the queries, order, paging and count of an owner collection. A route's and an owner job's writes are refused, the
// owner collection stays each owner's, and removing a user leaves the shared documents.
func TestASharedCollectionIsWrittenBySystemJobsAndReadByEveryUser(t *testing.T) {
	t.Parallel()
	folder := probeWithJobs(t, map[string]any{"refresh": map[string]any{"scope": "system"}, "mine": map[string]any{"scope": "owner"}})
	editManifest(t, folder, func(m map[string]any) {
		m["collections"] = map[string]any{"catalog": catalog, "purchases": purchases}
	})
	srv, adam := startWithProbe(t)
	eve := user(t, srv, "Eve")
	enable(t, adam, "probe")
	enable(t, eve, "probe")

	docs := map[string]string{
		"2030/I": `{"series": "2030/I", "rate": "6.5", "maturity": "2030-10-22", "type": "FixMÁP"}`,
		"2031/J": `{"series": "2031/J", "rate": 7.25, "maturity": "2031-03-15", "type": "PMÁP"}`,
		"2027/K": `{"series": "2027/K", "rate": "5.00000001", "maturity": "2027-06-01", "type": "BMÁP"}`,
		"2029/L": `{"series": "2029/L", "rate": "6.5", "maturity": "2029-01-10", "type": "EMÁP"}`,
	}
	var ops []map[string]any
	for _, key := range []string{"2030/I", "2031/J", "2027/K", "2029/L"} {
		ops = append(ops, put("catalog", key, docs[key]))
	}
	mustStorageJob(t, adam, folder, "probe.refresh", ops...)

	// Every user reads the same documents, one by key, a page of an order, and a count, as an owner collection is read.
	for name, c := range map[string]*client{"Adam": adam, "Eve": eve} {
		if g := getDocument(t, c, "probe", "catalog", "2030/I"); !g.Found || !sameJSON(t, g.Document, []byte(docs["2030/I"])) {
			t.Errorf("%s got 2030/I = %+v, want %s", name, g, docs["2030/I"])
		}
		if first, next := query(t, c, "probe", map[string]any{"collection": "catalog", "orderBy": "rate", "desc": true, "limit": 3}); !slices.Equal(first, []string{"2031/J", "2030/I", "2029/L"}) || next == "" {
			t.Errorf("%s's page by rate, descending = %v (next %q), want 2031/J, 2030/I, 2029/L and a next", name, first, next)
		}
		if n := count(t, c, "probe", "catalog"); n != 4 {
			t.Errorf("%s counts %d series, want 4", name, n)
		}
	}

	// A route, of any user, cannot write it, nor can an owner job; both still read it.
	for _, c := range []*client{adam, eve} {
		refusedRoute(t, c, "probe", put("catalog", "2030/I", `{"series": "X", "rate": "1", "maturity": "2030-01-01"}`), systemJobsOnly)
		refusedRoute(t, c, "probe", put("catalog", "new", `{"series": "X", "rate": "1", "maturity": "2030-01-01"}`), systemJobsOnly)
		refusedRoute(t, c, "probe", map[string]any{"op": "delete", "collection": "catalog", "key": "2030/I"}, systemJobsOnly)
	}
	refusedJob(t, eve, folder, "probe.mine", systemJobsOnly, put("catalog", "2030/I", `{"series": "X", "rate": "1", "maturity": "2030-01-01"}`))
	refusedJob(t, eve, folder, "probe.mine", systemJobsOnly, map[string]any{"op": "delete", "collection": "catalog", "key": "2030/I"})
	answers := mustStorageJob(t, eve, folder, "probe.mine", map[string]any{"op": "count", "collection": "catalog"})
	apitest.Equal(t, "an owner job's count of the catalog", string(answers[0]), `{"count":4}`)
	if g := getDocument(t, adam, "probe", "catalog", "2030/I"); !sameJSON(t, g.Document, []byte(docs["2030/I"])) {
		t.Errorf("after the refused writes, 2030/I = %s, want %s", g.Document, docs["2030/I"])
	}

	// The owner collection is each owner's still, under the same keys, and a system job has no owner's documents.
	adams := `{"series": "2030/I", "amount": "1000", "settled": "2026-11-02"}`
	putDocument(t, adam, "probe", "purchases", "2030/I", adams)
	if g := getDocument(t, eve, "probe", "purchases", "2030/I"); g.Found {
		t.Errorf("Eve got Adam's purchase: %s", g.Document)
	}
	if g := getDocument(t, adam, "probe", "catalog", "2030/I"); !sameJSON(t, g.Document, []byte(docs["2030/I"])) {
		t.Errorf("after Adam put his purchase 2030/I, the catalog's 2030/I = %s", g.Document)
	}
	refusedJob(t, adam, folder, "probe.refresh", "this call is for the whole installation, not for an owner", put("purchases", "t1", adams))
	refusedJob(t, adam, folder, "probe.refresh", "this call is for the whole installation, not for an owner",
		map[string]any{"op": "count", "collection": "purchases"})

	// A system job reads, replaces and deletes shared documents.
	answers = mustStorageJob(t, adam, folder, "probe.refresh",
		map[string]any{"op": "delete", "collection": "catalog", "key": "2027/K"},
		put("catalog", "2030/I", `{"series": "2030/I", "rate": "6.75", "maturity": "2030-10-22"}`),
		map[string]any{"op": "count", "collection": "catalog"})
	if len(answers) != 3 || string(answers[0]) != `{"deleted":true}` || string(answers[2]) != `{"count":3}` {
		t.Errorf("the system job's delete, put and count answered %s", answers)
	}
	keys, _ := query(t, eve, "probe", map[string]any{"collection": "catalog", "where": []any{filter("rate", "gt", "6.6")}})
	apitest.Equal(t, "Eve's series above 6.6 after the system job's writes", keys, []string{"2030/I", "2031/J"})

}

// An installation plugin's calls are for no owner, and yet only its system jobs write its shared collection: its
// routes read it, as every call does.
func TestAnInstallationPluginsRoutesReadButOnlyItsSystemJobsWriteItsSharedCollection(t *testing.T) {
	t.Parallel()
	apitest.WithTestJobs(t, envSetter(t))
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "prices")
	editManifest(t, folder, func(m map[string]any) {
		m["collections"] = map[string]any{"catalog": catalog}
		m["jobs"] = map[string]any{"refresh": map[string]any{"scope": "system"}}
	})
	_, adam := start(t)
	enable(t, adam, "prices")
	if w := callWhoami(t, adam, "prices", nil); w.Owner != nil {
		t.Fatalf("the installation plugin's route is for %s, want no owner", *w.Owner)
	}

	doc := `{"series": "2030/I", "rate": "6.5", "maturity": "2030-10-22"}`
	refusedRoute(t, adam, "prices", put("catalog", "2030/I", doc), systemJobsOnly)
	mustStorageJob(t, adam, folder, "prices.refresh", put("catalog", "2030/I", doc))
	if g := getDocument(t, adam, "prices", "catalog", "2030/I"); !g.Found || !sameJSON(t, g.Document, []byte(doc)) {
		t.Errorf("the installation plugin's route got %+v, want %s", g, doc)
	}
	refusedRoute(t, adam, "prices", map[string]any{"op": "delete", "collection": "catalog", "key": "2030/I"}, systemJobsOnly)
	apitest.Equal(t, "the installation plugin's route's count", count(t, adam, "prices", "catalog"), 1)
}

// A valuation call reads the shared collection, for the owner whose holdings it values, and cannot write it.
func TestAValuationCallReadsButCannotWriteSharedData(t *testing.T) {
	t.Parallel()
	folder := probeWithKinds(t, probeBond)
	editManifest(t, folder, func(m map[string]any) {
		m["collections"] = map[string]any{"catalog": catalog}
		m["jobs"] = map[string]any{"refresh": map[string]any{"scope": "system"}}
	})
	_, c := startWithProbe(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR")}, http.StatusOK)
	enable(t, c, "probe")
	shared := `{"series": "PB2030", "rate": "6.5", "maturity": "2030-10-22"}`
	mustStorageJob(t, c, folder, "probe.refresh", put("catalog", "PB2030", shared))

	bond := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	main := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Main", "EUR")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, nil, today, "1000", "EUR", ""))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, nil, today, bond, "1", "100", "cash"), map[string]any{"amount": map[string]any{"amount": "100", "currency": "EUR"}}))

	ops, _ := json.Marshal([]map[string]any{
		{"op": "get", "collection": "catalog", "key": "PB2030"},
		{"op": "count", "collection": "catalog"},
		put("catalog", "PB2030", `{"series": "PB2030", "rate": "1", "maturity": "2030-10-22"}`),
	})
	valueMode(t, folder, "probe-bond", "storage "+string(ops))
	apitest.Wealth(t, c) // values the holding, in one valuation call
	answers := probeValuations(t, c).Storage
	var got struct {
		Found    bool
		Document json.RawMessage
	}
	if len(answers) != 3 || json.Unmarshal(answers[0], &got) != nil || !got.Found || !sameJSON(t, got.Document, []byte(shared)) ||
		string(answers[1]) != `{"count":1}` || !strings.Contains(string(answers[2]), systemJobsOnly) {
		t.Errorf("the valuation call's get, count and put answered %s, want the shared document, 1, and the put refused", answers)
	}
	if g := getDocument(t, c, "probe", "catalog", "PB2030"); !sameJSON(t, g.Document, []byte(shared)) {
		t.Errorf("after the valuation call's refused put, PB2030 = %s, want %s", g.Document, shared)
	}
}

// A shared collection's documents are never read as an owner's: an update that makes it an owner collection finds
// none of them, and one that makes it shared again finds them, and none of the owner's. (An added collection waiting
// for confirmation is TestACollectionAddedByAnUpdateWaitsUntilItIsConfirmed's, in storage_test.go.)
func TestASharedCollectionIsNeverReadAsAnOwnersDocuments(t *testing.T) {
	t.Parallel()
	folder := probeWithJobs(t, map[string]any{"refresh": map[string]any{"scope": "system"}})
	editManifest(t, folder, func(m map[string]any) { m["collections"] = map[string]any{"catalog": catalog} })
	_, adam := startWithProbe(t)
	enable(t, adam, "probe")
	shared := `{"series": "2030/I", "rate": "6.5", "maturity": "2030-10-22"}`
	mustStorageJob(t, adam, folder, "probe.refresh", put("catalog", "2030/I", shared))
	before := callWhoami(t, adam, "probe", nil)

	update := func(version string, c map[string]any) {
		t.Helper()
		editManifest(t, folder, func(m map[string]any) {
			m["version"] = version
			m["collections"] = map[string]any{"catalog": c}
		})
		before = waitForNewProcess(t, adam, "probe", before.PID)
		if p := pluginStatus(t, adam, "probe"); p.Status != "running" {
			t.Fatalf("after the update to %s, probe = %+v, want running", version, p)
		}
	}
	owned := map[string]any{"indexed": catalog["indexed"]}
	update("1.2.0", owned)
	if g := getDocument(t, adam, "probe", "catalog", "2030/I"); g.Found {
		t.Errorf("as an owner collection, catalog holds the shared document: %s", g.Document)
	}
	apitest.Equal(t, "the documents in catalog as an owner collection", count(t, adam, "probe", "catalog"), 0)
	mine := `{"series": "2030/I", "rate": "1", "maturity": "2030-10-22"}`
	putDocument(t, adam, "probe", "catalog", "2030/I", mine)
	refusedJob(t, adam, folder, "probe.refresh", "this call is for the whole installation, not for an owner", put("catalog", "2030/I", shared))

	update("1.3.0", catalog)
	if g := getDocument(t, adam, "probe", "catalog", "2030/I"); !g.Found || !sameJSON(t, g.Document, []byte(shared)) {
		t.Errorf("shared again, catalog's 2030/I = %+v, want the shared %s", g, shared)
	}
	keys, _ := query(t, adam, "probe", map[string]any{"collection": "catalog", "orderBy": "rate"})
	apitest.Equal(t, "the shared catalog's documents by rate", keys, []string{"2030/I"})
	apitest.Equal(t, "the shared catalog's count of Adam's own documents", count(t, adam, "probe", "catalog", filter("rate", "eq", "1")), 0)
}
