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

// brokerageTaken is the message of a brokerage whose name another one of the user's already has.
const brokerageTaken = "You have a brokerage with this name already."

// brokerageOf makes the answer of a brokerages query from its row.
func brokerageOf(id db.UUID, name string, accountCount int64, createdAt, updatedAt db.Time) api.Brokerage {
	return api.Brokerage{
		ID: id, Name: name, AccountCount: int(accountCount),
		CreatedAt: createdAt.UTC(), UpdatedAt: updatedAt.UTC(),
	}
}

// Brokerages returns the owner's brokerages, by name.
func Brokerages(ctx context.Context, querier db.Querier, owner uuid.UUID) ([]api.Brokerage, error) {
	rows, err := q.New().Brokerages(ctx, querier, owner)
	if err != nil {
		return nil, err
	}
	items := make([]api.Brokerage, len(rows))
	for i, row := range rows {
		items[i] = brokerageOf(row.ID, row.Name, row.Count, row.CreatedAt, row.UpdatedAt)
	}
	return items, nil
}

// Brokerage returns the owner's brokerage id, and ErrNotFound when they have none.
func Brokerage(ctx context.Context, querier db.Querier, owner, id uuid.UUID) (api.Brokerage, error) {
	row, err := q.New().LoadBrokerage(ctx, querier, q.LoadBrokerageParams{ID: id, OwnerID: owner})
	if errors.Is(err, db.ErrNoRows) {
		return api.Brokerage{}, ErrNotFound
	} else if err != nil {
		return api.Brokerage{}, err
	}
	return brokerageOf(row.ID, row.Name, row.Count, row.CreatedAt, row.UpdatedAt), nil
}

// CreateBrokerage creates the owner's brokerage named name, trimmed; its name is Invalid when the name breaks
// NameRule, and ErrNameTaken when another of the owner's has it.
func CreateBrokerage(ctx context.Context, querier db.Querier, owner uuid.UUID, name string) (api.Brokerage, error) {
	clean, ok := CleanName(name)
	if !ok {
		return api.Brokerage{}, Invalid{"name": NameRule}
	}
	id := uuid.NewV7()
	if err := q.New().CreateBrokerage(ctx, querier, q.CreateBrokerageParams{
		ID: id, OwnerID: owner, Name: clean, NameKey: nameKey(clean)}); db.IsUniqueViolation(err) {
		return api.Brokerage{}, taken(brokerageTaken)
	} else if err != nil {
		return api.Brokerage{}, err
	}
	return Brokerage(ctx, querier, owner, id)
}

// RenameBrokerage renames the owner's brokerage id, when name is not nil, trimmed; its name is Invalid when the name
// breaks NameRule, and ErrNameTaken when another of the owner's has it. A brokerage deleted since it was read is
// ErrNotFound.
func RenameBrokerage(ctx context.Context, querier db.Querier, owner, id uuid.UUID, name *string, now time.Time) (api.Brokerage, error) {
	if name != nil {
		clean, ok := CleanName(*name)
		if !ok {
			return api.Brokerage{}, Invalid{"name": NameRule}
		}
		name = &clean
	}
	n, err := q.New().UpdateBrokerage(ctx, querier, q.UpdateBrokerageParams{
		Name: name, NameKey: nameKeyOf(name), UpdatedAt: db.Time{Time: now}, ID: id, OwnerID: owner})
	switch {
	case db.IsUniqueViolation(err):
		return api.Brokerage{}, taken(brokerageTaken)
	case err != nil:
		return api.Brokerage{}, err
	case n == 0: // deleted since it was read
		return api.Brokerage{}, ErrNotFound
	}
	return Brokerage(ctx, querier, owner, id)
}

// DeleteBrokerage deletes the owner's brokerage id, and says whether there was one to delete. Its error is the
// database's, a brokerage whose accounts still name it included: the foreign key refuses that delete.
func DeleteBrokerage(ctx context.Context, querier db.Querier, owner, id uuid.UUID) (bool, error) {
	n, err := q.New().DeleteBrokerage(ctx, querier, q.DeleteBrokerageParams{ID: id, OwnerID: owner})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
