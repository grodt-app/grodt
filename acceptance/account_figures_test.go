package acceptance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// A plugin reads the figures of any account of its owner on dates, in a currency it chooses: every holding of every kind
// with its value and cost, the cash by currency and in total, and the account's value,
// from the same replay and valuation as the Account screen, so that a plugin-valued kind is valued by its plugin.
// Values are at each date's rate, costs at the rates of their rows' days. What cannot be valued is left out and named.
// Another user's account and an unknown id are not found; a call for no owner has no ledger. A job's call
// account-figures calls Call.AccountFigures too (see testdata/probe).

// mustAccountFigures is the figures of the account in currency on dates, failing unless it answers them.
func mustAccountFigures(t *testing.T, c *client, id, account, currency string, dates ...string) sdk.AccountFigures {
	t.Helper()
	f := route[sdk.AccountFigures](t, c, id, "account-figures", wire.AccountFiguresRequest{AccountID: account, Currency: currency, Dates: dates})
	if f.Account.ID == "" {
		t.Fatalf("the figures of %s in %s on %v name no account: %+v", account, currency, dates, f)
	}
	return f
}

// orNone is d as text, "none" for nil.
func orNone(d *decimal.Decimal) string {
	if d == nil {
		return "none"
	}
	return d.String()
}

// describeDate writes the figures of one date in lines: the totals, the cash by currency, each holding, its
// instrument's id written by ids, and what is left out.
func describeDate(d sdk.DateFigures, ids *strings.Replacer) string {
	lines := []string{fmt.Sprintf("%s: value %s, cash %s, partial %v", d.Date, d.Value, d.Cash, d.Partial)}
	for _, c := range d.CashByCurrency {
		lines = append(lines, fmt.Sprintf("  cash %s %s = %s", c.Currency, c.Amount, orNone(c.Value)))
	}
	for _, h := range d.Holdings {
		lines = append(lines, fmt.Sprintf("  %s %s %s %s (%s) %s: value %s, cost %s, unvalued %q", h.Symbol, h.Kind, h.Currency,
			h.Name, ids.Replace(h.InstrumentID), h.Quantity, orNone(h.Value), orNone(h.Cost), h.Unvalued))
	}
	for _, l := range d.LeftOut {
		lines = append(lines, "  left out: "+l)
	}
	return strings.Join(lines, "\n")
}

func TestAPluginReadsAnAccountsFiguresOnDatesInACurrency(t *testing.T) {
	t.Parallel()
	folder := probeWithKinds(t, probeBond)
	apitest.WithTestJobs(t, envSetter(t))
	editManifest(t, folder, func(m map[string]any) {
		m["jobs"] = map[string]any{"refresh": map[string]any{"scope": "system"}, "mine": map[string]any{"scope": "owner"}}
	})
	srv, c := start(t) // its fx job reaches no rates service: only the rates put here
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	enable(t, c, "probe")

	// Forints a euro: 400 in June, 390 in July, 380 from August.
	dbtest.PutRates(t, openData(t, srv.DataDir), "HUF", "2026-05-25", "2026-06-30", "400")
	dbtest.PutRates(t, openData(t, srv.DataDir), "HUF", "2026-07-01", "2026-07-31", "390")
	dbtest.PutRates(t, openData(t, srv.DataDir), "HUF", "2026-08-01", today, "380")
	xyz := addInstrument(t, srv, "equity", "XYZ", "XETR", "EUR", "XYZ Corp")
	dbtest.PutQuotes(t, openData(t, srv.DataDir), xyz, "2026-06-04", "2026-07-31", "50", false)
	dbtest.PutQuotes(t, openData(t, srv.DataDir), xyz, "2026-08-01", today, "60", false)
	bond := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")

	erste := apitest.AddBrokerage(t, c, "Erste")
	tbsz := apitest.AddAccount(t, c, erste, "TBSZ", "HUF")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", tbsz, nil, "2026-06-02", "1000000", "HUF", ""))
	apitest.PostTransaction(t, c, apitest.Entry("deposit", tbsz, nil, "2026-06-03", "1000", "EUR", ""))
	// 500 EUR, 200,000 Ft at 400; then 200 EUR, 78,000 Ft at 390.
	apitest.PostTransaction(t, c, apitest.Trade("buy", tbsz, nil, "2026-06-04", xyz, "10", "50", "cash"))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", tbsz, nil, "2026-07-01", bond, "2", "100", "cash"),
		map[string]any{"amount": map[string]any{"amount": "200", "currency": "EUR"}}))
	// Another account's rows are not this one's.
	other := apitest.AddAccount(t, c, erste, "Other", "EUR")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", other, nil, "2026-06-02", "5000", "EUR", ""))

	// In forints, mid-July and today. The bond's units are worth 100 + 1 a day since 1 July (the probe's valuation),
	// valued in one call for both dates.
	var f sdk.AccountFigures
	v := oneCall(t, c, "the figures on two dates", func() {
		f = mustAccountFigures(t, c, "probe", tbsz.ID.String(), "HUF", "2026-07-15", today)
	})
	requested, datesWant := strings.Join(v.Last.Dates, " "), "2026-07-15 "+today
	apitest.Equal(t, "the dates the valuation call asked for", requested, datesWant)
	got, want := fmt.Sprintf("%v %s %s %v %s in %s", f.Account.ID == tbsz.ID.String(), f.Account.Name, f.Account.Currency,
		f.Account.BrokerageID == erste.ID.String(), f.Account.Brokerage, f.Currency), "true TBSZ HUF true Erste in HUF"
	apitest.Equal(t, "the account", got, want)
	if len(f.Dates) != 2 {
		t.Fatalf("the figures have %d dates, want 2", len(f.Dates))
	}
	ids := strings.NewReplacer(bond, "bond", xyz, "xyz")
	got, want = describeDate(f.Dates[0], ids), `2026-07-15: value 1400920, cash 1117000, partial false
  cash EUR 300 = 117000
  cash HUF 1000000 = 1000000
  PB2030 probe-bond EUR Probe Bond 2030 (bond) 2: value 88920, cost 78000, unvalued ""
  XYZ equity EUR XYZ Corp (xyz) 10: value 195000, cost 200000, unvalued ""`
	apitest.Equal(t, "the figures mid-July", got, want)
	end, _ := time.Parse(time.DateOnly, today)
	days := int64(end.Sub(time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	// The bond: 2 × (100 + days) € at 380. The value: the cash, XYZ at 60 €, and the bond.
	bondToday := decimal.NewFromInt(760 * (100 + days))
	valueToday := decimal.NewFromInt(1114000 + 228000).Add(bondToday)
	got, want = describeDate(f.Dates[1], ids), today+`: value `+valueToday.String()+`, cash 1114000, partial false
  cash EUR 300 = 114000
  cash HUF 1000000 = 1000000
  PB2030 probe-bond EUR Probe Bond 2030 (bond) 2: value `+bondToday.String()+`, cost 78000, unvalued ""
  XYZ equity EUR XYZ Corp (xyz) 10: value 228000, cost 200000, unvalued ""`
	apitest.Equal(t, "the figures today", got, want)
	// Today's are the Account screen's: its value, and its chart's last point.
	var a api.AccountScreen
	c.Do("GET", "/api/v1/screens/account/"+tbsz.ID.String(), nil, &a)
	last := a.Chart.Points[len(a.Chart.Points)-1]
	if !last.Value.Amount.Equal(valueToday.Round(int32(api.Currencies["HUF"]))) || a.Hero.Value != last.Value.Text || a.Hero.Partial {
		t.Errorf("the Account screen shows %s (%s, partial %v), want %s", a.Hero.Value, last.Value.Amount, a.Hero.Partial, valueToday)
	}
	// The dates in any order, each once or more; in euros, at the same rates.
	f = mustAccountFigures(t, c, "probe", tbsz.ID.String(), "EUR", today, "2026-07-15", today)
	if len(f.Dates) != 3 || f.Dates[0].Date != today || f.Dates[1].Date != "2026-07-15" || f.Dates[2].Date != today {
		t.Fatalf("the figures in euros are for %+v", f.Dates)
	}
	got, want = describeDate(f.Dates[1], ids), `2026-07-15: value 3592.1025641026, cash 2864.1025641026, partial false
  cash EUR 300 = 300
  cash HUF 1000000 = 2564.1025641026
  PB2030 probe-bond EUR Probe Bond 2030 (bond) 2: value 228, cost 200, unvalued ""
  XYZ equity EUR XYZ Corp (xyz) 10: value 500, cost 500, unvalued ""`
	apitest.Equal(t, "the figures mid-July in euros", got, want)

	// A holding its plugin cannot value has no value: the date's figures leave it out, and say so.
	valueMode(t, folder, "probe-bond", "cannot PB2030 matured")
	f = mustAccountFigures(t, c, "probe", tbsz.ID.String(), "HUF", "2026-07-15")
	got, want = describeDate(f.Dates[0], ids), `2026-07-15: value 1312000, cash 1117000, partial true
  cash EUR 300 = 117000
  cash HUF 1000000 = 1000000
  PB2030 probe-bond EUR Probe Bond 2030 (bond) 2: value none, cost 78000, unvalued "probe cannot value it (matured)"
  XYZ equity EUR XYZ Corp (xyz) 10: value 195000, cost 200000, unvalued ""
  left out: no value for Probe Bond 2030: probe cannot value it (matured)`
	apitest.Equal(t, "the figures with the bond unvalued", got, want)
	valueMode(t, folder, "probe-bond", "")
	// A currency with no rates: nothing but its own cash has a value, and every holding is left out, named.
	f = mustAccountFigures(t, c, "probe", tbsz.ID.String(), "USD", "2026-07-15")
	got, want = describeDate(f.Dates[0], ids), `2026-07-15: value 0, cash 0, partial true
  cash EUR 300 = none
  cash HUF 1000000 = none
  PB2030 probe-bond EUR Probe Bond 2030 (bond) 2: value none, cost none, unvalued "no EUR/USD rate on 1 Jul 2026"
  XYZ equity EUR XYZ Corp (xyz) 10: value none, cost none, unvalued "no EUR/USD rate on 4 Jun 2026"
  left out: no EUR/USD rate on 15 Jul 2026
  left out: no HUF/USD rate on 15 Jul 2026
  left out: Probe Bond 2030 left out: no EUR/USD rate on 1 Jul 2026
  left out: XYZ Corp left out: no EUR/USD rate on 4 Jun 2026`
	apitest.Equal(t, "the figures in dollars", got, want)
	// What is left out is a sentence for the owner, its dates written in the owner's locale.
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{Locale: new("hu-HU")}, http.StatusOK)
	f = mustAccountFigures(t, c, "probe", tbsz.ID.String(), "USD", "2026-07-15")
	got, want = strings.Join(f.Dates[0].LeftOut, "; ")+" | "+f.Dates[0].Holdings[1].Unvalued,
		"no EUR/USD rate on 2026. júl. 15.; no HUF/USD rate on 2026. júl. 15.; Probe Bond 2030 left out: no EUR/USD rate on "+
			"2026. júl. 1.; XYZ Corp left out: no EUR/USD rate on 2026. jún. 4. | no EUR/USD rate on 2026. jún. 4."
	apitest.Equal(t, "in hu-HU, the figures in dollars' left-out rows", got, want)
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{Locale: new("en-GB")}, http.StatusOK)
	// Before the first row, nothing; on the first deposit, its cash.
	f = mustAccountFigures(t, c, "probe", tbsz.ID.String(), "HUF", "2026-06-01", "2026-06-02")
	got, want = describeDate(f.Dates[0], ids)+"\n"+describeDate(f.Dates[1], ids), `2026-06-01: value 0, cash 0, partial false
2026-06-02: value 1000000, cash 1000000, partial false
  cash HUF 1000000 = 1000000`
	apitest.Equal(t, "the figures before and on the first deposit", got, want)

	// Refused: no dates, more than 10, a date that is not one, a currency the core does not know.
	eleven := make([]string, 11)
	for i := range eleven {
		eleven[i] = today
	}
	for _, bad := range []struct {
		currency string
		dates    []string
		want     string
	}{
		{"HUF", nil, "1 to 10 dates"}, {"HUF", eleven, "1 to 10 dates"}, {"HUF", []string{"yesterday"}, `"yesterday" is not a date`},
		{"XXX", []string{today}, `"XXX" is not a currency`},
	} {
		status, _, e := apitest.Call[api.ErrorDetail](c, "POST", "/api/v1/plugins/probe/routes/account-figures",
			wire.AccountFiguresRequest{AccountID: tbsz.ID.String(), Currency: bad.currency, Dates: bad.dates})
		if status != http.StatusBadGateway || !strings.Contains(e.Message, bad.want) {
			t.Errorf("the figures in %s on %v = %d %+v, want %q", bad.currency, bad.dates, status, e, bad.want)
		}
	}
	// Not found: an unknown id, one that is none, and another user's account.
	for _, id := range []string{"0193a5c4-0000-7000-8000-000000000000", "not-an-id"} {
		raw := route[json.RawMessage](t, c, "probe", "account-figures",
			wire.AccountFiguresRequest{AccountID: id, Currency: "HUF", Dates: []string{today}})
		apitest.Equal(t, "the figures of "+id, string(raw), `{"notFound":true}`)
	}
	eve := user(t, srv, "Eve")
	apitest.SetTimeZone(t, eve, "Europe/Budapest")
	enable(t, eve, "probe")
	raw := route[json.RawMessage](t, eve, "probe", "account-figures",
		wire.AccountFiguresRequest{AccountID: tbsz.ID.String(), Currency: "HUF", Dates: []string{today}})
	apitest.Equal(t, "Eve's figures of Adam's account", string(raw), `{"notFound":true}`)
}
