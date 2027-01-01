package screens

import (
	"reflect"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/fx"
)

// DateFigures answers a plugin's read of an account's figures: the cash by currency, each holding with what it leaves
// out, and every sentence once.
func TestDateFiguresSaysWhatTheFiguresLeaveOut(t *testing.T) {
	t.Parallel()
	value := decimal.RequireFromString("60")
	cash := decimal.RequireFromString("50")
	f := format.For("en-GB")
	priceGap := fx.Missing{From: "USD", To: "EUR", Date: "2026-01-02"}
	holding := func(name, kind, currency, unvalued, plugin string, quantity string, reporting *figures.Amounts,
		unconverted *fx.Missing) figures.Valued {
		return figures.Valued{Instrument: api.Instrument{ID: uuid.New(), Name: name, Kind: kind, Symbol: name, Currency: currency},
			Quantity: decimal.RequireFromString(quantity), Unvalued: unvalued, Plugin: plugin,
			Reporting: reporting, Unconverted: unconverted}
	}
	in := figures.Breakdown{Date: "2026-01-02", Figures: figures.Figures{Value: value, Cash: cash},
		CashByCurrency: []figures.CurrencyCash{
			{Currency: "USD", Amount: decimal.RequireFromString("100")},
			{Currency: "EUR", Amount: cash, Value: &cash},
		},
		Holdings: []figures.Valued{
			// Valued: its value and cost are in reporting.
			holding("VWCE", "equity", "EUR", "", "", "3", &figures.Amounts{Cost: decimal.RequireFromString("30"), Value: &value}, nil),
			// No price, and left out whole for a missing rate of one of its rows' days: both sentences.
			holding("AAPL", "equity", "USD", "no price", "", "2", nil, nil),
			// Its kind's plugin gave it no value.
			holding("House", "property", "EUR", "the plugin said no", "estate", "1", nil, nil),
			// Left out whole, its rate named.
			holding("Bond", "bond", "USD", "", "", "1", nil, &priceGap),
			// A cost but no value on the date: its rate is missing, and said once though two holdings lack it.
			holding("Fund", "fund", "USD", "", "", "4", &figures.Amounts{Cost: decimal.RequireFromString("10")}, nil),
			holding("Fund 2", "fund", "USD", "", "", "2", &figures.Amounts{Cost: decimal.RequireFromString("5")}, nil),
		}}

	got := DateFigures(in, "EUR", f)
	if got.Date != "2026-01-02" || !got.Value.Equal(value) || !got.Cash.Equal(cash) {
		t.Errorf("the date, value or cash = %s %s %s, want 2026-01-02 %s %s", got.Date, got.Value, got.Cash, value, cash)
	}
	if len(got.CashByCurrency) != 2 || got.CashByCurrency[0].Value != nil || got.CashByCurrency[1].Value == nil {
		t.Errorf("the cash by currency = %+v, want USD without a value and EUR with one", got.CashByCurrency)
	}
	want := []string{
		"no USD/EUR rate on 2 Jan 2026",
		"no price for AAPL",
		"AAPL left out: no rate",
		"no value for House: the plugin said no",
		"House left out: no rate",
		"Bond left out: no USD/EUR rate on 2 Jan 2026",
	}
	if !reflect.DeepEqual(got.LeftOut, want) {
		t.Errorf("the sentences left out =\n%q\nwant\n%q", got.LeftOut, want)
	}
	if !got.Partial || len(got.Holdings) != 6 {
		t.Fatalf("the figures are partial %v with %d holdings, want partial with 6", got.Partial, len(got.Holdings))
	}
	for n, h := range got.Holdings {
		switch n {
		case 0:
			if h.Value == nil || !h.Value.Equal(value) || h.Cost == nil || !h.Cost.Equal(decimal.RequireFromString("30")) || h.Unvalued != "" {
				t.Errorf("the valued holding = %+v, want its value and cost and nothing unvalued", h)
			}
		case 4, 5:
			if h.Cost == nil || h.Value != nil || h.Unvalued != "no USD/EUR rate on 2 Jan 2026" {
				t.Errorf("the holding with a missing rate = %+v, want its cost and the missing rate", h)
			}
		}
	}
}
