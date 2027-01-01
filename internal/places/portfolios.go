package places

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/places/q"
)

const (
	portfolioTaken = "You have a portfolio with this name already."
	iconRule       = "Choose an icon of the list, or none."
	// OrderRule is the rule of a portfolio order, as told to a client whose order breaks it.
	OrderRule = "List each of your portfolios exactly once."
)

// portfolioOf makes the answer of a portfolios query from its row and the ordered inner transfers of the owner's
// portfolios.
func portfolioOf(id db.UUID, name string, icon *string, currency string, longTerm bool, count int64,
	createdAt, updatedAt db.Time, transfers []q.PortfolioInnerTransfersRow) (api.Portfolio, error) {
	p := api.Portfolio{
		ID: id, Name: name, Icon: icon, Currency: currency, LongTerm: longTerm,
		TransactionCount: int(count), CreatedAt: createdAt.UTC(), UpdatedAt: updatedAt.UTC(),
	}
	p.InnerTransfers = innerTransfersOf(transfers, id)
	return p, nil
}

// innerTransfersOf picks one portfolio's transfers from the ordered rows of all of the owner's.
func innerTransfersOf(rows []q.PortfolioInnerTransfersRow, id db.UUID) []api.InnerTransfers {
	out := []api.InnerTransfers{}
	for _, row := range rows {
		if row.PortfolioID != nil && *row.PortfolioID == id {
			out = append(out, api.InnerTransfers{PortfolioID: row.PortfolioID_2, Count: int(row.N)})
		}
	}
	return out
}

// portfolioFields checks a portfolio's name, icon and currency, any of which may be nil, and trims the name. It
// returns the errors by field, empty when all are valid.
func portfolioFields(name, icon, currency *string) map[string]string {
	fields := AccountFields(name, currency)
	if icon != nil && !api.IsPortfolioIcon(*icon) {
		fields["icon"] = iconRule
	}
	return fields
}

// portfolioError is err, the error of writing a portfolio, as the place's errors; nil for nil.
func portfolioError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, db.ErrNoRows): // deleted since it was loaded
		return ErrNotFound
	case db.IsUniqueViolation(err):
		return taken(portfolioTaken)
	default:
		return err
	}
}

// Portfolios returns the owner's portfolios, in their order.
func Portfolios(ctx context.Context, querier db.Querier, owner uuid.UUID) ([]api.Portfolio, error) {
	rows, err := q.New().Portfolios(ctx, querier, owner)
	if err != nil {
		return nil, err
	}
	transfers, err := q.New().PortfolioInnerTransfers(ctx, querier, owner)
	if err != nil {
		return nil, err
	}
	items := make([]api.Portfolio, len(rows))
	for i, row := range rows {
		p, err := portfolioOf(row.ID, row.Name, row.Icon, row.Currency, row.LongTerm, row.Count,
			row.CreatedAt, row.UpdatedAt, transfers)
		if err != nil {
			return nil, err
		}
		items[i] = p
	}
	return items, nil
}

// Portfolio returns the owner's portfolio id, and ErrNotFound when they have none.
func Portfolio(ctx context.Context, querier db.Querier, owner, id uuid.UUID) (api.Portfolio, error) {
	row, err := q.New().LoadPortfolio(ctx, querier, q.LoadPortfolioParams{ID: id, OwnerID: owner})
	if errors.Is(err, db.ErrNoRows) {
		return api.Portfolio{}, ErrNotFound
	} else if err != nil {
		return api.Portfolio{}, err
	}
	transfers, err := q.New().PortfolioInnerTransfers(ctx, querier, owner)
	if err != nil {
		return api.Portfolio{}, err
	}
	return portfolioOf(row.ID, row.Name, row.Icon, row.Currency, row.LongTerm, row.Count,
		row.CreatedAt, row.UpdatedAt, transfers)
}

// CreatePortfolio creates the owner's portfolio as req says, its name trimmed and last in their order. Its fields are
// Invalid when the name, the icon or the currency breaks its rule, and its name is ErrNameTaken when another of the
// owner's has it.
func CreatePortfolio(ctx context.Context, querier db.Querier, owner uuid.UUID, req api.PortfolioCreate) (api.Portfolio, error) {
	if fields := portfolioFields(&req.Name, req.Icon, &req.Currency); len(fields) > 0 {
		return api.Portfolio{}, Invalid(fields)
	}
	longTerm := true
	if req.LongTerm != nil {
		longTerm = *req.LongTerm
	}
	id := uuid.NewV7()
	if err := portfolioError(q.New().CreatePortfolio(ctx, querier, q.CreatePortfolioParams{
		ID: id, OwnerID: owner, Name: req.Name, NameKey: nameKey(req.Name),
		Icon: req.Icon, Currency: req.Currency, LongTerm: longTerm})); err != nil {
		return api.Portfolio{}, err
	}
	return Portfolio(ctx, querier, owner, id)
}

// UpdatePortfolio changes the owner's portfolio id as req says, a field that is nil staying as it is and a new name
// trimmed. Its errors are as CreatePortfolio's, and ErrNotFound for a portfolio deleted since it was read.
func UpdatePortfolio(ctx context.Context, querier db.Querier, owner, id uuid.UUID, req api.PortfolioUpdate, now time.Time) (api.Portfolio, error) {
	if fields := portfolioFields(req.Name, req.Icon.Value, req.Currency); len(fields) > 0 {
		return api.Portfolio{}, Invalid(fields)
	}
	params := q.UpdatePortfolioParams{
		Name: req.Name, NameKey: nameKeyOf(req.Name), IconSet: req.Icon.Set, Icon: req.Icon.Value,
		Currency: req.Currency, LongTermSet: req.LongTerm != nil, UpdatedAt: db.Time{Time: now},
		ID: id, OwnerID: owner,
	}
	if req.LongTerm != nil {
		params.LongTerm = *req.LongTerm
	}
	n, err := q.New().UpdatePortfolio(ctx, querier, params)
	if err := portfolioError(err); err != nil {
		return api.Portfolio{}, err
	}
	if n == 0 { // deleted since it was read
		return api.Portfolio{}, ErrNotFound
	}
	return Portfolio(ctx, querier, owner, id)
}

// DeletePortfolio deletes the owner's portfolio id, and says whether there was one to delete. Its error is the
// database's, a portfolio that transactions still name included: the foreign key refuses that delete.
func DeletePortfolio(ctx context.Context, querier db.Querier, owner, id uuid.UUID) (bool, error) {
	n, err := q.New().DeletePortfolio(ctx, querier, q.DeletePortfolioParams{ID: id, OwnerID: owner})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// ReorderPortfolios stores the order of the owner's portfolios as ids says, and answers them in it. The ids must be
// the owner's portfolios, each once; otherwise nothing changes, and another user's id is refused like an unknown one.
func ReorderPortfolios(ctx context.Context, database *db.DB, owner uuid.UUID, ids []uuid.UUID) ([]api.Portfolio, error) {
	err := db.BeginFunc(ctx, database, func(tx *db.Tx) error {
		var affected int64
		for i, id := range ids {
			n, err := q.New().SetPortfolioPosition(ctx, tx, q.SetPortfolioPositionParams{
				Position: int64(i + 1), ID: id, OwnerID: owner})
			if err != nil {
				return err
			}
			affected += n
		}
		total, err := q.New().PortfolioCount(ctx, tx, owner)
		if err != nil {
			return err
		}
		if affected != int64(len(ids)) || total != int64(len(ids)) {
			return Invalid{"ids": OrderRule}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return Portfolios(ctx, database, owner)
}
