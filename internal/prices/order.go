package prices

import (
	"context"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/prices/q"
)

// ProviderOrder returns the user's order of the market-data providers: each provider id's position, from 1.
func ProviderOrder(ctx context.Context, d db.Querier) (map[string]int, error) {
	rows, err := q.New().ProviderOrder(ctx, d)
	if err != nil {
		return nil, err
	}
	position := make(map[string]int, len(rows))
	for _, row := range rows {
		position[row.ProviderID] = int(row.Position)
	}
	return position, nil
}

// SetProviderOrder stores ids as the user's order of the market-data providers, each once, its position from 1, in tx.
// sqlc leaves the json_each parameter as it is written, so this insert is hand-built.
func SetProviderOrder(ctx context.Context, tx *db.Tx, ids []string) error {
	if err := q.New().DeleteProviderOrder(ctx, tx); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO market_data_provider_order (provider_id, position)
		SELECT value, key + 1 FROM json_each($1)`, ids)
	return err
}
