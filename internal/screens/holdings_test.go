package screens

import (
	"testing"

	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/fx"
)

// Holdings lists the holdings with units, each rounded at the API's edge, and each rate once.
func TestHoldingsListsTheHoldingsWithUnits(t *testing.T) {
	t.Parallel()
	i := instrument(xyz, "XYZ", "XYZ Corp", "USD")
	v := priced(i, "3", "50.123456789", "2026-11-02", "150.370370367", "150.370370367")
	v.Reporting.Return = ptr(dec("0.2"))
	v.Missing = []fx.Missing{{From: "USD", To: "EUR", Date: "2026-11-02"}}
	none := priced(instrument(abc, "ABC", "ABC Corp", "EUR"), "0", "10", "2026-11-02", "0", "0")
	got := Holdings(HoldingsInput{Valued: []figures.Valued{v, none}, AsOf: "2026-11-02", Currency: "EUR"})
	if len(got.Items) != 1 || got.Items[0].Instrument.Name != "XYZ Corp" {
		t.Fatalf("the holdings are %+v, want XYZ Corp alone", got.Items)
	}
	h := got.Items[0]
	if h.Native.Value.Amount.String() != "150.37" || h.Reporting.Cost.Amount.String() != "0" {
		t.Errorf("the holding's figures are %+v and %+v", h.Native, h.Reporting)
	}
	if h.Price == nil || h.Price.String() != "USD 50.123456789" || *h.PriceDate != "2026-11-02" || *h.PriceSource != "quote" {
		t.Errorf("the holding's price is %+v", h.Price)
	}
	if len(got.Incomplete) != 1 || got.Incomplete[0].From != "USD" || got.Incomplete[0].To != "EUR" || got.Incomplete[0].Date != "2026-11-02" {
		t.Errorf("the holdings are incomplete for %+v", got.Incomplete)
	}
}

// HoldingDetail lists a holding's open lots, oldest first, each in the instrument's currency.
func TestHoldingDetailListsTheLots(t *testing.T) {
	t.Parallel()
	i := instrument(xyz, "XYZ", "XYZ Corp", "EUR")
	v := priced(i, "4", "12.5", "2026-11-06", "50", "50")
	v.Holding = &figures.Holding{InstrumentID: xyz, Positions: []*figures.Position{
		{Key: figures.Key{Account: main, Portfolio: long}, Lots: []figures.Lot{
			{Opened: "2026-11-06", Quantity: dec("1"), Price: dec("12.5"), Cost: dec("12.5")},
			{Opened: "2026-11-03", Quantity: dec("3"), Price: dec("10.123456"), Cost: dec("30.37")},
		}},
	}}
	got := HoldingDetail(HoldingDetailInput{Valued: v, AsOf: "2026-11-06", Currency: "EUR"})
	if len(got.Lots) != 2 {
		t.Fatalf("the holding has %d lots, want 2", len(got.Lots))
	}
	if got.Lots[0].Opened != "2026-11-03" || got.Lots[0].Quantity.String() != "3" || got.Lots[0].Cost.String() != "EUR 30.37" {
		t.Errorf("the oldest lot is %+v", got.Lots[0])
	}
	if got.Lots[1].Opened != "2026-11-06" || got.Lots[1].Price.String() != "EUR 12.50" {
		t.Errorf("the newest lot is %+v", got.Lots[1])
	}
}
