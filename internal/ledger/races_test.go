package ledger_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// raceState is what a race case keeps between rounds.
type raceState struct {
	accounts []uuid.UUID
	rows     [][]api.Transaction
}

// TestWritesAtTheSameMomentCannotTogetherBreakAGuardOnSeed races one write of each kind against itself: each round,
// more writes than the guard allows all run at once, and exactly those the guard allows pass. Without the lock, each
// write's guard would miss the others' rows, not yet committed, and more would pass.
func TestWritesAtTheSameMomentCannotTogetherBreakAGuardOnSeed(t *testing.T) {
	t.Parallel()
	type test struct {
		name           string
		racers, passed int
		before         func(t *testing.T, d *db.DB, l *ledger.Ledger, round int, s *raceState)
		write          func(t *testing.T, l *ledger.Ledger, i int, s *raceState) error
		after          func(t *testing.T, d *db.DB, l *ledger.Ledger, round int, s *raceState)
	}
	tests := []test{
		{
			name: "a withdrawal", racers: 15, passed: 10,
			before: func(t *testing.T, _ *db.DB, l *ledger.Ledger, _ int, _ *raceState) {
				mustCreate(t, l, deposit(dbtest.AdamMain, nil, today, "100", "EUR"))
			},
			write: func(_ *testing.T, l *ledger.Ledger, _ int, _ *raceState) error {
				_, err := l.Create(ctx, dbtest.Adam, today, "", withdrawal(dbtest.AdamMain, nil, today, "10", "EUR"))
				return err
			},
			after: func(t *testing.T, _ *db.DB, l *ledger.Ledger, _ int, _ *raceState) {
				if got := cashLines(t, l, ledger.Scope{AccountID: &dbtest.AdamMain}); len(got) != 1 ||
					got[0] != cashLine(dbtest.AdamMain, "EUR", "0") {
					t.Errorf("cash = %v, want Main EUR 0", got)
				}
			},
		},
		{
			name: "a sale", racers: 15, passed: 10,
			before: func(t *testing.T, _ *db.DB, l *ledger.Ledger, _ int, _ *raceState) {
				mustCreate(t, l, buy(dbtest.AdamMain, nil, today, dbtest.VWCE, "10", "1", ledger.SettlementExternal))
			},
			write: func(_ *testing.T, l *ledger.Ledger, _ int, _ *raceState) error {
				_, err := l.Create(ctx, dbtest.Adam, today, "",
					sell(dbtest.AdamMain, nil, today, dbtest.VWCE, "1", "1", ledger.SettlementExternal))
				return err
			},
			after: func(t *testing.T, _ *db.DB, l *ledger.Ledger, _ int, _ *raceState) {
				_, err := l.Create(ctx, dbtest.Adam, today, "",
					sell(dbtest.AdamMain, nil, today, dbtest.VWCE, "1", "1", ledger.SettlementExternal))
				var short *ledger.Shortfall
				if !errors.As(err, &short) || short.Quantity == nil {
					t.Errorf("a sale after the race = %v, want the quantity guard's shortfall", err)
				}
			},
		},
		{
			name: "a cash transfer", racers: 15, passed: 10,
			before: func(t *testing.T, _ *db.DB, l *ledger.Ledger, _ int, _ *raceState) {
				mustCreate(t, l, deposit(dbtest.AdamMain, nil, today, "100", "EUR"))
			},
			write: func(_ *testing.T, l *ledger.Ledger, _ int, _ *raceState) error {
				_, err := l.Transfer(ctx, dbtest.Adam, today, "",
					cashTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamMain, &dbtest.AdamGrowth), today, "10", "EUR"))
				return err
			},
			after: func(t *testing.T, _ *db.DB, l *ledger.Ledger, round int, _ *raceState) {
				moved := fmt.Sprintf("%d", 100*(round+1))
				if got := cashLines(t, l, ledger.Scope{PortfolioID: &dbtest.AdamGrowth}); len(got) != 1 ||
					got[0] != cashLine(dbtest.AdamMain, "EUR", moved) {
					t.Errorf("Growth's cash = %v, want Main EUR %s", got, moved)
				}
				if got := cashLines(t, l, ledger.Scope{AccountID: &dbtest.AdamMain}); len(got) != 1 ||
					got[0] != cashLine(dbtest.AdamMain, "EUR", moved) {
					t.Errorf("Main's cash = %v, want EUR %s", got, moved)
				}
			},
		},
		{
			name: "a transfer of units", racers: 15, passed: 10,
			before: func(t *testing.T, _ *db.DB, l *ledger.Ledger, _ int, _ *raceState) {
				mustCreate(t, l, buy(dbtest.AdamMain, nil, today, dbtest.VWCE, "10", "1", ledger.SettlementExternal))
			},
			write: func(_ *testing.T, l *ledger.Ledger, _ int, _ *raceState) error {
				_, err := l.Transfer(ctx, dbtest.Adam, today, "",
					unitsTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamMain, &dbtest.AdamGrowth), today,
						dbtest.VWCE, "1", "1"))
				return err
			},
			after: func(t *testing.T, d *db.DB, _ *ledger.Ledger, round int, _ *raceState) {
				held, err := ledger.Held(ctx, d, dbtest.Adam)
				if err != nil {
					t.Fatal(err)
				}
				if want := decimal.NewFromInt(int64(10 * (round + 1))); !held[dbtest.VWCE].Equal(want) {
					t.Errorf("VWCE held = %s, want %s", held[dbtest.VWCE], want)
				}
			},
		},
		{
			name: "an edit and a create", racers: 20, passed: 14,
			before: func(t *testing.T, d *db.DB, l *ledger.Ledger, round int, s *raceState) {
				a := newAccount(t, d, dbtest.AdamErste, fmt.Sprintf("Edit%d", round), "EUR")
				s.accounts = append(s.accounts, a)
				mustCreate(t, l, deposit(a, nil, today, "100", "EUR"))
				var ws []api.Transaction
				for range 15 {
					ws = append(ws, mustCreate(t, l, withdrawal(a, nil, today, "1", "EUR")))
				}
				s.rows = append(s.rows, ws)
			},
			write: func(_ *testing.T, l *ledger.Ledger, i int, s *raceState) error {
				ws, a := s.rows[len(s.rows)-1], s.accounts[len(s.accounts)-1]
				if i < 15 {
					_, err := l.Update(ctx, dbtest.Adam, ws[i].ID, today, api.TransactionUpdate{Amount: money("7", "EUR")})
					return err
				}
				_, err := l.Create(ctx, dbtest.Adam, today, "", withdrawal(a, nil, today, "6", "EUR"))
				return err
			},
			after: func(t *testing.T, _ *db.DB, l *ledger.Ledger, round int, s *raceState) {
				a := s.accounts[len(s.accounts)-1]
				if got := cashLines(t, l, ledger.Scope{AccountID: &a}); len(got) != 1 ||
					got[0] != cashLine(a, "EUR", "1") {
					t.Errorf("round %d: the account's cash = %v, want EUR 1", round, got)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			s := &raceState{}
			// Every case runs 3 rounds; the scan accepts that a rare interleaving is less likely to be caught.
			for round := range 3 {
				tt.before(t, d, l, round, s)
				errs := make([]error, tt.racers)
				var wg sync.WaitGroup
				for i := range tt.racers {
					wg.Go(func() { errs[i] = tt.write(t, l, i, s) })
				}
				wg.Wait()
				passed := 0
				for _, err := range errs {
					if err == nil {
						passed++
						continue
					}
					var short *ledger.Shortfall
					if !errors.As(err, &short) {
						t.Fatalf("round %d: %v, want nil or a shortfall", round, err)
					}
				}
				if passed != tt.passed {
					t.Fatalf("round %d: %d writes passed, want %d", round, passed, tt.passed)
				}
				if tt.after != nil {
					tt.after(t, d, l, round, s)
				}
			}
		})
	}
}
