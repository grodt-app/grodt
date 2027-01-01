package sdk

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk/wire"
)

// The converge function (GLOSSARY): a plugin that posts rows on the owner's behalf, such as coupons and redemptions,
// computes the rows that should be in the owner's ledger, and Converge makes the rows it posted match them, by a
// stable key.

// Expected is a row that should be in the owner's ledger: its stable Key, made from the plugin's own source data and
// never from a date it computed, such as "coupon/<account>/<series>/<period end>/<portfolio>", and the transaction as
// it should be, under NewTransaction's rules. An Amount or a Settlement it leaves out is the core's to set, and is not
// compared.
type Expected struct {
	Key         string
	Transaction NewTransaction
}

// Converged is what a Converge did. Created, Updated and Deleted count the rows it wrote; Edited the plugin's rows of
// its prefix that the owner edited, which it left as they are; DeletedByOwner the expected rows whose posted row the
// owner deleted, which stay deleted, so it did not write them; NotYet the expected rows dated after the owner's today,
// which it did not write; and Refused the writes the core refused, which it left undone, to try again on the next run.
type Converged struct {
	Created, Updated, Deleted int
	Edited                    int
	DeletedByOwner            int
	NotYet                    int
	Refused                   []RefusedRow
}

// RefusedRow is a write of Converge that the core refused: of the row Key, Write ("create", "update" or "delete"), with
// the refusal's Code and Reason, a sentence, as Refusal says them.
type RefusedRow struct {
	Key    string
	Write  string
	Code   string
	Reason string
}

// Summary is r as a job's summary on the Data and jobs page: every count, then each refusal's row and reason.
func (r Converged) Summary() string {
	s := fmt.Sprintf("%d created, %d updated, %d deleted, %d left as edited, %d left as deleted, %d refused, %d not yet",
		r.Created, r.Updated, r.Deleted, r.Edited, r.DeletedByOwner, len(r.Refused), r.NotYet)
	for i, f := range r.Refused {
		if i == 5 {
			s += fmt.Sprintf(" (and %d more)", len(r.Refused)-5)
			break
		}
		what := map[string]string{"create": "the creation", "update": "the update", "delete": "the deletion"}[f.Write]
		if i == 0 {
			s += ". Refused: " + what
		} else {
			s += " " + strings.ToUpper(what[:1]) + what[1:]
		}
		s += " of " + f.Key + ": " + f.Reason
	}
	return s
}

// Converge makes the plugin's own rows of the owner of this call whose key starts with prefix equal to expected, the
// rows that should be there: it creates those missing, updates those that differ, and deletes those not expected. Its
// prefix, which must not be "", is what it may change, so that it leaves the plugin's other rows, such as the buys of
// its forms, alone; it never touches a row another source wrote. Running it again with the same rows writes nothing.
//
//   - A row the owner edited (UserModified) is left as it is: never updated or deleted, whether or not it is expected,
//     and its key is never created again beside it. Each counts as Edited.
//   - A row the owner deleted stays deleted: the core keeps that the owner deleted the plugin's row under its key, and
//     writes nothing for its create (Result.DeletedByOwner), now or on any later run, whatever the plugin expects
//     under the key. Each expected one counts as DeletedByOwner, "left as deleted", and is not tried again in the run.
//     Only the owner brings it back, by recording it themselves; the plugin's own delete, of a row no longer
//     expected, leaves its key free.
//   - A row dated after the owner's today in their time zone is not written yet, and counts as NotYet; one posted
//     before with its key is deleted, as no row may be dated after today.
//   - A write the core refuses, such as lowering a coupon whose cash was since spent (the cash guard), is left undone,
//     reported in Refused, and tried again by the next Converge. One refused as the owner edited its row since it was
//     listed counts as Edited instead.
//
// It sends its writes in batches of at most 100: creates first, in the order of expected, then updates, then
// deletes. The core refuses a batch whole, naming the write it refused, so Converge takes that write out and sends the
// rest of the batch again, until the core takes it. Once every batch is written, it tries each write taken out again,
// alone, in their order, now that the others are written: one that a later write made possible goes through then.
//
// It returns an error, having written nothing more, when prefix is "", an expected key does not start with it or is
// there twice, the call is for no owner, the owner has no time zone yet, or the core failed; the writes of the batches
// sent before stay written.
func (c *Call) Converge(prefix string, expected []Expected) (Converged, error) {
	if _, _, err := plan(prefix, "", expected, nil); err != nil { // before asking the core anything
		return Converged{}, err
	}
	today, err := c.Today()
	if err != nil {
		return Converged{}, err
	}
	if today == "" {
		return Converged{}, errors.New("converge: the owner has no time zone yet, which says which day is today")
	}
	posted, err := c.OwnTransactions(TransactionFilter{})
	if err != nil {
		return Converged{}, err
	}
	return converge(prefix, today, expected, posted, c.Commit)
}

// convergeBatch is the most writes Converge sends in one batch.
const convergeBatch = 100

// write is a write of Converge: the key of its row, what it does to it, and its batch operation.
type write struct {
	row  string
	what string // create, update or delete
	op   wire.BatchOperation
}

// converge makes posted, the plugin's own rows, match expected at the owner's today, committing its writes with commit.
func converge(prefix, today string, expected []Expected, posted []Transaction, commit func(*Batch) ([]Result, error)) (Converged, error) {
	writes, out, err := plan(prefix, today, expected, posted)
	if err != nil {
		return out, err
	}
	var aside []write
	for start := 0; start < len(writes); start += convergeBatch {
		part := writes[start:min(start+convergeBatch, len(writes))]
		for len(part) > 0 {
			i, refusal, err := send(part, commit, &out)
			if err != nil {
				return out, err
			} else if refusal == nil {
				break
			}
			if refusal.Code == "user_modified" {
				out.Edited++
			} else {
				aside = append(aside, part[i])
			}
			part = slices.Delete(slices.Clone(part), i, i+1)
		}
	}
	for _, w := range aside {
		_, refusal, err := send([]write{w}, commit, &out)
		switch {
		case err != nil:
			return out, err
		case refusal != nil && refusal.Code == "user_modified":
			out.Edited++
		case refusal != nil:
			out.Refused = append(out.Refused, RefusedRow{Key: w.row, Write: w.what, Code: refusal.Code, Reason: refusal.Reason})
		}
	}
	return out, nil
}

// send commits writes as one batch and counts them in out, or returns the refusal and the index of the write it
// refused, when the core wrote none of them.
func send(writes []write, commit func(*Batch) ([]Result, error), out *Converged) (int, *Refusal, error) {
	b := &Batch{}
	for _, w := range writes {
		b.ops = append(b.ops, w.op)
	}
	results, err := commit(b)
	var refusal *Refusal
	switch {
	case errors.As(err, &refusal) && refusal.Operation >= 0 && refusal.Operation < len(writes):
		return refusal.Operation, refusal, nil
	case err != nil:
		return 0, nil, err
	case len(results) != len(writes):
		return 0, nil, fmt.Errorf("converge: the core answered %d results for %d writes", len(results), len(writes))
	}
	for i, r := range results {
		switch {
		case r.DeletedByOwner:
			out.DeletedByOwner++
			continue
		case r.Duplicate: // written by another run since this one listed the rows
			continue
		}
		switch writes[i].what {
		case "create":
			out.Created++
		case "update":
			out.Updated++
		case "delete":
			out.Deleted++
		}
	}
	return 0, nil, nil
}

// plan compares expected with posted, the plugin's own rows, at the owner's today, and returns the writes that make
// the rows of prefix match, creates, updates and deletes in that order, with the rows edited and not yet counted.
func plan(prefix, today string, expected []Expected, posted []Transaction) ([]write, Converged, error) {
	var out Converged
	if prefix == "" {
		return nil, out, errors.New("converge: give a prefix of the keys of the rows to converge, so that the plugin's other rows stay")
	}
	seen := map[string]bool{}
	for _, e := range expected {
		switch {
		case !strings.HasPrefix(e.Key, prefix):
			return nil, out, fmt.Errorf("converge: the key %q does not start with the prefix %q", e.Key, prefix)
		case seen[e.Key]:
			return nil, out, fmt.Errorf("converge: the key %q twice", e.Key)
		}
		seen[e.Key] = true
	}

	ours := map[string]Transaction{}
	for _, p := range posted {
		if strings.HasPrefix(p.Key, prefix) {
			ours[p.Key] = p
			if p.UserModified {
				out.Edited++
			}
		}
	}
	var creates, updates, deletes []write
	due := map[string]bool{}
	for _, e := range expected {
		if e.Transaction.Date > today {
			out.NotYet++
			continue
		}
		due[e.Key] = true
		p, found := ours[e.Key]
		switch {
		case !found:
			creates = append(creates, write{e.Key, "create",
				wire.BatchOperation{Op: "createTransaction", Key: e.Key, Transaction: new(e.Transaction)}})
		case !p.UserModified && differs(e.Transaction, p):
			key := "converge/update/" + p.ID + "/" + p.UpdatedAt.UTC().Format(time.RFC3339Nano)
			updates = append(updates, write{e.Key, "update",
				wire.BatchOperation{Op: "updateTransaction", Key: key, ID: p.ID, Transaction: new(e.Transaction)}})
		}
	}
	for _, p := range posted {
		if strings.HasPrefix(p.Key, prefix) && !due[p.Key] && !p.UserModified {
			deletes = append(deletes, write{p.Key, "delete", wire.BatchOperation{Op: "deleteTransaction", Key: "converge/delete/" + p.ID, ID: p.ID}})
		}
	}
	return slices.Concat(creates, updates, deletes), out, nil
}

// differs says whether updating p to e would change it: ids are compared without regard to capitals, decimals by
// value, and e's Amount and Settlement only when it gives them, as the core keeps them otherwise.
func differs(e NewTransaction, p Transaction) bool {
	switch {
	case e.Type != p.Type, e.Date != p.Date,
		!strings.EqualFold(e.AccountID, p.AccountID), !strings.EqualFold(e.PortfolioID, p.PortfolioID),
		!strings.EqualFold(e.InstrumentID, p.InstrumentID),
		!sameValue(e.Quantity, p.Quantity), !sameValue(e.Price, p.Price), !sameValue(e.Fees, p.Fees),
		e.Amount != nil && (!e.Amount.Amount.Equal(p.Amount.Amount) || e.Amount.Currency != p.Amount.Currency),
		e.Settlement != "" && e.Settlement != p.Settlement:
		return true
	}
	return false
}

// sameValue says whether a and b are both none, or the same value however written.
func sameValue(a, b *decimal.Decimal) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Equal(*b)
}
