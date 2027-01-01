package places

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// now is the clock a store test writes: later than every row of dbtest.Seed.
var now = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

// wantError checks that err is want, as errors.Is tells.
func wantError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
}

// wantInvalid checks that err is an Invalid with a message on field.
func wantInvalid(t *testing.T, err error, field string) {
	t.Helper()
	var fields Invalid
	if !errors.As(err, &fields) || fields[field] == "" {
		t.Errorf("error = %v, want a validation error on %s", err, field)
	}
}

// wantNames checks the names of items, in order.
func wantNames[T any](t *testing.T, what string, items []T, name func(T) string, want ...string) {
	t.Helper()
	var got []string
	for _, item := range items {
		got = append(got, name(item))
	}
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s = %v, want %v", what, got, want)
			return
		}
	}
}

// brokerageIn returns the brokerage id of items, and fails the test when it is not there.
func brokerageIn(t *testing.T, items []api.Brokerage, id uuid.UUID) api.Brokerage {
	t.Helper()
	for _, b := range items {
		if b.ID == id {
			return b
		}
	}
	t.Fatalf("no brokerage %s in %v", id, items)
	return api.Brokerage{}
}

func brokerageName(b api.Brokerage) string { return b.Name }
func accountName(a api.Account) string     { return a.Name }
func portfolioName(p api.Portfolio) string { return p.Name }

func TestBrokerageStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		about string
		call  func(t *testing.T, d *db.DB)
	}{
		{"create", func(t *testing.T, d *db.DB) {
			b, err := CreateBrokerage(ctx, d, dbtest.Adam, "  Revolut ")
			if err != nil {
				t.Fatal(err)
			}
			if b.Name != "Revolut" || b.AccountCount != 0 || b.CreatedAt.IsZero() || !b.UpdatedAt.Equal(b.CreatedAt) {
				t.Errorf("created %+v, want Revolut, trimmed, with no accounts and updatedAt = createdAt", b)
			}
		}},
		{"list with their accounts counted", func(t *testing.T, d *db.DB) {
			items, err := Brokerages(ctx, d, dbtest.Adam)
			if err != nil {
				t.Fatal(err)
			}
			wantNames(t, "the brokerages", items, brokerageName, "Erste")
			if b := brokerageIn(t, items, dbtest.AdamErste); b.AccountCount != 2 {
				t.Errorf("Erste's account count = %d, want 2", b.AccountCount)
			}
		}},
		{"load with its accounts counted", func(t *testing.T, d *db.DB) {
			b, err := Brokerage(ctx, d, dbtest.Adam, dbtest.AdamErste)
			if err != nil {
				t.Fatal(err)
			}
			if b.Name != "Erste" || b.AccountCount != 2 {
				t.Errorf("loaded %+v, want Erste with 2 accounts", b)
			}
		}},
		{"rename", func(t *testing.T, d *db.DB) {
			b, err := RenameBrokerage(ctx, d, dbtest.Adam, dbtest.AdamErste, new("  Erste Bank "), now)
			if err != nil {
				t.Fatal(err)
			}
			if b.Name != "Erste Bank" || !b.UpdatedAt.Equal(now) {
				t.Errorf("renamed %+v, want Erste Bank with updatedAt %v", b, now)
			}
		}},
		{"leave the name", func(t *testing.T, d *db.DB) {
			b, err := RenameBrokerage(ctx, d, dbtest.Adam, dbtest.AdamErste, nil, now)
			if err != nil {
				t.Fatal(err)
			}
			if b.Name != "Erste" {
				t.Errorf("the name after a rename with nil = %q, want Erste", b.Name)
			}
		}},
		{"delete", func(t *testing.T, d *db.DB) {
			id := uuid.NewV7()
			dbtest.Exec(t, d, "INSERT INTO brokerages (id, owner_id, name, name_key) VALUES ($1, $2, 'Revolut', 'revolut')",
				id, dbtest.Adam)
			deleted, err := DeleteBrokerage(ctx, d, dbtest.Adam, id)
			if err != nil || !deleted {
				t.Fatalf("DeleteBrokerage = %v, %v; want true, nil", deleted, err)
			}
			if left := dbtest.Strings(t, d, "SELECT count(*) FROM brokerages WHERE id = $1", id); left[0] != "0" {
				t.Errorf("the brokerages left with that id = %s, want 0", left[0])
			}
		}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			c.call(t, dbtest.Seed(t))
		})
	}
}

func TestAccountStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		about string
		call  func(t *testing.T, d *db.DB)
	}{
		{"create", func(t *testing.T, d *db.DB) {
			a, err := CreateAccount(ctx, d, dbtest.Adam, api.AccountCreate{
				Name: " TBSZ 2024 ", BrokerageID: dbtest.AdamErste.String(), Currency: "HUF"})
			if err != nil {
				t.Fatal(err)
			}
			if a.Name != "TBSZ 2024" || a.BrokerageID != dbtest.AdamErste || a.Currency != "HUF" || a.CreatedAt.IsZero() ||
				!a.UpdatedAt.Equal(a.CreatedAt) {
				t.Errorf("created %+v, want TBSZ 2024 at Erste in HUF, with updatedAt = createdAt", a)
			}
		}},
		{"list", func(t *testing.T, d *db.DB) {
			items, err := Accounts(ctx, d, dbtest.Adam, nil)
			if err != nil {
				t.Fatal(err)
			}
			wantNames(t, "the accounts", items, accountName, "Dollars", "Main")
		}},
		{"list of a brokerage", func(t *testing.T, d *db.DB) {
			items, err := Accounts(ctx, d, dbtest.Adam, &dbtest.AdamErste)
			if err != nil {
				t.Fatal(err)
			}
			wantNames(t, "the accounts of Erste", items, accountName, "Dollars", "Main")
		}},
		{"list of another user's brokerage", func(t *testing.T, d *db.DB) {
			items, err := Accounts(ctx, d, dbtest.Adam, &dbtest.EveRevolut)
			if err != nil {
				t.Fatal(err)
			}
			wantNames(t, "the accounts of another user's brokerage", items, accountName)
		}},
		{"rename", func(t *testing.T, d *db.DB) {
			a, err := UpdateAccount(ctx, d, dbtest.Adam, dbtest.AdamDollars, api.AccountUpdate{Name: new(" Brokerage ")}, now)
			if err != nil {
				t.Fatal(err)
			}
			if a.Name != "Brokerage" || a.BrokerageID != dbtest.AdamErste || a.Currency != "USD" || !a.UpdatedAt.Equal(now) {
				t.Errorf("renamed %+v, want Brokerage at Erste in USD with updatedAt %v", a, now)
			}
		}},
		{"leave every field", func(t *testing.T, d *db.DB) {
			a, err := UpdateAccount(ctx, d, dbtest.Adam, dbtest.AdamMain, api.AccountUpdate{}, now)
			if err != nil {
				t.Fatal(err)
			}
			if a.Name != "Main" || a.BrokerageID != dbtest.AdamErste || a.Currency != "EUR" {
				t.Errorf("changed %+v, want Main at Erste in EUR", a)
			}
		}},
		{"leave the currency", func(t *testing.T, d *db.DB) {
			a, err := UpdateAccount(ctx, d, dbtest.Adam, dbtest.AdamMain, api.AccountUpdate{Name: new("Main Account")}, now)
			if err != nil {
				t.Fatal(err)
			}
			if a.Name != "Main Account" || a.Currency != "EUR" || a.BrokerageID != dbtest.AdamErste {
				t.Errorf("changed %+v, want Main Account at Erste in EUR", a)
			}
		}},
		{"move", func(t *testing.T, d *db.DB) {
			revolut := uuid.NewV7()
			dbtest.Exec(t, d, "INSERT INTO brokerages (id, owner_id, name, name_key) VALUES ($1, $2, 'Revolut', 'revolut')",
				revolut, dbtest.Adam)
			a, err := UpdateAccount(ctx, d, dbtest.Adam, dbtest.AdamDollars, api.AccountUpdate{
				BrokerageID: new(revolut.String()), Currency: new("EUR")}, now)
			if err != nil {
				t.Fatal(err)
			}
			if a.Name != "Dollars" || a.BrokerageID != revolut || a.Currency != "EUR" || !a.UpdatedAt.Equal(now) {
				t.Errorf("moved %+v, want Dollars at Revolut in EUR with updatedAt %v", a, now)
			}
		}},
		{"move onto a name taken", func(t *testing.T, d *db.DB) {
			_, err := UpdateAccount(ctx, d, dbtest.Adam, dbtest.AdamDollars, api.AccountUpdate{
				Name: new("main"), BrokerageID: new(dbtest.AdamErste.String())}, now)
			wantError(t, err, ErrNameTaken)
		}},
		{"move to another user's brokerage", func(t *testing.T, d *db.DB) {
			_, err := UpdateAccount(ctx, d, dbtest.Adam, dbtest.AdamDollars, api.AccountUpdate{
				BrokerageID: new(dbtest.EveRevolut.String())}, now)
			wantError(t, err, ErrNoSuchBrokerage)
		}},
		{"move to a malformed id", func(t *testing.T, d *db.DB) {
			_, err := UpdateAccount(ctx, d, dbtest.Adam, dbtest.AdamDollars, api.AccountUpdate{
				BrokerageID: new("not-an-id")}, now)
			wantError(t, err, ErrNoSuchBrokerage)
		}},
		{"delete", func(t *testing.T, d *db.DB) {
			deleted, err := DeleteAccount(ctx, d, dbtest.Adam, dbtest.AdamDollars)
			if err != nil || !deleted {
				t.Fatalf("DeleteAccount = %v, %v; want true, nil", deleted, err)
			}
			if left := dbtest.Strings(t, d, "SELECT count(*) FROM accounts WHERE id = $1", dbtest.AdamDollars); left[0] != "0" {
				t.Errorf("the accounts left with that id = %s, want 0", left[0])
			}
		}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			c.call(t, dbtest.Seed(t))
		})
	}
}

func TestPortfolioStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		about string
		call  func(t *testing.T, d *db.DB)
	}{
		{"create", func(t *testing.T, d *db.DB) {
			p, err := CreatePortfolio(ctx, d, dbtest.Adam, api.PortfolioCreate{Name: " Retirement ", Currency: "HUF"})
			if err != nil {
				t.Fatal(err)
			}
			if p.Name != "Retirement" || p.Icon != nil || p.Currency != "HUF" || !p.LongTerm ||
				p.CreatedAt.IsZero() || !p.UpdatedAt.Equal(p.CreatedAt) {
				t.Errorf("created %+v, want Retirement, trimmed, in HUF, no icon, long-term", p)
			}
		}},
		{"create not long-term", func(t *testing.T, d *db.DB) {
			p, err := CreatePortfolio(ctx, d, dbtest.Adam, api.PortfolioCreate{
				Name: "Travel", Currency: "EUR", LongTerm: new(false)})
			if err != nil {
				t.Fatal(err)
			}
			if p.LongTerm {
				t.Errorf("created %+v, want not long-term", p)
			}
		}},
		{"list", func(t *testing.T, d *db.DB) {
			items, err := Portfolios(ctx, d, dbtest.Adam)
			if err != nil {
				t.Fatal(err)
			}
			wantNames(t, "the portfolios", items, portfolioName, "Growth", "Income")
		}},
		{"change", func(t *testing.T, d *db.DB) {
			p, err := UpdatePortfolio(ctx, d, dbtest.Adam, dbtest.AdamGrowth, api.PortfolioUpdate{
				Name: new(" Pension "), Icon: api.Optional[string]{Set: true, Value: new("MdSavings")},
				Currency: new("CHF"), LongTerm: new(false)}, now)
			if err != nil {
				t.Fatal(err)
			}
			if p.Name != "Pension" || p.Icon == nil || *p.Icon != "MdSavings" || p.Currency != "CHF" ||
				p.LongTerm || !p.UpdatedAt.Equal(now) {
				t.Errorf("changed %+v, want Pension, MdSavings, CHF, not long-term, with updatedAt %v", p, now)
			}
		}},
		{"leave every field", func(t *testing.T, d *db.DB) {
			p, err := UpdatePortfolio(ctx, d, dbtest.Adam, dbtest.AdamGrowth, api.PortfolioUpdate{}, now)
			if err != nil {
				t.Fatal(err)
			}
			if p.Name != "Growth" || p.Icon != nil || p.Currency != "EUR" || !p.LongTerm {
				t.Errorf("changed %+v, want Growth in EUR with no icon and long-term", p)
			}
		}},
		{"leave long-term when left out", func(t *testing.T, d *db.DB) {
			dbtest.Exec(t, d, "UPDATE portfolios SET long_term = 0 WHERE id = $1", dbtest.AdamGrowth)
			p, err := UpdatePortfolio(ctx, d, dbtest.Adam, dbtest.AdamGrowth, api.PortfolioUpdate{Name: new("Pension")}, now)
			if err != nil {
				t.Fatal(err)
			}
			if p.LongTerm {
				t.Errorf("changed %+v, want not long-term kept", p)
			}
		}},
		{"remove the icon", func(t *testing.T, d *db.DB) {
			dbtest.Exec(t, d, "UPDATE portfolios SET icon = 'MdHome' WHERE id = $1", dbtest.AdamGrowth)
			p, err := UpdatePortfolio(ctx, d, dbtest.Adam, dbtest.AdamGrowth,
				api.PortfolioUpdate{Icon: api.Optional[string]{Set: true}}, now)
			if err != nil {
				t.Fatal(err)
			}
			if p.Icon != nil {
				t.Errorf("the icon after null = %v, want nil", *p.Icon)
			}
		}},
		{"keep the icon when left out", func(t *testing.T, d *db.DB) {
			dbtest.Exec(t, d, "UPDATE portfolios SET icon = 'MdHome' WHERE id = $1", dbtest.AdamGrowth)
			p, err := UpdatePortfolio(ctx, d, dbtest.Adam, dbtest.AdamGrowth,
				api.PortfolioUpdate{Name: new("Pension")}, now)
			if err != nil {
				t.Fatal(err)
			}
			if p.Icon == nil || *p.Icon != "MdHome" {
				t.Errorf("the icon after a change that leaves it out = %v, want MdHome", p.Icon)
			}
		}},
		{"delete", func(t *testing.T, d *db.DB) {
			deleted, err := DeletePortfolio(ctx, d, dbtest.Adam, dbtest.AdamIncome)
			if err != nil || !deleted {
				t.Fatalf("DeletePortfolio = %v, %v; want true, nil", deleted, err)
			}
			if left := dbtest.Strings(t, d, "SELECT count(*) FROM portfolios WHERE id = $1", dbtest.AdamIncome); left[0] != "0" {
				t.Errorf("the portfolios left with that id = %s, want 0", left[0])
			}
		}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			c.call(t, dbtest.Seed(t))
		})
	}
}

func TestNamesAreUniqueWithoutRegardToCapitals(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		about string
		call  func(t *testing.T, d *db.DB)
	}{
		{"a brokerage's name in other capitals", func(t *testing.T, d *db.DB) {
			_, err := CreateBrokerage(ctx, d, dbtest.Adam, " erste ")
			wantError(t, err, ErrNameTaken)
		}},
		{"a brokerage renamed to its own name in other capitals", func(t *testing.T, d *db.DB) {
			b, err := RenameBrokerage(ctx, d, dbtest.Adam, dbtest.AdamErste, new("ERSTE"), now)
			if err != nil || b.Name != "ERSTE" {
				t.Errorf("RenameBrokerage = %+v, %v; want ERSTE, nil", b, err)
			}
		}},
		{"a brokerage renamed to another's name in other capitals", func(t *testing.T, d *db.DB) {
			other := uuid.NewV7()
			dbtest.Exec(t, d, "INSERT INTO brokerages (id, owner_id, name, name_key) VALUES ($1, $2, 'Other', 'other')",
				other, dbtest.Adam)
			_, err := RenameBrokerage(ctx, d, dbtest.Adam, other, new(" erste "), now)
			wantError(t, err, ErrNameTaken)
		}},
		{"an account's name in other capitals", func(t *testing.T, d *db.DB) {
			_, err := CreateAccount(ctx, d, dbtest.Adam, api.AccountCreate{
				Name: "MAIN", BrokerageID: dbtest.AdamErste.String(), Currency: "USD"})
			wantError(t, err, ErrNameTaken)
		}},
		{"an account renamed to its own name in other capitals", func(t *testing.T, d *db.DB) {
			a, err := UpdateAccount(ctx, d, dbtest.Adam, dbtest.AdamMain, api.AccountUpdate{Name: new("MAIN")}, now)
			if err != nil || a.Name != "MAIN" {
				t.Errorf("UpdateAccount = %+v, %v; want MAIN, nil", a, err)
			}
		}},
		{"an account renamed onto another's name in other capitals", func(t *testing.T, d *db.DB) {
			_, err := UpdateAccount(ctx, d, dbtest.Adam, dbtest.AdamDollars, api.AccountUpdate{Name: new("main")}, now)
			wantError(t, err, ErrNameTaken)
		}},
		{"a portfolio's name in other capitals", func(t *testing.T, d *db.DB) {
			_, err := CreatePortfolio(ctx, d, dbtest.Adam, api.PortfolioCreate{Name: " GROWTH ", Currency: "EUR"})
			wantError(t, err, ErrNameTaken)
		}},
		{"a portfolio renamed to its own name in other capitals", func(t *testing.T, d *db.DB) {
			p, err := UpdatePortfolio(ctx, d, dbtest.Adam, dbtest.AdamGrowth, api.PortfolioUpdate{Name: new("GROWTH")}, now)
			if err != nil || p.Name != "GROWTH" {
				t.Errorf("UpdatePortfolio = %+v, %v; want GROWTH, nil", p, err)
			}
		}},
		{"a portfolio renamed to another's name in other capitals", func(t *testing.T, d *db.DB) {
			_, err := UpdatePortfolio(ctx, d, dbtest.Adam, dbtest.AdamGrowth, api.PortfolioUpdate{Name: new("income")}, now)
			wantError(t, err, ErrNameTaken)
		}},
		{"the same names for another user", func(t *testing.T, d *db.DB) {
			if _, err := CreateBrokerage(ctx, d, dbtest.Eve, "Erste"); err != nil {
				t.Errorf("CreateBrokerage = %v, want nil", err)
			}
		}},
		{"an account at another user's brokerage", func(t *testing.T, d *db.DB) {
			_, err := CreateAccount(ctx, d, dbtest.Eve, api.AccountCreate{
				Name: "Mine", BrokerageID: dbtest.AdamErste.String(), Currency: "EUR"})
			wantError(t, err, ErrNoSuchBrokerage)
		}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			c.call(t, dbtest.Seed(t))
		})
	}
}

func TestPortfoliosAreReorderedOnlyByTheFullListOfTheUsersIds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("the full list", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		before := dbtest.Strings(t, d, "SELECT updated_at FROM portfolios WHERE id = $1", dbtest.AdamGrowth)
		items, err := ReorderPortfolios(ctx, d, dbtest.Adam, []uuid.UUID{dbtest.AdamIncome, dbtest.AdamGrowth})
		if err != nil {
			t.Fatal(err)
		}
		wantNames(t, "the reordered portfolios", items, portfolioName, "Income", "Growth")
		after := dbtest.Strings(t, d, "SELECT updated_at FROM portfolios WHERE id = $1", dbtest.AdamGrowth)
		if before[0] != after[0] {
			t.Errorf("reordering changed the portfolio's updatedAt from %s to %s", before[0], after[0])
		}
	})

	for _, c := range []struct {
		about string
		ids   func() []uuid.UUID
	}{
		{"missing one", func() []uuid.UUID { return []uuid.UUID{dbtest.AdamGrowth} }},
		{"one twice", func() []uuid.UUID { return []uuid.UUID{dbtest.AdamGrowth, dbtest.AdamIncome, dbtest.AdamGrowth} }},
		{"another user's", func() []uuid.UUID { return []uuid.UUID{dbtest.AdamGrowth, dbtest.EveSavings} }},
		{"an unknown id", func() []uuid.UUID {
			return []uuid.UUID{dbtest.AdamGrowth, dbtest.AdamIncome, uuid.MustParse("00000000-0000-7000-8000-000000000099")}
		}},
		{"none", func() []uuid.UUID { return nil }},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			_, err := ReorderPortfolios(ctx, d, dbtest.Adam, c.ids())
			wantInvalid(t, err, "ids")
			names := dbtest.Strings(t, d, "SELECT name FROM portfolios WHERE owner_id = $1 ORDER BY position, id", dbtest.Adam)
			if len(names) != 2 || names[0] != "Growth" || names[1] != "Income" {
				t.Errorf("the portfolios after the refusal = %v, want [Growth Income]", names)
			}
		})
	}

	t.Run("another user's ids", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		_, err := ReorderPortfolios(ctx, d, dbtest.Eve, []uuid.UUID{dbtest.AdamGrowth})
		wantInvalid(t, err, "ids")
	})
}

// OwnAccount, OwnBrokerage and OwnPortfolio are 1 for an id the owner has, and 0 for another user's or an unknown one.
func TestOwnPlacesStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	unknown := uuid.MustParse("00000000-0000-7000-8000-000000000099")
	for _, c := range []struct {
		about string
		own   func(context.Context, db.Querier, uuid.UUID, uuid.UUID) (int64, error)
		id    uuid.UUID
		want  int64
	}{
		{"Adam's account", OwnAccount, dbtest.AdamMain, 1},
		{"Adam's brokerage", OwnBrokerage, dbtest.AdamErste, 1},
		{"Adam's portfolio", OwnPortfolio, dbtest.AdamGrowth, 1},
		{"Eve's account", OwnAccount, dbtest.EveEveryday, 0},
		{"Eve's brokerage", OwnBrokerage, dbtest.EveRevolut, 0},
		{"Eve's portfolio", OwnPortfolio, dbtest.EveSavings, 0},
		{"an unknown id", OwnAccount, unknown, 0},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			got, err := c.own(ctx, dbtest.Seed(t), dbtest.Adam, c.id)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("own = %d, want %d", got, c.want)
			}
		})
	}
}

func TestAUserNeverReachesAnotherUsersRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		about string
		call  func(t *testing.T, d *db.DB)
	}{
		{"a brokerage", func(t *testing.T, d *db.DB) {
			_, err := Brokerage(ctx, d, dbtest.Adam, dbtest.EveRevolut)
			wantError(t, err, ErrNotFound)
		}},
		{"an account", func(t *testing.T, d *db.DB) {
			_, err := Account(ctx, d, dbtest.Adam, dbtest.EveEveryday)
			wantError(t, err, ErrNotFound)
		}},
		{"a portfolio", func(t *testing.T, d *db.DB) {
			_, err := Portfolio(ctx, d, dbtest.Adam, dbtest.EveSavings)
			wantError(t, err, ErrNotFound)
		}},
		{"a brokerage renamed", func(t *testing.T, d *db.DB) {
			_, err := RenameBrokerage(ctx, d, dbtest.Adam, dbtest.EveRevolut, new("Mine"), now)
			wantError(t, err, ErrNotFound)
		}},
		{"an account changed", func(t *testing.T, d *db.DB) {
			_, err := UpdateAccount(ctx, d, dbtest.Adam, dbtest.EveEveryday, api.AccountUpdate{Name: new("Mine")}, now)
			wantError(t, err, ErrNotFound)
		}},
		{"a portfolio changed", func(t *testing.T, d *db.DB) {
			_, err := UpdatePortfolio(ctx, d, dbtest.Adam, dbtest.EveSavings, api.PortfolioUpdate{Name: new("Mine")}, now)
			wantError(t, err, ErrNotFound)
		}},
		{"a brokerage deleted", func(t *testing.T, d *db.DB) {
			deleted, err := DeleteBrokerage(ctx, d, dbtest.Adam, dbtest.EveRevolut)
			if err != nil || deleted {
				t.Errorf("DeleteBrokerage = %v, %v; want false, nil", deleted, err)
			}
		}},
		{"an account deleted", func(t *testing.T, d *db.DB) {
			deleted, err := DeleteAccount(ctx, d, dbtest.Adam, dbtest.EveEveryday)
			if err != nil || deleted {
				t.Errorf("DeleteAccount = %v, %v; want false, nil", deleted, err)
			}
		}},
		{"a portfolio deleted", func(t *testing.T, d *db.DB) {
			deleted, err := DeletePortfolio(ctx, d, dbtest.Adam, dbtest.EveSavings)
			if err != nil || deleted {
				t.Errorf("DeletePortfolio = %v, %v; want false, nil", deleted, err)
			}
		}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			c.call(t, dbtest.Seed(t))
		})
	}
}
