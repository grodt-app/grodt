package ledger

import (
	"context"
	"uuid"

	ledgerq "github.com/grodt-app/grodt/internal/ledger/q"
)

// CreationKeys returns the key each of owner's rows ids was created under by a batch of plugin (the key of its create
// operation, sdk.Batch), by id: only rows that plugin wrote, so that a plugin learns neither another plugin's keys nor
// those the owner's own writes were sent with. A row the owner edited since keeps its key.
func (l *Ledger) CreationKeys(ctx context.Context, owner uuid.UUID, plugin string, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if len(ids) == 0 || plugin == User {
		return out, nil
	}
	rows, err := ledgerq.New().CreationKeys(ctx, l.db, ledgerq.CreationKeysParams{OwnerID: owner, Source: plugin, Ids: ids})
	for _, row := range rows {
		if row.IdempotencyKey != nil { // never NULL: the query keeps only rows that have one
			out[row.ID] = *row.IdempotencyKey
		}
	}
	return out, err
}
