// Package demo fills an empty database with a made-up household's three years of investing, for grodt demo.
package demo

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/places"
	"github.com/grodt-app/grodt/internal/prices"
)

// The demo user's credentials and time zone.
const (
	Username = "demo"
	Password = "demo-grodt"
	TimeZone = "Europe/Berlin"
)

var errNotEmpty = errors.New("the demo needs an empty database")

// Seed fills the empty database d with a made-up household's three years of investing up to today (YYYY-MM-DD).
func Seed(ctx context.Context, d *db.DB, today string) error {
	users, err := auth.UsersExist(ctx, d)
	if err != nil {
		return err
	}
	if users > 0 {
		return errNotEmpty
	}
	todayDate, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return fmt.Errorf("today: %w", err)
	}
	if _, err := auth.CreateUser(ctx, d, Username, Password); err != nil {
		return fmt.Errorf("creating the user: %w", err)
	}
	user, _, err := auth.UserByUsername(ctx, d, Username)
	if err != nil {
		return fmt.Errorf("reading the new user: %w", err)
	}
	owner := user.ID
	if _, err := auth.UpdateMe(ctx, d, owner, nil, new("EUR"), new(TimeZone), nil); err != nil {
		return fmt.Errorf("setting the user's settings: %w", err)
	}

	northbank, err := places.CreateBrokerage(ctx, d, owner, "Northbank")
	if err != nil {
		return fmt.Errorf("creating the Northbank brokerage: %w", err)
	}
	harbor, err := places.CreateBrokerage(ctx, d, owner, "Harbor Invest")
	if err != nil {
		return fmt.Errorf("creating the Harbor Invest brokerage: %w", err)
	}
	investing, err := places.CreateAccount(ctx, d, owner, api.AccountCreate{
		Name: "Investing", BrokerageID: northbank.ID.String(), Currency: "EUR"})
	if err != nil {
		return fmt.Errorf("creating the Investing account: %w", err)
	}
	pensionAccount, err := places.CreateAccount(ctx, d, owner, api.AccountCreate{
		Name: "Pension", BrokerageID: harbor.ID.String(), Currency: "EUR"})
	if err != nil {
		return fmt.Errorf("creating the Pension account: %w", err)
	}
	savings, err := places.CreateAccount(ctx, d, owner, api.AccountCreate{
		Name: "Savings", BrokerageID: harbor.ID.String(), Currency: "EUR"})
	if err != nil {
		return fmt.Errorf("creating the Savings account: %w", err)
	}
	retirement, err := places.CreatePortfolio(ctx, d, owner, api.PortfolioCreate{
		Name: "Retirement", Currency: "EUR", LongTerm: new(true)})
	if err != nil {
		return fmt.Errorf("creating the Retirement portfolio: %w", err)
	}
	pensionPortfolio, err := places.CreatePortfolio(ctx, d, owner, api.PortfolioCreate{
		Name: "Pension", Currency: "EUR", LongTerm: new(true)})
	if err != nil {
		return fmt.Errorf("creating the Pension portfolio: %w", err)
	}
	houseDeposit, err := places.CreatePortfolio(ctx, d, owner, api.PortfolioCreate{
		Name: "House deposit", Currency: "EUR", LongTerm: new(false)})
	if err != nil {
		return fmt.Errorf("creating the House deposit portfolio: %w", err)
	}

	if _, err := places.CreatePlanLine(ctx, d, owner, api.PlanLineCreate{
		PortfolioID: new(retirement.ID.String()),
		Amount:      &api.Money{Amount: decimal.RequireFromString("500.00"), Currency: "EUR"},
		Period:      new("monthly"),
	}); err != nil {
		return fmt.Errorf("creating the Retirement plan line: %w", err)
	}
	if _, err := places.CreatePlanLine(ctx, d, owner, api.PlanLineCreate{
		PortfolioID: new(pensionPortfolio.ID.String()),
		Amount:      &api.Money{Amount: decimal.RequireFromString("900.00"), Currency: "EUR"},
		Period:      new("every3Months"),
	}); err != nil {
		return fmt.Errorf("creating the Pension plan line: %w", err)
	}

	l := ledger.New(d)
	dwldID, err := l.CreateInstrument(ctx, ledger.Equity, "DWLD", "XETR", "Demo World Stocks", "EUR")
	if err != nil {
		return fmt.Errorf("creating DWLD: %w", err)
	}
	demgID, err := l.CreateInstrument(ctx, ledger.Equity, "DEMG", "XETR", "Demo Emerging Markets", "EUR")
	if err != nil {
		return fmt.Errorf("creating DEMG: %w", err)
	}
	dbndID, err := l.CreateInstrument(ctx, ledger.Equity, "DBND", "XETR", "Demo Global Bonds", "EUR")
	if err != nil {
		return fmt.Errorf("creating DBND: %w", err)
	}

	months := todayDate.Year()*12 + int(todayDate.Month()) - 1 - 35
	start := time.Date(months/12, time.Month(months%12+1), 1, 0, 0, 0, 0, time.UTC)
	dwld := quoteSeriesFor(dwldID, "DWLD", dwldPrice, start, todayDate)
	demg := quoteSeriesFor(demgID, "DEMG", demgPrice, start, todayDate)
	dbnd := quoteSeriesFor(dbndID, "DBND", dbndPrice, start, todayDate)
	job := &prices.Job{DB: d}
	for _, s := range []*quoteSeries{dwld, demg, dbnd} {
		if err := job.Store(ctx, s.id, "demo", s.dates, s.prices); err != nil {
			return fmt.Errorf("storing the prices of %s: %w", s.symbol, err)
		}
	}

	deposit := func(account api.Account, portfolio api.Portfolio, amount string) api.TransactionCreate {
		return api.TransactionCreate{
			Type: ledger.Deposit, AccountID: account.ID.String(), PortfolioID: new(portfolio.ID.String()),
			Amount: &api.Money{Amount: decimal.RequireFromString(amount), Currency: "EUR"},
		}
	}
	feeOne := decimal.RequireFromString("1.00")
	buy := func(account api.Account, portfolio api.Portfolio, date string, instrument uuid.UUID,
		target int64, quote decimal.Decimal, fees *decimal.Decimal) *api.TransactionCreate {
		quantity := decimal.NewFromInt(target).Div(quote).Floor()
		if !quantity.IsPositive() {
			return nil
		}
		tx := api.TransactionCreate{
			Type: ledger.Buy, AccountID: account.ID.String(), PortfolioID: new(portfolio.ID.String()),
			Date: date, InstrumentID: new(instrument.String()), Quantity: &quantity, Price: &quote, Fees: fees,
		}
		return &tx
	}

	type event struct {
		date  string
		order int // 0 deposit, 1 buy, 2 income
		tx    api.TransactionCreate
	}
	var events []event
	add := func(date string, order int, tx api.TransactionCreate) {
		if date > today {
			return
		}
		tx.Date = date
		tx.Settlement = new(ledger.SettlementCash)
		events = append(events, event{date: date, order: order, tx: tx})
	}
	dbndUnits := decimal.Zero
	startMonth := months
	for m := 0; m < 36; m++ {
		ym := startMonth + m
		year, month := ym/12, time.Month(ym%12+1)
		add(firstWeekday(year, month, 1).Format(time.DateOnly), 0, deposit(investing, retirement, "510.00"))
		if monthIn(month, time.January, time.April, time.July, time.October) {
			add(firstWeekday(year, month, 1).Format(time.DateOnly), 0, deposit(pensionAccount, pensionPortfolio, "900.00"))
		}
		fifth := firstWeekday(year, month, 5).Format(time.DateOnly)
		if fifth <= today && m != 14 && m != 35 {
			if tx := buy(investing, retirement, fifth, dwldID, 400, dwld.byDate[fifth], &feeOne); tx != nil {
				add(fifth, 1, *tx)
			}
			if tx := buy(investing, retirement, fifth, demgID, 100, demg.byDate[fifth], &feeOne); tx != nil {
				add(fifth, 1, *tx)
			}
		}
		if fifth <= today && monthIn(month, time.January, time.April, time.July, time.October) && m != 35 {
			if tx := buy(pensionAccount, pensionPortfolio, fifth, dbndID, 900, dbnd.byDate[fifth], nil); tx != nil {
				dbndUnits = dbndUnits.Add(*tx.Quantity)
				add(fifth, 1, *tx)
			}
		}
		if monthIn(month, time.March, time.June, time.September, time.December) {
			date := firstWeekday(year, month, 15).Format(time.DateOnly)
			if date <= today && dbndUnits.IsPositive() {
				amount := dbndUnits.Mul(decimal.RequireFromString("0.35")).Round(2)
				add(date, 2, api.TransactionCreate{
					Type: ledger.Income, AccountID: pensionAccount.ID.String(),
					PortfolioID: new(pensionPortfolio.ID.String()), InstrumentID: new(dbndID.String()),
					Amount: &api.Money{Amount: amount, Currency: "EUR"},
				})
			}
		}
		add(firstWeekday(year, month, 25).Format(time.DateOnly), 0, deposit(savings, houseDeposit, "200.00"))
	}
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].date != events[j].date {
			return events[i].date < events[j].date
		}
		return events[i].order < events[j].order
	})
	batch := api.TransactionBatch{Items: make([]api.BatchItem, len(events))}
	for i := range events {
		batch.Items[i] = api.BatchItem{Transaction: &events[i].tx}
	}
	if _, err := l.Import(ctx, owner, today, "demo", batch); err != nil {
		return fmt.Errorf("importing the transactions: %w", err)
	}
	if _, err := l.SetOverride(ctx, owner, dbndID, api.Optional[string]{},
		api.Optional[decimal.Decimal]{Set: true, Value: new(decimal.Zero)}); err != nil {
		return fmt.Errorf("setting the bond fund's stock share: %w", err)
	}
	return nil
}

// quoteSeries is one instrument's daily quotes from the start day to today.
type quoteSeries struct {
	id     uuid.UUID
	symbol string
	dates  []string
	prices []decimal.Decimal
	byDate map[string]decimal.Decimal
}

// quoteSeriesFor computes the quotes of the instrument id from start to today, one per weekday.
func quoteSeriesFor(id uuid.UUID, symbol string, price func(float64) float64, start, today time.Time) *quoteSeries {
	s := &quoteSeries{id: id, symbol: symbol, byDate: map[string]decimal.Decimal{}}
	for day := start; !day.After(today); day = day.AddDate(0, 0, 1) {
		if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
			continue
		}
		n := float64(day.Sub(start) / (24 * time.Hour))
		date := day.Format(time.DateOnly)
		p := decimal.NewFromFloat(price(n)).Round(2)
		s.dates = append(s.dates, date)
		s.prices = append(s.prices, p)
		s.byDate[date] = p
	}
	return s
}

func dwldPrice(n float64) float64 {
	t := n / 365.25
	return 80 * math.Pow(1.07, t) *
		(1 + 0.04*math.Sin(2*math.Pi*n/97) + 0.02*math.Sin(2*math.Pi*n/23) - 0.14*math.Exp(-math.Pow((n-420)/45, 2)))
}

func demgPrice(n float64) float64 {
	t := n / 365.25
	return 30 * math.Pow(1.05, t) *
		(1 + 0.06*math.Sin(2*math.Pi*n/131) + 0.03*math.Sin(2*math.Pi*n/29) - 0.18*math.Exp(-math.Pow((n-420)/50, 2)))
}

func dbndPrice(n float64) float64 {
	t := n / 365.25
	return 50 * math.Pow(1.02, t) * (1 + 0.01*math.Sin(2*math.Pi*n/181) + 0.004*math.Sin(2*math.Pi*n/37))
}

// firstWeekday returns the first weekday on or after day in month of year.
func firstWeekday(year int, month time.Month, day int) time.Time {
	d := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

func monthIn(month time.Month, months ...time.Month) bool {
	for _, m := range months {
		if month == m {
			return true
		}
	}
	return false
}
