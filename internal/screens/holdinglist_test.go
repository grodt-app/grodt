package screens

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/ledger"
)

// noClasses is a ClassesOf for a test of the rows alone: no holding counts in an asset class.
func noClasses(figures.Valued) []string { return nil }

// idLines are ids as one line, the first first.
func idLines(ids []uuid.UUID) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return strings.Join(out, " ")
}

// classLines are asset classes as "class: ids", one per line.
func classLines(classes []api.AssetClassHoldings) string {
	out := make([]string, len(classes))
	for i, c := range classes {
		out[i] = c.Class + ": " + idLines(c.IDs)
	}
	return strings.Join(out, "\n")
}

// The Holdings screen lists the scope's holdings as the Account screen does, in the book's order.
func TestHoldingListShowsTheSameRowsAsAccount(t *testing.T) {
	t.Parallel()
	other := priced(instrument(abc, "ABC", "ABC Corp", "EUR"), "2", "10", "2026-11-06", "20", "20")
	holdings := []figures.Valued{placeHolding(), other}
	in := placeInput("EUR")
	in.Holdings = holdings
	account, _ := Account(AccountInput{Place: in, Account: api.Account{ID: main, BrokerageID: erste, Name: "Main", Currency: "EUR"}})
	got, missing := HoldingList(HoldingListInput{Base: in.Base, Currency: in.Currency, Holdings: holdings, ClassesOf: noClasses})
	if missing {
		t.Error("the screen reports a missing rate with none")
	}
	if want := holdingRowLines(account.Holdings); holdingRowLines(got.Holdings) != want {
		t.Errorf("the holdings are\n%s\nwant\n%s", holdingRowLines(got.Holdings), want)
	}
}

// The rows' ids are ordered by value and by gain, the highest first, a tie keeping the rows' order; a holding with no
// value is a row but in neither order.
func TestHoldingListOrdersByValueAndGain(t *testing.T) {
	t.Parallel()
	a, b, c, d := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	held := func(id uuid.UUID, symbol, name, value, gain string) figures.Valued {
		amts := amounts(value, "0", gain, "", "0", "0")
		return valued(instrument(id, symbol, name, "EUR"), "1", amts, amts)
	}
	holdings := []figures.Valued{
		held(a, "A", "A Corp", "10", "-2"),
		held(b, "B", "B Corp", "30", "5"),
		held(c, "C", "C Corp", "20", "5"),
		valued(instrument(d, "D", "D Corp", "EUR"), "1", nil, nil),
	}
	got, _ := HoldingList(HoldingListInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()},
		Currency: "EUR", Holdings: holdings, ClassesOf: noClasses})
	if want := idLines([]uuid.UUID{b, c, a}); idLines(got.ByValue) != want {
		t.Errorf("the ids by value are %s, want %s", idLines(got.ByValue), want)
	}
	if want := idLines([]uuid.UUID{b, c, a}); idLines(got.ByGain) != want {
		t.Errorf("the ids by gain are %s, want %s", idLines(got.ByGain), want)
	}
	if len(got.Holdings) != 4 || strings.Contains(idLines(got.ByValue), d.String()) ||
		strings.Contains(idLines(got.ByGain), d.String()) {
		t.Errorf("the rows are %d, by value %s, by gain %s with a holding of no value; want four rows and neither list",
			len(got.Holdings), idLines(got.ByValue), idLines(got.ByGain))
	}
}

// A holding valued only in its own currency, with no rate to the screen's, is a row but in neither order.
func TestHoldingListLeavesAValueInAnotherCurrencyOutOfTheOrders(t *testing.T) {
	t.Parallel()
	v := valued(instrument(abc, "ABC", "ABC Corp", "USD"), "2", amounts("10", "0", "1", "", "0", "0"), nil)
	got, _ := HoldingList(HoldingListInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()},
		Currency: "EUR", Holdings: []figures.Valued{v}, ClassesOf: noClasses})
	if len(got.Holdings) != 1 || len(got.ByValue) != 0 || len(got.ByGain) != 0 {
		t.Errorf("the rows are %+v, by value %s, by gain %s; want one row and neither list",
			got.Holdings, idLines(got.ByValue), idLines(got.ByGain))
	}
}

// The asset classes held are the ones of the rows' holdings, in the order stocks, bonds, cash, other, each with its
// ids in the rows' order; a mixed equity is in both stocks and bonds.
func TestHoldingListGroupsTheAssetClassesHeld(t *testing.T) {
	t.Parallel()
	mix, x, y := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	bond := instrument(y, "BND", "Y Bond", "EUR")
	bond.Kind = "bond"
	classes := func(v figures.Valued) []string {
		switch v.Instrument.Symbol {
		case "MIX":
			return []string{"stocks", "bonds"}
		case "BND":
			return []string{"bonds"}
		}
		return []string{"stocks"}
	}
	held := func(i api.Instrument) figures.Valued {
		amts := amounts("10", "0", "0", "", "0", "0")
		return valued(i, "1", amts, amts)
	}
	got, _ := HoldingList(HoldingListInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()},
		Currency: "EUR", ClassesOf: classes,
		Holdings: []figures.Valued{held(instrument(mix, "MIX", "Mixed Fund", "EUR")), held(instrument(x, "XCH", "X Corp", "EUR")), held(bond)}})
	want := fmt.Sprintf("stocks: %s %s\nbonds: %s %s", mix, x, mix, y)
	if got := classLines(got.AssetClasses); got != want {
		t.Errorf("the asset classes are\n%s\nwant\n%s", got, want)
	}
}

// A holding with no units left is not a row, so in none of the three lists.
func TestHoldingListLeavesOutAHoldingWithNoUnits(t *testing.T) {
	t.Parallel()
	empty := priced(instrument(abc, "ABC", "ABC Corp", "EUR"), "0", "10", "2026-11-06", "0", "0")
	stocks := func(figures.Valued) []string { return []string{"stocks"} }
	got, _ := HoldingList(HoldingListInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()},
		Currency: "EUR", Holdings: []figures.Valued{placeHolding(), empty}, ClassesOf: stocks})
	if want := "XYZ Corp: 4 × XYZ | €50.00 | +€7.13 up | stale true | partial false"; holdingRowLines(got.Holdings) != want {
		t.Errorf("the holdings are\n%s\nwant\n%s", holdingRowLines(got.Holdings), want)
	}
	if want := idLines([]uuid.UUID{xyz}); idLines(got.ByValue) != want || idLines(got.ByGain) != want ||
		classLines(got.AssetClasses) != "stocks: "+want {
		t.Errorf("the lists are by value %s, by gain %s, classes\n%s\nwant only %s in each",
			idLines(got.ByValue), idLines(got.ByGain), classLines(got.AssetClasses), want)
	}
}

// The scope names its account, portfolio or brokerage, and null when the screen is of all the user's holdings.
func TestHoldingListNamesTheScopesPlace(t *testing.T) {
	t.Parallel()
	table := []struct {
		name  string
		scope ledger.Scope
		want  *string
	}{
		{"an account", ledger.Scope{AccountID: ptr(main)}, ptr("Main")},
		{"a portfolio", ledger.Scope{PortfolioID: ptr(long)}, ptr("Long")},
		{"a brokerage", ledger.Scope{BrokerageID: ptr(erste)}, ptr("Erste")},
		{"no scope", ledger.Scope{}, nil},
		{"an account and a portfolio", ledger.Scope{AccountID: ptr(main), PortfolioID: ptr(long)}, ptr("Main")},
	}
	for _, c := range table {
		t.Run(c.name, func(t *testing.T) {
			got, _ := HoldingList(HoldingListInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()},
				Currency: "EUR", Holdings: []figures.Valued{placeHolding()}, Scope: c.scope, ClassesOf: noClasses})
			switch {
			case c.want == nil && got.ScopeName != nil:
				t.Errorf("the scope name is %q, want null", *got.ScopeName)
			case c.want != nil && (got.ScopeName == nil || *got.ScopeName != *c.want):
				t.Errorf("the scope name is %v, want %q", got.ScopeName, *c.want)
			}
		})
	}
}

// No holdings is an empty list, never null, in each of the three lists too.
func TestHoldingListAnswersNoHoldingsAsAnEmptyList(t *testing.T) {
	t.Parallel()
	got, _ := HoldingList(HoldingListInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Currency: "EUR", ClassesOf: noClasses})
	if got.Holdings == nil || len(got.Holdings) != 0 {
		t.Errorf("the holdings are %+v, want an empty list", got.Holdings)
	}
	if got.ByValue == nil || len(got.ByValue) != 0 || got.ByGain == nil || len(got.ByGain) != 0 ||
		got.AssetClasses == nil || len(got.AssetClasses) != 0 {
		t.Errorf("the lists are by value %v, by gain %v, classes %v; want each non-nil and empty",
			got.ByValue, got.ByGain, got.AssetClasses)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"holdings":[]`, `"byValue":[]`, `"byGain":[]`, `"assetClasses":[]`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the answer is %s, want %s", data, want)
		}
	}
}
