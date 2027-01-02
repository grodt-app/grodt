package demo_test

import (
	"context"
	"math"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/demo"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/places"
)

const today = "2026-06-17"

func ownerOf(t *testing.T, d *db.DB) uuid.UUID {
	t.Helper()
	u, _, err := auth.UserByUsername(context.Background(), d, demo.Username)
	if err != nil {
		t.Fatalf("reading the demo user: %v", err)
	}
	return u.ID
}

func seeded(t *testing.T) (*db.DB, uuid.UUID) {
	t.Helper()
	d := dbtest.Open(t)
	if err := demo.Seed(context.Background(), d, today); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	return d, ownerOf(t, d)
}

func weekdayDates(from, to string) []string {
	start, _ := time.Parse(time.DateOnly, from)
	end, _ := time.Parse(time.DateOnly, to)
	var out []string
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			continue
		}
		out = append(out, day.Format(time.DateOnly))
	}
	return out
}

func dec(t *testing.T, s string) decimal.Decimal {
	t.Helper()
	v, err := decimal.NewFromString(s)
	if err != nil {
		t.Fatalf("parsing decimal %q: %v", s, err)
	}
	return v
}

func TestSeedUserAndLogin(t *testing.T) {
	t.Parallel()
	d := dbtest.Open(t)
	ctx := context.Background()
	if err := demo.Seed(ctx, d, today); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	usernames := dbtest.Strings(t, d, "SELECT username FROM users")
	if !reflect.DeepEqual(usernames, []string{"demo"}) {
		t.Errorf("the users = %v, want only demo", usernames)
	}
	u, _, err := auth.UserByUsername(ctx, d, demo.Username)
	if err != nil {
		t.Fatalf("UserByUsername: %v", err)
	}
	if u.Username != "demo" || u.HomeCurrency == nil || *u.HomeCurrency != "EUR" ||
		u.TimeZone == nil || *u.TimeZone != "Europe/Berlin" || u.Locale != "en-GB" {
		t.Errorf("the demo user = %+v, want demo in EUR, Europe/Berlin, en-GB", u)
	}
	found, ok, err := auth.CheckPassword(ctx, d, auth.NewHasher(auth.MaxHashes), "demo", "demo-grodt")
	if err != nil || !ok || found.ID != u.ID {
		t.Errorf("CheckPassword(demo, demo-grodt) = %+v, %v, %v; want the demo user", found, ok, err)
	}
}

func TestSeedPlacesAndPlanLines(t *testing.T) {
	t.Parallel()
	d, owner := seeded(t)
	ctx := context.Background()
	brokerages, err := places.Brokerages(ctx, d, owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(brokerages) != 2 {
		t.Fatalf("the brokerages = %+v, want Northbank and Harbor Invest", brokerages)
	}
	brokerage := map[string]uuid.UUID{}
	for _, b := range brokerages {
		brokerage[b.Name] = b.ID
	}
	if _, ok := brokerage["Northbank"]; !ok {
		t.Errorf("no Northbank brokerage in %+v", brokerages)
	}
	if _, ok := brokerage["Harbor Invest"]; !ok {
		t.Errorf("no Harbor Invest brokerage in %+v", brokerages)
	}
	accounts, err := places.Accounts(ctx, d, owner, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 3 {
		t.Fatalf("the accounts = %+v, want Investing, Pension and Savings", accounts)
	}
	wantAccounts := map[string]string{"Investing": "Northbank", "Pension": "Harbor Invest", "Savings": "Harbor Invest"}
	for _, a := range accounts {
		if a.Currency != "EUR" {
			t.Errorf("the account %s is in %s, want EUR", a.Name, a.Currency)
		}
		if want := wantAccounts[a.Name]; brokerage[want] != a.BrokerageID {
			t.Errorf("the account %s is in brokerage %s, want %s", a.Name, a.BrokerageID, want)
		}
	}
	portfolios, err := places.Portfolios(ctx, d, owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(portfolios) != 3 {
		t.Fatalf("the portfolios = %+v, want Retirement, Pension and House deposit", portfolios)
	}
	wantLongTerm := map[string]bool{"Retirement": true, "Pension": true, "House deposit": false}
	seenPortfolios := map[string]int{}
	portfolio := map[string]uuid.UUID{}
	for _, p := range portfolios {
		want, ok := wantLongTerm[p.Name]
		if !ok {
			t.Errorf("unexpected portfolio %q = %+v", p.Name, p)
			continue
		}
		seenPortfolios[p.Name]++
		if p.Currency != "EUR" || p.Icon != nil || p.LongTerm != want {
			t.Errorf("the portfolio %s = %+v, want EUR, no icon, long_term %v", p.Name, p, want)
		}
		portfolio[p.Name] = p.ID
	}
	for name := range wantLongTerm {
		if seenPortfolios[name] != 1 {
			t.Errorf("the portfolio %s was seen %d times, want 1", name, seenPortfolios[name])
		}
	}
	lines, err := places.PlanLines(ctx, d, owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("the plan lines = %+v, want two", lines)
	}
	seenLines := map[string]int{}
	for _, line := range lines {
		if line.PortfolioID == nil {
			t.Errorf("the plan line %+v has no portfolio", line)
			continue
		}
		switch *line.PortfolioID {
		case portfolio["Retirement"]:
			seenLines["Retirement"]++
			if !line.Amount.Amount.Equal(decimal.RequireFromString("500.00")) || line.Amount.Currency != "EUR" || line.Period != "monthly" {
				t.Errorf("the Retirement plan line = %+v, want 500.00 EUR monthly", line)
			}
		case portfolio["Pension"]:
			seenLines["Pension"]++
			if !line.Amount.Amount.Equal(decimal.RequireFromString("900.00")) || line.Amount.Currency != "EUR" || line.Period != "every3Months" {
				t.Errorf("the Pension plan line = %+v, want 900.00 EUR every3Months", line)
			}
		default:
			t.Errorf("the plan line %+v names no known portfolio", line)
		}
	}
	for _, name := range []string{"Retirement", "Pension"} {
		if seenLines[name] != 1 {
			t.Errorf("there are %d plan lines on %s, want 1", seenLines[name], name)
		}
	}
}

type quoteRow struct {
	date, price, provider string
}

func TestSeedQuotes(t *testing.T) {
	t.Parallel()
	d, _ := seeded(t)
	wantDates := weekdayDates("2023-07-01", today)
	rows := map[string][]quoteRow{}
	r, err := d.QueryContext(context.Background(),
		`SELECT i.symbol, q.date, q.price, q.provider_id FROM quotes q JOIN instruments i ON i.id = q.instrument_id ORDER BY i.symbol, q.date`)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for r.Next() {
		var symbol string
		var q quoteRow
		if err := r.Scan(&symbol, &q.date, &q.price, &q.provider); err != nil {
			t.Fatal(err)
		}
		rows[symbol] = append(rows[symbol], q)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	for _, symbol := range []string{"DWLD", "DEMG", "DBND"} {
		got := rows[symbol]
		if len(got) != len(wantDates) {
			t.Errorf("%s has %d quotes, want %d weekdays", symbol, len(got), len(wantDates))
			continue
		}
		for i, q := range got {
			if q.date != wantDates[i] {
				t.Errorf("%s quote %d is on %s, want %s", symbol, i, q.date, wantDates[i])
				break
			}
			if q.provider != "demo" {
				t.Errorf("%s quote on %s is from %s, want demo", symbol, q.date, q.provider)
			}
			price, err := decimal.NewFromString(q.price)
			if err != nil {
				t.Fatalf("%s price %q on %s: %v", symbol, q.price, q.date, err)
			}
			if !price.IsPositive() || !price.Equal(price.Round(2)) {
				t.Errorf("%s price on %s = %s, want a positive price with at most 2 decimals", symbol, q.date, price)
			}
		}
		if len(got) > 0 && got[0].date != "2023-07-03" {
			t.Errorf("%s's first quote is on %s, want 2023-07-03", symbol, got[0].date)
		}
	}
	var dwld string
	for _, q := range rows["DWLD"] {
		if q.date == "2023-07-03" {
			dwld = q.price
		}
	}
	n := 2.0
	x := 80 * math.Pow(1.07, n/365.25) *
		(1 + 0.04*math.Sin(2*math.Pi*n/97) + 0.02*math.Sin(2*math.Pi*n/23) - 0.14*math.Exp(-math.Pow((n-420)/45, 2)))
	want := decimal.NewFromFloat(x).Round(2)
	if !dec(t, dwld).Equal(want) {
		t.Errorf("DWLD on 2023-07-03 = %s, want %s", dwld, want)
	}
}

type txRow struct {
	date, typ, account, portfolio, symbol               string
	quantity, price, fees, amount, currency, settlement string
}

func loadTransactions(t *testing.T, d *db.DB) []txRow {
	t.Helper()
	r, err := d.QueryContext(context.Background(), `
		SELECT t.date, t.type, a.name, COALESCE(p.name, ''), COALESCE(i.symbol, ''),
			COALESCE(t.quantity, ''), COALESCE(t.price, ''), COALESCE(t.fees, ''), t.amount, t.currency, t.settlement
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		LEFT JOIN portfolios p ON p.id = t.portfolio_id
		LEFT JOIN instruments i ON i.id = t.instrument_id
		ORDER BY t.date, t.rowid`)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var out []txRow
	for r.Next() {
		var tx txRow
		if err := r.Scan(&tx.date, &tx.typ, &tx.account, &tx.portfolio, &tx.symbol, &tx.quantity,
			&tx.price, &tx.fees, &tx.amount, &tx.currency, &tx.settlement); err != nil {
			t.Fatal(err)
		}
		out = append(out, tx)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSeedTransactions(t *testing.T) {
	t.Parallel()
	d, _ := seeded(t)
	txs := loadTransactions(t, d)
	for _, tx := range txs {
		if tx.date > today {
			t.Errorf("a transaction is dated %s, after %s", tx.date, today)
		}
		if tx.settlement != "cash" {
			t.Errorf("the %s on %s is settled %s, want cash", tx.typ, tx.date, tx.settlement)
		}
	}
	for _, tx := range txs {
		if tx.portfolio == "Retirement" && tx.typ == "buy" &&
			(strings.HasPrefix(tx.date, "2024-09") || strings.HasPrefix(tx.date, "2026-06")) {
			t.Errorf("Retirement has a buy on %s; it should have none in 2024-09 or 2026-06", tx.date)
		}
	}
	foundDeposit := false
	for _, tx := range txs {
		if tx.account == "Investing" && tx.typ == "deposit" && tx.date == "2026-06-01" {
			if !dec(t, tx.amount).Equal(decimal.RequireFromString("510")) || tx.currency != "EUR" {
				t.Errorf("the Investing deposit on 2026-06-01 = %s %s, want 510 EUR", tx.amount, tx.currency)
			}
			foundDeposit = true
		}
	}
	if !foundDeposit {
		t.Errorf("Investing has no deposit of 510 on 2026-06-01")
	}

	var firstDWLD *txRow
	for i := range txs {
		tx := &txs[i]
		if tx.symbol == "DWLD" && tx.typ == "buy" && (firstDWLD == nil || tx.date < firstDWLD.date) {
			firstDWLD = tx
		}
	}
	if firstDWLD == nil {
		t.Fatal("no DWLD buy")
	}
	if firstDWLD.date != "2023-07-05" || firstDWLD.account != "Investing" || firstDWLD.portfolio != "Retirement" {
		t.Errorf("the first DWLD buy = %+v, want Investing/Retirement on 2023-07-05", *firstDWLD)
	}
	if !dec(t, firstDWLD.fees).Equal(decimal.RequireFromString("1")) {
		t.Errorf("the first DWLD buy's fee = %s, want 1", firstDWLD.fees)
	}
	quoteText := dbtest.Strings(t, d, `SELECT q.price FROM quotes q JOIN instruments i ON i.id = q.instrument_id
		WHERE i.symbol = 'DWLD' AND q.date = '2023-07-05'`)
	if len(quoteText) != 1 {
		t.Fatalf("the DWLD quote on 2023-07-05 = %v, want one", quoteText)
	}
	wantQty := decimal.NewFromInt(400).Div(dec(t, quoteText[0])).Floor()
	if !dec(t, firstDWLD.quantity).Equal(wantQty) {
		t.Errorf("the first DWLD buy's quantity = %s, want floor(400 / %s) = %s", firstDWLD.quantity, quoteText[0], wantQty)
	}

	var dbndBuys, incomes []txRow
	for _, tx := range txs {
		if tx.portfolio != "Pension" || tx.symbol != "DBND" {
			continue
		}
		switch tx.typ {
		case "buy":
			dbndBuys = append(dbndBuys, tx)
		case "income":
			incomes = append(incomes, tx)
		}
	}
	wantBuyMonths := map[string]bool{}
	wantIncomeMonths := map[string]bool{}
	for y := 2023; y <= 2026; y++ {
		for m := time.January; m <= time.December; m++ {
			ym := y*12 + int(m) - 1
			from := 2023*12 + 7 - 1
			to := 2026*12 + 6 - 1
			if ym < from || ym > to {
				continue
			}
			key := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
			switch m {
			case time.January, time.April, time.July, time.October:
				if key != "2026-06" {
					wantBuyMonths[key] = true
				}
			case time.March, time.June, time.September, time.December:
				wantIncomeMonths[key] = true
			}
		}
	}
	gotBuyMonths := map[string]int{}
	for _, tx := range dbndBuys {
		gotBuyMonths[tx.date[:7]]++
	}
	for month := range wantBuyMonths {
		if gotBuyMonths[month] != 1 {
			t.Errorf("Pension has %d DBND buys in %s, want 1", gotBuyMonths[month], month)
		}
	}
	for month := range gotBuyMonths {
		if !wantBuyMonths[month] {
			t.Errorf("Pension has a DBND buy in %s", month)
		}
	}
	gotIncomeMonths := map[string]int{}
	for _, tx := range incomes {
		gotIncomeMonths[tx.date[:7]]++
		units := decimal.Zero
		for _, b := range dbndBuys {
			if b.date <= tx.date {
				units = units.Add(dec(t, b.quantity))
			}
		}
		want := units.Mul(decimal.RequireFromString("0.35")).Round(2)
		if !dec(t, tx.amount).Equal(want) || tx.currency != "EUR" {
			t.Errorf("the income on %s = %s %s, want %s EUR (units %s × 0.35)", tx.date, tx.amount, tx.currency, want, units)
		}
	}
	for month := range wantIncomeMonths {
		if gotIncomeMonths[month] != 1 {
			t.Errorf("Pension has %d DBND incomes in %s, want 1", gotIncomeMonths[month], month)
		}
	}
	for month := range gotIncomeMonths {
		if !wantIncomeMonths[month] {
			t.Errorf("Pension has a DBND income in %s", month)
		}
	}
	if len(incomes) > 0 && len(dbndBuys) > 0 {
		want := dec(t, dbndBuys[0].quantity).Mul(decimal.RequireFromString("0.35")).Round(2)
		if !dec(t, incomes[0].amount).Equal(want) {
			t.Errorf("the first income on %s = %s, want %s (the first buy's %s units × 0.35)",
				incomes[0].date, incomes[0].amount, want, dbndBuys[0].quantity)
		}
	}
}

func TestSeedBondFundStockShare(t *testing.T) {
	t.Parallel()
	d, owner := seeded(t)
	instruments, err := ledger.New(d).Instruments(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	wantNames := map[string]string{
		"DWLD": "Demo World Stocks", "DEMG": "Demo Emerging Markets", "DBND": "Demo Global Bonds",
	}
	if len(instruments) != len(wantNames) {
		t.Fatalf("the instruments = %+v, want %d", instruments, len(wantNames))
	}
	for _, inst := range instruments {
		if inst.Kind != "equity" || inst.Exchange == nil || *inst.Exchange != "XETR" ||
			inst.Currency != "EUR" || inst.Name != wantNames[inst.Symbol] {
			t.Errorf("the instrument %+v, want equity on XETR in EUR named %q", inst, wantNames[inst.Symbol])
		}
		if inst.Symbol == "DBND" {
			if !inst.StockShare.IsZero() || inst.Override.StockShare == nil || !inst.Override.StockShare.IsZero() {
				t.Errorf("DBND's stock share = %s (override %v), want 0", inst.StockShare, inst.Override.StockShare)
			}
		} else if !inst.StockShare.Equal(decimal.NewFromInt(1)) || inst.Override.StockShare != nil {
			t.Errorf("%s's stock share = %s (override %v), want the default 1", inst.Symbol, inst.StockShare, inst.Override.StockShare)
		}
	}
}

func TestSeedRefusesANonEmptyDatabase(t *testing.T) {
	t.Parallel()
	d := dbtest.Open(t)
	ctx := context.Background()
	if err := demo.Seed(ctx, d, today); err != nil {
		t.Fatalf("the first Seed: %v", err)
	}
	err := demo.Seed(ctx, d, today)
	if err == nil || err.Error() != "the demo needs an empty database" {
		t.Errorf("the second Seed = %v, want the demo needs an empty database", err)
	}
}

func TestSeedIsDeterministic(t *testing.T) {
	t.Parallel()
	d1 := dbtest.Open(t)
	d2 := dbtest.Open(t)
	ctx := context.Background()
	if err := demo.Seed(ctx, d1, today); err != nil {
		t.Fatalf("the first Seed: %v", err)
	}
	if err := demo.Seed(ctx, d2, today); err != nil {
		t.Fatalf("the second Seed: %v", err)
	}
	quotes := func(d *db.DB) []string {
		rows := dbtest.Strings(t, d, `SELECT i.symbol || '|' || q.date || '|' || q.price
			FROM quotes q JOIN instruments i ON i.id = q.instrument_id`)
		sort.Strings(rows)
		return rows
	}
	if q1, q2 := quotes(d1), quotes(d2); len(q1) == 0 || !reflect.DeepEqual(q1, q2) {
		t.Errorf("the quotes differ between two seeds (%d and %d rows)", len(q1), len(q2))
	}
	transactions := func(d *db.DB) []string {
		rows := dbtest.Strings(t, d, `SELECT t.date || '|' || t.type || '|' || a.name || '|' || COALESCE(i.symbol, '') ||
			'|' || COALESCE(t.quantity, '') || '|' || t.amount || '|' || COALESCE(t.fees, '')
			FROM transactions t JOIN accounts a ON a.id = t.account_id
			LEFT JOIN instruments i ON i.id = t.instrument_id`)
		sort.Strings(rows)
		return rows
	}
	if t1, t2 := transactions(d1), transactions(d2); len(t1) == 0 || !reflect.DeepEqual(t1, t2) {
		t.Errorf("the transactions differ between two seeds (%d and %d rows)", len(t1), len(t2))
	}
}
