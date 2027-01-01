package main

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// The probe serves the ledger operations that both a route and a job's call ask for from ledgerOps (see main.go), and
// the route transactions:
//
//   - batch: its body is {"operations": [...]}, each operation as wire.BatchOperation; it builds a batch of them with
//     the SDK's Batch methods, commits it, and answers {"results": [...]} or, when the core refused it,
//     {"refused": {...}}, as wire.BatchAnswer;
//   - transactions: its body is an sdk.TransactionFilter; it answers the plugin's own transactions it picks;
//   - positions: its body is a date, a JSON string; it answers the owner's positions of the plugin's kinds then;
//   - held: it answers the instruments of the plugin's kinds the owner ever held;
//   - account-figures: its body is a wire.AccountFiguresRequest; it answers the account's figures as
//     Call.AccountFigures returns them, or {"notFound": true} when its error wraps sdk.ErrNotFound;
//   - paid-in-and-withdrawn: its body is a wire.PaidInAndWithdrawnRequest; it answers the account's rows paid in and
//     withdrawn as Call.PaidInAndWithdrawn returns them, or {"notFound": true} when its error wraps sdk.ErrNotFound;
//   - time-zone: it answers the owner's time zone, an IANA name, or "" while they have none, as Call.TimeZone returns
//     it.
func ledgerOps() map[string]func(*sdk.Call, json.RawMessage) (any, error) {
	return map[string]func(*sdk.Call, json.RawMessage) (any, error){
		"account-figures": func(c *sdk.Call, body json.RawMessage) (any, error) { return accountFigures(c, body) },
		"batch":           func(c *sdk.Call, body json.RawMessage) (any, error) { return commit(c, body) },
		"held":            func(c *sdk.Call, _ json.RawMessage) (any, error) { return c.HeldInstruments() },
		"paid-in-and-withdrawn": func(c *sdk.Call, body json.RawMessage) (any, error) {
			return paidInAndWithdrawn(c, body)
		},
		"positions": func(c *sdk.Call, body json.RawMessage) (any, error) {
			var date string
			if err := json.Unmarshal(body, &date); err != nil {
				return nil, err
			}
			return c.Positions(date)
		},
		"time-zone": func(c *sdk.Call, _ json.RawMessage) (any, error) {
			loc, err := c.TimeZone()
			if err != nil || loc == nil {
				return "", err
			}
			return loc.String(), nil
		},
	}
}

// transactionsRoute registers the route transactions.
func transactionsRoute(p *sdk.Plugin) {
	p.Route("transactions", func(c *sdk.Call, body json.RawMessage) (any, error) {
		var f sdk.TransactionFilter
		if err := json.Unmarshal(body, &f); err != nil {
			return nil, err
		}
		return c.OwnTransactions(f)
	})
}

// commit builds the batch the JSON body {"operations": [...]} describes with the SDK, commits it, and returns the SDK's
// answer as a wire.BatchAnswer: a refusal is an answer, any other error an error.
func commit(c *sdk.Call, body json.RawMessage) (wire.BatchAnswer, error) {
	var req wire.BatchRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return wire.BatchAnswer{}, err
	}
	b := &sdk.Batch{}
	for _, op := range req.Operations {
		var t sdk.NewTransaction
		if op.Transaction != nil {
			t = *op.Transaction
		}
		switch op.Op {
		case "createTransaction":
			b.CreateTransaction(op.Key, t)
		case "updateTransaction":
			b.UpdateTransaction(op.Key, op.ID, t)
		case "deleteTransaction":
			b.DeleteTransaction(op.Key, op.ID)
		case "putDocument":
			b.PutDocument(op.Collection, op.DocumentKey, op.Document)
		case "deleteDocument":
			b.DeleteDocument(op.Collection, op.DocumentKey)
		default:
			return wire.BatchAnswer{}, fmt.Errorf("the SDK's Batch has no %q", op.Op)
		}
	}
	results, err := c.Commit(b)
	var refusal *sdk.Refusal
	if errors.As(err, &refusal) {
		return wire.BatchAnswer{Refused: refusal}, nil
	}
	return wire.BatchAnswer{Results: results}, err
}

// accountFigures calls Call.AccountFigures with the JSON body, a wire.AccountFiguresRequest, and returns the figures,
// or {"notFound": true} when the SDK's error wraps sdk.ErrNotFound; any other error is an error.
func accountFigures(c *sdk.Call, body json.RawMessage) (any, error) {
	var req wire.AccountFiguresRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	figures, err := c.AccountFigures(req.AccountID, req.Currency, req.Dates...)
	if errors.Is(err, sdk.ErrNotFound) {
		return map[string]bool{"notFound": true}, nil
	}
	return figures, err
}

// paidInAndWithdrawn calls Call.PaidInAndWithdrawn with the JSON body, a wire.PaidInAndWithdrawnRequest, and returns
// the rows, or {"notFound": true} when the SDK's error wraps sdk.ErrNotFound; any other error is an error.
func paidInAndWithdrawn(c *sdk.Call, body json.RawMessage) (any, error) {
	var req wire.PaidInAndWithdrawnRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	rows, err := c.PaidInAndWithdrawn(req.AccountID, req.Currency, req.From, req.To)
	if errors.Is(err, sdk.ErrNotFound) {
		return map[string]bool{"notFound": true}, nil
	}
	return rows, err
}
