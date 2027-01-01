package sdk

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/grodt-app/grodt/sdk/wire"
)

// Documents are the documents of one of the plugin's storage collections, as the call that returned
// them sees them. The core keeps each plugin's documents apart, and the manifest says whose they are:
//
//   - An owner collection (the default) has each owner's documents apart: its methods reach only those of this plugin
//     and the owner of this call, whatever they are given. A call for the whole installation, such as a system job's
//     or an installation plugin's, has no owner and cannot use it.
//   - A shared collection ("shared": true) has one set of documents for the whole installation, which belong to no
//     owner and stay when a user is removed: every call of the plugin reads them, for any owner or none, and only a
//     call of one of its system jobs writes them. Put and Delete in any other call, a route, an owner job or a
//     valuation, are refused.
//
// A collection is one or the other: a shared collection's documents are never an owner's, nor the other way round.
//
// A document is a JSON object under a key of its own: any text of 1 to 256 bytes, such as a transaction's id. It holds
// at most 256 KB. Each indexed field the manifest declares for the collection must be at its top level, as its type:
// a string; a decimal, as a JSON string such as "12.50" (decimal.Decimal marshals so) or a JSON number; a date, as a
// string YYYY-MM-DD. A document without one, or with one of another type, is refused. Decimals come back as they
// were sent, exactly, so read them into decimal.Decimal, never a float. There are no joins, no SQL and no migrations:
// a plugin versions its own documents, as with a field "v" of its own.
type Documents struct {
	c    *Call
	name string
}

// Collection returns the documents of the collection name, which the manifest must declare under collections: for the
// owner of this call, or the shared ones when the manifest marks it shared.
func (c *Call) Collection(name string) Documents { return Documents{c, name} }

// Put keeps doc, marshalled to a JSON object, under key, replacing the document there. In a shared collection, only a
// system job's call may.
func (col Documents) Put(key string, doc any) error {
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return col.c.callCore("storage.put", wire.StoragePut{Collection: col.name, Key: key, Document: b}, &struct{}{})
}

// Get reads the document under key into doc, as json.Unmarshal would, with numbers kept as json.Number in an any,
// and says whether there is one; without one doc is left as it is.
func (col Documents) Get(key string, doc any) (found bool, err error) {
	var g wire.StorageGot
	if err := col.c.callCore("storage.get", wire.StorageKey{Collection: col.name, Key: key}, &g); err != nil || !g.Found {
		return false, err
	}
	return true, decode(g.Document, doc)
}

// Delete deletes the document under key, and says whether there was one. In a shared collection, only a system job's
// call may.
func (col Documents) Delete(key string) (deleted bool, err error) {
	var d wire.StorageDeleted
	err = col.c.callCore("storage.delete", wire.StorageKey{Collection: col.name, Key: key}, &d)
	return d.Deleted, err
}

// Query is what Documents.Query finds: the documents that every filter of Where finds, in the order of the indexed
// field OrderBy, then of their keys, or of their keys alone when OrderBy is "", descending when Desc. Limit is the
// most documents on one page, from 1 to 1000; 0 is 100. Cursor is the Next of the page before, "" for the first.
// A query that filters or orders by a field leaves out the documents that do not hold it as its type, as those put
// before the manifest declared it.
type Query struct {
	Where   []Filter
	OrderBy string
	Desc    bool
	Limit   int
	Cursor  string
}

// Filter compares an indexed field with a value of its type: a string, a decimal (decimal.Decimal, or its text), or a
// date (a time.Time, whose date is taken as it is, or the text YYYY-MM-DD). Make one with Eq, Lt, Lte, Gt or Gte;
// two of them on one field make a range.
type Filter struct {
	field, op string
	value     any
}

// Eq finds the documents whose field equals value.
func Eq(field string, value any) Filter { return Filter{field, "eq", value} }

// Lt finds the documents whose field is less than value.
func Lt(field string, value any) Filter { return Filter{field, "lt", value} }

// Lte finds the documents whose field is at most value.
func Lte(field string, value any) Filter { return Filter{field, "lte", value} }

// Gt finds the documents whose field is greater than value.
func Gt(field string, value any) Filter { return Filter{field, "gt", value} }

// Gte finds the documents whose field is at least value.
func Gte(field string, value any) Filter { return Filter{field, "gte", value} }

// Page is a page of what a query found, and Next, the cursor of the page after it, "" when there is none.
type Page struct {
	Documents []Document
	Next      string
}

// Document is a document a query found, with its key. JSON is the document as it was put, except for the order of
// its keys and the spaces between them.
type Document struct {
	Key  string
	JSON json.RawMessage
}

// Decode reads the document into v, as Get does.
func (d Document) Decode(v any) error { return decode(d.JSON, v) }

// Query returns the page of documents q finds.
func (col Documents) Query(q Query) (Page, error) {
	where, err := filters(q.Where)
	if err != nil {
		return Page{}, err
	}
	var p wire.StoragePage
	if err := col.c.callCore("storage.query", wire.StorageQuery{Collection: col.name, Where: where, OrderBy: q.OrderBy,
		Desc: q.Desc, Limit: q.Limit, Cursor: q.Cursor}, &p); err != nil {
		return Page{}, err
	}
	page := Page{Documents: make([]Document, len(p.Documents)), Next: p.Next}
	for i, d := range p.Documents {
		page.Documents[i] = Document{Key: d.Key, JSON: d.Document}
	}
	return page, nil
}

// Count returns how many documents every filter of where finds: all of them for none.
func (col Documents) Count(where ...Filter) (int, error) {
	w, err := filters(where)
	if err != nil {
		return 0, err
	}
	var n wire.StorageCount
	err = col.c.callCore("storage.count", wire.StorageQuery{Collection: col.name, Where: w}, &n)
	return n.Count, err
}

// filters returns fs as the core takes them.
func filters(fs []Filter) ([]wire.StorageFilter, error) {
	out := make([]wire.StorageFilter, len(fs))
	for i, f := range fs {
		v := f.value
		if t, ok := v.(time.Time); ok {
			v = t.Format(time.DateOnly)
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		out[i] = wire.StorageFilter{Field: f.field, Op: f.op, Value: b}
	}
	return out, nil
}

// decode unmarshals the JSON b into v, keeping numbers in an any as json.Number, so that none passes through a float.
func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(v)
}
