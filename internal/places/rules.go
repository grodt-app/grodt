package places

import (
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
)

const (
	// ChoiceRule is the rule of what becomes of a portfolio's transactions when it is deleted, as told to a client whose
	// choice breaks it.
	ChoiceRule = "Choose what becomes of the transactions: move them to another portfolio, keep them with no " +
		"portfolio, or delete them."
	moveOnlyRule  = "Only a move names a portfolio."
	moveWhereRule = "Choose the portfolio to move the transactions to."
	moveRule      = "Choose another of your portfolios."
)

// CheckOrder parses the ids of a portfolio order: the ids of the owner's portfolios, each once. It returns the parsed
// ids and the message for each field that breaks the rule, empty when it is valid.
func CheckOrder(raw []string) ([]uuid.UUID, map[string]string) {
	return checkOrder(raw, OrderRule)
}

// checkOrder parses an order's ids, each once, and reports rule for the field when one is malformed or repeated.
func checkOrder(raw []string, rule string) ([]uuid.UUID, map[string]string) {
	ids := make([]uuid.UUID, len(raw))
	seen := make(map[uuid.UUID]bool, len(raw))
	for i, s := range raw {
		id, err := uuid.Parse(s)
		if err != nil || seen[id] {
			return nil, map[string]string{"ids": rule}
		}
		ids[i], seen[id] = id, true
	}
	return ids, nil
}

// CheckDeletePortfolio checks what becomes of a portfolio's transactions when the portfolio id is deleted: they move to
// the portfolio req.MoveTo, another of the owner's, they are kept with none, or they are deleted. It returns the
// portfolio they move to, nil otherwise, and the message for each field of req that breaks the rule, empty when it is
// valid.
func CheckDeletePortfolio(req api.PortfolioDelete, id uuid.UUID) (*uuid.UUID, map[string]string) {
	var to *uuid.UUID
	fields := map[string]string{}
	switch {
	case req.Transactions == nil || *req.Transactions != "move" && *req.Transactions != "keep" && *req.Transactions != "delete":
		fields["transactions"] = ChoiceRule
	case *req.Transactions != "move" && req.MoveTo != nil:
		fields["moveTo"] = moveOnlyRule
	case *req.Transactions == "move" && req.MoveTo == nil:
		fields["moveTo"] = moveWhereRule
	case *req.Transactions == "move":
		moved, err := uuid.Parse(*req.MoveTo)
		if err != nil || moved == id {
			fields["moveTo"] = moveRule
		}
		to = &moved
	}
	return to, fields
}
