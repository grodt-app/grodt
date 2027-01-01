package places

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
)

func TestCleanName(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		about  string
		name   string
		want   string
		wantOK bool
	}{
		{"one character", "a", "a", true},
		{"64 characters", strings.Repeat("é", 64), strings.Repeat("é", 64), true},
		{"trimmed", "  x  ", "x", true},
		{"empty", "", "", false},
		{"only spaces", "   ", "", false},
		{"65 characters", strings.Repeat("x", 65), strings.Repeat("x", 65), false},
		{"a control character", "a\x00b", "a\x00b", false},
		{"a tab", "tab\there", "tab\there", false},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			got, ok := CleanName(c.name)
			if got != c.want || ok != c.wantOK {
				t.Errorf("CleanName(%q) = %q, %v; want %q, %v", c.name, got, ok, c.want, c.wantOK)
			}
		})
	}
}

func TestPortfolioFields(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		about                string
		name, icon, currency *string
		want                 map[string]string
	}{
		{"all valid", new("Retirement"), new("MdHome"), new("HUF"), nil},
		{"no icon", new("Retirement"), nil, new("EUR"), nil},
		{"nothing sent", nil, nil, nil, nil},
		{"64 characters", new(strings.Repeat("é", 64)), nil, new("EUR"), nil},
		{"a name of no characters", new(""), nil, new("EUR"), map[string]string{"name": NameRule}},
		{"only spaces", new("   "), nil, new("EUR"), map[string]string{"name": NameRule}},
		{"65 characters", new(strings.Repeat("x", 65)), nil, new("EUR"), map[string]string{"name": NameRule}},
		{"a control character", new("a\x00b"), nil, new("EUR"), map[string]string{"name": NameRule}},
		{"a currency not on the list", new("Retirement"), nil, new("eur"), map[string]string{"currency": api.CurrencyRule}},
		{"an empty currency", new("Retirement"), nil, new(""), map[string]string{"currency": api.CurrencyRule}},
		{"an icon not on the list", new("Retirement"), new("mdwallet"), new("EUR"), map[string]string{"icon": iconRule}},
		{"every field invalid", new(""), new("FaWallet"), new("XYZ"),
			map[string]string{"name": NameRule, "currency": api.CurrencyRule, "icon": iconRule}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			if got := portfolioFields(c.name, c.icon, c.currency); !maps.Equal(got, c.want) {
				t.Errorf("portfolioFields(%v, %v, %v) = %v, want %v", c.name, c.icon, c.currency, got, c.want)
			}
		})
	}
	// Every icon of the list is accepted.
	for _, g := range api.PortfolioIconGroups {
		for _, icon := range g.Icons {
			if got := portfolioFields(new("Retirement"), &icon, new("EUR")); len(got) > 0 {
				t.Errorf("portfolioFields with icon %s = %v, want none", icon, got)
			}
		}
	}
}

func TestCheckOrder(t *testing.T) {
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
		{"a malformed id", []string{first.String(), "x"}, nil, map[string]string{"ids": OrderRule}},
		{"an empty id", []string{""}, nil, map[string]string{"ids": OrderRule}},
		{"one twice", []string{first.String(), second.String(), first.String()}, nil, map[string]string{"ids": OrderRule}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			got, fields := CheckOrder(c.in)
			if !slices.Equal(got, c.want) || !maps.Equal(fields, c.wantFields) {
				t.Errorf("CheckOrder(%v) = %v, %v; want %v, %v", c.in, got, fields, c.want, c.wantFields)
			}
		})
	}
}

func TestCheckDeletePortfolio(t *testing.T) {
	t.Parallel()
	id := uuid.MustParse("00000000-0000-7000-8000-000000000001")
	other := uuid.MustParse("00000000-0000-7000-8000-000000000002")
	for _, c := range []struct {
		about      string
		req        api.PortfolioDelete
		want       *uuid.UUID
		wantFields map[string]string
	}{
		{"no choice", api.PortfolioDelete{}, nil, map[string]string{"transactions": ChoiceRule}},
		{"a choice not on the list", api.PortfolioDelete{Transactions: new("take")}, nil,
			map[string]string{"transactions": ChoiceRule}},
		{"a keep that names a portfolio", api.PortfolioDelete{Transactions: new("keep"), MoveTo: new(other.String())}, nil,
			map[string]string{"moveTo": "Only a move names a portfolio."}},
		{"a delete that names a portfolio", api.PortfolioDelete{Transactions: new("delete"), MoveTo: new(other.String())}, nil,
			map[string]string{"moveTo": "Only a move names a portfolio."}},
		{"a move with no portfolio", api.PortfolioDelete{Transactions: new("move")}, nil,
			map[string]string{"moveTo": "Choose the portfolio to move the transactions to."}},
		{"a move to a malformed id", api.PortfolioDelete{Transactions: new("move"), MoveTo: new("x")}, &uuid.UUID{},
			map[string]string{"moveTo": moveRule}},
		{"a move to itself", api.PortfolioDelete{Transactions: new("move"), MoveTo: new(id.String())}, &id,
			map[string]string{"moveTo": moveRule}},
		{"a keep", api.PortfolioDelete{Transactions: new("keep")}, nil, nil},
		{"a delete", api.PortfolioDelete{Transactions: new("delete")}, nil, nil},
		{"a move to another portfolio", api.PortfolioDelete{Transactions: new("move"), MoveTo: new(other.String())}, &other, nil},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			got, fields := CheckDeletePortfolio(c.req, id)
			if (got == nil) != (c.want == nil) || got != nil && *got != *c.want || !maps.Equal(fields, c.wantFields) {
				t.Errorf("CheckDeletePortfolio(%+v, %v) = %v, %v; want %v, %v", c.req, id, got, fields, c.want, c.wantFields)
			}
		})
	}
}
