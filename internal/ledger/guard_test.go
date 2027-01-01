package ledger

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/dbtest"
)

// TestTheGuardsReadUsesAnIndex checks that shortest's read is driven from the groups: SQLite reads each group's rows
// through transactions_account, not every row of the owner.
func TestTheGuardsReadUsesAnIndex(t *testing.T) {
	d := dbtest.Open(t)
	groups, err := json.Marshal([]group{{AccountID: uuid.NewV7(), Key: "EUR"}})
	if err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(dbtest.Plan(t, d, shortestQuery("currency", "amount", cashRows),
		uuid.NewV7(), json.RawMessage(groups)), "\n")
	if !strings.Contains(plan, "USING INDEX") || !strings.Contains(plan, "transactions_account") {
		t.Fatalf("the plan does not use transactions_account:\n%s", plan)
	}
}

// TestADuplicateGroupIsSummedOnce checks that shortest lists each group once: the same group twice must not read its
// rows twice and double the sums.
func TestADuplicateGroupIsSummedOnce(t *testing.T) {
	ctx := context.Background()
	d := dbtest.Open(t)
	owner, _, account := dbtest.Owner(t, d)
	dbtest.Exec(t, d, `INSERT INTO transactions (id, owner_id, account_id, type, date, amount, currency, settlement, source)
		VALUES ($1, $2, $3, 'deposit', '2026-01-01', 100, 'EUR', 'cash', 'user')`, uuid.NewV7(), owner, account)
	dbtest.Exec(t, d, `INSERT INTO transactions (id, owner_id, account_id, type, date, amount, currency, settlement, source)
		VALUES ($1, $2, $3, 'withdrawal', '2026-01-02', 150, 'EUR', 'cash', 'user')`, uuid.NewV7(), owner, account)

	groups := []group{
		{AccountID: account, Key: "EUR"},
		{AccountID: account, Key: "EUR"},
	}
	tx, err := d.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	s, err := shortest(ctx, tx, owner, groups, "2026-01-01", cashGuard)
	if err != nil {
		t.Fatal(err)
	}
	if s == nil {
		t.Fatal("no shortfall")
	}
	if want := decimal.NewFromInt(50); !s.Amount.Amount.Equal(want) {
		t.Errorf("short %s, want %s", s.Amount.Amount, want)
	}
}
