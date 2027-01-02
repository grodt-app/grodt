package imports

import (
	"testing"
)

var planHeaders = []string{"Date", "Type", "Instrument", "Quantity", "Price", "Amount", "Fee", "Currency"}

func planMapping() Mapping {
	return Mapping{
		Columns: Columns{Date: "Date", Type: "Type", Instrument: "Instrument", Quantity: "Quantity",
			Price: "Price", Amount: "Amount", Fee: "Fee", Currency: "Currency"},
		Types: map[string]string{
			"Buy": "buy", "Sell": "sell", "Deposit": "deposit", "Withdrawal": "withdrawal",
			"Exchange": "exchange", "Ignore": "ignore", "Dividend": "income",
		},
		Instruments: map[string]string{},
		DateOrder:   "dmy",
	}
}

func planContext() PlanContext {
	return PlanContext{
		Currency:    "EUR",
		Instruments: []Instrument{{ID: "vwce", Symbol: "VWCE", Currency: "EUR"}},
	}
}

func planRows(rows ...[]string) Planned {
	t := Table{Headers: planHeaders, Rows: rows, Separator: ",", Lines: nil}
	return Plan(t, planMapping(), planContext())
}

func TestPlanSamples(t *testing.T) {
	t.Parallel()
	t.Run("broker-de has 23 ready rows, one paired exchange row, no problems", func(t *testing.T) {
		t.Parallel()
		table := readSample(t, "broker-de.csv")
		m := GuessMapping(table)
		plan := Plan(table, m, PlanContext{Currency: "EUR", Instruments: []Instrument{
			{ID: "vwce", Symbol: "IE00BK5BQT80", Currency: "EUR"},
			{ID: "dist", Symbol: "IE00B3RBWM25", Currency: "EUR"},
		}})
		if len(plan.Rows) != 24 {
			t.Fatalf("rows = %d, want 24", len(plan.Rows))
		}
		if plan.Counts != (Counts{Ready: 23}) {
			var got []string
			for _, r := range plan.Rows {
				got = append(got, r.Status+":"+r.TypeValue)
			}
			t.Errorf("counts = %+v, want 23 ready, no duplicates, ignored or problems; rows %v", plan.Counts, got)
		}
		if len(plan.Items) != 23 {
			t.Errorf("items = %d, want 23", len(plan.Items))
		}
		if plan.Settlement != SettlementCash {
			t.Errorf("settlement = %q, want cash", plan.Settlement)
		}
		if len(plan.UnknownInstruments) != 0 {
			t.Errorf("unknown instruments = %v, want none", plan.UnknownInstruments)
		}
		paired := 0
		for _, row := range plan.Rows {
			if row.Status == StatusPaired {
				paired++
			}
		}
		if paired != 1 {
			t.Errorf("paired rows = %d, want 1", paired)
		}
		// The two exchange rows are one transfer item, the out side first (neither amount is negative).
		var ex *Item
		for i := range plan.Items {
			if plan.Items[i].Kind == "exchange" {
				ex = &plan.Items[i]
			}
		}
		if ex == nil || ex.Amount != "40000" || ex.Currency != "HUF" || ex.ToAmount != "100" || ex.ToCurrency != "EUR" {
			t.Errorf("exchange item = %+v, want 40000 HUF to 100 EUR", ex)
		}
	})
	t.Run("broker-en has 12 ready rows and settles externally", func(t *testing.T) {
		t.Parallel()
		table := readSample(t, "broker-en.csv")
		m := GuessMapping(table)
		plan := Plan(table, m, PlanContext{Currency: "EUR", Instruments: []Instrument{
			{ID: "vwce", Symbol: "VWCE", Currency: "EUR"},
		}})
		if len(plan.Rows) != 12 || plan.Counts != (Counts{Ready: 12}) || len(plan.Items) != 12 {
			var got []string
			for _, r := range plan.Rows {
				got = append(got, r.Status+":"+r.TypeValue)
			}
			t.Errorf("rows %d counts %+v items %d, want 12 ready and 12 items; rows %v", len(plan.Rows), plan.Counts, len(plan.Items), got)
		}
		if plan.Settlement != SettlementExternal {
			t.Errorf("settlement = %q, want external", plan.Settlement)
		}
	})
}

func TestPlanStatuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		rows       [][]string
		ctx        *PlanContext
		wantStatus []string
		wantCounts Counts
	}{
		{
			name:       "ignored",
			rows:       [][]string{{"2024-01-02", "Ignore", "", "", "", "", "", "EUR"}},
			wantStatus: []string{StatusIgnored},
			wantCounts: Counts{Ignored: 1},
		},
		{
			name:       "no date",
			rows:       [][]string{{"", "Buy", "VWCE", "1", "10", "", "", "EUR"}},
			wantStatus: []string{StatusNoDate},
			wantCounts: Counts{Problems: 1},
		},
		{
			name:       "invalid date is no date",
			rows:       [][]string{{"31.02.2024", "Buy", "VWCE", "1", "10", "", "", "EUR"}},
			wantStatus: []string{StatusNoDate},
			wantCounts: Counts{Problems: 1},
		},
		{
			name:       "no type",
			rows:       [][]string{{"2024-01-02", "Unknown", "VWCE", "1", "10", "", "", "EUR"}},
			wantStatus: []string{StatusNoType},
			wantCounts: Counts{Problems: 1},
		},
		{
			name:       "buy without price is no number",
			rows:       [][]string{{"2024-01-02", "Buy", "VWCE", "1", "", "", "", "EUR"}},
			wantStatus: []string{StatusNoNumber},
			wantCounts: Counts{Problems: 1},
		},
		{
			name:       "deposit without a number is no number",
			rows:       [][]string{{"2024-01-02", "Deposit", "", "", "", "abc", "", "EUR"}},
			wantStatus: []string{StatusNoNumber},
			wantCounts: Counts{Problems: 1},
		},
		{
			name:       "buy of zero units is zero",
			rows:       [][]string{{"2024-01-02", "Buy", "VWCE", "0", "10", "", "", "EUR"}},
			wantStatus: []string{StatusZero},
			wantCounts: Counts{Problems: 1},
		},
		{
			name:       "unknown instrument",
			rows:       [][]string{{"2024-01-02", "Buy", "NOPE", "1", "10", "", "", "EUR"}},
			wantStatus: []string{StatusUnknownInstrument},
			wantCounts: Counts{Problems: 1},
		},
		{
			name: "several instruments of the symbol are unknown",
			rows: [][]string{{"2024-01-02", "Buy", "VWCE", "1", "10", "", "", "EUR"}},
			ctx: &PlanContext{Currency: "EUR", Instruments: []Instrument{
				{ID: "a", Symbol: "VWCE", Currency: "EUR"}, {ID: "b", Symbol: "vwce", Currency: "EUR"}}},
			wantStatus: []string{StatusUnknownInstrument},
			wantCounts: Counts{Problems: 1},
		},
		{
			name:       "wrong currency",
			rows:       [][]string{{"2024-01-02", "Buy", "VWCE", "1", "10", "", "", "USD"}},
			wantStatus: []string{StatusWrongCurrency},
			wantCounts: Counts{Problems: 1},
		},
		{
			name:       "unpaired exchange",
			rows:       [][]string{{"2024-01-02", "Exchange", "", "", "", "100", "", "EUR"}},
			wantStatus: []string{StatusUnpairedExchange},
			wantCounts: Counts{Problems: 1},
		},
		{
			name:       "ready buy takes absolute quantity and fee",
			rows:       [][]string{{"2024-01-02", "Buy", "vwce", "-2", "10", "", "-1", "EUR"}},
			wantStatus: []string{StatusReady},
			wantCounts: Counts{Ready: 1},
		},
		{
			name: "duplicate buy absorbs one existing",
			rows: [][]string{
				{"2024-01-02", "Buy", "VWCE", "1", "10", "", "", "EUR"},
				{"2024-01-02", "Buy", "VWCE", "1", "11", "", "", "EUR"},
			},
			ctx: &PlanContext{Currency: "EUR", Instruments: []Instrument{
				{ID: "vwce", Symbol: "VWCE", Currency: "EUR"}},
				Existing: []Existing{{Date: "2024-01-02", Type: "buy", InstrumentID: "vwce", Quantity: "1"}}},
			wantStatus: []string{StatusDuplicate, StatusReady},
			wantCounts: Counts{Ready: 1, Duplicates: 1},
		},
		{
			name: "duplicate deposit",
			rows: [][]string{{"2024-01-02", "Deposit", "", "", "", "100.00", "", "EUR"}},
			ctx: &PlanContext{Currency: "EUR", Existing: []Existing{
				{Date: "2024-01-02", Type: "deposit", Amount: "100", Currency: "EUR"}}},
			wantStatus: []string{StatusDuplicate},
			wantCounts: Counts{Duplicates: 1},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var plan Planned
			if tc.ctx != nil {
				plan = Plan(Table{Headers: planHeaders, Rows: tc.rows}, planMapping(), *tc.ctx)
			} else {
				plan = planRows(tc.rows...)
			}
			if len(plan.Rows) != len(tc.wantStatus) {
				t.Fatalf("rows = %d, want %d", len(plan.Rows), len(tc.wantStatus))
			}
			for i, want := range tc.wantStatus {
				if plan.Rows[i].Status != want {
					t.Errorf("row %d status = %q, want %q", i, plan.Rows[i].Status, want)
				}
			}
			if plan.Counts != tc.wantCounts {
				t.Errorf("counts = %+v, want %+v", plan.Counts, tc.wantCounts)
			}
		})
	}
}

func TestPlanIgnoresAnInstrumentMappedToIgnore(t *testing.T) {
	t.Parallel()
	m := planMapping()
	m.Instruments = map[string]string{"NOPE": "ignore", "VWCE": "ignore"}
	plan := Plan(Table{Headers: planHeaders, Rows: [][]string{
		{"2024-01-02", "Buy", "NOPE", "1", "10", "", "", "EUR"},
		{"2024-01-02", "Buy", "VWCE", "1", "10", "", "", "EUR"},
		{"2024-01-02", "Deposit", "", "", "", "100", "", "EUR"},
	}}, m, planContext())
	if len(plan.Rows) != 3 || plan.Rows[0].Status != StatusIgnored || plan.Rows[1].Status != StatusIgnored ||
		plan.Rows[2].Status != StatusReady {
		t.Fatalf("rows = %+v, want two ignored rows and one ready", plan.Rows)
	}
	if plan.Counts != (Counts{Ready: 1, Ignored: 2}) || len(plan.Items) != 1 || len(plan.UnknownInstruments) != 0 {
		t.Errorf("counts = %+v items = %+v unknown = %+v, want ready 1, ignored 2, one item", plan.Counts, plan.Items, plan.UnknownInstruments)
	}
}

func TestPlanBuyFieldsAndItem(t *testing.T) {
	t.Parallel()
	plan := planRows([]string{"2024-01-02", "Buy", "vwce", "-2", "10", "", "-1", "EUR"})
	row := plan.Rows[0]
	if row.Date != "2024-01-02" || row.Type != "buy" || row.InstrumentID != "vwce" || row.InstrumentSymbol != "VWCE" ||
		row.Quantity != "2" || row.Price != "10" || row.Fee != "1" || row.Currency != "EUR" {
		t.Errorf("row = %+v", row)
	}
	if len(plan.Items) != 1 {
		t.Fatalf("items = %+v, want 1", plan.Items)
	}
	it := plan.Items[0]
	if it.Kind != "buy" || it.Line != 2 || it.InstrumentID != "vwce" || it.Quantity != "2" || it.Price != "10" ||
		it.Fee != "1" || it.Currency != "EUR" {
		t.Errorf("item = %+v", it)
	}
}

func TestPlanDepositAmountFallbackAndFee(t *testing.T) {
	t.Parallel()
	t.Run("amount, then price, then quantity", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name string
			row  []string
			want string
		}{
			{"amount", []string{"2024-01-02", "Deposit", "", "5", "10", "100", "", "EUR"}, "100"},
			{"price", []string{"2024-01-02", "Deposit", "", "", "200", "", "", "EUR"}, "200"},
			{"quantity", []string{"2024-01-02", "Deposit", "", "300", "", "", "", "EUR"}, "300"},
		} {
			plan := planRows(tc.row)
			if plan.Rows[0].Status != StatusReady || plan.Rows[0].Amount != tc.want {
				t.Errorf("%s: plan = %+v, want ready amount %s", tc.name, plan.Rows[0], tc.want)
			}
		}
	})
	t.Run("non-zero fee adds a fee item after the deposit", func(t *testing.T) {
		t.Parallel()
		plan := planRows([]string{"2024-01-02", "Deposit", "", "", "", "100", "2.5", "EUR"})
		if len(plan.Items) != 2 {
			t.Fatalf("items = %+v, want 2", plan.Items)
		}
		if plan.Items[0].Kind != "deposit" || plan.Items[0].Amount != "100" || plan.Items[0].Currency != "EUR" ||
			plan.Items[1].Kind != "fee" || plan.Items[1].Amount != "2.5" || plan.Items[1].Line != 2 ||
			plan.Items[1].Currency != "EUR" {
			t.Errorf("items = %+v, want deposit 100 then fee 2.5 EUR", plan.Items)
		}
	})
	t.Run("zero fee adds no fee item", func(t *testing.T) {
		t.Parallel()
		plan := planRows([]string{"2024-01-02", "Deposit", "", "", "", "100", "0", "EUR"})
		if len(plan.Items) != 1 {
			t.Errorf("items = %+v, want only the deposit", plan.Items)
		}
	})
}

func TestPlanIncome(t *testing.T) {
	t.Parallel()
	income := func(instrumentID, amount, currency string) Item {
		return Item{Line: 2, Kind: "income", Date: "2024-03-01", InstrumentID: instrumentID, Amount: amount, Currency: currency}
	}
	for _, tc := range []struct {
		name             string
		row              []string
		existing         []Existing
		wantStatus       string
		wantInstrumentID string
		wantAmount       string
		wantItems        []Item
	}{
		{
			name:             "dividend of the instrument is ready",
			row:              []string{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "", "EUR"},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantItems:        []Item{income("vwce", "12.34", "EUR")},
		},
		{
			name:             "negative amount is taken absolute",
			row:              []string{"2024-03-01", "Dividend", "VWCE", "", "", "-12.34", "", "EUR"},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantItems:        []Item{income("vwce", "12.34", "EUR")},
		},
		{
			name:             "trailing zero is dropped",
			row:              []string{"2024-03-01", "Dividend", "VWCE", "", "", "12.340", "", "EUR"},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantItems:        []Item{income("vwce", "12.34", "EUR")},
		},
		{
			name:             "amount from quantity times price",
			row:              []string{"2026-01-29", "Dividend", "VWCE", "100", "0.35", "", "", "EUR"},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantAmount:       "35",
			wantItems:        []Item{{Line: 2, Kind: "income", Date: "2026-01-29", InstrumentID: "vwce", Amount: "35", Currency: "EUR"}},
		},
		{
			name:             "fee is subtracted from quantity times price",
			row:              []string{"2026-01-29", "Dividend", "VWCE", "100", "0.35", "", "5.25", "EUR"},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantAmount:       "35",
			wantItems:        []Item{{Line: 2, Kind: "income", Date: "2026-01-29", InstrumentID: "vwce", Amount: "29.75", Currency: "EUR"}},
		},
		{
			name:             "price only falls back to price",
			row:              []string{"2026-01-29", "Dividend", "VWCE", "", "0.35", "", "", "EUR"},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantAmount:       "0.35",
			wantItems:        []Item{{Line: 2, Kind: "income", Date: "2026-01-29", InstrumentID: "vwce", Amount: "0.35", Currency: "EUR"}},
		},
		{
			name:             "amount cell wins over quantity times price",
			row:              []string{"2026-01-29", "Dividend", "VWCE", "100", "0.35", "40", "", "EUR"},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantAmount:       "40",
			wantItems:        []Item{{Line: 2, Kind: "income", Date: "2026-01-29", InstrumentID: "vwce", Amount: "40", Currency: "EUR"}},
		},
		{
			name:       "empty symbol has no instrument",
			row:        []string{"2024-03-01", "Dividend", "", "", "", "12.34", "", "EUR"},
			wantStatus: StatusReady,
			wantItems:  []Item{income("", "12.34", "EUR")},
		},
		{
			name:       "unknown symbol is unknown instrument",
			row:        []string{"2024-03-01", "Dividend", "XYZ", "", "", "12.34", "", "EUR"},
			wantStatus: StatusUnknownInstrument,
		},
		{
			name:       "no amount, price or quantity is no number",
			row:        []string{"2024-03-01", "Dividend", "VWCE", "", "", "", "", "EUR"},
			wantStatus: StatusNoNumber,
		},
		{
			name:       "zero amount is zero",
			row:        []string{"2024-03-01", "Dividend", "VWCE", "", "", "0", "", "EUR"},
			wantStatus: StatusZero,
		},
		{
			name:             "a fee is subtracted from the income",
			row:              []string{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "1.85", "EUR"},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantItems:        []Item{income("vwce", "10.49", "EUR")},
		},
		{
			name:             "a negative fee is taken absolute",
			row:              []string{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "-1.85", "EUR"},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantItems:        []Item{income("vwce", "10.49", "EUR")},
		},
		{
			name:             "a zero fee leaves the income unchanged",
			row:              []string{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "0", "EUR"},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantItems:        []Item{income("vwce", "12.34", "EUR")},
		},
		{
			name:       "a fee equal to the income is zero",
			row:        []string{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "12.34", "EUR"},
			wantStatus: StatusZero,
		},
		{
			name:       "a fee above the income is zero",
			row:        []string{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "20", "EUR"},
			wantStatus: StatusZero,
		},
		{
			name:             "foreign currency dividend is ready",
			row:              []string{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "", "USD"},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantItems:        []Item{income("vwce", "12.34", "USD")},
		},
		{
			name:             "an existing income is a duplicate",
			row:              []string{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "", "EUR"},
			existing:         []Existing{{Date: "2024-03-01", Type: "income", InstrumentID: "vwce", Amount: "12.34", Currency: "EUR"}},
			wantStatus:       StatusDuplicate,
			wantInstrumentID: "vwce",
		},
		{
			name:             "an existing income of no instrument is not a duplicate",
			row:              []string{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "", "EUR"},
			existing:         []Existing{{Date: "2024-03-01", Type: "income", InstrumentID: "", Amount: "12.34", Currency: "EUR"}},
			wantStatus:       StatusReady,
			wantInstrumentID: "vwce",
			wantItems:        []Item{income("vwce", "12.34", "EUR")},
		},
		{
			name:             "a duplicate matches the net amount",
			row:              []string{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "1.85", "EUR"},
			existing:         []Existing{{Date: "2024-03-01", Type: "income", InstrumentID: "vwce", Amount: "10.49", Currency: "EUR"}},
			wantStatus:       StatusDuplicate,
			wantInstrumentID: "vwce",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := planContext()
			ctx.Existing = tc.existing
			plan := Plan(Table{Headers: planHeaders, Rows: [][]string{tc.row}}, planMapping(), ctx)
			if len(plan.Rows) != 1 {
				t.Fatalf("rows = %+v, want 1", plan.Rows)
			}
			row := plan.Rows[0]
			if row.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", row.Status, tc.wantStatus)
			}
			if row.Type != "income" {
				t.Errorf("type = %q, want income", row.Type)
			}
			if row.InstrumentID != tc.wantInstrumentID {
				t.Errorf("instrument = %q, want %q", row.InstrumentID, tc.wantInstrumentID)
			}
			if tc.wantAmount != "" && row.Amount != tc.wantAmount {
				t.Errorf("row amount = %q, want %q", row.Amount, tc.wantAmount)
			}
			if len(plan.Items) != len(tc.wantItems) {
				t.Fatalf("items = %+v, want %+v", plan.Items, tc.wantItems)
			}
			for i, want := range tc.wantItems {
				if plan.Items[i] != want {
					t.Errorf("item %d = %+v, want %+v", i, plan.Items[i], want)
				}
			}
		})
	}
}

func TestPlanExchangePairing(t *testing.T) {
	t.Parallel()
	t.Run("neither negative: the first row is out", func(t *testing.T) {
		t.Parallel()
		plan := planRows(
			[]string{"2024-01-02", "Exchange", "", "", "", "40000", "", "HUF"},
			[]string{"2024-01-02", "Exchange", "", "", "", "100", "", "EUR"},
		)
		if plan.Rows[0].Status != StatusReady || plan.Rows[1].Status != StatusPaired || !plan.Rows[0].Out {
			t.Fatalf("rows = %+v", plan.Rows)
		}
		if len(plan.Items) != 1 || plan.Items[0].Kind != "exchange" || plan.Items[0].Amount != "40000" ||
			plan.Items[0].Currency != "HUF" || plan.Items[0].ToAmount != "100" || plan.Items[0].ToCurrency != "EUR" ||
			plan.Items[0].Line != 2 {
			t.Errorf("items = %+v", plan.Items)
		}
	})
	t.Run("second negative: the second row is out", func(t *testing.T) {
		t.Parallel()
		plan := planRows(
			[]string{"2024-01-02", "Exchange", "", "", "", "100", "", "EUR"},
			[]string{"2024-01-02", "Exchange", "", "", "", "-40000", "", "HUF"},
		)
		if plan.Rows[0].Status != StatusPaired || plan.Rows[1].Status != StatusReady || !plan.Rows[1].Out {
			t.Fatalf("rows = %+v", plan.Rows)
		}
		if len(plan.Items) != 1 || plan.Items[0].Amount != "40000" || plan.Items[0].Currency != "HUF" ||
			plan.Items[0].ToAmount != "100" || plan.Items[0].ToCurrency != "EUR" || plan.Items[0].Line != 2 {
			t.Errorf("items = %+v", plan.Items)
		}
	})
	t.Run("both negative: the first row is out", func(t *testing.T) {
		t.Parallel()
		plan := planRows(
			[]string{"2024-01-02", "Exchange", "", "", "", "-40000", "", "HUF"},
			[]string{"2024-01-02", "Exchange", "", "", "", "-100", "", "EUR"},
		)
		if !plan.Rows[0].Out || plan.Rows[0].Status != StatusReady || plan.Rows[1].Status != StatusPaired {
			t.Errorf("rows = %+v", plan.Rows)
		}
	})
	t.Run("different dates do not pair", func(t *testing.T) {
		t.Parallel()
		plan := planRows(
			[]string{"2024-01-02", "Exchange", "", "", "", "40000", "", "HUF"},
			[]string{"2024-01-03", "Exchange", "", "", "", "100", "", "EUR"},
		)
		if plan.Rows[0].Status != StatusUnpairedExchange || plan.Rows[1].Status != StatusUnpairedExchange ||
			plan.Counts.Problems != 2 {
			t.Errorf("rows = %+v counts %+v", plan.Rows, plan.Counts)
		}
	})
	t.Run("same currency does not pair", func(t *testing.T) {
		t.Parallel()
		plan := planRows(
			[]string{"2024-01-02", "Exchange", "", "", "", "40000", "", "EUR"},
			[]string{"2024-01-02", "Exchange", "", "", "", "100", "", "EUR"},
		)
		if plan.Rows[0].Status != StatusUnpairedExchange || plan.Rows[1].Status != StatusUnpairedExchange {
			t.Errorf("rows = %+v", plan.Rows)
		}
	})
	t.Run("a fee on either row adds a fee transaction in that row's currency", func(t *testing.T) {
		t.Parallel()
		plan := planRows(
			[]string{"2024-01-02", "Exchange", "", "", "", "40000", "1", "HUF"},
			[]string{"2024-01-02", "Exchange", "", "", "", "100", "2", "EUR"},
		)
		if len(plan.Items) != 3 {
			t.Fatalf("items = %+v, want 3", plan.Items)
		}
		if plan.Items[0].Kind != "exchange" || plan.Items[1].Kind != "fee" || plan.Items[1].Currency != "HUF" ||
			plan.Items[1].Amount != "1" || plan.Items[2].Kind != "fee" || plan.Items[2].Currency != "EUR" ||
			plan.Items[2].Amount != "2" {
			t.Errorf("items = %+v", plan.Items)
		}
	})
	t.Run("an existing exchange makes the pair duplicate", func(t *testing.T) {
		t.Parallel()
		ctx := planContext()
		ctx.Existing = []Existing{
			{Date: "2024-01-02", Type: "transferOut", Amount: "40000", Currency: "HUF", TransferID: "t1"},
			{Date: "2024-01-02", Type: "transferIn", Amount: "100", Currency: "EUR", TransferID: "t1"},
		}
		plan := Plan(Table{Headers: planHeaders, Rows: [][]string{
			{"2024-01-02", "Exchange", "", "", "", "40000", "", "HUF"},
			{"2024-01-02", "Exchange", "", "", "", "100", "", "EUR"},
		}}, planMapping(), ctx)
		if plan.Rows[0].Status != StatusDuplicate || plan.Rows[1].Status != StatusPaired ||
			plan.Counts != (Counts{Duplicates: 1}) || len(plan.Items) != 0 {
			t.Errorf("plan = %+v, want duplicate pair and no items", plan)
		}
	})
}

func TestPlanSettlement(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		rows [][]string
		want string
	}{
		{"buy only is external", [][]string{
			{"2024-01-02", "Buy", "VWCE", "1", "10", "", "", "EUR"}}, SettlementExternal},
		{"a deposit makes trades cash", [][]string{
			{"2024-01-02", "Buy", "VWCE", "1", "10", "", "", "EUR"},
			{"2024-01-03", "Deposit", "", "", "", "100", "", "EUR"}}, SettlementCash},
		{"an ignored deposit does not", [][]string{
			{"2024-01-02", "Buy", "VWCE", "1", "10", "", "", "EUR"},
			{"2024-01-03", "Ignore", "", "", "", "100", "", "EUR"}}, SettlementExternal},
		{"a withdrawal with a problem still makes trades cash", [][]string{
			{"2024-01-02", "Buy", "VWCE", "1", "10", "", "", "EUR"},
			{"", "Withdrawal", "", "", "", "100", "", "EUR"}}, SettlementCash},
		{"income only is external", [][]string{
			{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "", "EUR"}}, SettlementExternal},
		{"income with a deposit is cash", [][]string{
			{"2024-03-01", "Dividend", "VWCE", "", "", "12.34", "", "EUR"},
			{"2024-03-02", "Deposit", "", "", "", "100", "", "EUR"}}, SettlementCash},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := planRows(tc.rows...).Settlement; got != tc.want {
				t.Errorf("settlement = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPlanUnknownInstrumentsCounts(t *testing.T) {
	t.Parallel()
	plan := planRows(
		[]string{"2024-01-02", "Buy", "AAA", "1", "10", "", "", "EUR"},
		[]string{"2024-01-03", "Buy", "BBB", "1", "10", "", "", "EUR"},
		[]string{"2024-01-04", "Buy", "AAA", "1", "10", "", "", "EUR"},
	)
	if len(plan.UnknownInstruments) != 2 || plan.UnknownInstruments[0] != (UnknownInstrument{Value: "AAA", Count: 2}) ||
		plan.UnknownInstruments[1] != (UnknownInstrument{Value: "BBB", Count: 1}) {
		t.Errorf("unknown = %+v", plan.UnknownInstruments)
	}
}

func TestPlanMappingInstrumentMustBeOneOfTheUsers(t *testing.T) {
	t.Parallel()
	m := planMapping()
	m.Instruments = map[string]string{"VWCE": "00000000-0000-7000-8000-00000000ffff"}
	plan := Plan(Table{Headers: planHeaders, Rows: [][]string{
		{"2024-01-02", "Buy", "VWCE", "1", "10", "", "", "EUR"},
	}}, m, planContext())
	if plan.Rows[0].Status != StatusUnknownInstrument || plan.Counts.Problems != 1 {
		t.Errorf("plan = %+v, want unknown-instrument for a mapping id not among the user's instruments", plan)
	}
}
