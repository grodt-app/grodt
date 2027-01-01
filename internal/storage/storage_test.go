package storage

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/sdk/wire"
)

// bonds is the collection of the tests: price (decimal), series (string) and due (date), indexed.
var bonds = Collection{
	Name:    "bonds",
	Indexed: map[string]string{"price": "decimal", "series": "string", "due": "date"},
}

// probeScope inserts the user the tests' documents belong to, and returns their scope.
func probeScope(t *testing.T, d DB) Scope {
	t.Helper()
	id := uuid.NewV7()
	if _, err := d.Exec(context.Background(),
		"INSERT INTO users (id, username, password_hash) VALUES ($1, $2, $3)",
		id, "probe", "scrypt"); err != nil {
		t.Fatalf("inserting the user: %v", err)
	}
	return OwnerScope("probe", id)
}

// put keeps doc under key in the collection c.
func put(t *testing.T, d DB, sc Scope, c Collection, key, doc string) {
	t.Helper()
	if err := Put(context.Background(), d, sc, c, key, []byte(doc)); err != nil {
		t.Fatalf("Put(%q): %v", key, err)
	}
}

// keys returns the keys of a page's documents, in its order.
func keys(page wire.StoragePage) []string {
	got := make([]string, len(page.Documents))
	for i, doc := range page.Documents {
		got[i] = doc.Key
	}
	return got
}

// query returns the page q finds.
func query(t *testing.T, d DB, sc Scope, q wire.StorageQuery) wire.StoragePage {
	t.Helper()
	page, err := Query(context.Background(), d, sc, bonds, q)
	if err != nil {
		t.Fatalf("Query(%+v): %v", q, err)
	}
	return page
}

func TestFillReadsEveryPage(t *testing.T) {
	old := fillPage
	fillPage = 2
	t.Cleanup(func() { fillPage = old })
	d := dbtest.Open(t)
	sc := probeScope(t, d)
	priceOnly := Collection{Name: "bonds", Indexed: map[string]string{"price": "decimal"}}
	for _, key := range []string{"a", "b", "c", "d", "e"} {
		put(t, d, sc, priceOnly, key, `{"price":"1","series":"A"}`)
	}
	shared := SharedScope("probe")
	for _, key := range []string{"x", "y"} {
		put(t, d, shared, priceOnly, key, `{"price":"1","series":"A"}`)
	}

	filter := []wire.StorageFilter{{Field: "series", Op: "eq", Value: json.RawMessage(`"A"`)}}
	if got := keys(query(t, d, sc, wire.StorageQuery{Collection: "bonds", Where: filter})); !slices.Equal(got, []string{"a", "b", "c", "d", "e"}) {
		t.Errorf(`series eq "A" = %v, want [a b c d e]`, got)
	}
	page, err := Query(context.Background(), d, shared, bonds, wire.StorageQuery{Collection: "bonds", Where: filter})
	if err != nil {
		t.Fatalf(`Query of the shared documents with series eq "A": %v`, err)
	}
	if got := keys(page); !slices.Equal(got, []string{"x", "y"}) {
		t.Errorf(`series eq "A" of the shared documents = %v, want [x y]`, got)
	}

	slots, _ := layout(bonds.Indexed)
	s, ok := find(slots, "series")
	if !ok {
		t.Fatal("series is not an indexed field of bonds")
	}
	var nulls int
	if err := d.QueryRow(context.Background(), "SELECT count(*) FROM plugin_documents WHERE "+s.column+" IS NULL").Scan(&nulls); err != nil {
		t.Fatalf("counting the documents without a series slot: %v", err)
	}
	if nulls != 0 {
		t.Errorf("%d documents have no series slot, want none", nulls)
	}
}

// TestPutRefusesADocumentThatDoesNotMatchTheIndexedFields proves every refusal of a document whose indexed fields are
// not their types, each with the message that tells the plugin's author what to send, and that a decimal may be a JSON
// number.
func TestPutRefusesADocumentThatDoesNotMatchTheIndexedFields(t *testing.T) {
	d := dbtest.Open(t)
	sc := probeScope(t, d)
	for _, c := range []struct{ what, key, doc, want string }{
		{"a document without an indexed field", "t1", `{"series": "2030/I", "price": "1"}`,
			"document.due: is required: it is an indexed field of bonds"},
		{"a number for a string", "t1", `{"series": 2030, "price": "1", "due": "2026-11-20"}`,
			"document.series: must be a string of at most 1024 bytes"},
		{"null for a string", "t1", `{"series": null, "price": "1", "due": "2026-11-20"}`,
			"document.series: must be a string of at most 1024 bytes"},
		{"text for a decimal", "t1", `{"series": "2030/I", "price": "ten", "due": "2026-11-20"}`,
			`document.price: must be a decimal, such as "12.50"`},
		{"a decimal with an exponent", "t1", `{"series": "2030/I", "price": 1e5, "due": "2026-11-20"}`,
			`document.price: must be a decimal, such as "12.50"`},
		{"a day that does not exist", "t1", `{"series": "2030/I", "price": "1", "due": "2026-02-30"}`,
			`document.due: must be a date, such as "2026-11-20"`},
		{"a time for a date", "t1", `{"series": "2030/I", "price": "1", "due": "2026-11-20T10:00:00Z"}`,
			`document.due: must be a date, such as "2026-11-20"`},
		{"an array", "t1", `[1, 2]`, "document: must be a JSON object"},
		{"an empty key", "", `{"series": "2030/I", "price": "1", "due": "2026-11-20"}`,
			"key: must be text of 1 to 256 bytes, not \"\""},
	} {
		err := Put(context.Background(), d, sc, bonds, c.key, []byte(c.doc))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s = %v, want an error with %q", c.what, err, c.want)
		}
	}
	// A decimal as a JSON number is a decimal.
	put(t, d, sc, bonds, "t1", `{"series": "2030/I", "price": 12.50, "due": "2026-11-20"}`)
	if n, err := Count(context.Background(), d, sc, bonds, nil); err != nil || n != 1 {
		t.Errorf("after a document of every indexed field, Count = %d (%v), want 1", n, err)
	}
}

// TestQueryRefusesWhatIsNotAnIndexedField proves every refusal of a query, each with the message that tells the
// plugin's author what to ask.
func TestQueryRefusesWhatIsNotAnIndexedField(t *testing.T) {
	d := dbtest.Open(t)
	sc := probeScope(t, d)
	filter := func(field, op, value string) wire.StorageFilter {
		return wire.StorageFilter{Field: field, Op: op, Value: json.RawMessage(value)}
	}
	for _, c := range []struct {
		what string
		q    wire.StorageQuery
		want string
	}{
		{"a filter on a field that is not indexed", wire.StorageQuery{Where: []wire.StorageFilter{filter("rate", "eq", `"1"`)}},
			`where.0.field: must be an indexed field of bonds, not "rate"`},
		{"a date filter with a decimal", wire.StorageQuery{Where: []wire.StorageFilter{filter("series", "eq", `"x"`), filter("due", "gte", `"12.5"`)}},
			`where.1.value: must be a date, such as "2026-11-20", as due is`},
		{"a decimal filter with text", wire.StorageQuery{Where: []wire.StorageFilter{filter("price", "lt", `"much"`)}},
			`where.0.value: must be a decimal, such as "12.50", as price is`},
		{"an order by a field that is not indexed", wire.StorageQuery{OrderBy: "rate"},
			`orderBy: must be an indexed field of bonds, not "rate"`},
		{"a page of 1001", wire.StorageQuery{Limit: 1001}, "limit: must be from 1 to 1000, not 1001"},
		{"a cursor that is not one", wire.StorageQuery{Cursor: "nonsense"},
			"cursor: must be the next of a page of a query in the same order"},
	} {
		if _, err := Query(context.Background(), d, sc, bonds, c.q); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s = %v, want an error with %q", c.what, err, c.want)
		}
	}
}

// TestQueriesFilterOrderAndPageByIndexedFields proves that a query finds documents by equality and range on indexed
// fields, in the order of one, ascending or descending, by pages with a cursor, and that a count counts what its
// filters find: decimals compare as numbers and dates as days.
func TestQueriesFilterOrderAndPageByIndexedFields(t *testing.T) {
	d := dbtest.Open(t)
	sc := probeScope(t, d)
	for _, doc := range []struct{ key, series, price, due string }{
		{"a", "2030/I", "9", "2026-11-05"},
		{"b", "2030/I", "10", "2026-11-02"},
		{"c", "2031/J", "0.10000000000000000001", "2026-11-04"},
		{"d", "2030/I", "0.1", "2026-11-03"},
		{"e", "2030/I", "100.5", "2026-11-03"},
		{"f", "2032/K", "-3", "2025-12-31"},
	} {
		put(t, d, sc, bonds, doc.key, `{"series": "`+doc.series+`", "price": "`+doc.price+`", "due": "`+doc.due+`"}`)
	}
	filter := func(field, op, value string) wire.StorageFilter {
		return wire.StorageFilter{Field: field, Op: op, Value: json.RawMessage(value)}
	}
	for _, c := range []struct {
		what    string
		q       wire.StorageQuery
		want    []string
		matches int // what Count finds with the same filters
	}{
		{"all, by key", wire.StorageQuery{}, []string{"a", "b", "c", "d", "e", "f"}, 6},
		{"one series, by key", wire.StorageQuery{Where: []wire.StorageFilter{filter("series", "eq", `"2030/I"`)}},
			[]string{"a", "b", "d", "e"}, 4},
		{"by price, as numbers", wire.StorageQuery{OrderBy: "price"}, []string{"f", "d", "c", "a", "b", "e"}, 6},
		{"by price, descending", wire.StorageQuery{OrderBy: "price", Desc: true}, []string{"e", "b", "a", "c", "d", "f"}, 6},
		{"above 0.1, exactly", wire.StorageQuery{Where: []wire.StorageFilter{filter("price", "gt", `"0.1"`)}, OrderBy: "price"},
			[]string{"c", "a", "b", "e"}, 4},
		{"0.1, exactly", wire.StorageQuery{Where: []wire.StorageFilter{filter("price", "eq", `"0.1"`)}}, []string{"d"}, 1},
		{"a price range as numbers", wire.StorageQuery{Where: []wire.StorageFilter{filter("price", "gte", "0.1"), filter("price", "lt", `"10"`)}},
			[]string{"a", "c", "d"}, 3},
		{"a date range, by date then key", wire.StorageQuery{Where: []wire.StorageFilter{filter("due", "gte", `"2026-11-03"`), filter("due", "lte", `"2026-11-04"`)},
			OrderBy: "due"}, []string{"d", "e", "c"}, 3},
		{"a series and a date, by date descending", wire.StorageQuery{Where: []wire.StorageFilter{filter("series", "eq", `"2030/I"`), filter("due", "lt", `"2026-11-05"`)},
			OrderBy: "due", Desc: true}, []string{"e", "d", "b"}, 3},
		{"no match", wire.StorageQuery{Where: []wire.StorageFilter{filter("series", "eq", `"2099/Z"`)}}, []string{}, 0},
	} {
		if got := keys(query(t, d, sc, c.q)); !slices.Equal(got, c.want) {
			t.Errorf("%s: found %v, want %v", c.what, got, c.want)
		}
		if n, err := Count(context.Background(), d, sc, bonds, c.q.Where); err != nil || n != c.matches {
			t.Errorf("%s: Count = %d (%v), want %d", c.what, n, err, c.matches)
		}
	}

	// Pages of two: each cursor goes on where its page ended, also past equal values.
	for _, order := range []struct {
		by   string
		desc bool
		want []string
	}{
		{"due", true, []string{"a", "c", "e", "d", "b", "f"}},
		{"due", false, []string{"f", "b", "d", "e", "c", "a"}},
		{"", true, []string{"f", "e", "d", "c", "b", "a"}},
		{"series", false, []string{"a", "b", "d", "e", "c", "f"}},
		{"price", false, []string{"f", "d", "c", "a", "b", "e"}},
	} {
		var all []string
		cursor, pages := "", 0
		for {
			page := query(t, d, sc, wire.StorageQuery{OrderBy: order.by, Desc: order.desc, Limit: 2, Cursor: cursor})
			all, pages = append(all, keys(page)...), pages+1
			if page.Next == "" || pages > 5 {
				break
			}
			cursor = page.Next
		}
		if !slices.Equal(all, order.want) || pages != 3 {
			t.Errorf("pages of 2 by %q (desc %v) found %v in %d pages, want %v in 3", order.by, order.desc, all, pages, order.want)
		}
		if order.by == "due" && order.desc {
			// A cursor is only for a query in its own order.
			next := query(t, d, sc, wire.StorageQuery{OrderBy: "due", Desc: true, Limit: 2}).Next
			if _, err := Query(context.Background(), d, sc, bonds, wire.StorageQuery{OrderBy: "price", Limit: 2, Cursor: next}); err == nil ||
				!strings.Contains(err.Error(), "cursor: must be the next of a page of a query in the same order") {
				t.Errorf("a cursor in another order = %v, want it refused", err)
			}
		}
	}
}
