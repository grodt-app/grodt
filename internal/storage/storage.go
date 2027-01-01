// Package storage is plugin storage: the documents a plugin keeps through the core, in
// the collections its manifest declares, each a JSON object under a key, with up to four indexed fields of type
// string, decimal or date. It is the only code that writes plugin_collections and plugin_documents.
//
// Every function takes a Scope, which binds it to one plugin and either one owner or the plugin's shared documents,
// which have no owner: every statement names the collection by the scope's plugin and filters, or writes, the scope's
// owner (owner_id = the owner, or owner_id IS NULL for the shared scope), so no call reaches another plugin's or another
// owner's documents, nor an owner's documents through the shared scope or shared ones through an owner's. The core
// makes the scope from the plugin call the SDK call came in (internal/plugins) and the manifest, never from what the
// plugin sends.
//
// The indexed fields are stored beside the document in typed columns, slots s1 to s4 (string), n1 to n4 (decimal)
// and d1 to d4 (date), each with an index, and assigned to the fields by the collection's layout: the fields of each
// type in the order of their names. When the manifest declares other fields, the slots of every document of the
// collection are filled again from its body, before the call that noticed goes on (fill). Every function takes a DB,
// the pool or a transaction, so that a batch of writes can run them in its own transaction.
package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/sdk/wire"
)

// Limits of a request.
const (
	MaxKey       = 256       // bytes in a key
	MaxDocument  = 256 << 10 // bytes in a document
	MaxLimit     = 1000      // documents on a page
	DefaultLimit = 100
	MaxFilters   = 8
	// MaxIndexedText is the most bytes of an indexed string, and characters of an indexed decimal: a database index
	// entry has to fit in a page.
	MaxIndexedText = 1024
)

// DB is where storage reads and writes: the pool, or a transaction (*db.Tx), in which Begin starts a savepoint.
type DB = db.Querier

// Scope is whose documents a call reaches: those of one plugin, for one owner or shared. Only OwnerScope and
// SharedScope make one; the zero Scope, an owner scope of no user, finds no documents and can put none.
type Scope struct {
	plugin string
	owner  uuid.UUID
	shared bool
}

// OwnerScope is the documents of the plugin for the owner: those of the calls the core makes for that owner.
func OwnerScope(plugin string, owner uuid.UUID) Scope { return Scope{plugin: plugin, owner: owner} }

// SharedScope is the plugin's shared documents: one set for the whole installation, without an
// owner. Who may write them is the caller's to decide.
func SharedScope(plugin string) Scope { return Scope{plugin: plugin, shared: true} }

// whose returns the SQL condition on owner_id that finds the scope's documents, and args with what it takes appended:
// for an owner scope, owner_id = the owner, as the next argument; for the shared scope, owner_id IS NULL, which takes
// none, and which only the partial indexes of the shared documents serve in order. Every statement that reads or
// deletes documents filters by it, after collection_id.
func (sc Scope) whose(args []any) (string, []any) {
	if sc.shared {
		return "owner_id IS NULL", args
	}
	args = append(args, sc.owner)
	return fmt.Sprintf("owner_id = $%d", len(args)), args
}

// ownerID is the owner_id of the documents the scope puts: its owner, or NULL for the shared scope.
func (sc Scope) ownerID() any {
	if sc.shared {
		return nil
	}
	return sc.owner
}

// Collection is a collection as the plugin's manifest declares it now: its name, and its indexed fields by name with
// their types, "string", "decimal" or "date".
type Collection struct {
	Name    string
	Indexed map[string]string
}

// Error is a request the plugin got wrong; its message says what, for the plugin's author.
type Error struct{ msg string }

func (e *Error) Error() string { return e.msg }

func refuse(format string, args ...any) error { return &Error{fmt.Sprintf(format, args...)} }

// slot is where an indexed field is stored: its column, such as "n1".
type slot struct{ field, typ, column string }

// columns are every slot column, in the order of the INSERT.
var columns = []string{"s1", "s2", "s3", "s4", "n1", "n2", "n3", "n4", "d1", "d2", "d3", "d4"}

// layout returns the slots of the indexed fields, the fields of each type in the order of their names, and its text,
// which plugin_collections keeps.
func layout(indexed map[string]string) ([]slot, string) {
	n := map[string]int{}
	var slots []slot
	var text []string
	for _, field := range slices.Sorted(maps.Keys(indexed)) {
		typ := indexed[field]
		n[typ]++
		s := slot{field, typ, fmt.Sprintf("%s%d", types[typ].prefix, n[typ])}
		slots = append(slots, s)
		text = append(text, s.field+" "+s.typ+" "+s.column)
	}
	return slots, strings.Join(text, ",")
}

// types are the types of indexed fields and the first letter of their slot columns; their values are sent as text.
var types = map[string]struct{ prefix string }{
	"string":  {"s"},
	"decimal": {"n"},
	"date":    {"d"},
}

// collection returns the id of the collection c of the scope's plugin and its slots, creating it at its first use, and
// filling the slots of its documents again when the manifest declares other fields than when they were filled.
func collection(ctx context.Context, d DB, sc Scope, c Collection) (uuid.UUID, []slot, error) {
	slots, text := layout(c.Indexed)
	var id uuid.UUID
	var have string
	err := d.QueryRow(ctx, "SELECT id, layout FROM plugin_collections WHERE plugin_id = $1 AND name = $2",
		sc.plugin, c.Name).Scan(&id, &have)
	if err == nil && have == text {
		return id, slots, nil
	} else if err != nil && !errors.Is(err, db.ErrNoRows) {
		return uuid.UUID{}, nil, err
	}
	// The write transaction runs alone until the slots are filled, so that two calls fill them once, one after the
	// other.
	err = db.BeginFunc(ctx, d, func(tx *db.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO plugin_collections (id, plugin_id, name, layout) VALUES ($1, $2, $3, $4)
			ON CONFLICT (plugin_id, name) DO UPDATE SET layout = plugin_collections.layout RETURNING id, layout`,
			uuid.NewV7(), sc.plugin, c.Name, text).Scan(&id, &have); err != nil || have == text {
			return err
		}
		if err := fill(ctx, tx, id, slots); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE plugin_collections SET layout = $2 WHERE id = $1", id, text)
		return err
	})
	return id, slots, err
}

// fillPage is how many documents fill reads at a time; a variable so that a test can make it small.
var fillPage = 500

// fill sets the slots of every document of the collection id, of every owner and shared, from its body: each to its
// field's value when the body holds it as its type, as Put checks it, and to null otherwise, as for a field the
// documents were put without. It reads them fillPage at a time, in the order of the collection's unique key, so that
// its memory does not grow with the collection.
func fill(ctx context.Context, tx *db.Tx, id uuid.UUID, slots []slot) error {
	sets := make([]string, len(columns))
	for i, col := range columns {
		sets[i] = fmt.Sprintf("%s = $%d", col, i+2)
	}
	update := "UPDATE plugin_documents SET " + strings.Join(sets, ", ") + " WHERE rowid = $1"
	type document struct {
		rowid int64
		owner string
		key   string
		body  string
	}
	owner, key := "", "" // before every document: Put refuses an empty key
	for {
		rows, err := tx.Query(ctx, `SELECT rowid, owner_id_key, key, body FROM plugin_documents
			WHERE collection_id = $1 AND (owner_id_key, key) > ($2, $3)
			ORDER BY owner_id_key, key LIMIT $4`, id, owner, key, fillPage)
		if err != nil {
			return err
		}
		page, err := db.CollectRows(rows, func(row db.CollectableRow) (document, error) {
			var d document
			err := row.Scan(&d.rowid, &d.owner, &d.key, &d.body)
			return d, err
		})
		if err != nil {
			return err
		}
		for _, d := range page {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal([]byte(d.body), &fields); err != nil {
				return err
			}
			args := make([]any, 0, len(columns)+1)
			args = append(args, d.rowid)
			for _, col := range columns {
				i := slices.IndexFunc(slots, func(s slot) bool { return s.column == col })
				if i < 0 {
					args = append(args, nil)
					continue
				}
				raw, ok := fields[slots[i].field]
				if !ok {
					args = append(args, nil)
					continue
				}
				v, err := value(slots[i].typ, raw)
				if err != nil {
					args = append(args, nil)
					continue
				}
				args = append(args, v)
			}
			if _, err := tx.Exec(ctx, update, args...); err != nil {
				return err
			}
		}
		if len(page) < fillPage {
			return nil
		}
		last := page[len(page)-1]
		owner, key = last.owner, last.key
	}
}

var datePattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

// value returns the JSON value raw of an indexed field of type typ as the text its slot takes, or what is wrong
// with it: a string is a JSON string of at most MaxIndexedText bytes; a decimal, a JSON string or number such as
// "12.50" or 12.50, without an exponent, of at most MaxIndexedText characters; a date, a JSON string YYYY-MM-DD of a
// real day. fill takes the same values from a document's body.
func value(typ string, raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	var s string
	isString := len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, &s) == nil
	switch typ {
	case "string":
		if isString && len(s) <= MaxIndexedText {
			return s, nil
		}
		return "", fmt.Errorf("must be a string of at most %d bytes", MaxIndexedText)
	case "decimal":
		if !isString {
			s = string(raw) // a JSON number as written, or something that is not a decimal
		}
		if db.DecimalText.MatchString(s) && len(s) <= MaxIndexedText {
			return s, nil
		}
		return "", errors.New(`must be a decimal, such as "12.50"`)
	case "date":
		if isString && datePattern.MatchString(s) {
			if d, err := time.Parse(time.DateOnly, s); err == nil && d.Year() >= 1 {
				return s, nil
			}
		}
		return "", errors.New(`must be a date, such as "2026-11-20"`)
	}
	return "", fmt.Errorf("has the unknown type %q", typ)
}

// checkKey returns what is wrong with a document's key.
func checkKey(key string) error {
	if len(key) == 0 || len(key) > MaxKey || !utf8.ValidString(key) || strings.ContainsRune(key, 0) {
		return refuse("key: must be text of 1 to %d bytes, not %q", MaxKey, key)
	}
	return nil
}

// Put keeps doc, a JSON object, under key in the collection c of the scope's plugin and owner (none for the shared
// scope), replacing the document there. doc must hold each indexed field at its top level, as its type.
func Put(ctx context.Context, d DB, sc Scope, c Collection, key string, doc []byte) error {
	if err := checkKey(key); err != nil {
		return err
	}
	if len(doc) > MaxDocument {
		return refuse("document: must be at most %d KB, not %d bytes", MaxDocument>>10, len(doc))
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(doc, &fields); err != nil || fields == nil {
		return refuse("document: must be a JSON object")
	}
	if bytes.Contains(doc, []byte(`\u0000`)) {
		return refuse(`document: must not hold the character \u0000, which the database cannot keep`)
	}
	id, slots, err := collection(ctx, d, sc, c)
	if err != nil {
		return err
	}
	values := make([]any, len(columns))
	for _, s := range slots {
		raw, ok := fields[s.field]
		if !ok {
			return refuse("document.%s: is required: it is an indexed field of %s", s.field, c.Name)
		}
		v, err := value(s.typ, raw)
		if err != nil {
			return refuse("document.%s: %v", s.field, err)
		}
		values[slices.Index(columns, s.column)] = v
	}
	params := make([]string, len(columns))
	for i := range columns {
		params[i] = fmt.Sprintf("$%d", i+5)
	}
	_, err = d.Exec(ctx, fmt.Sprintf(`INSERT INTO plugin_documents (collection_id, owner_id, key, body, %s)
		VALUES ($1, $2, $3, $4, %s)
		ON CONFLICT (collection_id, owner_id_key, key) DO UPDATE SET body = EXCLUDED.body, %s, updated_at = (strftime('%%Y-%%m-%%dT%%H:%%M:%%f', 'now') || '000Z')`,
		strings.Join(columns, ", "), strings.Join(params, ", "), excluded()),
		append([]any{id, sc.ownerID(), key, string(doc)}, values...)...)
	return err
}

// excluded sets every slot column to the inserted row's.
func excluded() string {
	sets := make([]string, len(columns))
	for i, col := range columns {
		sets[i] = col + " = EXCLUDED." + col
	}
	return strings.Join(sets, ", ")
}

// Get returns the document under key in the collection c of the scope, and whether there is one.
func Get(ctx context.Context, d DB, sc Scope, c Collection, key string) (doc []byte, found bool, err error) {
	if err := checkKey(key); err != nil {
		return nil, false, err
	}
	id, _, err := collection(ctx, d, sc, c)
	if err != nil {
		return nil, false, err
	}
	whose, args := sc.whose([]any{id})
	args = append(args, key)
	var body string
	err = d.QueryRow(ctx, fmt.Sprintf("SELECT body FROM plugin_documents WHERE collection_id = $1 AND %s AND key = $%d",
		whose, len(args)), args...).Scan(&body)
	if errors.Is(err, db.ErrNoRows) {
		return nil, false, nil
	}
	return []byte(body), err == nil, err
}

// Delete deletes the document under key in the collection c of the scope, and says whether there was one.
func Delete(ctx context.Context, d DB, sc Scope, c Collection, key string) (bool, error) {
	if err := checkKey(key); err != nil {
		return false, err
	}
	id, _, err := collection(ctx, d, sc, c)
	if err != nil {
		return false, err
	}
	whose, args := sc.whose([]any{id})
	args = append(args, key)
	tag, err := d.Exec(ctx, fmt.Sprintf("DELETE FROM plugin_documents WHERE collection_id = $1 AND %s AND key = $%d",
		whose, len(args)), args...)
	return tag.RowsAffected() > 0, err
}

// DeletePlugin deletes every collection of the plugin and every document in them, of every owner and the shared ones,
// in tx, and says how many rows it deleted: its collections and its documents.
func DeletePlugin(ctx context.Context, tx *db.Tx, pluginID string) (int64, error) {
	docs, err := tx.Exec(ctx, `DELETE FROM plugin_documents
		WHERE collection_id IN (SELECT id FROM plugin_collections WHERE plugin_id = $1)`, pluginID)
	if err != nil {
		return 0, err
	}
	collections, err := tx.Exec(ctx, "DELETE FROM plugin_collections WHERE plugin_id = $1", pluginID)
	return docs.RowsAffected() + collections.RowsAffected(), err
}

// cursor is where a page ends: the order it was in, and its last document's key and value of the field it was
// ordered by (nil when by key). Sent to the plugin as base64 of its JSON.
type cursor struct {
	By    string  `json:"by"`
	Desc  bool    `json:"desc"`
	Key   string  `json:"key"`
	Value *string `json:"value,omitempty"`
}

// where is the SQL condition of a query's filters, from the argument after args, and the arguments.
func where(c Collection, slots []slot, filters []wire.StorageFilter, args []any) (string, []any, error) {
	if len(filters) > MaxFilters {
		return "", nil, refuse("where: must hold at most %d filters, not %d", MaxFilters, len(filters))
	}
	ops := map[string]string{"eq": "=", "lt": "<", "lte": "<=", "gt": ">", "gte": ">="}
	var sql strings.Builder
	for i, f := range filters {
		s, ok := find(slots, f.Field)
		if !ok {
			return "", nil, refuse("where.%d.field: must be an indexed field of %s, not %q", i, c.Name, f.Field)
		}
		op, ok := ops[f.Op]
		if !ok {
			return "", nil, refuse("where.%d.op: must be eq, lt, lte, gt or gte, not %q", i, f.Op)
		}
		v, err := value(s.typ, f.Value)
		if err != nil {
			return "", nil, refuse("where.%d.value: %v, as %s is", i, err, f.Field)
		}
		args = append(args, v)
		fmt.Fprintf(&sql, " AND %s %s $%d", s.column, op, len(args))
	}
	return sql.String(), args, nil
}

// find returns the slot of the indexed field field.
func find(slots []slot, field string) (slot, bool) {
	i := slices.IndexFunc(slots, func(s slot) bool { return s.field == field })
	if i < 0 {
		return slot{}, false
	}
	return slots[i], true
}

// Query returns the page of documents q finds in the collection c of the scope, as wire.StorageQuery says.
func Query(ctx context.Context, d DB, sc Scope, c Collection, q wire.StorageQuery) (wire.StoragePage, error) {
	limit := q.Limit
	if limit == 0 {
		limit = DefaultLimit
	}
	if limit < 1 || limit > MaxLimit {
		return wire.StoragePage{}, refuse("limit: must be from 1 to %d, not %d", MaxLimit, q.Limit)
	}
	id, slots, err := collection(ctx, d, sc, c)
	if err != nil {
		return wire.StoragePage{}, err
	}
	whose, args := sc.whose([]any{id})
	cond, args, err := where(c, slots, q.Where, args)
	if err != nil {
		return wire.StoragePage{}, err
	}
	var by slot // its column is "" when by key
	if q.OrderBy != "" {
		var ok bool
		if by, ok = find(slots, q.OrderBy); !ok {
			return wire.StoragePage{}, refuse("orderBy: must be an indexed field of %s, not %q", c.Name, q.OrderBy)
		}
		cond += " AND " + by.column + " IS NOT NULL"
	}
	cmp, dir := ">", ""
	if q.Desc {
		cmp, dir = "<", " DESC"
	}
	if q.Cursor != "" {
		var cur cursor
		b, err := base64.RawURLEncoding.DecodeString(q.Cursor)
		if err == nil {
			err = json.Unmarshal(b, &cur)
		}
		if err != nil || cur.By != q.OrderBy || cur.Desc != q.Desc || (cur.Value != nil) != (by.column != "") {
			return wire.StoragePage{}, refuse("cursor: must be the next of a page of a query in the same order")
		}
		args = append(args, cur.Key)
		if by.column == "" {
			cond += fmt.Sprintf(" AND key %s $%d", cmp, len(args))
		} else {
			args = append(args, *cur.Value)
			cond += fmt.Sprintf(" AND (%s, key) %s ($%d, $%d)", by.column, cmp, len(args), len(args)-1)
		}
	}
	order, text := "key"+dir, "NULL"
	if by.column != "" {
		order = by.column + dir + ", " + order
		text = by.column
	}
	args = append(args, limit+1)
	// The value is named apart from its column, which ORDER BY would otherwise take it for.
	rows, _ := d.Query(ctx, fmt.Sprintf(`SELECT key, body, %s AS order_value FROM plugin_documents
		WHERE collection_id = $1 AND %s%s ORDER BY %s LIMIT $%d`, text, whose, cond, order, len(args)), args...)
	page := wire.StoragePage{Documents: []wire.StorageDocument{}}
	var key, body string
	var value, last *string // of the order's field: of this row, and of the page's last
	if _, err := db.ForEachRow(rows, []any{&key, &body, &value}, func() error {
		if len(page.Documents) == limit { // one more than the page: there is a page after it
			b, _ := json.Marshal(cursor{By: q.OrderBy, Desc: q.Desc, Key: page.Documents[limit-1].Key, Value: last})
			page.Next = base64.RawURLEncoding.EncodeToString(b)
			return nil
		}
		page.Documents = append(page.Documents, wire.StorageDocument{Key: key, Document: json.RawMessage(body)})
		last = value
		return nil
	}); err != nil {
		return wire.StoragePage{}, err
	}
	return page, nil
}

// Count returns how many documents of the collection c of the scope every filter finds.
func Count(ctx context.Context, d DB, sc Scope, c Collection, filters []wire.StorageFilter) (int, error) {
	id, slots, err := collection(ctx, d, sc, c)
	if err != nil {
		return 0, err
	}
	whose, args := sc.whose([]any{id})
	cond, args, err := where(c, slots, filters, args)
	if err != nil {
		return 0, err
	}
	var n int
	err = d.QueryRow(ctx, "SELECT count(*) FROM plugin_documents WHERE collection_id = $1 AND "+whose+cond, args...).Scan(&n)
	return n, err
}
