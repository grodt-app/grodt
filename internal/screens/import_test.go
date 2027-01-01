package screens

import (
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/imports"
)

func TestImportScreenFormatsRows(t *testing.T) {
	t.Parallel()
	table := imports.Table{
		Headers: []string{"Date", "Type", "Symbol", "Quantity", "Price", "Amount", "Fee", "Currency"},
		Rows: [][]string{
			{"2024-01-15", "Buy", "VWCE", "10", "100", "", "1", "EUR"},
			{"2024-01-16", "Deposit", "", "", "", "2000", "", "EUR"},
			{"2024-01-17", "Exchange", "", "", "", "40000", "", "HUF"},
			{"2024-01-17", "Exchange", "", "", "", "100", "", "EUR"},
			{"2024-01-18", "Unknown", "", "", "", "", "", "EUR"},
			{"2024-01-19", "Buy", "NOPE", "1", "10", "", "", "EUR"},
		},
		Lines: []int{2, 3, 4, 5, 6, 7},
	}
	mapping := api.ImportMapping{
		Columns: api.ImportColumns{Date: "Date", Type: "Type", Instrument: "Symbol", Quantity: "Quantity",
			Price: "Price", Amount: "Amount", Fee: "Fee", Currency: "Currency"},
		Types:       map[string]string{"Buy": "buy", "Deposit": "deposit", "Exchange": "exchange"},
		Instruments: map[string]string{},
		DateOrder:   "dmy",
	}
	ctx := imports.PlanContext{Currency: "EUR", Instruments: []imports.Instrument{{ID: "vwce", Symbol: "VWCE", Currency: "EUR"}}}
	plan := imports.Plan(table, mapping, ctx)
	f := format.For("en-GB")
	out := Import(ImportInput{Format: f, Table: table, Mapping: mapping, Plan: plan})
	if len(out.Columns) != 8 || len(out.Sample) != 5 || out.Sample[0][2] != "VWCE" {
		t.Fatalf("columns %v sample %v", out.Columns, out.Sample)
	}
	if out.Settlement != "cash" || len(out.Rows) != 6 || out.TypeValues[0] != "Buy" {
		t.Fatalf("preview = %+v", out)
	}
	if out.Counts != (api.ImportCounts{Ready: 3, Problems: 2}) {
		t.Errorf("counts = %+v, want 3 ready and 2 problems", out.Counts)
	}
	buy := out.Rows[0]
	if buy.Line != 2 || buy.Status != "ready" || buy.Date == nil || *buy.Date != "15 Jan 2024" ||
		buy.Type == nil || *buy.Type != "buy" || buy.Instrument == nil || *buy.Instrument != "VWCE" ||
		buy.Quantity == nil || *buy.Quantity != "10" || buy.Amount == nil || *buy.Amount != f.Money(dec("1001"), "EUR") {
		t.Errorf("buy row = %+v", buy)
	}
	deposit := out.Rows[1]
	if deposit.Quantity != nil || deposit.Instrument != nil || deposit.Amount == nil ||
		*deposit.Amount != f.Money(dec("2000"), "EUR") {
		t.Errorf("deposit row = %+v", deposit)
	}
	exchange := out.Rows[2]
	wantExchange := f.Money(dec("40000"), "HUF") + " → " + f.Money(dec("100"), "EUR")
	if exchange.Status != "ready" || exchange.Amount == nil || *exchange.Amount != wantExchange {
		t.Errorf("exchange row = %+v, want amount %q", exchange, wantExchange)
	}
	paired := out.Rows[3]
	if paired.Status != "paired" || paired.Amount != nil || paired.Date == nil || *paired.Date != "17 Jan 2024" {
		t.Errorf("paired row = %+v, want status paired and no amount", paired)
	}
	unknown := out.Rows[5]
	if unknown.Status != "unknown-instrument" || unknown.Instrument != nil || unknown.Amount == nil ||
		*unknown.Amount != f.Money(dec("10"), "EUR") {
		t.Errorf("unknown instrument row = %+v", unknown)
	}
	if len(out.UnknownInstruments) != 1 || out.UnknownInstruments[0] != (api.ImportUnknownInstrument{Value: "NOPE", Count: 1}) {
		t.Errorf("unknown instruments = %+v", out.UnknownInstruments)
	}
}
