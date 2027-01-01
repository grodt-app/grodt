// Package batch runs a plugin's atomic batch: writes of the owner's ledger and of the plugin's
// documents that the plugin hands the core at once, all in one database transaction, all of them or none. The whole
// batch has arrived before the transaction begins, so no transaction is ever held open waiting for a plugin.
//
// The ledger's writes go through ledger.Writer, the one path of the user's writes too, with the plugin as their source:
// each is checked by the same rules and guards, in the batch's order, against the ledger as the operations before it
// left it, and a plugin updates or deletes only the transactions it wrote that the owner has not edited. The document
// writes go through package storage, in the same transaction, in the scope the server binds them to.
//
// Each transaction write has a key. A create's key is its transaction's idempotency key: while the plugin has a
// transaction of the owner with it, the create is a duplicate; once the owner deleted the plugin's transaction with it,
// the create writes nothing and its result is DeletedByOwner, which is no more a refusal than a duplicate is. Any other
// transaction write is kept under its key once written, with a digest of it, in plugin_batch_operations, which only
// this package writes: the same operation again is a duplicate, another one under the key is refused. A key is kept
// until it has not been sent for KeepDays days, as a duplicate sends it again; then Prune removes it, and the key is
// free again. A create's key and a row
// the owner deleted (owner_deleted_rows) are the ledger's, and Prune never touches them. A document write has no key:
// it is last-writer-wins, as Documents.Put, and adds no row to plugin_batch_operations.
//
// Before-hooks are not built. They fit here: Run would call each hook for every transaction write in
// the batch's transaction, just before ledger.Writer writes it, and a hook's refusal would be a Refusal of that
// operation, which rolls the whole batch back as a guard's does.
package batch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/batch/q"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/storage"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// Limits of a batch.
const (
	MaxOperations = 1000
	MaxKey        = 255 // bytes in a key, as in an Idempotency-Key
)

// Binding is whose batch it is, as the core binds the call that sent it, never as the plugin says: the plugin, the
// owner (nil for a call for no owner, which has no ledger), and the owner's today (YYYY-MM-DD, "" while they have no
// time zone). Documents returns the scope and collection a document write in the collection name writes, or why it
// may not, an error that refuses it.
type Binding struct {
	Plugin    string
	Owner     *uuid.UUID
	Today     string
	Documents func(name string) (storage.Scope, storage.Collection, error)
}

// refusal carries a Refusal out of the batch's transaction, which it rolls back.
type refusal struct{ sdk.Refusal }

func (r *refusal) Error() string { return r.Reason }

// refuse is the refusal of the operation i of ops with code and reason.
func refuse(i int, ops []wire.BatchOperation, code, reason string) *refusal {
	return &refusal{sdk.Refusal{Operation: i, Key: ops[i].Key, Code: code, Reason: reason}}
}

// Run writes ops as b's batch, in one database transaction of pool, through l: it answers a result per operation, or
// the refusal of the first operation that was refused, and then has written nothing. Its error is the core's failure.
func Run(ctx context.Context, pool *db.DB, l *ledger.Ledger, b Binding, ops []wire.BatchOperation, now time.Time) (wire.BatchAnswer, error) {
	if r := precheck(ops); r != nil {
		return wire.BatchAnswer{Refused: &r.Refusal}, nil
	}
	results := make([]sdk.Result, len(ops))
	run := func(tx *db.Tx, w *ledger.Writer) error {
		for i := range ops {
			var err error
			if results[i], err = do(ctx, tx, w, b, ops, i, now); err != nil {
				return err
			}
		}
		return nil
	}
	var err error
	if b.Owner != nil {
		err = l.Write(ctx, *b.Owner, b.Plugin, func(w *ledger.Writer) error { return run(w.Tx(), w) })
	} else {
		err = db.BeginFunc(ctx, pool, func(tx *db.Tx) error { return run(tx, nil) })
	}
	var r *refusal
	if errors.As(err, &r) {
		return wire.BatchAnswer{Refused: &r.Refusal}, nil
	} else if err != nil {
		return wire.BatchAnswer{}, err
	}
	return wire.BatchAnswer{Results: results}, nil
}

// CheckOwnTransactions checks a plugin's page request of its own transactions — its limit, from 1 to 1000, its ids and
// its dates — and returns the filter it picks.
func CheckOwnTransactions(req wire.TransactionsRequest) (ledger.Filter, error) {
	if req.Limit < 1 || req.Limit > 1000 {
		return ledger.Filter{}, fmt.Errorf("ledger: the limit must be from 1 to 1000, not %d", req.Limit)
	}
	f := ledger.Filter{From: req.From, To: req.To}
	for name, field := range map[string]struct {
		text string
		id   **uuid.UUID
	}{"accountId": {req.AccountID, &f.AccountID}, "instrumentId": {req.InstrumentID, &f.InstrumentID}} {
		if field.text == "" {
			continue
		}
		parsed, err := uuid.Parse(field.text)
		if err != nil {
			return ledger.Filter{}, fmt.Errorf("ledger: %s %q is not an id", name, field.text)
		}
		*field.id = &parsed
	}
	for name, date := range map[string]string{"from": req.From, "to": req.To} {
		if date != "" && !api.IsDate(date) {
			return ledger.Filter{}, fmt.Errorf("ledger: %s %q is not a date as YYYY-MM-DD", name, date)
		}
	}
	return f, nil
}

// precheck refuses, before any transaction, a batch that is too long, or an operation that no batch may hold: an
// unknown one, a document write with a key, or a transaction write whose key is not one or is used twice.
func precheck(ops []wire.BatchOperation) *refusal {
	seen := map[string]bool{}
	for i, op := range ops {
		document := op.Op == "putDocument" || op.Op == "deleteDocument"
		switch {
		case i == MaxOperations:
			return refuse(i, ops, "too_many", fmt.Sprintf("A batch holds at most %d operations.", MaxOperations))
		case !slices.Contains([]string{"createTransaction", "updateTransaction", "deleteTransaction", "putDocument", "deleteDocument"}, op.Op):
			return refuse(i, ops, "invalid", fmt.Sprintf("There is no operation %q.", op.Op))
		case document && op.Key != "":
			return refuse(i, ops, "invalid", "A document operation takes no key.")
		case !document && (op.Key == "" || len(op.Key) > MaxKey || !utf8.ValidString(op.Key) || strings.ContainsRune(op.Key, 0)):
			return refuse(i, ops, "invalid", fmt.Sprintf("The key must be text of 1 to %d bytes.", MaxKey))
		case !document && seen[op.Key]:
			return refuse(i, ops, "key_reused", "The key is used by another operation of this batch.")
		}
		if !document {
			seen[op.Key] = true
		}
	}
	return nil
}

// do writes the operation i of ops in tx, through w for the owner's ledger (nil for no owner), as b binds it, now being
// the clock.
func do(ctx context.Context, tx *db.Tx, w *ledger.Writer, b Binding, ops []wire.BatchOperation, i int, now time.Time) (sdk.Result, error) {
	op := ops[i]
	transaction := op.Op == "createTransaction" || op.Op == "updateTransaction" || op.Op == "deleteTransaction"
	switch {
	case transaction && w == nil:
		return sdk.Result{}, refuse(i, ops, "no_owner", "This call is for the whole installation, not for an owner, so it has no ledger.")
	case transaction && op.Op != "deleteTransaction" && b.Today == "":
		return sdk.Result{}, refuse(i, ops, "no_time_zone", "The owner has no time zone yet, which says which day is today.")
	case transaction && op.Op != "deleteTransaction" && op.Transaction == nil:
		return sdk.Result{}, refuse(i, ops, "invalid", "The operation names no transaction.")
	}
	if op.Op == "createTransaction" {
		// The key first, so that a create sent again is a duplicate whatever has changed since.
		t, found, err := w.ByKey(ctx, op.Key)
		if err == nil && !found {
			t, found, err = w.Create(ctx, b.Today, op.Key, create(*op.Transaction))
		}
		if errors.Is(err, ledger.ErrDeletedByOwner) { // the row stays deleted: nothing written, and not a refusal
			return sdk.Result{DeletedByOwner: true}, nil
		}
		if err != nil {
			return sdk.Result{}, refused(err, i, ops)
		}
		row := Transaction(ledger.Own{Transaction: t, Key: &op.Key})
		if found {
			if row, err = written(ctx, w, t.ID); err != nil {
				return sdk.Result{}, err
			}
		}
		return sdk.Result{Duplicate: found, Transaction: &row}, nil
	}

	if op.Op == "putDocument" || op.Op == "deleteDocument" {
		// A document write has no key: it writes, or overwrites, and is added to no key's record.
		sc, c, err := b.Documents(op.Collection)
		if err != nil { // the binding's refusal: never the database's
			return sdk.Result{}, refuse(i, ops, "storage", err.Error())
		}
		if op.Op == "putDocument" {
			err = storage.Put(ctx, tx, sc, c, op.DocumentKey, op.Document)
		} else {
			_, err = storage.Delete(ctx, tx, sc, c, op.DocumentKey)
		}
		if se := (*storage.Error)(nil); errors.As(err, &se) {
			return sdk.Result{}, refuse(i, ops, "storage", "storage: "+se.Error())
		} else if err != nil {
			return sdk.Result{}, err
		}
		return sdk.Result{}, nil
	}

	digest, err := json.Marshal(op)
	if err != nil {
		return sdk.Result{}, err
	}
	sum := sha256.Sum256(digest)
	hash := hex.EncodeToString(sum[:])
	// Sent again, the key is used now: a duplicate keeps it for another KeepDays days. A key reused for another
	// operation refuses the batch, which rolls this back.
	had, err := q.New().TouchBatchOperation(ctx, tx, q.TouchBatchOperationParams{
		UsedAt: db.Time{Time: now}, PluginID: b.Plugin, OwnerID: b.Owner, Key: op.Key})
	switch {
	case err == nil && had == hash:
		return sdk.Result{Duplicate: true}, nil
	case err == nil:
		return sdk.Result{}, refuse(i, ops, "key_reused", "The key was used for another operation.")
	case !errors.Is(err, db.ErrNoRows):
		return sdk.Result{}, err
	}

	var res sdk.Result
	switch op.Op {
	case "updateTransaction", "deleteTransaction":
		id, err := uuid.Parse(op.ID)
		if err != nil {
			return res, refused(ledger.ErrNotFound, i, ops)
		}
		if op.Op == "deleteTransaction" {
			err = w.Delete(ctx, id)
		} else if _, err = w.Update(ctx, id, b.Today, update(*op.Transaction)); err == nil {
			var row sdk.Transaction
			row, err = written(ctx, w, id)
			res.Transaction = &row
		}
		if err != nil {
			return res, refused(err, i, ops)
		}
	}
	err = q.New().InsertBatchOperation(ctx, tx, q.InsertBatchOperationParams{
		PluginID: b.Plugin, OwnerID: b.Owner, Key: op.Key, Digest: hash})
	return res, err
}

// How long a key is kept, and how many keys one Prune removes at most.
const (
	KeepDays   = 90
	PruneBatch = 1000
)

// Prune removes at most PruneBatch keys of plugin_batch_operations that have not been sent for KeepDays days, and says
// how many it removed, now being the clock. Each call is one short statement, so that no prune holds a long lock; one
// write transaction runs at a time, and a batch using a key holds the writer, so Prune waits for it.
func Prune(ctx context.Context, d *db.DB, now time.Time) (int64, error) {
	return q.New().PruneBatchOperations(ctx, d, q.PruneBatchOperationsParams{
		UsedAt: db.Time{Time: now.AddDate(0, 0, -KeepDays)}, Limit: PruneBatch})
}

// DeletePlugin deletes every key of the plugin's batch operations, of every owner, in tx, and says how many rows it
// deleted.
func DeletePlugin(ctx context.Context, tx *db.Tx, pluginID string) (int64, error) {
	return q.New().DeleteBatchOperationsOfPlugin(ctx, tx, pluginID)
}

// written is the transaction id as the writer's source wrote it, now.
func written(ctx context.Context, w *ledger.Writer, id uuid.UUID) (sdk.Transaction, error) {
	o, err := w.Get(ctx, id)
	return Transaction(o), err
}

// batchCodes are the codes a ledger refusal gives a batch refusal, keyed by the ledger's code.
var batchCodes = map[string]string{
	"invalid":               "invalid",
	"insufficient_cash":     "insufficient_cash",
	"insufficient_quantity": "insufficient_quantity",
	"not_found":             "not_found",
	"no_such_account":       "not_found",
	"no_such_portfolio":     "not_found",
	"no_such_instrument":    "not_found",
	"other_source":          "not_own",
	"user_modified":         "user_modified",
}

// refused is err, an error of ledger.Writer, as the refusal of the operation i of ops, or as it is when it is the
// database's. The reason and the fields of an invalid transaction, and the reason of one that is not found, are the
// batch's own.
func refused(err error, i int, ops []wire.BatchOperation) error {
	r, ok := ledger.RefusalOf(err)
	if !ok {
		return err
	}
	code, ok := batchCodes[r.Code]
	if !ok {
		return err
	}
	switch r.Code {
	case "invalid":
		var parts []string
		for _, field := range slices.Sorted(maps.Keys(r.Fields)) {
			parts = append(parts, field+": "+r.Fields[field])
		}
		ref := refuse(i, ops, code, "The transaction is not valid: "+strings.Join(parts, " "))
		ref.Fields = r.Fields
		return ref
	case "not_found":
		return refuse(i, ops, code, "The owner has no such transaction.")
	case "no_such_account":
		return notFound(i, ops, "accountId", r.Message)
	case "no_such_portfolio":
		return notFound(i, ops, "portfolioId", r.Message)
	case "no_such_instrument":
		return notFound(i, ops, "instrumentId", r.Message)
	}
	return refuse(i, ops, code, r.Message)
}

// notFound refuses the operation i of ops for naming something that does not exist in field.
func notFound(i int, ops []wire.BatchOperation, field, reason string) *refusal {
	r := refuse(i, ops, "not_found", reason)
	r.Fields = map[string]string{field: reason}
	return r
}

// orNil is s, or nil for "".
func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// create is t as the ledger's request to create it.
func create(t sdk.NewTransaction) api.TransactionCreate {
	req := api.TransactionCreate{Type: t.Type, AccountID: t.AccountID, PortfolioID: orNil(t.PortfolioID), Date: t.Date,
		InstrumentID: orNil(t.InstrumentID), Quantity: t.Quantity, Price: t.Price, Fees: t.Fees,
		Settlement: orNil(t.Settlement)}
	if t.Amount != nil {
		req.Amount = &api.Money{Amount: t.Amount.Amount, Currency: t.Amount.Currency}
	}
	return req
}

// update is t as the ledger's edit that makes a transaction it: every field is set, but an Amount or a Settlement
// that t leaves out, which the edit keeps, or for a buy's or sell's amount computes again, as the user's edit does.
func update(t sdk.NewTransaction) api.TransactionUpdate {
	c := create(t)
	return api.TransactionUpdate{Type: &c.Type, AccountID: &c.AccountID, PortfolioID: api.Optional[string]{Set: true, Value: c.PortfolioID},
		Date: &c.Date, InstrumentID: api.Optional[string]{Set: true, Value: c.InstrumentID},
		Quantity: api.Optional[decimal.Decimal]{Set: true, Value: c.Quantity}, Price: api.Optional[decimal.Decimal]{Set: true, Value: c.Price},
		Fees: api.Optional[decimal.Decimal]{Set: true, Value: c.Fees}, Amount: c.Amount, Settlement: c.Settlement}
}

// Transaction is o as the SDK gives it to the plugin that wrote it.
func Transaction(o ledger.Own) sdk.Transaction {
	t := sdk.Transaction{ID: o.ID.String(), UserModified: o.UserModified, Type: o.Type, AccountID: o.AccountID.String(),
		Date: o.Date, Quantity: o.Quantity, Price: o.Price, Fees: o.Fees,
		Amount: sdk.Money{Amount: o.Amount.Amount, Currency: o.Amount.Currency}, Settlement: o.Settlement,
		CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt}
	if o.Key != nil {
		t.Key = *o.Key
	}
	if o.PortfolioID != nil {
		t.PortfolioID = o.PortfolioID.String()
	}
	if o.InstrumentID != nil {
		t.InstrumentID = o.InstrumentID.String()
	}
	return t
}
