package ledger

import (
	"context"
	"strconv"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
)

// ItemError is a refusal of one item of a batch: its index, the field it was set in ("transaction" or "transfer"),
// and the refusal itself.
type ItemError struct {
	Index int
	Path  string
	Err   error
}

func (e *ItemError) Error() string { return e.Err.Error() }

func (e *ItemError) Unwrap() error { return e.Err }

// Batch records every item of req for owner as written by the user, with today (YYYY-MM-DD) the owner's today, in
// one write transaction: all or none. The items are written in order, so a transfer can bring the cash a later buy
// uses. With an idempotencyKey that is not "" each item is created under the key followed by "#" and its index, so a
// repeat of the same batch writes nothing and answers the same rows. It returns Invalid for no items, more than 200,
// or an item with both or neither of transaction and transfer set, and *ItemError for an item the ledger refuses.
func (l *Ledger) Batch(ctx context.Context, owner uuid.UUID, today, idempotencyKey string, req api.TransactionBatch) (answer api.TransactionBatchAnswer, err error) {
	return l.batch(ctx, owner, today, idempotencyKey, req, 200, "Send at most 200 transactions at once.")
}

// Import records every item of req as Batch does, except that it takes up to 5000 items, the rows of one imported
// file.
func (l *Ledger) Import(ctx context.Context, owner uuid.UUID, today, idempotencyKey string, req api.TransactionBatch) (answer api.TransactionBatchAnswer, err error) {
	return l.batch(ctx, owner, today, idempotencyKey, req, 5000, "Import at most 5000 rows at once. Split the file.")
}

// batch is Batch and Import: records req's items in one write transaction, refusing more than limit of them with
// limitMessage on items.
func (l *Ledger) batch(ctx context.Context, owner uuid.UUID, today, idempotencyKey string, req api.TransactionBatch, limit int, limitMessage string) (answer api.TransactionBatchAnswer, err error) {
	if len(req.Items) == 0 {
		return answer, Invalid{"items": "Send at least one transaction."}
	}
	if len(req.Items) > limit {
		return answer, Invalid{"items": limitMessage}
	}
	fields := Invalid{}
	for i, item := range req.Items {
		if (item.Transaction == nil) == (item.Transfer == nil) {
			fields["items."+strconv.Itoa(i)] = "Set either transaction or transfer."
		}
	}
	if len(fields) > 0 {
		return answer, fields
	}
	err = l.Write(ctx, owner, User, func(w *Writer) error {
		answer.Items = make([]api.BatchItemAnswer, len(req.Items))
		for i, item := range req.Items {
			key := ""
			if idempotencyKey != "" {
				key = idempotencyKey + "#" + strconv.Itoa(i)
			}
			if item.Transaction != nil {
				t, _, err := w.Create(ctx, today, key, *item.Transaction)
				if err != nil {
					return &ItemError{Index: i, Path: "transaction", Err: err}
				}
				answer.Items[i].Transaction = &t
			} else {
				t, err := w.Transfer(ctx, today, key, *item.Transfer)
				if err != nil {
					return &ItemError{Index: i, Path: "transfer", Err: err}
				}
				answer.Items[i].Transfer = &t
			}
		}
		return nil
	})
	if err != nil {
		return api.TransactionBatchAnswer{}, err
	}
	return answer, nil
}
