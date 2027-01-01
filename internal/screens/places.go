package screens

import (
	"sort"
	"strings"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/splits"
)

// The screens of one place: Account, Portfolio, Brokerage and Holding, each what its screen shows,
// formatted in the user's locale.

// transaction is t as a row of a list: its detail is its date, its instrument's symbol (but for a transfer of units,
// whose amount says it), the other side of a transfer (inside one account, by its portfolio), and "Paid out" for what
// was paid out of the account.
func (s *screen) transaction(t api.Transaction) api.TransactionRow {
	parts := []string{s.f.Date(t.Date)}
	if t.InstrumentID != nil && !ledger.UnitTransfer(t) {
		parts = append(parts, s.n.Instruments[*t.InstrumentID].Symbol)
	}
	if o := t.Counterpart; o != nil && !(o.AccountID == t.AccountID && sameID(o.PortfolioID, t.PortfolioID)) {
		place := s.n.Portfolio(o.PortfolioID) // inside one account, the other portfolio
		if o.AccountID != t.AccountID {
			place = s.n.Account(o.AccountID)
		}
		if t.Type == ledger.TransferOut {
			parts = append(parts, "to "+place)
		} else {
			parts = append(parts, "from "+place)
		}
	}
	ex := s.exchange(t)
	if ex != nil {
		parts = append(parts, *ex)
	}
	if t.Settlement == ledger.SettlementExternal && t.Type != ledger.Buy {
		parts = append(parts, "Paid out")
	}
	return api.TransactionRow{ID: t.ID, Type: t.Type, Detail: strings.Join(parts, " · "), Amount: s.amount(t), Exchange: ex}
}

// exchange is t's exchange text, "{out amount} → {in amount}" with the out side first, for a row of an exchange: a
// cash transfer whose counterpart's currency differs; nil for any other row.
func (s *screen) exchange(t api.Transaction) *string {
	c := t.Counterpart
	if c == nil || ledger.UnitTransfer(t) || c.Amount.Currency == t.Amount.Currency {
		return nil
	}
	out, in := t.Amount, c.Amount
	if t.Type == ledger.TransferIn {
		out, in = in, out
	}
	return new(s.f.Money(out.Amount, out.Currency) + " → " + s.f.Money(in.Amount, in.Currency))
}

// sameID says whether a and b are both nil or the same id.
func sameID(a, b *uuid.UUID) bool { return a == b || a != nil && b != nil && *a == *b }

// amount is t's amount with the sign of its direction, "+€100.00" or "−€40.00", or for a transfer of units its
// quantity and symbol, "−3 ASML". An income or a sale paid out still came in, and a buy paid from outside still went
// out, though not as cash.
func (s *screen) amount(t api.Transaction) string {
	sign := "+"
	if !ledger.CashIn(t.Type) {
		sign = "−" // a minus sign, U+2212
	}
	if ledger.UnitTransfer(t) {
		return sign + s.f.Quantity(*t.Quantity) + " " + s.n.Instruments[*t.InstrumentID].Symbol
	}
	return sign + s.f.Money(t.Amount.Amount, t.Amount.Currency)
}

// PlaceInput is what the screens of a place share: the user's formatter, their names, its currency, and what the
// handler loaded for it.
type PlaceInput struct {
	Base
	Currency     string
	Cash         []ledger.Cash
	Transactions []api.Transaction
	Holdings     []figures.Valued
	Hero         figures.Figures
	Chart        ChartData
}

// placeParts are what the screens of a place share: its cash, its holdings, its latest transactions, its figures and
// its chart.
type placeParts struct {
	cash         []api.CashRow
	holdings     []api.HoldingRow
	transactions []api.TransactionRow
	hero         api.Hero
	chart        api.Chart
}

// buildPlace adds the parts of a place's screen: its cash, each row named by cashName from its account; its holdings
// today valued in currency; its latest transactions; and its figures today and its chart, in currency.
func (s *screen) buildPlace(in PlaceInput, cashName func(account uuid.UUID) string) placeParts {
	out := placeParts{cash: []api.CashRow{}, holdings: []api.HoldingRow{}, transactions: []api.TransactionRow{}}
	for _, c := range in.Cash {
		if c.Amount.Amount.Round(api.Minor(c.Amount.Currency)).IsZero() {
			continue
		}
		out.cash = append(out.cash, api.CashRow{AccountID: c.AccountID, Name: cashName(c.AccountID), Currency: c.Amount.Currency,
			Value: s.f.Money(c.Amount.Amount, c.Amount.Currency)})
	}
	for _, t := range in.Transactions {
		out.transactions = append(out.transactions, s.transaction(t))
	}
	out.hero = s.hero(in.Hero, in.Currency)
	out.chart = s.chartOf(in.Chart.Dates, in.Chart.Series, in.Currency)
	out.holdings = s.holdingRows(in.Holdings, in.Currency)
	return out
}

// holdingRows are vs's rows with units, valued in currency, as a place screen lists them; never nil.
func (s *screen) holdingRows(vs []figures.Valued, currency string) []api.HoldingRow {
	out := []api.HoldingRow{}
	for _, v := range vs {
		if !v.Quantity.IsPositive() {
			continue
		}
		row := api.HoldingRow{ID: v.Instrument.ID, Name: v.Instrument.Name, Detail: s.f.Quantity(v.Quantity) + " × " + v.Instrument.Symbol,
			Value: unknown, Gain: unknownSigned, Stale: v.Stale, Partial: s.holding(v), CheckSplit: v.CheckSplit}
		if a, in := amountsIn(v, currency); a != nil && a.Value != nil {
			row.Value, row.Gain = s.f.Money(*a.Value, in), s.money(*a.Gain, in)
		}
		out = append(out, row)
	}
	return out
}

// AccountInput is what Account is built from.
type AccountInput struct {
	Place      PlaceInput
	Account    api.Account
	Brokerages []api.Choice
	Panels     []api.Panel
}

// Account answers the Account screen of an account, and whether a rate was missing.
func Account(in AccountInput) (api.AccountScreen, bool) {
	s := &screen{f: in.Place.Format, n: in.Place.Names, reasons: in.Place.Unvalued}
	p := s.buildPlace(in.Place, func(uuid.UUID) string { return in.Account.Name })
	brokerage := api.Choice{ID: in.Account.BrokerageID, Name: s.n.Name[in.Account.BrokerageID]}
	return api.AccountScreen{Account: in.Account, Brokerage: brokerage, Brokerages: in.Brokerages, Cash: p.cash,
		Holdings: p.holdings, Transactions: p.transactions, Incomplete: s.close(), Hero: p.hero, Chart: p.chart, Panels: in.Panels}, s.missingRate()
}

// PortfolioInput is what Portfolio is built from.
type PortfolioInput struct {
	Place      PlaceInput
	Portfolio  api.Portfolio
	Others     []api.Choice
	Allocation Allocation
}

// Portfolio answers the Portfolio screen of a portfolio, and whether a rate was missing.
func Portfolio(in PortfolioInput) (api.PortfolioScreen, bool) {
	s := &screen{f: in.Place.Format, n: in.Place.Names, reasons: in.Place.Unvalued}
	p := s.buildPlace(in.Place, s.n.Account)
	allocation := s.allocation(in.Allocation, in.Portfolio.Currency)
	return api.PortfolioScreen{Portfolio: in.Portfolio, Others: in.Others, Allocation: allocation, Cash: p.cash,
		Holdings: p.holdings, Transactions: p.transactions, Incomplete: s.close(), Hero: p.hero, Chart: p.chart}, s.missingRate()
}

// BrokerageInput is what Brokerage is built from.
type BrokerageInput struct {
	Place     PlaceInput
	Brokerage api.Brokerage
}

// Brokerage answers the Brokerage screen of a brokerage, and whether a rate was missing.
func Brokerage(in BrokerageInput) (api.BrokerageScreen, bool) {
	s := &screen{f: in.Place.Format, n: in.Place.Names, reasons: in.Place.Unvalued}
	p := s.buildPlace(in.Place, func(a uuid.UUID) string { return s.n.Name[a] })
	accounts := []api.TextRow{}
	for _, a := range s.n.Accounts {
		if a.BrokerageID == in.Brokerage.ID {
			accounts = append(accounts, api.TextRow{ID: a.ID, Name: a.Name, Detail: a.Currency})
		}
	}
	return api.BrokerageScreen{Brokerage: in.Brokerage, Accounts: accounts, Cash: p.cash, Transactions: p.transactions,
		Hero: p.hero, Chart: p.chart, Incomplete: s.close()}, s.missingRate()
}

// HoldingScreenInput is what HoldingScreen is built from: the holding valued in the scope's currency, its
// transactions, its splits and unit rows, its price or its plugin's chart, and its panel.
type HoldingScreenInput struct {
	Base
	Instrument   api.Instrument
	Valued       figures.Valued
	Transactions []api.Transaction
	Splits       splits.History // the instrument's splits and how they stand
	SplitRows    []splits.Row   // its unit rows, on every date, as the splits were decided on
	Currency     string
	Chart        ChartData       // a plugin-valued holding's: its value and profit
	Quotes       []figures.Quote // any other's: its price
	PriceDates   []string        // the dates of Quotes' chart
	Panel        *api.Panel
}

// HoldingScreen answers the Holding screen of one holding in a scope, and whether a rate was missing.
func HoldingScreen(in HoldingScreenInput) (api.HoldingScreen, bool) {
	s := &screen{f: in.Format, n: in.Names, reasons: in.Unvalued}
	v, i := in.Valued, in.Instrument
	listing := []string{i.Symbol}
	if i.Exchange != nil {
		listing = append(listing, *i.Exchange)
	}
	out := api.HoldingScreen{Instrument: i, Listing: strings.Join(append(listing, i.Currency), " · "), Stale: v.Stale,
		Lots: []api.LotRow{}, Transactions: []api.TransactionRow{}, Splits: []api.SplitRow{}}
	// In both currencies when they differ.
	if a, in := amountsIn(v, in.Currency); a != nil {
		both := func(write func(decimal.Decimal, string) string, pick func(*figures.Amounts) decimal.Decimal) string {
			text := write(pick(a), in)
			if v.Native != nil && in != i.Currency {
				text += " · " + write(pick(v.Native), i.Currency)
			}
			return text
		}
		f := &api.HoldingScreenFigures{Quantity: s.f.Quantity(v.Quantity), AvgPrice: unknown, Value: unknown, Gain: unknownSigned,
			Cost:         both(s.f.Money, func(a *figures.Amounts) decimal.Decimal { return a.Cost }),
			Income:       both(s.f.Money, func(a *figures.Amounts) decimal.Decimal { return a.Income }),
			RealisedGain: s.money(a.RealisedGain, in)}
		if a.Value != nil { // with no value, its value and gain are unknown, not 0 and its cost lost
			f.Value = both(s.f.Money, func(a *figures.Amounts) decimal.Decimal { return *a.Value })
			f.Gain = s.money(*a.Gain, in)
		}
		if a.AvgPrice != nil {
			f.AvgPrice = both(s.f.Price, func(a *figures.Amounts) decimal.Decimal { return *a.AvgPrice })
		}
		out.Figures = f
	}
	if v.Price != nil {
		out.Price, out.PriceDate = new(s.f.Price(v.Price.Price, i.Currency)), new(s.f.Date(v.Price.Date))
		out.LastTrade = v.Price.Source == "trade"
	}
	for _, lot := range v.Holding.Lots() {
		out.Lots = append(out.Lots, api.LotRow{Opened: s.f.Date(lot.Opened),
			Place: s.n.Name[lot.Account] + " · " + s.n.Portfolio(lot.PortfolioID()), Quantity: s.f.Quantity(lot.Quantity),
			Price: s.f.Price(lot.Price, i.Currency), Cost: s.f.Money(lot.Cost, i.Currency)})
	}
	for _, t := range in.Transactions {
		out.Transactions = append(out.Transactions, s.transaction(t))
	}
	out.Splits = s.splitRows(in.Splits, in.SplitRows, i.Currency)
	out.Fraction = s.splitFraction(in.Splits, in.SplitRows)
	if v.Plugin != "" { // a plugin-valued kind has no price: its value and profit, as a place's chart has them
		out.Chart = new(s.chartOf(in.Chart.Dates, in.Chart.Series, in.Currency))
	} else {
		out.Chart = s.priceChart(in.Quotes, in.PriceDates, i.Currency)
	}
	out.Panel = in.Panel
	if v.Plugin != "" && v.Unvalued != "" { // a plugin-valued kind has no price's line
		s.note(v.Missing, i.ID)
	} else {
		s.note(v.Missing) // a missing price is said by the price's line
	}
	out.Incomplete = s.close()
	return out, s.missingRate()
}

// priceChart is the chart of an instrument's price in currency over dates, from its quotes (ascending): the latest
// quote on or before each date, from the first quote on; nil without one.
func (s *screen) priceChart(quotes []figures.Quote, dates []string, currency string) *api.Chart {
	if len(quotes) == 0 {
		return nil
	}
	out := &api.Chart{Points: []api.ChartPoint{}}
	var first, last decimal.Decimal
	for _, d := range dates {
		i := sort.Search(len(quotes), func(i int) bool { return quotes[i].Date > d }) - 1
		if i < 0 {
			continue
		}
		if len(out.Points) == 0 {
			first = quotes[i].Price
		}
		last = quotes[i].Price
		out.Points = append(out.Points, api.ChartPoint{Date: s.f.Date(d),
			Value: api.Amount{Amount: last.Round(4), Text: s.f.Price(last, currency)}})
	}
	if len(out.Points) == 0 {
		return nil
	}
	change := last.Sub(first).Round(format.PricePlaces(currency)) // at the prices' precision
	out.Change = api.Signed{Text: s.f.SignedPrice(change, currency), Direction: direction(change)}
	out.Return = s.percent(figures.Ratio(last.Sub(first), first))
	return out
}

// Allocation is what a portfolio's Allocation is built from: its slices by instrument and by class, and the figures
// they come from.
type Allocation struct {
	ByInstrument []figures.Slice
	ByClass      []figures.Slice
	Figures      figures.Figures
}

// allocation is the Allocation of the place the screen's book was read for, valued in currency, formatted. What it
// leaves out, such as a rate for cash that no other part of the screen converts, joins the screen's Partial line.
func (s *screen) allocation(in Allocation, currency string) api.Allocation {
	format := func(slices []figures.Slice) []api.AllocationSlice {
		list := make([]api.AllocationSlice, 0, len(slices))
		for _, x := range slices {
			share := x.Share.Round(4)
			a := api.AllocationSlice{Key: x.Key, Value: s.f.Money(x.Value, currency), Share: s.f.Percent(share), Ratio: share}
			if x.Instrument != nil {
				a.ID, a.Name = &x.Instrument.ID, &x.Instrument.Name
			}
			list = append(list, a)
		}
		return list
	}
	classes := format(in.ByClass)
	return api.Allocation{Instruments: format(in.ByInstrument), Classes: classes, Partial: s.noteFigures(in.Figures)}
}
