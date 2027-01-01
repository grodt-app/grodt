package sdk

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
	_ "time/tzdata" // TimeZone loads the zone the core sends in a plugin's container, which has no /usr/share/zoneinfo

	"github.com/grodt-app/grodt/sdk/wire"
)

// A plugin writes to the owner's ledger only through the core, and only as the user's own writes are checked
// : it hands the core a Batch of transaction and document writes, which the core runs in one
// database transaction, all or nothing; and it lists, updates and deletes only the transactions it wrote itself, its
// own rows. It reads the owner's positions in the kinds it owns, whoever wrote their rows (Call.Positions), and the
// instruments of those kinds the owner ever held (Call.HeldInstruments); and the figures of any account of the owner
// on dates, every holding of every kind and the cash (Call.AccountFigures), and its rows paid in and withdrawn between
// two dates (Call.PaidInAndWithdrawn). A call for no owner, such as a system job's or an installation plugin's, has no
// ledger.
//
// The ledger's messages are in sdk/wire, with the wire's requests and answers; the ones a plugin's own code works
// with are aliased here, so that sdk.Money is wire.Money.

// Money is an exact amount in a currency, a code such as "HUF" (wire.Money). It never passes through a float.
type Money = wire.Money

// NewTransaction is a transaction as the plugin writes it (wire.NewTransaction), under the rules of the core's
// POST /api/v1/transactions.
type NewTransaction = wire.NewTransaction

// Transaction is a transaction the plugin wrote, as it is now (wire.Transaction).
type Transaction = wire.Transaction

// TransactionFilter picks the plugin's own transactions (wire.TransactionFilter).
type TransactionFilter = wire.TransactionFilter

// OpenPosition is a position of an instrument of one of the plugin's own kinds that holds units at the end of a date
// (wire.OpenPosition), as Call.Positions answers it.
type OpenPosition = wire.OpenPosition

// HeldInstrument is an instrument of one of the plugin's own kinds that the owner has held (wire.HeldInstrument), as
// Call.HeldInstruments answers it.
type HeldInstrument = wire.HeldInstrument

// AccountFigures are an account's figures on the dates Call.AccountFigures asked for (wire.AccountFigures).
type AccountFigures = wire.AccountFigures

// AccountSummary names an account of the owner (wire.AccountSummary).
type AccountSummary = wire.AccountSummary

// DateFigures are an account's figures at the end of a date (wire.DateFigures).
type DateFigures = wire.DateFigures

// CurrencyCash is an account's cash in one currency on a date (wire.CurrencyCash).
type CurrencyCash = wire.CurrencyCash

// HoldingFigures is a holding of an account with units on a date (wire.HoldingFigures).
type HoldingFigures = wire.HoldingFigures

// PaidInAndWithdrawn are an account's rows paid in and withdrawn between two dates (wire.PaidInAndWithdrawn).
type PaidInAndWithdrawn = wire.PaidInAndWithdrawn

// MoneyRow is a row of an account's ledger that the core's figures count as money paid into the account or withdrawn
// from it (wire.MoneyRow).
type MoneyRow = wire.MoneyRow

// MovedUnits are the units a transfer moved (wire.MovedUnits).
type MovedUnits = wire.MovedUnits

// Result is what one operation of a committed batch did (wire.Result).
type Result = wire.Result

// Refusal is the error of a batch the core refused (wire.Refusal): test for it with errors.As.
type Refusal = wire.Refusal

// OwnTransactions returns the transactions of the owner of this call that this plugin wrote, and no other, that f
// picks, newest first: those the owner edited too, marked UserModified.
func (c *Call) OwnTransactions(f TransactionFilter) ([]Transaction, error) {
	all := []Transaction{}
	req := wire.TransactionsRequest{TransactionFilter: f, Limit: 500}
	for {
		var page wire.TransactionsPage
		if err := c.callCore("ledger.transactions", req, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Transactions...)
		if page.Next == "" {
			return all, nil
		}
		req.Cursor = page.Next
	}
}

// Positions returns the positions of the owner of this call that hold units at the end of date (YYYY-MM-DD) in
// instruments of the kinds this plugin owns, and no others: never an equity, nor an instrument of another plugin's
// kind. They come from the replay of the owner's whole ledger that values them, so they count the owner's own buys,
// sales and transfers as well as the plugin's rows; they are in the order of their instrument, account and portfolio
// ids. A call for no owner, such as a system job's, has no ledger, and gets an error.
func (c *Call) Positions(date string) ([]OpenPosition, error) {
	var a wire.PositionsAnswer
	err := c.callCore("ledger.positions", wire.PositionsRequest{Date: date}, &a)
	return a.Positions, err
}

// HeldInstruments returns every instrument of the kinds this plugin owns that the owner of this call has ever held,
// now or in the past, and no others: never an equity, nor an instrument of another plugin's kind, nor one the owner
// only added. Like Call.Positions, it comes from the replay of the owner's whole ledger, so the owner's own buys,
// sales and transfers count as well as the plugin's rows. They are in the order of their symbol, then id. A call for
// no owner, such as a system job's, has no ledger, and gets an error.
func (c *Call) HeldInstruments() ([]HeldInstrument, error) {
	var a wire.HeldInstrumentsAnswer
	err := c.callCore("ledger.heldInstruments", nil, &a)
	return a.Instruments, err
}

// ErrNotFound is the error Call.AccountFigures and Call.PaidInAndWithdrawn wrap when the owner of the call has no such
// account: it is another user's, it was deleted, or there never was one. Test for it with errors.Is.
var ErrNotFound = errors.New("not found")

// MaxFigureDates is the most dates one Call.AccountFigures asks for.
const MaxFigureDates = 10

// AccountFigures returns the figures of the account accountID of the owner of this call in currency at the end of
// each of dates (YYYY-MM-DD, 1 to MaxFigureDates): the Account screen's figures, from the same replay and valuation,
// so that every holding of every kind is in them, a plugin-valued kind valued by its plugin, and the cash. Values are
// converted at each date's rate, costs at the rates of their rows' days, as the core's figures are.
//
// It answers only the owner's own accounts: another user's account, or an id that is none, is an error wrapping
// ErrNotFound. A call for no owner, such as a system job's, has no ledger, and gets an error; so do no dates, more
// than MaxFigureDates, a date that is not one, and a currency the core does not know.
func (c *Call) AccountFigures(accountID, currency string, dates ...string) (AccountFigures, error) {
	var a wire.AccountFiguresAnswer
	if err := c.callCore("ledger.accountFigures", wire.AccountFiguresRequest{AccountID: accountID, Currency: currency, Dates: dates}, &a); err != nil {
		return AccountFigures{}, err
	}
	if a.NotFound || a.Figures == nil {
		return AccountFigures{}, fmt.Errorf("ledger: the owner has no account %q: %w", accountID, ErrNotFound)
	}
	return *a.Figures, nil
}

// PaidInAndWithdrawn returns the rows of the account accountID of the owner of this call, dated from from to to
// (YYYY-MM-DD, both included), that the core's figures count as paid in or withdrawn for that account, whoever wrote
// them: deposits, transfers in from another account and buys paid from outside are paid in; withdrawals, transfers
// out to another account, and sales and income paid out are withdrawn. A transfer between two portfolios of the
// account is neither, nor is any other row. Each is converted to currency at the rate of its day, as the figures
// convert it, so that over all dates the converted amounts add up to the Account screen's "Paid in" and "Withdrawn"
// in that currency, which leave out the same rows without a rate.
//
// It answers only the owner's own accounts: another user's account, or an id that is none, is an error wrapping
// ErrNotFound. A call for no owner, such as a system job's, has no ledger, and gets an error; so do a date that is not
// one, from after to, and a currency the core does not know.
func (c *Call) PaidInAndWithdrawn(accountID, currency, from, to string) (PaidInAndWithdrawn, error) {
	var a wire.PaidInAndWithdrawnAnswer
	req := wire.PaidInAndWithdrawnRequest{AccountID: accountID, Currency: currency, From: from, To: to}
	if err := c.callCore("ledger.paidInAndWithdrawn", req, &a); err != nil {
		return PaidInAndWithdrawn{}, err
	}
	if a.NotFound || a.Rows == nil {
		return PaidInAndWithdrawn{}, fmt.Errorf("ledger: the owner has no account %q: %w", accountID, ErrNotFound)
	}
	return *a.Rows, nil
}

// Today returns the owner's today in their time zone, YYYY-MM-DD: the latest date a transaction of theirs may have. It
// returns "" while the owner has no time zone, and an error in a call for no owner, which has no ledger.
func (c *Call) Today() (string, error) {
	var a wire.TodayAnswer
	err := c.callCore("ledger.today", nil, &a)
	return a.Today, err
}

// TimeZone returns the owner's time zone, nil while they have none: it turns the owner's dates, such as a trade at
// 23:30 UTC, into the ledger's dates. It is an error in a call for no owner, which has no ledger.
func (c *Call) TimeZone() (*time.Location, error) {
	var a wire.TimeZoneAnswer
	if err := c.callCore("ledger.timeZone", nil, &a); err != nil {
		return nil, err
	}
	if a.TimeZone == "" {
		return nil, nil
	}
	return time.LoadLocation(a.TimeZone)
}

// Batch is writes the core runs in one database transaction, in their order, all of them or none:
// it creates, updates and deletes the plugin's transactions, and puts and deletes its documents. Build one with its
// methods and send it with Call.Commit; the core holds no transaction open while the plugin works, as the whole batch
// is sent at once.
//
// Each transaction write has a key, which makes it safe to send again: 1 to 255 bytes, each used once in a batch. A
// document write has none: it is idempotent by nature, the last write winning, as Documents.Put.
//
//   - A create's key is its transaction's: while a transaction of the plugin has it, for the owner, the create is a
//     duplicate and writes nothing, whether or not that transaction was since updated or edited by the owner. Once the
//     plugin deletes it, a create with the key writes a new one; once the owner deletes it, by itself or with its
//     account or portfolio, the row stays deleted: a create with the key writes nothing, ever, and its result is
//     DeletedByOwner. Only the owner brings it back, by recording it themselves. Make the key from what the row stands
//     for, such as "coupon/<account>/<series>/<period end>/<portfolio>".
//   - Any other operation's key is kept by the core once the operation was written, with the operation: the same
//     operation sent again with it is a duplicate, and another one is refused. Make it from what the operation is for,
//     including what it starts from, such as "update/<id>/<updatedAt as read>", so that a later change gets a new one.
//     The core keeps it until it has not been sent for 90 days, each duplicate counting as sent; after that the key
//     is free, and the same operation sent again is written again, so make one sent that late safe to write again.
//
// Every transaction write is checked by the same rules and guards as the owner's own writes, one after the other, as
// the operations before it left the ledger: so put what brings cash or units in before what takes them out.
//
// A batch is at most MaxBatchBytes of JSON; Commit refuses a larger one before sending it.
type Batch struct {
	ops []wire.BatchOperation
	err error
}

// MaxBatchBytes is the most a batch may be, as the JSON of its operations: the core's gRPC server takes a message of at most 4 MiB, and the rest is the call's envelope.
const MaxBatchBytes = 4_000_000

// CreateTransaction adds the creation of t under key.
func (b *Batch) CreateTransaction(key string, t NewTransaction) {
	b.ops = append(b.ops, wire.BatchOperation{Op: "createTransaction", Key: key, Transaction: &t})
}

// UpdateTransaction adds the update of the plugin's transaction id to t, the whole of it as it should be, under key,
// checked as the owner's edit of it is: an Amount or a Settlement that t leaves out stays as it was, but for a buy's or
// sell's amount, which is computed again unless its kind is valued by its plugin. The core refuses it for a row the
// owner edited.
func (b *Batch) UpdateTransaction(key, id string, t NewTransaction) {
	b.ops = append(b.ops, wire.BatchOperation{Op: "updateTransaction", Key: key, ID: id, Transaction: &t})
}

// DeleteTransaction adds the deletion of the plugin's transaction id under key. The core refuses it for a row the
// owner edited.
func (b *Batch) DeleteTransaction(key, id string) {
	b.ops = append(b.ops, wire.BatchOperation{Op: "deleteTransaction", Key: key, ID: id})
}

// PutDocument adds the put of doc, marshalled to a JSON object, under documentKey in collection, as Documents.Put does
// it: the last write wins, and it needs no key.
func (b *Batch) PutDocument(collection, documentKey string, doc any) {
	raw, err := json.Marshal(doc)
	if err != nil && b.err == nil {
		b.err = fmt.Errorf("the document %s of %s: %w", documentKey, collection, err)
	}
	b.ops = append(b.ops, wire.BatchOperation{Op: "putDocument", Collection: collection, DocumentKey: documentKey, Document: raw})
}

// DeleteDocument adds the deletion of the document under documentKey in collection, as Documents.Delete does it: one
// that is not there is deleted all the same, and it needs no key.
func (b *Batch) DeleteDocument(collection, documentKey string) {
	b.ops = append(b.ops, wire.BatchOperation{Op: "deleteDocument", Collection: collection, DocumentKey: documentKey})
}

// Commit sends b to the core, which writes all of it in one database transaction, or none of it. It returns a result
// per operation, in order, or a *Refusal (errors.As) naming the operation that the core refused, and why; any other
// error says that the batch did not reach the core or the core failed, and then nothing was written either.
func (c *Call) Commit(b *Batch) ([]Result, error) {
	if b.err != nil {
		return nil, b.err
	}
	body, err := json.Marshal(wire.BatchRequest{Operations: b.ops})
	if err != nil {
		return nil, err
	}
	if len(body) > MaxBatchBytes {
		return nil, fmt.Errorf("sdk: the batch is %d bytes of JSON, more than the %d a batch may be: commit it in smaller batches", len(body), MaxBatchBytes)
	}
	var a wire.BatchAnswer
	if err := c.callCore("batch", wire.BatchRequest{Operations: b.ops}, &a); err != nil {
		return nil, err
	}
	if a.Refused != nil {
		return nil, a.Refused
	}
	return a.Results, nil
}
