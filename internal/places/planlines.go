package places

import (
	"context"
	"errors"
	"slices"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/places/q"
)

const (
	noSuchPlanPortfolio = "There is no such portfolio."
	planAmountRule      = "Must be greater than zero."
	planPeriodRule      = "Choose how often."
	// PlanOrderRule is the rule of a plan line order, as told to a client whose order breaks it.
	PlanOrderRule = "List each of your plan lines exactly once."
)

// planLineOf makes a plan line from the fields of a plan_lines row.
func planLineOf(id db.UUID, portfolioID *db.UUID, amount db.Decimal, currency, period string,
	createdAt, updatedAt db.Time) api.PlanLine {
	return api.PlanLine{
		ID: id, PortfolioID: portfolioID,
		Amount: api.Money{Amount: amount.Decimal, Currency: currency}, Period: period,
		CreatedAt: createdAt.UTC(), UpdatedAt: updatedAt.UTC(),
	}
}

// planLine loads the owner's plan line id, and ErrNotFound when they have none.
func planLine(ctx context.Context, querier db.Querier, owner, id uuid.UUID) (api.PlanLine, error) {
	row, err := q.New().LoadPlanLine(ctx, querier, q.LoadPlanLineParams{ID: id, OwnerID: owner})
	if errors.Is(err, db.ErrNoRows) {
		return api.PlanLine{}, ErrNotFound
	} else if err != nil {
		return api.PlanLine{}, err
	}
	return planLineOf(row.ID, row.PortfolioID, row.Amount, row.Currency, row.Period,
		row.CreatedAt, row.UpdatedAt), nil
}

// checkPlanLine checks the line as a whole: its portfolio, amount and period. It returns the parsed portfolio and the
// message for each field that breaks a rule, empty when it is valid.
func checkPlanLine(ctx context.Context, querier db.Querier, owner uuid.UUID, portfolioID *string, amount *api.Money,
	period string) (*uuid.UUID, map[string]string, error) {
	var portfolio *uuid.UUID
	fields := map[string]string{}
	if portfolioID != nil {
		if id, err := uuid.Parse(*portfolioID); err != nil {
			fields["portfolioId"] = noSuchPlanPortfolio
		} else if own, err := OwnPortfolio(ctx, querier, owner, id); err != nil {
			return portfolio, nil, err
		} else if own == 0 {
			fields["portfolioId"] = noSuchPlanPortfolio
		} else {
			portfolio = &id
		}
	}
	if amount == nil || !amount.Amount.IsPositive() {
		fields["amount.amount"] = planAmountRule
	}
	if amount != nil {
		if _, ok := api.Currencies[amount.Currency]; !ok {
			fields["amount.currency"] = api.CurrencyRule
		}
	}
	if !slices.Contains(api.PlanPeriods, period) {
		fields["period"] = planPeriodRule
	}
	return portfolio, fields, nil
}

// PlanLines returns the owner's plan lines, in their order.
func PlanLines(ctx context.Context, querier db.Querier, owner uuid.UUID) ([]api.PlanLine, error) {
	rows, err := q.New().PlanLines(ctx, querier, owner)
	if err != nil {
		return nil, err
	}
	items := make([]api.PlanLine, len(rows))
	for i, row := range rows {
		items[i] = planLineOf(row.ID, row.PortfolioID, row.Amount, row.Currency, row.Period,
			row.CreatedAt, row.UpdatedAt)
	}
	return items, nil
}

// CreatePlanLine creates the owner's plan line as req says, last in their order. Its errors are Invalid when any field
// breaks a rule, all of the failing fields at once.
func CreatePlanLine(ctx context.Context, querier db.Querier, owner uuid.UUID, req api.PlanLineCreate) (api.PlanLine, error) {
	period := "monthly"
	if req.Period != nil {
		period = *req.Period
	}
	portfolio, fields, err := checkPlanLine(ctx, querier, owner, req.PortfolioID, req.Amount, period)
	if err != nil {
		return api.PlanLine{}, err
	}
	if len(fields) > 0 {
		return api.PlanLine{}, Invalid(fields)
	}
	id := uuid.NewV7()
	if err := q.New().CreatePlanLine(ctx, querier, q.CreatePlanLineParams{
		ID: id, OwnerID: owner, PortfolioID: portfolio, Amount: db.Decimal{Decimal: req.Amount.Amount},
		Currency: req.Amount.Currency, Period: period,
	}); err != nil {
		return api.PlanLine{}, err
	}
	return planLine(ctx, querier, owner, id)
}

// UpdatePlanLine changes the owner's plan line id as req says, a field that is nil staying as it is and a null
// PortfolioID removing it. The line it leaves is checked as a whole. Its error is ErrNotFound for a line the owner has
// not got.
func UpdatePlanLine(ctx context.Context, querier db.Querier, owner, id uuid.UUID, req api.PlanLineUpdate, now time.Time) (api.PlanLine, error) {
	row, err := q.New().LoadPlanLine(ctx, querier, q.LoadPlanLineParams{ID: id, OwnerID: owner})
	if errors.Is(err, db.ErrNoRows) {
		return api.PlanLine{}, ErrNotFound
	} else if err != nil {
		return api.PlanLine{}, err
	}
	var portfolioID *string
	if row.PortfolioID != nil {
		portfolioID = new(row.PortfolioID.String())
	}
	if req.PortfolioID.Set {
		if req.PortfolioID.Value == nil {
			portfolioID = nil
		} else {
			portfolioID = req.PortfolioID.Value
		}
	}
	money := &api.Money{Amount: row.Amount.Decimal, Currency: row.Currency}
	if req.Amount != nil {
		money = req.Amount
	}
	period := row.Period
	if req.Period != nil {
		period = *req.Period
	}
	portfolio, fields, err := checkPlanLine(ctx, querier, owner, portfolioID, money, period)
	if err != nil {
		return api.PlanLine{}, err
	}
	if len(fields) > 0 {
		return api.PlanLine{}, Invalid(fields)
	}
	n, err := q.New().UpdatePlanLine(ctx, querier, q.UpdatePlanLineParams{
		PortfolioID: portfolio, Amount: db.Decimal{Decimal: money.Amount}, Currency: money.Currency,
		Period: period, UpdatedAt: db.Time{Time: now}, ID: id, OwnerID: owner,
	})
	if err != nil {
		return api.PlanLine{}, err
	}
	if n == 0 { // deleted since it was read
		return api.PlanLine{}, ErrNotFound
	}
	return planLine(ctx, querier, owner, id)
}

// DeletePlanLine deletes the owner's plan line id, and says whether there was one to delete.
func DeletePlanLine(ctx context.Context, querier db.Querier, owner, id uuid.UUID) (bool, error) {
	n, err := q.New().DeletePlanLine(ctx, querier, q.DeletePlanLineParams{ID: id, OwnerID: owner})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// CheckPlanLineOrder parses the ids of a plan line order: the ids of the owner's plan lines, each once. It returns the
// parsed ids and the message for each field that breaks the rule, empty when it is valid.
func CheckPlanLineOrder(raw []string) ([]uuid.UUID, map[string]string) {
	return checkOrder(raw, PlanOrderRule)
}

// ReorderPlanLines stores the order of the owner's plan lines as ids says, and answers them in it. The ids must be the
// owner's plan lines, each once; otherwise nothing changes, and another user's id is refused like an unknown one.
func ReorderPlanLines(ctx context.Context, database *db.DB, owner uuid.UUID, ids []uuid.UUID) ([]api.PlanLine, error) {
	err := db.BeginFunc(ctx, database, func(tx *db.Tx) error {
		var affected int64
		for i, id := range ids {
			n, err := q.New().SetPlanLinePosition(ctx, tx, q.SetPlanLinePositionParams{
				Position: int64(i + 1), ID: id, OwnerID: owner})
			if err != nil {
				return err
			}
			affected += n
		}
		total, err := q.New().PlanLineCount(ctx, tx, owner)
		if err != nil {
			return err
		}
		if affected != int64(len(ids)) || total != int64(len(ids)) {
			return Invalid{"ids": PlanOrderRule}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return PlanLines(ctx, database, owner)
}
