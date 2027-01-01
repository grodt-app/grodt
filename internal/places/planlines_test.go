package places

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// planLineRequest is a valid request for a new plan line in portfolio (or none), for amount in currency, every period.
func planLineRequest(portfolio *uuid.UUID, amount, currency, period string) api.PlanLineCreate {
	req := api.PlanLineCreate{
		Amount: &api.Money{Amount: decimal.RequireFromString(amount), Currency: currency},
	}
	if portfolio != nil {
		req.PortfolioID = new(portfolio.String())
	}
	if period != "" {
		req.Period = new(period)
	}
	return req
}

// addPlanLine creates a valid plan line for owner in portfolio (or none), and fails the test on its error.
func addPlanLine(t *testing.T, d *db.DB, owner uuid.UUID, portfolio *uuid.UUID, amount string) api.PlanLine {
	t.Helper()
	line, err := CreatePlanLine(context.Background(), d, owner, planLineRequest(portfolio, amount, "EUR", ""))
	if err != nil {
		t.Fatal(err)
	}
	return line
}

func TestPlanLineStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		about string
		call  func(t *testing.T, d *db.DB)
	}{
		{"create", func(t *testing.T, d *db.DB) {
			req := planLineRequest(&dbtest.AdamGrowth, "144.50", "EUR", "monthly")
			line, err := CreatePlanLine(ctx, d, dbtest.Adam, req)
			if err != nil {
				t.Fatal(err)
			}
			if line.ID == (uuid.UUID{}) || line.PortfolioID == nil ||
				*line.PortfolioID != dbtest.AdamGrowth ||
				!line.Amount.Amount.Equal(decimal.RequireFromString("144.50")) || line.Amount.Currency != "EUR" ||
				line.Period != "monthly" || line.CreatedAt.IsZero() || !line.UpdatedAt.Equal(line.CreatedAt) {
				t.Errorf("created %+v, want Growth, 144.50 EUR, monthly, updatedAt = createdAt", line)
			}
			stored := dbtest.Strings(t, d, "SELECT amount FROM plan_lines WHERE id = $1", line.ID)
			if got, err := decimal.NewFromString(stored[0]); err != nil || !got.Equal(decimal.RequireFromString("144.50")) {
				t.Errorf("the stored amount = %q, want 144.50", stored[0])
			}
		}},
		{"list of none", func(t *testing.T, d *db.DB) {
			items, err := PlanLines(ctx, d, dbtest.Eve)
			if err != nil {
				t.Fatal(err)
			}
			if items == nil || len(items) != 0 {
				t.Errorf("the plan lines = %#v, want a non-nil empty list", items)
			}
		}},
		{"list", func(t *testing.T, d *db.DB) {
			line := addPlanLine(t, d, dbtest.Adam, &dbtest.AdamGrowth, "100")
			items, err := PlanLines(ctx, d, dbtest.Adam)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 1 || items[0].ID != line.ID || !items[0].Amount.Amount.Equal(line.Amount.Amount) ||
				items[0].Amount.Currency != line.Amount.Currency {
				t.Errorf("the plan lines = %+v, want only %+v", items, line)
			}
		}},
		{"a second is last", func(t *testing.T, d *db.DB) {
			first := addPlanLine(t, d, dbtest.Adam, &dbtest.AdamGrowth, "100")
			second := addPlanLine(t, d, dbtest.Adam, nil, "200")
			items, err := PlanLines(ctx, d, dbtest.Adam)
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 2 || items[0].ID != first.ID || items[1].ID != second.ID {
				t.Errorf("the plan lines = %+v, want first then second", items)
			}
			if positions := dbtest.Strings(t, d, "SELECT position FROM plan_lines WHERE id = $1", second.ID); positions[0] != "2" {
				t.Errorf("the second line's position = %q, want 2", positions[0])
			}
		}},
		{"edit amount and period", func(t *testing.T, d *db.DB) {
			line := addPlanLine(t, d, dbtest.Adam, &dbtest.AdamGrowth, "100")
			amount := &api.Money{Amount: decimal.RequireFromString("200.25"), Currency: "USD"}
			changed, err := UpdatePlanLine(ctx, d, dbtest.Adam, line.ID,
				api.PlanLineUpdate{Amount: amount, Period: new("every3Months")}, now)
			if err != nil {
				t.Fatal(err)
			}
			if !changed.Amount.Amount.Equal(amount.Amount) || changed.Amount.Currency != "USD" ||
				changed.Period != "every3Months" || changed.PortfolioID == nil ||
				*changed.PortfolioID != dbtest.AdamGrowth || !changed.UpdatedAt.Equal(now) {
				t.Errorf("changed %+v, want 200.25 USD, every3Months, still Growth, updatedAt %v", changed, now)
			}
		}},
		{"remove the portfolio", func(t *testing.T, d *db.DB) {
			req := planLineRequest(&dbtest.AdamGrowth, "100", "EUR", "")
			line, err := CreatePlanLine(ctx, d, dbtest.Adam, req)
			if err != nil {
				t.Fatal(err)
			}
			changed, err := UpdatePlanLine(ctx, d, dbtest.Adam, line.ID,
				api.PlanLineUpdate{PortfolioID: api.Optional[string]{Set: true}}, now)
			if err != nil {
				t.Fatal(err)
			}
			if changed.PortfolioID != nil ||
				!changed.Amount.Amount.Equal(line.Amount.Amount) || changed.Amount.Currency != line.Amount.Currency ||
				changed.Period != line.Period || !changed.UpdatedAt.Equal(now) {
				t.Errorf("changed %+v, want no portfolio, the same fields, updatedAt %v", changed, now)
			}
		}},
		{"delete", func(t *testing.T, d *db.DB) {
			line := addPlanLine(t, d, dbtest.Adam, &dbtest.AdamGrowth, "100")
			deleted, err := DeletePlanLine(ctx, d, dbtest.Adam, line.ID)
			if err != nil || !deleted {
				t.Fatalf("DeletePlanLine = %v, %v; want true, nil", deleted, err)
			}
			deleted, err = DeletePlanLine(ctx, d, dbtest.Adam, line.ID)
			if err != nil || deleted {
				t.Fatalf("DeletePlanLine again = %v, %v; want false, nil", deleted, err)
			}
		}},
		{"another user's line", func(t *testing.T, d *db.DB) {
			line := addPlanLine(t, d, dbtest.Adam, &dbtest.AdamGrowth, "100")
			_, err := UpdatePlanLine(ctx, d, dbtest.Eve, line.ID,
				api.PlanLineUpdate{Period: new("weekly")}, now)
			wantError(t, err, ErrNotFound)
			deleted, err := DeletePlanLine(ctx, d, dbtest.Eve, line.ID)
			if err != nil || deleted {
				t.Fatalf("DeletePlanLine of another user's line = %v, %v; want false, nil", deleted, err)
			}
		}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			c.call(t, dbtest.Seed(t))
		})
	}
}

func TestAPlanLineIsChecked(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	unknown := uuid.MustParse("00000000-0000-7000-8000-000000000099")
	valid := func() api.PlanLineCreate {
		return planLineRequest(&dbtest.AdamGrowth, "100", "EUR", "")
	}
	for _, c := range []struct {
		about string
		req   func(t *testing.T, d *db.DB) api.PlanLineCreate
		valid bool
		want  map[string]string
	}{
		{"a valid line", func(t *testing.T, d *db.DB) api.PlanLineCreate { return valid() }, true, nil},
		{"a portfolio not an id", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.PortfolioID = new("not-an-id")
			return req
		}, false, map[string]string{"portfolioId": "There is no such portfolio."}},
		{"an unknown portfolio", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.PortfolioID = new(unknown.String())
			return req
		}, false, map[string]string{"portfolioId": "There is no such portfolio."}},
		{"another user's portfolio", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.PortfolioID = new(dbtest.EveSavings.String())
			return req
		}, false, map[string]string{"portfolioId": "There is no such portfolio."}},
		{"a yearly period", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.Period = new("yearly")
			return req
		}, true, nil},
		{"a period not on the list", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.Period = new("fortnightly")
			return req
		}, false, map[string]string{"period": "Choose how often."}},
		{"an amount missing", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.Amount = nil
			return req
		}, false, map[string]string{"amount.amount": "Must be greater than zero."}},
		{"an amount of zero", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.Amount.Amount = decimal.Zero
			return req
		}, false, map[string]string{"amount.amount": "Must be greater than zero."}},
		{"a negative amount", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.Amount.Amount = decimal.RequireFromString("-1")
			return req
		}, false, map[string]string{"amount.amount": "Must be greater than zero."}},
		{"a currency not on the list", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.Amount.Currency = "XYZ"
			return req
		}, false, map[string]string{"amount.currency": api.CurrencyRule}},
		{"two bad fields at once", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.PortfolioID = new("not-an-id")
			req.Amount.Amount = decimal.Zero
			return req
		}, false, map[string]string{"portfolioId": "There is no such portfolio.", "amount.amount": "Must be greater than zero."}},
		{"a negative amount in an unknown currency", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.Amount.Amount = decimal.RequireFromString("-1")
			req.Amount.Currency = "XYZ"
			return req
		}, false, map[string]string{"amount.amount": "Must be greater than zero.", "amount.currency": api.CurrencyRule}},
		{"an amount in another currency", func(t *testing.T, d *db.DB) api.PlanLineCreate {
			req := valid()
			req.Amount.Currency = "USD"
			return req
		}, true, nil},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			req := c.req(t, d)
			line, err := CreatePlanLine(ctx, d, dbtest.Adam, req)
			if c.valid {
				if err != nil {
					t.Fatal(err)
				}
				wantPeriod := "monthly"
				if req.Period != nil {
					wantPeriod = *req.Period
				}
				if !line.Amount.Amount.Equal(req.Amount.Amount) || line.Amount.Currency != req.Amount.Currency ||
					line.Period != wantPeriod {
					t.Errorf("created %+v, want %s %s every %s", line.Amount, req.Amount.Amount, req.Amount.Currency, wantPeriod)
				}
				return
			}
			var got Invalid
			if !errors.As(err, &got) {
				t.Fatalf("CreatePlanLine = %v, want an Invalid error %v", err, c.want)
			}
			if len(got) != len(c.want) {
				t.Errorf("fields = %v, want %v", got, c.want)
			}
			for field, message := range c.want {
				if got[field] != message {
					t.Errorf("field %s = %q, want %q", field, got[field], message)
				}
			}
		})
	}

	t.Run("a line with no portfolio and no period", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		line, err := CreatePlanLine(ctx, d, dbtest.Adam, api.PlanLineCreate{
			Amount: &api.Money{Amount: decimal.RequireFromString("25"), Currency: "EUR"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if line.PortfolioID != nil || line.Period != "monthly" ||
			!line.Amount.Amount.Equal(decimal.RequireFromString("25")) || line.Amount.Currency != "EUR" {
			t.Errorf("created %+v, want no portfolio, 25 EUR, monthly", line)
		}
	})

	t.Run("an edit of only the period keeps the portfolio and amount", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		line := addPlanLine(t, d, dbtest.Adam, &dbtest.AdamGrowth, "100")
		changed, err := UpdatePlanLine(ctx, d, dbtest.Adam, line.ID,
			api.PlanLineUpdate{Period: new("weekly")}, now)
		if err != nil {
			t.Fatal(err)
		}
		if changed.Period != "weekly" || changed.PortfolioID == nil || *changed.PortfolioID != dbtest.AdamGrowth ||
			!changed.Amount.Amount.Equal(line.Amount.Amount) || changed.Amount.Currency != line.Amount.Currency {
			t.Errorf("changed %+v, want weekly in Growth with the same amount", changed)
		}
	})

	t.Run("each period is accepted", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		for _, period := range api.PlanPeriods {
			req := valid()
			req.Period = new(period)
			line, err := CreatePlanLine(ctx, d, dbtest.Adam, req)
			if err != nil {
				t.Fatalf("period %q: %v", period, err)
			}
			if line.Period != period {
				t.Errorf("created period = %q, want %q", line.Period, period)
			}
		}
	})

	t.Run("an edit checks the line as a whole", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		line := addPlanLine(t, d, dbtest.Adam, &dbtest.AdamGrowth, "100")
		_, err := UpdatePlanLine(ctx, d, dbtest.Adam, line.ID,
			api.PlanLineUpdate{PortfolioID: api.Optional[string]{Set: true, Value: new(dbtest.EveSavings.String())}},
			now)
		var got Invalid
		if !errors.As(err, &got) || len(got) != 1 || got["portfolioId"] != "There is no such portfolio." {
			t.Fatalf("UpdatePlanLine to another user's portfolio = %v, want portfolioId invalid", err)
		}
		items, err := PlanLines(ctx, d, dbtest.Adam)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 || items[0].PortfolioID == nil || *items[0].PortfolioID != dbtest.AdamGrowth {
			t.Errorf("the line after the refused edit = %+v, want it unchanged", items)
		}
	})
}

func TestPlanLinesAreReorderedOnlyByTheFullListOfTheUsersIds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	addLines := func(t *testing.T, d *db.DB) (first, second, eve uuid.UUID) {
		t.Helper()
		first = addPlanLine(t, d, dbtest.Adam, &dbtest.AdamGrowth, "100").ID
		second = addPlanLine(t, d, dbtest.Adam, &dbtest.AdamIncome, "200").ID
		eve = addPlanLine(t, d, dbtest.Eve, nil, "300").ID
		return first, second, eve
	}
	wantOrder := func(t *testing.T, d *db.DB, want ...string) {
		t.Helper()
		items, err := PlanLines(ctx, d, dbtest.Adam)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != len(want) {
			t.Fatalf("the plan lines = %+v, want %d", items, len(want))
		}
		for i := range want {
			if items[i].ID.String() != want[i] {
				t.Errorf("plan line %d = %s, want %s", i, items[i].ID, want[i])
			}
		}
	}

	t.Run("the full list", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		first, second, _ := addLines(t, d)
		before := dbtest.Strings(t, d, "SELECT updated_at FROM plan_lines WHERE id = $1", first)
		items, err := ReorderPlanLines(ctx, d, dbtest.Adam, []uuid.UUID{second, first})
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 2 || items[0].ID != second || items[1].ID != first {
			t.Errorf("the reordered plan lines = %+v, want second then first", items)
		}
		after := dbtest.Strings(t, d, "SELECT updated_at FROM plan_lines WHERE id = $1", first)
		if before[0] != after[0] {
			t.Errorf("reordering changed a line's updatedAt from %s to %s", before[0], after[0])
		}
	})

	for _, c := range []struct {
		about string
		ids   func(first, second, eve uuid.UUID) []uuid.UUID
	}{
		{"missing one", func(first, second, eve uuid.UUID) []uuid.UUID { return []uuid.UUID{first} }},
		{"one twice", func(first, second, eve uuid.UUID) []uuid.UUID {
			return []uuid.UUID{first, second, first}
		}},
		{"another user's", func(first, second, eve uuid.UUID) []uuid.UUID { return []uuid.UUID{first, eve} }},
		{"an unknown id", func(first, second, eve uuid.UUID) []uuid.UUID {
			return []uuid.UUID{first, second, uuid.MustParse("00000000-0000-7000-8000-000000000099")}
		}},
		{"none", func(first, second, eve uuid.UUID) []uuid.UUID { return nil }},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			first, second, eve := addLines(t, d)
			_, err := ReorderPlanLines(ctx, d, dbtest.Adam, c.ids(first, second, eve))
			var fields Invalid
			if !errors.As(err, &fields) || len(fields) != 1 || fields["ids"] != PlanOrderRule {
				t.Fatalf("ReorderPlanLines = %v, want an Invalid on ids with %q", err, PlanOrderRule)
			}
			wantOrder(t, d, first.String(), second.String())
		})
	}

	t.Run("another user's ids", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		first, second, _ := addLines(t, d)
		_, err := ReorderPlanLines(ctx, d, dbtest.Eve, []uuid.UUID{first})
		var fields Invalid
		if !errors.As(err, &fields) || len(fields) != 1 || fields["ids"] != PlanOrderRule {
			t.Fatalf("ReorderPlanLines = %v, want an Invalid on ids with %q", err, PlanOrderRule)
		}
		wantOrder(t, d, first.String(), second.String())
	})
}

func TestCheckPlanLineOrder(t *testing.T) {
	t.Parallel()
	first := uuid.MustParse("00000000-0000-7000-8000-000000000001")
	second := uuid.MustParse("00000000-0000-7000-8000-000000000002")
	for _, c := range []struct {
		about      string
		in         []string
		want       []uuid.UUID
		wantFields map[string]string
	}{
		{"none", nil, []uuid.UUID{}, nil},
		{"two ids", []string{second.String(), first.String()}, []uuid.UUID{second, first}, nil},
		{"a malformed id", []string{first.String(), "x"}, nil, map[string]string{"ids": PlanOrderRule}},
		{"one twice", []string{first.String(), second.String(), first.String()}, nil,
			map[string]string{"ids": PlanOrderRule}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			got, fields := CheckPlanLineOrder(c.in)
			if !slices.Equal(got, c.want) || !maps.Equal(fields, c.wantFields) {
				t.Errorf("CheckPlanLineOrder(%v) = %v, %v; want %v, %v", c.in, got, fields, c.want, c.wantFields)
			}
		})
	}
}

func TestDeletingAPortfolioDeletesItsPlanLines(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	doomed, err := CreatePlanLine(ctx, d, dbtest.Adam,
		planLineRequest(&dbtest.AdamGrowth, "100", "EUR", ""))
	if err != nil {
		t.Fatal(err)
	}
	kept, err := CreatePlanLine(ctx, d, dbtest.Adam,
		planLineRequest(&dbtest.AdamIncome, "200", "EUR", ""))
	if err != nil {
		t.Fatal(err)
	}
	dbtest.Exec(t, d, "DELETE FROM transactions WHERE owner_id = $1 AND portfolio_id = $2",
		dbtest.Adam, dbtest.AdamGrowth)
	dbtest.Exec(t, d, "DELETE FROM portfolios WHERE id = $1 AND owner_id = $2", dbtest.AdamGrowth, dbtest.Adam)
	left := dbtest.Strings(t, d, "SELECT id FROM plan_lines WHERE owner_id = $1", dbtest.Adam)
	if len(left) != 1 || left[0] != kept.ID.String() {
		t.Errorf("the plan lines left = %v, want only %s (not %s)", left, kept.ID, doomed.ID)
	}
}
