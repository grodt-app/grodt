package acceptance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// A plugin reads the rows of any account of its owner that the core's figures count as paid in or withdrawn for that
// account, between two dates, in a currency it chooses: deposits, transfers in from another
// account and buys paid from outside; withdrawals, transfers out to another account, and sales and income paid out.
// A transfer between two portfolios of the account is neither. Each is converted at its day's rate, and a transfer of
// units carries the cost of the units it moved. Their sums over all dates are the Account screen's hero figures.
// Another user's account and an unknown id are not found; a call for no owner has no ledger. A job's call
// paid-in-and-withdrawn calls Call.PaidInAndWithdrawn too (see testdata/probe).

// mustPaidInAndWithdrawn is the rows of the account in currency from from to to, failing unless it answers them.
func mustPaidInAndWithdrawn(t *testing.T, c *client, id, account, currency, from, to string) sdk.PaidInAndWithdrawn {
	t.Helper()
	p := route[sdk.PaidInAndWithdrawn](t, c, id, "paid-in-and-withdrawn",
		wire.PaidInAndWithdrawnRequest{AccountID: account, Currency: currency, From: from, To: to})
	if p.Account.ID == "" {
		t.Fatalf("the rows paid in and withdrawn of %s in %s from %s to %s name no account: %+v", account, currency, from, to, p)
	}
	return p
}

// describeMoneyRows writes p's rows one a line, each id written by ids, then what is left out, and returns the sums of the
// rows' converted amounts paid in and withdrawn.
func describeMoneyRows(p sdk.PaidInAndWithdrawn, ids *strings.Replacer) (string, decimal.Decimal, decimal.Decimal) {
	lines := []string{fmt.Sprintf("%s from %s to %s in %s, partial %v", p.Account.Name, p.From, p.To, p.Currency, p.Partial)}
	paidIn, withdrawn := decimal.Zero, decimal.Zero
	for _, r := range p.Rows {
		counted := "withdrawn"
		if r.PaidIn {
			counted = "paidIn"
		}
		line := fmt.Sprintf("  %s %s %s %s: %s %s = %s", r.Date, ids.Replace(r.ID), r.Type, counted, r.Amount.Amount,
			r.Amount.Currency, orNone(r.Value))
		if r.Unconverted != "" {
			line += fmt.Sprintf(" (%s)", r.Unconverted)
		}
		if a := r.OtherAccount; a != nil {
			line += fmt.Sprintf(", with %s (%s) at %s", a.Name, ids.Replace(a.ID), a.Brokerage)
		}
		if u := r.Units; u != nil {
			line += fmt.Sprintf(", %s %s %s %s (%s) costing %s %s = %s", u.Quantity, u.Symbol, u.Kind, u.Name,
				ids.Replace(u.InstrumentID), u.Cost, u.Currency, orNone(u.CostValue))
			if u.Unconverted != "" {
				line += fmt.Sprintf(" (%s)", u.Unconverted)
			}
		}
		lines = append(lines, line)
		if r.Value != nil && r.PaidIn {
			paidIn = paidIn.Add(*r.Value)
		} else if r.Value != nil {
			withdrawn = withdrawn.Add(*r.Value)
		}
	}
	for _, l := range p.LeftOut {
		lines = append(lines, "  left out: "+l)
	}
	return strings.Join(lines, "\n"), paidIn, withdrawn
}

func TestAPluginReadsAnAccountsRowsPaidInAndWithdrawn(t *testing.T) {
	t.Parallel()
	folder := probeWithKinds(t, probeBond)
	apitest.WithTestJobs(t, envSetter(t))
	editManifest(t, folder, func(m map[string]any) {
		m["jobs"] = map[string]any{"refresh": map[string]any{"scope": "system"}, "mine": map[string]any{"scope": "owner"}}
	})
	srv, c := start(t) // its fx job reaches no rates service: only the rates put here
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	enable(t, c, "probe")

	// Forints a euro: 400 in June, 390 in July, 380 from August; none in May.
	dbtest.PutRates(t, openData(t, srv.DataDir), "HUF", "2026-05-25", "2026-06-30", "400")
	dbtest.PutRates(t, openData(t, srv.DataDir), "HUF", "2026-07-01", "2026-07-31", "390")
	dbtest.PutRates(t, openData(t, srv.DataDir), "HUF", "2026-08-01", today, "380")
	xyz := addInstrument(t, srv, "equity", "XYZ", "XETR", "EUR", "XYZ Corp")

	erste := apitest.AddBrokerage(t, c, "Erste")
	tbsz := apitest.AddAccount(t, c, erste, "TBSZ", "HUF")
	other := apitest.AddAccount(t, c, erste, "Other", "EUR")
	growth := apitest.AddPortfolio(t, c, "Growth", "HUF")
	income := apitest.AddPortfolio(t, c, "Income", "HUF")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", other, nil, "2026-06-01", "1000", "EUR", ""))
	apitest.PostTransaction(t, c, apitest.Trade("buy", other, nil, "2026-06-08", xyz, "2", "45", "external"))

	// Paid in: a deposit with no rate that day, two deposits, a buy paid from outside, a cash transfer from Other and
	// units from Other. Withdrawn: units to Other, a sale and an income paid out, a withdrawal and a cash transfer to
	// Other. Neither: a buy from cash, a sale into cash, units and cash between the account's two portfolios.
	may := apitest.PostTransaction(t, c, apitest.Entry("deposit", tbsz, nil, "2026-05-04", "100", "EUR", ""))
	huf := apitest.PostTransaction(t, c, apitest.Entry("deposit", tbsz, &growth, "2026-06-02", "1000000", "HUF", ""))
	eur := apitest.PostTransaction(t, c, apitest.Entry("deposit", tbsz, &growth, "2026-06-03", "1000", "EUR", ""))
	apitest.PostTransaction(t, c, apitest.Trade("buy", tbsz, &growth, "2026-06-04", xyz, "10", "50", "cash"))
	extBuy := apitest.PostTransaction(t, c, apitest.Trade("buy", tbsz, &growth, "2026-06-05", xyz, "4", "50", "external"))
	cashIn := apitest.Transfer(t, c, apitest.TransferBody(apitest.Place(other, nil), apitest.Place(tbsz, &growth), "2026-06-10", "300", "EUR"))
	between := apitest.Transfer(t, c, apitest.UnitsBody(apitest.Place(tbsz, &growth), apitest.Place(tbsz, &income), "2026-07-01", xyz, "5", "52"))
	// Growth's oldest units left are 5 of the 4 June buy, at 50 € each, 400 Ft a euro: 3 cost 150 €, 60,000 Ft.
	unitsOut := apitest.Transfer(t, c, apitest.UnitsBody(apitest.Place(tbsz, &growth), apitest.Place(other, nil), "2026-07-02", xyz, "3", "55"))
	// Other's oldest units are the 3 it got on 2 July, opened by the 4 June buy (FIFO by opening), not its own of 8 June at
	// 45 €: 2 cost 100 €, 40,000 Ft.
	unitsIn := apitest.Transfer(t, c, apitest.UnitsBody(apitest.Place(other, nil), apitest.Place(tbsz, &income), "2026-08-03", xyz, "2", "60"))
	apitest.PostTransaction(t, c, apitest.Trade("sell", tbsz, &growth, "2026-08-04", xyz, "1", "60", "cash"))
	extSell := apitest.PostTransaction(t, c, apitest.Trade("sell", tbsz, &income, "2026-08-04", xyz, "2", "60", "external"))
	paidOut := apitest.PostTransaction(t, c, apitest.With(apitest.Entry("income", tbsz, &growth, "2026-08-05", "30", "EUR", "external"),
		map[string]any{"instrumentId": xyz}))
	out := apitest.PostTransaction(t, c, apitest.Entry("withdrawal", tbsz, &growth, "2026-08-06", "100000", "HUF", ""))
	cashOut := apitest.Transfer(t, c, apitest.TransferBody(apitest.Place(tbsz, &growth), apitest.Place(other, nil), "2026-08-07", "50000", "HUF"))
	apitest.Transfer(t, c, apitest.TransferBody(apitest.Place(tbsz, &growth), apitest.Place(tbsz, &income), "2026-08-07", "1000", "HUF"))

	ids := strings.NewReplacer(tbsz.ID.String(), "tbsz", other.ID.String(), "other", xyz, "xyz",
		may.ID, "may", huf.ID, "huf", eur.ID, "eur", extBuy.ID, "extBuy", cashIn.In.ID, "cashIn", unitsOut.Out.ID, "unitsOut",
		unitsIn.In.ID, "unitsIn", extSell.ID, "extSell", paidOut.ID, "paidOut", out.ID, "out", cashOut.Out.ID, "cashOut",
		between.Out.ID, "between", between.In.ID, "between")
	p := mustPaidInAndWithdrawn(t, c, "probe", tbsz.ID.String(), "HUF", "2000-01-01", today)
	got, paidIn, withdrawn := describeMoneyRows(p, ids)
	want := `TBSZ from 2000-01-01 to ` + today + ` in HUF, partial true
  2026-05-04 may deposit paidIn: 100 EUR = none (no EUR/HUF rate on 4 May 2026)
  2026-06-02 huf deposit paidIn: 1000000 HUF = 1000000
  2026-06-03 eur deposit paidIn: 1000 EUR = 400000
  2026-06-05 extBuy buy paidIn: 200 EUR = 80000
  2026-06-10 cashIn transferIn paidIn: 300 EUR = 120000, with Other (other) at Erste
  2026-07-02 unitsOut transferOut withdrawn: 165 EUR = 64350, with Other (other) at Erste, 3 XYZ equity XYZ Corp (xyz) costing 150 EUR = 60000
  2026-08-03 unitsIn transferIn paidIn: 120 EUR = 45600, with Other (other) at Erste, 2 XYZ equity XYZ Corp (xyz) costing 100 EUR = 40000
  2026-08-04 extSell sell withdrawn: 120 EUR = 45600
  2026-08-05 paidOut income withdrawn: 30 EUR = 11400
  2026-08-06 out withdrawal withdrawn: 100000 HUF = 100000
  2026-08-07 cashOut transferOut withdrawn: 50000 HUF = 50000, with Other (other) at Erste
  left out: no EUR/HUF rate on 4 May 2026`
	apitest.Equal(t, "the rows paid in and withdrawn", got, want)
	apitest.Equal(t, "the rows' sums paid in and withdrawn", paidIn.String()+" "+withdrawn.String(), "1645600 271350")
	// Their sums are the Account screen's hero figures, which leave out the same row without a rate.
	var a api.AccountScreen
	c.Do("GET", "/api/v1/screens/account/"+tbsz.ID.String(), nil, &a)
	hero, heroWant := a.Chart.Parts.PaidIn+" | "+a.Chart.Parts.Withdrawn, "HUF\u00a01,645,600 | HUF\u00a0271,350"
	apitest.Equal(t, "the Account screen's hero's paid in and withdrawn", hero, heroWant)

	// The dates bound the rows, both included.
	p = mustPaidInAndWithdrawn(t, c, "probe", tbsz.ID.String(), "HUF", "2026-06-03", "2026-07-02")
	got, _, _ = describeMoneyRows(p, ids)
	want = `TBSZ from 2026-06-03 to 2026-07-02 in HUF, partial false
  2026-06-03 eur deposit paidIn: 1000 EUR = 400000
  2026-06-05 extBuy buy paidIn: 200 EUR = 80000
  2026-06-10 cashIn transferIn paidIn: 300 EUR = 120000, with Other (other) at Erste
  2026-07-02 unitsOut transferOut withdrawn: 165 EUR = 64350, with Other (other) at Erste, 3 XYZ equity XYZ Corp (xyz) costing 150 EUR = 60000`
	apitest.Equal(t, "the rows from 3 June to 2 July", got, want)
	// One day; and none.
	p = mustPaidInAndWithdrawn(t, c, "probe", tbsz.ID.String(), "HUF", "2026-08-07", "2026-08-07")
	got, _, _ = describeMoneyRows(p, ids)
	want = `TBSZ from 2026-08-07 to 2026-08-07 in HUF, partial false
  2026-08-07 cashOut transferOut withdrawn: 50000 HUF = 50000, with Other (other) at Erste`
	apitest.Equal(t, "the rows of 7 August", got, want)
	p = mustPaidInAndWithdrawn(t, c, "probe", tbsz.ID.String(), "HUF", "2026-07-03", "2026-08-02")
	if p.Rows == nil || len(p.Rows) != 0 || p.Partial || p.LeftOut == nil {
		t.Errorf("the rows of July after the 2nd = %+v, want none", p)
	}

	// In a currency with no rates, only its own amounts convert; each other row says which rate it lacks.
	p = mustPaidInAndWithdrawn(t, c, "probe", tbsz.ID.String(), "USD", "2026-07-02", "2026-08-03")
	got, _, _ = describeMoneyRows(p, ids)
	want = `TBSZ from 2026-07-02 to 2026-08-03 in USD, partial true
  2026-07-02 unitsOut transferOut withdrawn: 165 EUR = none (no EUR/USD rate on 2 Jul 2026), with Other (other) at Erste, 3 XYZ equity XYZ Corp (xyz) costing 150 EUR = none (no EUR/USD rate on 4 Jun 2026)
  2026-08-03 unitsIn transferIn paidIn: 120 EUR = none (no EUR/USD rate on 3 Aug 2026), with Other (other) at Erste, 2 XYZ equity XYZ Corp (xyz) costing 100 EUR = none (no EUR/USD rate on 4 Jun 2026)
  left out: no EUR/USD rate on 2 Jul 2026
  left out: no EUR/USD rate on 4 Jun 2026
  left out: no EUR/USD rate on 3 Aug 2026`
	apitest.Equal(t, "the rows in dollars", got, want)
	// What is left out is a sentence for the owner, its dates written in the owner's locale.
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{Locale: new("hu-HU")}, http.StatusOK)
	p = mustPaidInAndWithdrawn(t, c, "probe", tbsz.ID.String(), "USD", "2026-07-02", "2026-07-02")
	leftOut := p.Rows[0].Unconverted + " | " + p.Rows[0].Units.Unconverted + " | " + strings.Join(p.LeftOut, "; ")
	apitest.Equal(t, "in hu-HU, the row of 2 July in dollars", leftOut,
		"no EUR/USD rate on 2026. júl. 2. | no EUR/USD rate on 2026. jún. 4. | no EUR/USD rate on 2026. júl. 2.; "+
			"no EUR/USD rate on 2026. jún. 4.")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{Locale: new("en-GB")}, http.StatusOK)
	// From the other side: Other's rows with the TBSZ name it.
	p = mustPaidInAndWithdrawn(t, c, "probe", other.ID.String(), "EUR", "2026-07-02", "2026-07-02")
	got, _, _ = describeMoneyRows(p, ids)
	want = `Other from 2026-07-02 to 2026-07-02 in EUR, partial false
  2026-07-02 ` + unitsOut.In.ID + ` transferIn paidIn: 165 EUR = 165, with TBSZ (tbsz) at Erste, 3 XYZ equity XYZ Corp (xyz) costing 150 EUR = 150`
	apitest.Equal(t, "Other's rows of 2 July", got, want)

	// Refused: a date that is not one, from after to, a currency the core does not know.
	for _, bad := range []struct{ currency, from, to, want string }{
		{"HUF", "yesterday", today, `"yesterday" is not a date`}, {"HUF", "2026-06-01", "2026-13-01", `"2026-13-01" is not a date`},
		{"HUF", "2026-07-02", "2026-07-01", "from 2026-07-02 is after to 2026-07-01"}, {"XXX", "2026-06-01", today, `"XXX" is not a currency`},
	} {
		status, _, e := apitest.Call[api.ErrorDetail](c, "POST", "/api/v1/plugins/probe/routes/paid-in-and-withdrawn",
			wire.PaidInAndWithdrawnRequest{AccountID: tbsz.ID.String(), Currency: bad.currency, From: bad.from, To: bad.to})
		if status != http.StatusBadGateway || !strings.Contains(e.Message, bad.want) {
			t.Errorf("the rows in %s from %s to %s = %d %+v, want %q", bad.currency, bad.from, bad.to, status, e, bad.want)
		}
	}
	// Not found: an unknown id, one that is none, and another user's account.
	for _, id := range []string{"0193a5c4-0000-7000-8000-000000000000", "not-an-id"} {
		raw := route[json.RawMessage](t, c, "probe", "paid-in-and-withdrawn",
			wire.PaidInAndWithdrawnRequest{AccountID: id, Currency: "HUF", From: "2026-01-01", To: today})
		apitest.Equal(t, "the rows of "+id, string(raw), `{"notFound":true}`)
	}
	eve := user(t, srv, "Eve")
	apitest.SetTimeZone(t, eve, "Europe/Budapest")
	enable(t, eve, "probe")
	raw := route[json.RawMessage](t, eve, "probe", "paid-in-and-withdrawn",
		wire.PaidInAndWithdrawnRequest{AccountID: tbsz.ID.String(), Currency: "HUF", From: "2026-01-01", To: today})
	apitest.Equal(t, "Eve's rows of Adam's account", string(raw), `{"notFound":true}`)

	// Once Other is deleted with its rows, the TBSZ's transfers with it came from and went to outside, with no other
	// account; the units that came in are a lot of their own, at the transfer's amount.
	c.Want("DELETE", "/api/v1/accounts/"+other.ID.String(), api.AccountDelete{Password: new(apitest.Password)}, http.StatusNoContent)
	p = mustPaidInAndWithdrawn(t, c, "probe", tbsz.ID.String(), "HUF", "2026-06-10", "2026-08-03")
	got, _, _ = describeMoneyRows(p, ids)
	want = `TBSZ from 2026-06-10 to 2026-08-03 in HUF, partial false
  2026-06-10 cashIn transferIn paidIn: 300 EUR = 120000
  2026-07-02 unitsOut transferOut withdrawn: 165 EUR = 64350, 3 XYZ equity XYZ Corp (xyz) costing 150 EUR = 60000
  2026-08-03 unitsIn transferIn paidIn: 120 EUR = 45600, 2 XYZ equity XYZ Corp (xyz) costing 120 EUR = 45600`
	apitest.Equal(t, "the rows with Other deleted", got, want)
	c.Do("GET", "/api/v1/screens/account/"+tbsz.ID.String(), nil, &a)
	hero, heroWant = a.Chart.Parts.PaidIn+" | "+a.Chart.Parts.Withdrawn, "HUF\u00a01,645,600 | HUF\u00a0271,350"
	apitest.Equal(t, "with Other deleted, the Account screen's hero's paid in and withdrawn", hero, heroWant)
}
