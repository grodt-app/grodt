package ledger_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// rich is a ledger worth deleting a portfolio from: A is the account and P the portfolio deleted, Q its target; B is
// another account. Its transfers are named by the place their rows move between.
type rich struct {
	a, b, p, q                                         uuid.UUID
	pToB, pToQ, noneToP, pToNone, pToQUnits, pToBUnits api.Transfer
}

// richLedger writes rich's rows in Adam's ledger.
func richLedger(t *testing.T, l *ledger.Ledger) rich {
	t.Helper()
	r := rich{a: dbtest.AdamMain, b: dbtest.AdamDollars, p: dbtest.AdamGrowth, q: dbtest.AdamIncome}
	a, b, p, q := r.a, r.b, r.p, r.q
	for _, req := range []api.TransactionCreate{
		deposit(a, &p, "2026-01-02", "1000", "EUR"),
		deposit(a, &q, "2026-01-02", "500", "EUR"),
		deposit(a, nil, "2026-01-02", "300", "EUR"),
		deposit(b, &p, "2026-01-02", "10", "EUR"),
		deposit(b, nil, "2026-01-02", "200", "EUR"),
		buy(a, &p, "2026-01-03", dbtest.VWCE, "10", "20", ledger.SettlementCash),
		buy(b, &p, "2026-01-03", dbtest.VWCE, "5", "10", ledger.SettlementExternal),
		sell(a, &p, "2026-01-05", dbtest.VWCE, "3", "25", ledger.SettlementCash),
	} {
		mustCreate(t, l, req)
	}
	r.pToB = mustTransfer(t, l, cashTransfer(place(a, &p), place(b, nil), "2026-01-04", "100", "EUR"))
	r.pToQ = mustTransfer(t, l, cashTransfer(place(a, &p), place(a, &q), "2026-01-04", "50", "EUR"))
	r.noneToP = mustTransfer(t, l, cashTransfer(place(a, nil), place(a, &p), "2026-01-07", "40", "EUR"))
	r.pToNone = mustTransfer(t, l, cashTransfer(place(a, &p), place(a, nil), "2026-01-07", "20", "EUR"))
	r.pToQUnits = mustTransfer(t, l, unitsTransfer(place(a, &p), place(a, &q), "2026-01-06", dbtest.VWCE, "2", "20"))
	r.pToBUnits = mustTransfer(t, l, unitsTransfer(place(a, &p), place(b, nil), "2026-01-06", dbtest.VWCE, "1", "20"))
	return r
}

// pairRows is both rows of each of the transfers.
func pairRows(pairs ...api.Transfer) []api.Transaction {
	var rows []api.Transaction
	for _, p := range pairs {
		rows = append(rows, p.Out, p.In)
	}
	return rows
}

// TestDeletingAPortfolioMovesKeepsOrDeletesItsRows checks each way of deleting a portfolio: its rows move to
// the target or to no portfolio, or go; the pairs between it and its target are removed rather than moved onto one
// place; and the other rows stay as they were.
func TestDeletingAPortfolioMovesKeepsOrDeletesItsRows(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		move   bool
		to     func(r rich) *uuid.UUID
		target func(r rich) *uuid.UUID
		gone   func(r rich) []api.Transaction
	}{
		{
			name: "move", move: true,
			to:     func(r rich) *uuid.UUID { return &r.q },
			target: func(r rich) *uuid.UUID { return &r.q },
			// The pairs that would end in one place are removed; every other row of P moves.
			gone: func(r rich) []api.Transaction { return pairRows(r.pToQ, r.pToQUnits) },
		},
		{
			name: "keep", move: true,
			to:     func(rich) *uuid.UUID { return nil },
			target: func(rich) *uuid.UUID { return nil },
			// The pairs between P and no portfolio are removed; every other row of P moves to none.
			gone: func(r rich) []api.Transaction { return pairRows(r.noneToP, r.pToNone) },
		},
		{
			name: "delete", move: false,
			gone: func(r rich) []api.Transaction {
				return pairRows(r.pToQ, r.pToQUnits)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			r := richLedger(t, l)
			before := allRows(t, l)
			was := rowsByID(before)
			cashBefore := cashLines(t, l, ledger.Scope{})

			var gone []api.Transaction
			switch tt.name {
			case "delete":
				// Every row naming P goes, whichever its transfer's other half.
				for _, row := range before {
					if row.PortfolioID != nil && *row.PortfolioID == r.p {
						gone = append(gone, row)
					}
				}
			default:
				gone = tt.gone(r)
			}
			var to *uuid.UUID
			if tt.to != nil {
				to = tt.to(r)
			}
			if err := l.DeletePortfolio(ctx, dbtest.Adam, r.p, tt.move, to); err != nil {
				t.Fatal(err)
			}
			after := allRows(t, l)
			now := rowsByID(after)
			for _, row := range after {
				if row.PortfolioID != nil && *row.PortfolioID == r.p {
					t.Errorf("row %+v still names the deleted portfolio", row)
				}
			}

			switch tt.name {
			case "delete":
				for _, row := range gone {
					if _, ok := now[row.ID]; ok {
						t.Errorf("row %+v is still there after the delete", row)
					}
				}
				for _, row := range before {
					if row.PortfolioID != nil && *row.PortfolioID == r.p {
						continue
					}
					got, ok := now[row.ID]
					if !ok {
						t.Errorf("row %+v is gone, want it kept", row)
						continue
					}
					if row.Counterpart != nil && isIn(was[row.Counterpart.ID], r.p) {
						if got.TransferID == nil || got.Counterpart != nil {
							t.Errorf("row %+v after the delete, want it kept with its transfer id and no counterpart", got)
						}
						continue
					}
					if !reflect.DeepEqual(got, row) {
						t.Errorf("row after the delete = %+v, want %+v", got, row)
					}
				}
			default:
				goneIDs := map[uuid.UUID]bool{}
				for _, row := range gone {
					goneIDs[row.ID] = true
				}
				for _, row := range before {
					got, ok := now[row.ID]
					if goneIDs[row.ID] {
						if ok {
							t.Errorf("row %+v is still there after the %s", row, tt.name)
						}
						continue
					}
					if !ok {
						t.Errorf("row %+v is gone, want it kept", row)
						continue
					}
					if row.PortfolioID != nil && *row.PortfolioID == r.p {
						if !sameUUID(got.PortfolioID, tt.target(r)) {
							t.Errorf("row %+v after the %s, want it in %v", got, tt.name, tt.target(r))
						}
						continue
					}
					// The other row of a transfer may have moved; the row itself is as it was.
					want := row
					if row.Counterpart != nil {
						other := now[row.Counterpart.ID]
						counterpart := *row.Counterpart
						counterpart.AccountID, counterpart.PortfolioID = other.AccountID, other.PortfolioID
						want.Counterpart = &counterpart
					}
					if !reflect.DeepEqual(got, want) {
						t.Errorf("row after the %s = %+v, want %+v", tt.name, got, want)
					}
				}
				// Moving labels no cash: the accounts hold what they did.
				if cash := cashLines(t, l, ledger.Scope{}); !reflect.DeepEqual(cash, cashBefore) {
					t.Errorf("cash after the %s = %v, want %v", tt.name, cash, cashBefore)
				}
			}
			if want := len(before) - len(gone); len(after) != want {
				t.Errorf("%d rows after the %s, want %d", len(after), tt.name, want)
			}
		})
	}
}

// TestDeletingAnAccountDeletesItsRowsAndLeavesTheOtherHalves checks that deleting an account deletes every row
// in it, and keeps the other rows of its transfers where they are, with their transfer id and no counterpart.
func TestDeletingAnAccountDeletesItsRowsAndLeavesTheOtherHalves(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	a, b := dbtest.AdamMain, dbtest.AdamDollars
	mustCreate(t, l, deposit(a, nil, "2026-01-02", "100", "EUR"))
	mustCreate(t, l, deposit(b, nil, "2026-01-02", "100", "EUR"))
	mustCreate(t, l, deposit(b, &dbtest.AdamGrowth, "2026-01-02", "50", "EUR"))
	mustCreate(t, l, buy(b, nil, "2026-01-03", dbtest.VWCE, "10", "1", ledger.SettlementExternal))
	cash := mustTransfer(t, l, cashTransfer(place(a, nil), place(b, nil), "2026-01-05", "40", "EUR"))
	units := mustTransfer(t, l, unitsTransfer(place(b, nil), place(a, nil), "2026-01-06", dbtest.VWCE, "2", "1"))
	before := allRows(t, l)
	cashB := cashLines(t, l, ledger.Scope{AccountID: &b})

	if err := l.DeleteAccount(ctx, dbtest.Adam, a); err != nil {
		t.Fatal(err)
	}
	if err := l.DeleteAccount(ctx, dbtest.Adam, a); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("a second delete = %v, want ErrNotFound", err)
	}
	after := allRows(t, l)
	now := rowsByID(after)
	for _, row := range after {
		if row.AccountID != b {
			t.Errorf("row %+v is not B's", row)
		}
	}
	for _, row := range before {
		if row.AccountID == a {
			if _, ok := now[row.ID]; ok {
				t.Errorf("row %+v of the deleted account is still there", row)
			}
		}
	}
	// The other halves stay, each still a transfer's row, without the other.
	for _, row := range []api.Transaction{cash.In, units.Out} {
		got, ok := now[row.ID]
		if !ok {
			t.Fatalf("row %+v is gone, want it kept", row)
		}
		if got.TransferID == nil || got.Counterpart != nil {
			t.Errorf("row %+v, want it kept with its transfer id and no counterpart", got)
		}
		if got.AccountID != b {
			t.Errorf("row %+v, want it still in B", got)
		}
	}
	if got := cashLines(t, l, ledger.Scope{AccountID: &b}); !reflect.DeepEqual(got, cashB) {
		t.Errorf("B's cash after the delete = %v, want %v", got, cashB)
	}

	// Each orphan is edited and deleted alone: no other row changes.
	editAndDeleteAlone(t, l, cash.In)
	editAndDeleteAlone(t, l, units.Out)
}

// editAndDeleteAlone edits the orphan row's date to an earlier day and deletes it, checking that it keeps its transfer
// id and no counterpart, that no other row changes, and that it alone goes.
func editAndDeleteAlone(t *testing.T, l *ledger.Ledger, row api.Transaction) {
	t.Helper()
	before := allRows(t, l)
	edited, err := l.Update(ctx, dbtest.Adam, row.ID, today, api.TransactionUpdate{Date: ptr("2026-01-04")})
	if err != nil {
		t.Fatal(err)
	}
	if edited.Date != "2026-01-04" || edited.TransferID == nil || edited.Counterpart != nil {
		t.Errorf("editing the orphan gave %+v, want its earlier date alone", edited)
	}
	was, now := rowsByID(before), rowsByID(allRows(t, l))
	for id, old := range was {
		if id == row.ID {
			continue
		}
		if !reflect.DeepEqual(now[id], old) {
			t.Errorf("editing the orphan changed row %+v to %+v", old, now[id])
		}
	}

	if err := l.Delete(ctx, dbtest.Adam, row.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Get(ctx, dbtest.Adam, row.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Get(%s) after the delete = %v, want ErrNotFound", row.ID, err)
	}
	now = rowsByID(allRows(t, l))
	for id, old := range was {
		if id == row.ID {
			continue
		}
		if !reflect.DeepEqual(now[id], old) {
			t.Errorf("deleting the orphan changed row %+v to %+v", old, now[id])
		}
	}
}

// TestADeleteThatFailsAtItsLastStepLeavesTheRows makes the database refuse to delete an account or a portfolio after
// the ledger has deleted or relabelled its transactions, and checks that the delete changes nothing.
func TestADeleteThatFailsAtItsLastStepLeavesTheRows(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		remove func(t *testing.T, l *ledger.Ledger, r rich) error
	}{
		{"a portfolio moved", func(t *testing.T, l *ledger.Ledger, r rich) error {
			return l.DeletePortfolio(ctx, dbtest.Adam, r.p, true, &r.q)
		}},
		{"a portfolio kept", func(t *testing.T, l *ledger.Ledger, r rich) error {
			return l.DeletePortfolio(ctx, dbtest.Adam, r.p, true, nil)
		}},
		{"a portfolio deleted", func(t *testing.T, l *ledger.Ledger, r rich) error {
			return l.DeletePortfolio(ctx, dbtest.Adam, r.p, false, nil)
		}},
		{"an account", func(t *testing.T, l *ledger.Ledger, r rich) error {
			return l.DeleteAccount(ctx, dbtest.Adam, r.a)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			r := richLedger(t, l)
			refuseDeletes(t, d)
			before := snapshot(t, l)
			err := tt.remove(t, l, r)
			if err == nil {
				t.Errorf("the delete = nil, want the database's refusal")
			}
			if after := snapshot(t, l); after != before {
				t.Errorf("a failed delete changed something:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

// TestDeletesAtTheSameMomentLeaveNoDanglingRow races a portfolio's and an account's deletes with
// a transfer, and checks that no row is left naming an account or a portfolio that is gone.
func TestDeletesAtTheSameMomentLeaveNoDanglingRow(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	bank := dbtest.AdamErste
	for round := range 3 {
		suffix := string(rune('a' + round))
		a := newAccount(t, d, bank, "A"+suffix, "EUR")
		b := newAccount(t, d, bank, "B"+suffix, "EUR")
		one, two := newPortfolio(t, d, "One"+suffix, "EUR"), newPortfolio(t, d, "Two"+suffix, "EUR")
		mustCreate(t, l, deposit(a, &one, today, "10", "EUR"))
		mustCreate(t, l, deposit(b, &two, today, "20", "EUR"))
		mustCreate(t, l, deposit(b, nil, today, "30", "EUR"))

		// Each portfolio moves its rows to the other, while A is deleted and B sends A cash.
		errs := make([]error, 4)
		var wg sync.WaitGroup
		wg.Go(func() { errs[0] = l.DeletePortfolio(ctx, dbtest.Adam, one, true, &two) })
		wg.Go(func() { errs[1] = l.DeletePortfolio(ctx, dbtest.Adam, two, true, &one) })
		wg.Go(func() { errs[2] = l.DeleteAccount(ctx, dbtest.Adam, a) })
		wg.Go(func() {
			_, errs[3] = l.Transfer(ctx, dbtest.Adam, today, "",
				cashTransfer(place(b, nil), place(a, nil), today, "5", "EUR"))
		})
		wg.Wait()

		done := 0
		for _, err := range errs[:2] {
			if err == nil {
				done++
			}
		}
		if done != 1 {
			t.Errorf("round %d: %v, want one portfolio delete done and one refused", round, errs[:2])
		}
		if errs[2] != nil {
			t.Errorf("round %d: the account delete = %v, want nil", round, errs[2])
		}
		if errs[3] != nil && !errors.Is(errs[3], ledger.ErrNoSuchAccount) {
			t.Errorf("round %d: the transfer = %v, want nil or ErrNoSuchAccount", round, errs[3])
		}
	}
	exists := map[uuid.UUID]bool{}
	for _, table := range []string{"accounts", "portfolios"} {
		for _, id := range dbtest.Strings(t, d, "SELECT id FROM "+table+" WHERE owner_id = $1", dbtest.Adam) {
			parsed, err := uuid.Parse(id)
			if err != nil {
				t.Fatal(err)
			}
			exists[parsed] = true
		}
	}
	for _, row := range allRows(t, l) {
		if !exists[row.AccountID] || row.PortfolioID != nil && !exists[*row.PortfolioID] {
			t.Errorf("row %+v names a deleted account or portfolio", row)
		}
	}
}

// isIn says whether row names portfolio id.
func isIn(row api.Transaction, id uuid.UUID) bool {
	return row.PortfolioID != nil && *row.PortfolioID == id
}

// rowsByID is rows by id.
func rowsByID(rows []api.Transaction) map[uuid.UUID]api.Transaction {
	m := map[uuid.UUID]api.Transaction{}
	for _, row := range rows {
		m[row.ID] = row
	}
	return m
}

// refuseDeletes makes the database refuse to delete an account or a portfolio, so that a delete fails at its last step.
func refuseDeletes(t *testing.T, d *db.DB) {
	t.Helper()
	dbtest.Exec(t, d, `CREATE TRIGGER refuse_portfolios BEFORE DELETE ON portfolios BEGIN SELECT RAISE(ABORT, 'refused by the test'); END`)
	dbtest.Exec(t, d, `CREATE TRIGGER refuse_accounts BEFORE DELETE ON accounts BEGIN SELECT RAISE(ABORT, 'refused by the test'); END`)
}

// snapshot is what a failed delete must leave as it was: every row, and the cash, encoded so that a pointer is
// compared by the value it names.
func snapshot(t *testing.T, l *ledger.Ledger) string {
	t.Helper()
	rows, err := json.Marshal(allRows(t, l))
	if err != nil {
		t.Fatal(err)
	}
	cash, err := json.Marshal(cashLines(t, l, ledger.Scope{}))
	if err != nil {
		t.Fatal(err)
	}
	return string(rows) + "\n" + string(cash)
}
