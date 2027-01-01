package ledger

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
)

// counterpartRow is a fake row for scan: the columns scan reads hold placeholder values, the counterpart column the
// text r.counterpart, and NULL for none when it is "".
type counterpartRow struct{ counterpart string }

func (r counterpartRow) Scan(dest ...any) error {
	for _, d := range dest {
		switch d := d.(type) {
		case *uuid.UUID:
			*d = uuid.MustParse("019a0000-0000-7000-8000-000000000001")
		case **uuid.UUID:
			*d = nil
		case *string:
			*d = "1"
		case **string:
			*d = nil
		case *decimal.Decimal:
			*d = decimal.NewFromInt(1)
		case **decimal.Decimal:
			*d = nil
		case *json.RawMessage:
			if r.counterpart == "" {
				*d = nil
			} else {
				*d = json.RawMessage(r.counterpart)
			}
		case *time.Time:
			*d = time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
		default:
			return fmt.Errorf("counterpartRow cannot fill %T", d)
		}
	}
	return nil
}

// TestCounterpartIsReadFromJSON checks that scan turns the counterpart column, JSON text, into the other row of the
// transfer, and leaves it nil when the column is NULL.
func TestCounterpartIsReadFromJSON(t *testing.T) {
	const (
		id      = "019a0000-0000-7000-8000-0000000000aa"
		account = "019a0000-0000-7000-8000-0000000000bb"
	)

	t.Run("json", func(t *testing.T) {
		got, err := scan(counterpartRow{counterpart: `{"id":"` + id + `","accountId":"` + account + `","portfolioId":null}`})
		if err != nil {
			t.Fatal(err)
		}
		if got.Counterpart == nil {
			t.Fatal("no counterpart")
		}
		if got.Counterpart.ID.String() != id || got.Counterpart.AccountID.String() != account ||
			got.Counterpart.PortfolioID != nil {
			t.Errorf("counterpart %+v, want id %s, account %s and no portfolio", *got.Counterpart, id, account)
		}
	})

	t.Run("with an amount", func(t *testing.T) {
		got, err := scan(counterpartRow{counterpart: `{"id":"` + id + `","accountId":"` + account + `","portfolioId":null,` +
			`"amount":{"amount":"100000","currency":"HUF"}}`})
		if err != nil {
			t.Fatal(err)
		}
		if got.Counterpart == nil {
			t.Fatal("no counterpart")
		}
		if got.Counterpart.Amount.Currency != "HUF" ||
			!got.Counterpart.Amount.Amount.Equal(decimal.RequireFromString("100000")) {
			t.Errorf("counterpart amount %+v, want 100000 HUF", got.Counterpart.Amount)
		}
	})

	t.Run("null", func(t *testing.T) {
		got, err := scan(counterpartRow{})
		if err != nil {
			t.Fatal(err)
		}
		if got.Counterpart != nil {
			t.Errorf("counterpart %+v, want none", *got.Counterpart)
		}
	})
}
