package places

import (
	"context"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/places/q"
)

// The statements internal/server runs itself: each is one query of queries.sql, with plain values, so that the
// package q stays internal to this package.

// AccountSummary is one of the owner's accounts with the brokerage it is held at, as AccountSummaries reads them.
type AccountSummary struct {
	ID          uuid.UUID
	Name        string
	Currency    string
	BrokerageID uuid.UUID
	Brokerage   string
}

// ScreenBrokerages returns the owner's brokerages by name, for the screens' lists of them.
func ScreenBrokerages(ctx context.Context, querier db.Querier, owner uuid.UUID) ([]api.Choice, error) {
	rows, err := q.New().ScreenBrokerages(ctx, querier, owner)
	if err != nil {
		return nil, err
	}
	items := make([]api.Choice, len(rows))
	for i, row := range rows {
		items[i] = api.Choice{ID: row.ID, Name: row.Name}
	}
	return items, nil
}

// ScreenPortfolios returns the owner's portfolios in their order, with only what a screen names them by.
func ScreenPortfolios(ctx context.Context, querier db.Querier, owner uuid.UUID) ([]api.Portfolio, error) {
	rows, err := q.New().ScreenPortfolios(ctx, querier, owner)
	if err != nil {
		return nil, err
	}
	items := make([]api.Portfolio, len(rows))
	for i, row := range rows {
		items[i] = api.Portfolio{ID: row.ID, Name: row.Name, Icon: row.Icon, Currency: row.Currency,
			LongTerm: row.LongTerm}
	}
	return items, nil
}

// ScreenAccounts returns the owner's accounts by name, with only what a screen names them by.
func ScreenAccounts(ctx context.Context, querier db.Querier, owner uuid.UUID) ([]api.Account, error) {
	rows, err := q.New().ScreenAccounts(ctx, querier, owner)
	if err != nil {
		return nil, err
	}
	items := make([]api.Account, len(rows))
	for i, row := range rows {
		items[i] = api.Account{ID: row.ID, Name: row.Name, BrokerageID: row.BrokerageID, Currency: row.Currency}
	}
	return items, nil
}

// OwnAccount says whether the account id is one of the owner's: 1 or 0.
func OwnAccount(ctx context.Context, querier db.Querier, owner, id uuid.UUID) (int64, error) {
	return q.New().OwnAccount(ctx, querier, q.OwnAccountParams{ID: id, OwnerID: owner})
}

// OwnPortfolio says whether the portfolio id is one of the owner's: 1 or 0.
func OwnPortfolio(ctx context.Context, querier db.Querier, owner, id uuid.UUID) (int64, error) {
	return q.New().OwnPortfolio(ctx, querier, q.OwnPortfolioParams{ID: id, OwnerID: owner})
}

// OwnBrokerage says whether the brokerage id is one of the owner's: 1 or 0.
func OwnBrokerage(ctx context.Context, querier db.Querier, owner, id uuid.UUID) (int64, error) {
	return q.New().OwnBrokerage(ctx, querier, q.OwnBrokerageParams{ID: id, OwnerID: owner})
}

// AccountSummaries returns the owner's accounts, each with its brokerage.
func AccountSummaries(ctx context.Context, querier db.Querier, owner uuid.UUID) ([]AccountSummary, error) {
	rows, err := q.New().AccountSummaries(ctx, querier, owner)
	if err != nil {
		return nil, err
	}
	items := make([]AccountSummary, len(rows))
	for i, row := range rows {
		items[i] = AccountSummary{ID: row.ID, Name: row.Name, Currency: row.Currency,
			BrokerageID: row.ID_2, Brokerage: row.Name_2}
	}
	return items, nil
}
