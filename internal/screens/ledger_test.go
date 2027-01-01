package screens

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/ledger"
)

// CheckPeriod is the first day of a period that ends today, and the message of one it does not know.
func TestCheckPeriod(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ period, today, want, problem string }{
		{"year", "2026-11-21", "2026-01-01", ""},
		{"year", "2026-01-01", "2026-01-01", ""},
		{"12m", "2026-11-21", "2025-11-22", ""},
		{"12m", "2026-12-31", "2026-01-01", ""},
		{"12m", "2028-02-28", "2027-03-01", ""}, // the day after is 29 February, which 2027 lacks
		{"12m", "2028-02-29", "2027-03-01", ""},
		{"12m", "2027-02-28", "2026-03-01", ""},
		{"week", "2026-11-21", "", `is not "year" or "12m".`},
	} {
		got, problem := CheckPeriod(tc.period, tc.today)
		if got != tc.want || problem != tc.problem {
			t.Errorf("CheckPeriod(%s, %s) = %s, %q; want %s, %q", tc.period, tc.today, got, problem, tc.want, tc.problem)
		}
	}
}

// Transactions groups a page by month, newest first, each row with its date, symbol, the other side, how a sale or an
// income settled outside ("Paid out", never "Paid from outside") and its amount signed by its direction.
func TestTransactionsGroupsByMonth(t *testing.T) {
	t.Parallel()
	out := Transactions(TransactionsInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Items: []api.Transaction{
		{ID: uuid.NewV7(), AccountID: main, Type: ledger.TransferOut, Date: "2026-11-04", InstrumentID: &xyz, Quantity: ptr(dec("1")),
			Counterpart: &api.Counterpart{ID: uuid.NewV7(), AccountID: swissAccount}, Amount: api.Money{Amount: dec("1"), Currency: "EUR"}},
		{ID: uuid.NewV7(), AccountID: main, Type: ledger.Buy, Date: "2026-11-02", InstrumentID: &xyz, Settlement: ledger.SettlementExternal,
			Amount: api.Money{Amount: dec("201"), Currency: "EUR"}},
		{ID: uuid.NewV7(), AccountID: main, Type: ledger.Deposit, Date: "2026-10-15",
			Amount: api.Money{Amount: dec("1234.5"), Currency: "EUR"}},
	}})
	if len(out.Months) != 2 || out.Months[0].Title != "November 2026" || out.Months[1].Title != "October 2026" {
		t.Fatalf("the months are %+v", out.Months)
	}
	if want := "transferOut: 4 Nov 2026 · to Swiss · Swissquote | −1 XYZ"; rowLine(out.Months[0].Rows[0]) != want {
		t.Errorf("the transfer row is %s, want %s", rowLine(out.Months[0].Rows[0]), want)
	}
	if want := "buy: 2 Nov 2026 · XYZ | −€201.00"; rowLine(out.Months[0].Rows[1]) != want {
		t.Errorf("the buy row is %s, want %s", rowLine(out.Months[0].Rows[1]), want)
	}
	if want := "deposit: 15 Oct 2026 | +€1,234.50"; rowLine(out.Months[1].Rows[0]) != want {
		t.Errorf("the deposit row is %s, want %s", rowLine(out.Months[1].Rows[0]), want)
	}
}

// rowLine is a transaction row as "<type>: <detail> | <amount>".
func rowLine(r api.TransactionRow) string { return r.Type + ": " + r.Detail + " | " + r.Amount }

// The Transaction screen formats one transaction's figures, names its places, and keeps its exact values for the
// edit form.
func TestTransactionShowsOneTransaction(t *testing.T) {
	t.Parallel()
	tx := api.Transaction{ID: uuid.NewV7(), AccountID: main, PortfolioID: &long, Type: ledger.Buy, Date: "2026-11-02",
		InstrumentID: &xyz, Quantity: ptr(dec("2")), Price: ptr(dec("123.456789")), Fees: ptr(dec("1.5")),
		Amount: api.Money{Amount: dec("248.41"), Currency: "EUR"}, Settlement: ledger.SettlementExternal}
	got := Transaction(TransactionInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Transaction: tx})
	if got.Amount != "−€248.41" || got.Date != "2 Nov 2026" || got.Account.Name != "Main · Erste" || got.Portfolio == nil || got.Portfolio.Name != "Long" {
		t.Errorf("the screen is %+v", got)
	}
	if got.Instrument == nil || got.Instrument.Name != "XYZ · XYZ Corp" || got.Quantity == nil || *got.Quantity != "2" {
		t.Errorf("the instrument or quantity is %+v, %v", got.Instrument, got.Quantity)
	}
	if got.Price == nil || *got.Price != "€123.4568" || got.Fees == nil || *got.Fees != "€1.50" || got.Units {
		t.Errorf("the price, fees or units are %v, %v, %v", got.Price, got.Fees, got.Units)
	}
	if got.Form.Transaction.ID != tx.ID || got.Form.Instrument == nil {
		t.Errorf("the form is %+v", got.Form)
	}
}

// The Transaction screen of an exchange's in row has its two amounts, out first, as its exchange.
func TestTransactionScreenShowsAnExchange(t *testing.T) {
	t.Parallel()
	paid := api.Money{Amount: dec("40000"), Currency: "HUF"}
	gotAmount := api.Money{Amount: dec("100.12"), Currency: "EUR"}
	tx := api.Transaction{ID: uuid.NewV7(), AccountID: main, PortfolioID: &long, Type: ledger.TransferIn, Date: "2026-11-06",
		Amount: gotAmount, Counterpart: &api.Counterpart{ID: uuid.NewV7(), AccountID: main, PortfolioID: &long, Amount: paid}}
	got := Transaction(TransactionInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Transaction: tx})
	f := format.For("en-GB")
	want := f.Money(paid.Amount, paid.Currency) + " → " + f.Money(gotAmount.Amount, gotAmount.Currency)
	if got.Exchange == nil || *got.Exchange != want {
		t.Errorf("the exchange is %v, want %q", got.Exchange, want)
	}
	// An exchange in one place has no other side to show.
	if got.Counterpart != nil {
		t.Errorf("an exchange in one place has counterpart %+v, want nil", got.Counterpart)
	}
	// One in another account still names it.
	overThere := tx
	overThere.Counterpart = &api.Counterpart{ID: uuid.NewV7(), AccountID: franken, Amount: paid}
	if got := Transaction(TransactionInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Transaction: overThere}); got.Counterpart == nil ||
		got.Counterpart.ID != overThere.Counterpart.ID {
		t.Errorf("an exchange in another account has counterpart %+v, want %s", got.Counterpart, overThere.Counterpart.ID)
	}
	plain := api.Transaction{ID: uuid.NewV7(), AccountID: main, Type: ledger.TransferIn, Date: "2026-11-06",
		Amount:      api.Money{Amount: dec("100"), Currency: "EUR"},
		Counterpart: &api.Counterpart{ID: uuid.NewV7(), AccountID: franken, Amount: api.Money{Amount: dec("100"), Currency: "EUR"}}}
	if got := Transaction(TransactionInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Transaction: plain}); got.Exchange != nil {
		t.Errorf("a plain transfer has exchange %q, want null", *got.Exchange)
	}
}

// A transfer of units shows its quantity as its amount and no quantity of its own.
func TestTransactionShowsATransferOfUnits(t *testing.T) {
	t.Parallel()
	tx := api.Transaction{ID: uuid.NewV7(), AccountID: main, PortfolioID: &long, Type: ledger.TransferIn, Date: "2026-11-04",
		InstrumentID: &xyz, Quantity: ptr(dec("1")), Amount: api.Money{Amount: dec("100"), Currency: "EUR"}}
	got := Transaction(TransactionInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Transaction: tx})
	if !got.Units || got.Amount != "+1 XYZ" || got.Quantity != nil {
		t.Errorf("the transfer of units is %+v", got)
	}
}

// Data and jobs: the freshness of the stored data, and each job with its schedule, state, last result and what its
// active run waits for, its times in the user's time zone and locale.
func TestJobsShowsTheDataAndTheJobs(t *testing.T) {
	t.Parallel()
	now, err := time.Parse(time.RFC3339, "2026-11-20T17:00:00+01:00")
	if err != nil {
		t.Fatal(err)
	}
	finished := now.Add(-time.Hour)
	schedule := "15 3 * * *"
	zone := "UTC"
	got := Jobs(JobsInput{Base: Base{Format: format.For("en-GB")}, TimeZone: ptr("Europe/Budapest"), Now: now,
		Status: api.DataStatus{FXDate: ptr("2026-11-20"), Quotes: []api.KindQuotes{{Kind: ledger.Equity, OldestDate: ptr("2026-11-02")}}},
		Jobs: []api.Job{
			{ID: "housekeeping", Scope: "system", Schedule: &schedule, TimeZone: zone,
				Last: &api.JobRun{State: jobs.StateSucceeded, FinishedAt: &finished, Summary: ptr("3 rows")}},
			{ID: "fx", Scope: "system", Active: &api.JobRun{State: jobs.StateWaiting, RunAt: now.Add(time.Hour), Reason: ptr("no rate published yet")}},
		}})
	if want := "Exchange rates up to 20 Nov 2026\nEquities you hold: prices up to 2 Nov 2026"; dataLines(got.Data) != want {
		t.Errorf("the data is\n%s\nwant\n%s", dataLines(got.Data), want)
	}
	if len(got.Jobs) != 2 {
		t.Fatalf("the jobs are %+v", got.Jobs)
	}
	if got.Jobs[0].State != "succeeded" || !strings.HasPrefix(got.Jobs[0].Note, "Schedule 15 3 * * * (UTC). Last run ") ||
		!strings.HasSuffix(got.Jobs[0].Note, ": Succeeded. 3 rows") {
		t.Errorf("the housekeeping row is %+v", got.Jobs[0])
	}
	if got.Jobs[1].State != "waiting" || got.Jobs[1].Error == nil || !strings.HasPrefix(*got.Jobs[1].Error, "Waiting until ") {
		t.Errorf("the fx row is %+v", got.Jobs[1])
	}
	if got.Busy {
		t.Error("with no run due or running the screen is busy")
	}
}

// dataLines are the data lines as text.
func dataLines(lines []api.ScreenLine) string {
	var out []string
	for _, l := range lines {
		out = append(out, l.Text)
	}
	return strings.Join(out, "\n")
}
