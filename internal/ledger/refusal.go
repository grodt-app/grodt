package ledger

import (
	"errors"
	"strconv"
)

// Refusal is a ledger error as the API and a plugin's batch tell it: its code, the message a person reads, and the
// request fields it says are wrong, keyed by their path (nil when none is).
type Refusal struct {
	Code    string
	Message string
	Fields  map[string]string
}

// RefusalOf is err, an error of this package, as its refusal; false for nil and for any other error. The codes are the
// ledger's own words: invalid, insufficient_cash, insufficient_quantity, not_found, no_such_account,
// no_such_portfolio, no_such_instrument, key_taken, other_source, user_modified, split_that_day and split_needed.
func RefusalOf(err error) (Refusal, bool) {
	var invalid Invalid
	var short *Shortfall
	var item *ItemError
	switch {
	case err == nil:
		return Refusal{}, false
	case errors.As(err, &item):
		r, ok := RefusalOf(item.Err)
		if !ok {
			return Refusal{}, false
		}
		prefix := "items." + strconv.Itoa(item.Index) + "." + item.Path + "."
		fields := map[string]string{}
		for key, text := range r.Fields {
			fields[prefix+key] = text
		}
		if len(fields) == 0 {
			fields["items."+strconv.Itoa(item.Index)] = r.Message
		}
		return Refusal{Code: r.Code, Message: r.Message, Fields: fields}, true
	case errors.Is(err, ErrNotFound):
		return Refusal{Code: "not_found", Message: "There is nothing at this address."}, true
	case errors.As(err, &invalid):
		return Refusal{Code: "invalid", Message: "Some fields are not valid.", Fields: invalid}, true
	case errors.As(err, &short):
		code := "insufficient_cash"
		if short.Quantity != nil {
			code = "insufficient_quantity"
		}
		return Refusal{Code: code, Message: short.Error()}, true
	case errors.Is(err, ErrNoSuchAccount):
		const message = "There is no such account."
		return Refusal{Code: "no_such_account", Message: message, Fields: map[string]string{"accountId": message}}, true
	case errors.Is(err, ErrNoSuchPortfolio):
		const message = "There is no such portfolio."
		return Refusal{Code: "no_such_portfolio", Message: message, Fields: map[string]string{"portfolioId": message}}, true
	case errors.Is(err, ErrNoSuchInstrument):
		const message = "There is no such instrument."
		return Refusal{Code: "no_such_instrument", Message: message, Fields: map[string]string{"instrumentId": message}}, true
	case errors.Is(err, ErrKeyTaken):
		return Refusal{Code: "key_taken", Message: "This Idempotency-Key was used for another request."}, true
	case errors.Is(err, ErrOtherSource):
		return Refusal{Code: "other_source", Message: "The transaction was not written by this plugin, which changes only its own."}, true
	case errors.Is(err, ErrUserModified):
		return Refusal{Code: "user_modified", Message: "The owner edited the transaction, so the plugin leaves it as it is."}, true
	case errors.Is(err, ErrSplitThatDay):
		return Refusal{Code: "split_that_day", Message: "There is already a split on this day."}, true
	case errors.Is(err, ErrSplitNeeded):
		return Refusal{Code: "split_needed", Message: "Transactions recorded after this split depend on it, so it stays as it is."}, true
	}
	return Refusal{}, false
}
