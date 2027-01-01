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

const accountTaken = "This brokerage has an account with this name already."

// accountOf makes the answer of an accounts query from its row.
func accountOf(id db.UUID, name string, brokerageID db.UUID, currency string, count int64, createdAt, updatedAt db.Time) api.Account {
	return api.Account{
		ID: id, Name: name, BrokerageID: brokerageID, Currency: currency, TransactionCount: int(count),
		CreatedAt: createdAt.UTC(), UpdatedAt: updatedAt.UTC(),
	}
}

// AccountFields checks an account's name and currency, either of which may be nil, and trims the name. It returns the
// errors by field, empty when both are valid.
func AccountFields(name, currency *string) map[string]string {
	fields := map[string]string{}
	if name != nil {
		var ok bool
		if *name, ok = CleanName(*name); !ok {
			fields["name"] = NameRule
		}
	}
	if currency != nil {
		if _, ok := api.Currencies[*currency]; !ok {
			fields["currency"] = api.CurrencyRule
		}
	}
	return fields
}

// accountError is err, the error of writing an account, as the place's errors; nil for nil.
func accountError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, db.ErrNoRows): // deleted since it was read
		return ErrNotFound
	case db.IsForeignKeyViolation(err): // no brokerage with this id and owner
		return ErrNoSuchBrokerage
	case db.IsUniqueViolation(err):
		return taken(accountTaken)
	default:
		return err
	}
}

// Accounts returns the owner's accounts, by name, those of brokerageID when it is not nil.
func Accounts(ctx context.Context, querier db.Querier, owner uuid.UUID, brokerageID *uuid.UUID) ([]api.Account, error) {
	rows, err := q.New().Accounts(ctx, querier, q.AccountsParams{OwnerID: owner, BrokerageID: brokerageID})
	if err != nil {
		return nil, err
	}
	items := make([]api.Account, len(rows))
	for i, row := range rows {
		items[i] = accountOf(row.ID, row.Name, row.BrokerageID, row.Currency, row.Count, row.CreatedAt, row.UpdatedAt)
	}
	return items, nil
}

// Account returns the owner's account id, and ErrNotFound when they have none.
func Account(ctx context.Context, querier db.Querier, owner, id uuid.UUID) (api.Account, error) {
	row, err := q.New().LoadAccount(ctx, querier, q.LoadAccountParams{ID: id, OwnerID: owner})
	if errors.Is(err, db.ErrNoRows) {
		return api.Account{}, ErrNotFound
	} else if err != nil {
		return api.Account{}, err
	}
	return accountOf(row.ID, row.Name, row.BrokerageID, row.Currency, row.Count, row.CreatedAt, row.UpdatedAt), nil
}

// CreateAccount creates the owner's account as req says, its name trimmed and its brokerage one of the owner's. Its
// fields are Invalid when the name or the currency breaks its rule, and its brokerage is ErrNoSuchBrokerage when it is
// not one of the owner's; its name is ErrNameTaken when another account of that brokerage has it.
func CreateAccount(ctx context.Context, querier db.Querier, owner uuid.UUID, req api.AccountCreate) (api.Account, error) {
	if fields := AccountFields(&req.Name, &req.Currency); len(fields) > 0 {
		return api.Account{}, Invalid(fields)
	}
	brokerageID, err := uuid.Parse(req.BrokerageID)
	if err != nil {
		return api.Account{}, ErrNoSuchBrokerage
	}
	id := uuid.NewV7()
	if err := accountError(q.New().CreateAccount(ctx, querier, q.CreateAccountParams{
		ID: id, OwnerID: owner, BrokerageID: brokerageID, Name: req.Name,
		NameKey: nameKey(req.Name), Currency: req.Currency})); err != nil {
		return api.Account{}, err
	}
	return Account(ctx, querier, owner, id)
}

// UpdateAccount changes the owner's account id as req says, a field that is nil staying as it is and a new name
// trimmed. Its errors are as CreateAccount's, and ErrNotFound for an account deleted since it was read.
func UpdateAccount(ctx context.Context, querier db.Querier, owner, id uuid.UUID, req api.AccountUpdate, now time.Time) (api.Account, error) {
	if fields := AccountFields(req.Name, req.Currency); len(fields) > 0 {
		return api.Account{}, Invalid(fields)
	}
	var brokerageID *uuid.UUID
	if req.BrokerageID != nil {
		parsed, err := uuid.Parse(*req.BrokerageID)
		if err != nil {
			return api.Account{}, ErrNoSuchBrokerage
		}
		brokerageID = &parsed
	}
	params := q.UpdateAccountParams{
		Name: req.Name, NameKey: nameKeyOf(req.Name), BrokerageSet: brokerageID != nil,
		Currency: req.Currency, UpdatedAt: db.Time{Time: now}, ID: id, OwnerID: owner,
	}
	if brokerageID != nil {
		params.BrokerageID = *brokerageID
	}
	n, err := q.New().UpdateAccount(ctx, querier, params)
	if err := accountError(err); err != nil {
		return api.Account{}, err
	}
	if n == 0 { // deleted since it was read
		return api.Account{}, ErrNotFound
	}
	return Account(ctx, querier, owner, id)
}

// DeleteAccount deletes the owner's account id, and says whether there was one to delete. Its error is the database's,
// an account that transactions still name included: the foreign key refuses that delete.
func DeleteAccount(ctx context.Context, querier db.Querier, owner, id uuid.UUID) (bool, error) {
	n, err := q.New().DeleteAccount(ctx, querier, q.DeleteAccountParams{ID: id, OwnerID: owner})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
