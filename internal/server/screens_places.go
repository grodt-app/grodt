package server

import (
	"context"
	"net/http"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/places"
	"github.com/grodt-app/grodt/internal/screens"
)

// The screens of one place: GET /screens/account/{id}, /screens/portfolio/{id}, /screens/brokerage/{id}
// and /screens/holding/{instrumentId}, each what its screen shows, formatted in the user's locale.

// latest is how many transactions a place's screen lists.
const latest = 5

// names are what a screen names the user's places and instruments by.
type names struct {
	brokerages  []api.Choice                 // by name
	portfolios  []api.Portfolio              // in the user's order; only the id, name, icon, currency and the flag
	accounts    []api.Account                // by name; only the id, name, brokerage and currency
	name        map[uuid.UUID]string         // of every account, brokerage and portfolio, by id
	brokerageOf map[uuid.UUID]uuid.UUID      // by account
	instruments map[uuid.UUID]api.Instrument // every instrument the ledger names, as the user sees it, by id
}

// readNames reads the names of owner's places and instruments.
func (s *Server) readNames(ctx context.Context, owner uuid.UUID) (*names, error) {
	n := &names{brokerages: []api.Choice{}, name: map[uuid.UUID]string{}, brokerageOf: map[uuid.UUID]uuid.UUID{},
		instruments: map[uuid.UUID]api.Instrument{}}
	brokerages, err := places.ScreenBrokerages(ctx, s.db, owner)
	if err != nil {
		return nil, err
	}
	for _, b := range brokerages {
		n.brokerages, n.name[b.ID] = append(n.brokerages, b), b.Name
	}
	portfolios, err := places.ScreenPortfolios(ctx, s.db, owner)
	if err != nil {
		return nil, err
	}
	for _, p := range portfolios {
		n.portfolios, n.name[p.ID] = append(n.portfolios, p), p.Name
	}
	accounts, err := places.ScreenAccounts(ctx, s.db, owner)
	if err != nil {
		return nil, err
	}
	for _, a := range accounts {
		n.accounts, n.name[a.ID], n.brokerageOf[a.ID] = append(n.accounts, a), a.Name, a.BrokerageID
	}
	instruments, err := s.ledger.Instruments(ctx, owner)
	for _, i := range instruments {
		n.instruments[i.ID] = i
	}
	return n, err
}

// placeInput loads what the screens of a place show: its cash, its latest transactions, its holdings and its figures
// today, and its chart over range.
func (s *Server) placeInput(r *http.Request, sc *screen, scope ledger.Scope, currency string, chart screens.ChartQuery) (screens.PlaceInput, *figures.Book, error) {
	cash, err := s.ledger.Cash(r.Context(), sc.u.ID, scope)
	if err != nil {
		return screens.PlaceInput{}, nil, err
	}
	txs, _, err := s.ledger.List(r.Context(), sc.u.ID, ledger.Filter{Scope: scope}, "", latest)
	if err != nil {
		return screens.PlaceInput{}, nil, err
	}
	book, err := s.reader.Read(r.Context(), sc.u.ID, scope, nil, sc.today, currency)
	if err != nil {
		return screens.PlaceInput{}, nil, err
	}
	dates := chart.Dates(book.First(book.In))
	book.Ask(dates...) // one valuation call per plugin-valued kind, the chart's dates and today
	holdings := book.Holdings(book.In, currency)
	return screens.PlaceInput{
		Base:     screens.Base{Format: sc.f, Names: screenNames(sc.n), Unvalued: unvalued(book, holdings)},
		Currency: currency, Cash: cash, Transactions: txs,
		Holdings: holdings,
		Hero:     book.Figures(book.In, currency),
		Chart:    screens.ChartData{Dates: dates, Series: book.Series(book.In, currency, dates)},
	}, book, nil
}

// getAccountScreen answers the Account screen of the path's account.
func (s *Server) getAccountScreen(w http.ResponseWriter, r *http.Request) error {
	a, err := s.loadAccountRow(r)
	if err != nil {
		return err
	}
	sc, err := s.openScreen(r)
	if err != nil {
		return err
	}
	if err := sc.dated(); err != nil {
		return err
	}
	chart, field, problem := screens.CheckChart(r.URL.Query(), sc.today)
	if field != "" {
		return queryError(field, problem)
	}
	p, _, err := s.placeInput(r, sc, ledger.Scope{AccountID: &a.ID}, a.Currency, chart)
	if err != nil {
		return err
	}
	panels := s.accountPanels(currentUser(r))
	out, missing := screens.Account(screens.AccountInput{Place: p, Account: a, Brokerages: sc.n.brokerages, Panels: panels})
	if missing {
		s.queueFX(r.Context())
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// getHoldingListScreen answers the Holdings screen: every holding of the query's scope with units, as
// GET /holdings values them.
func (s *Server) getHoldingListScreen(w http.ResponseWriter, r *http.Request) error {
	sc, err := s.openScreen(r)
	if err != nil {
		return err
	}
	if err := sc.dated(); err != nil {
		return err
	}
	scope, err := scopeOf(r.URL.Query())
	if err != nil {
		return err
	}
	if err := s.checkScope(r, scope); err != nil {
		return err
	}
	currency, err := s.reportingCurrencyFor(r, scope)
	if err != nil {
		return err
	}
	book, err := s.reader.Read(r.Context(), sc.u.ID, scope, nil, sc.today, currency)
	if err != nil {
		return err
	}
	book.Ask() // today only
	holdings := book.Holdings(book.In, currency)
	out, missing := screens.HoldingList(screens.HoldingListInput{
		Base:      screens.Base{Format: sc.f, Names: screenNames(sc.n), Unvalued: unvalued(book, holdings)},
		Currency:  currency,
		Holdings:  holdings,
		Scope:     scope,
		ClassesOf: book.ClassesOf,
	})
	if missing {
		s.queueFX(r.Context())
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// getPortfolioScreen answers the Portfolio screen of the path's portfolio.
func (s *Server) getPortfolioScreen(w http.ResponseWriter, r *http.Request) error {
	portfolio, err := s.loadPortfolioRow(r)
	if err != nil {
		return err
	}
	sc, err := s.openScreen(r)
	if err != nil {
		return err
	}
	if err := sc.dated(); err != nil {
		return err
	}
	chart, field, problem := screens.CheckChart(r.URL.Query(), sc.today)
	if field != "" {
		return queryError(field, problem)
	}
	p, book, err := s.placeInput(r, sc, ledger.Scope{PortfolioID: &portfolio.ID}, portfolio.Currency, chart)
	if err != nil {
		return err
	}
	others := []api.Choice{}
	for _, o := range sc.n.portfolios {
		if o.ID != portfolio.ID {
			others = append(others, api.Choice{ID: o.ID, Name: o.Name})
		}
	}
	byInstrument, byClass, fig := book.Allocation(book.In, portfolio.Currency)
	allocation := screens.Allocation{ByInstrument: byInstrument, ByClass: byClass, Figures: fig}
	out, missing := screens.Portfolio(screens.PortfolioInput{Place: p, Portfolio: portfolio, Others: others, Allocation: allocation})
	if missing {
		s.queueFX(r.Context())
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// getBrokerageScreen answers the Brokerage screen of the path's brokerage.
func (s *Server) getBrokerageScreen(w http.ResponseWriter, r *http.Request) error {
	b, err := s.loadBrokerageRow(r)
	if err != nil {
		return err
	}
	sc, err := s.openScreen(r)
	if err != nil {
		return err
	}
	scope := ledger.Scope{BrokerageID: &b.ID}
	home, err := s.reportingCurrencyFor(r, scope)
	if err != nil {
		return err
	}
	if err := sc.dated(); err != nil {
		return err
	}
	chart, field, problem := screens.CheckChart(r.URL.Query(), sc.today)
	if field != "" {
		return queryError(field, problem)
	}
	p, _, err := s.placeInput(r, sc, scope, home, chart)
	if err != nil {
		return err
	}
	out, missing := screens.Brokerage(screens.BrokerageInput{Place: p, Brokerage: b})
	if missing {
		s.queueFX(r.Context())
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// getHoldingScreen answers the Holding screen of the path's instrument in the query's scope, as GET
// /holdings/{instrumentId} reads it.
func (s *Server) getHoldingScreen(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(r.PathValue("instrumentId"))
	if err != nil {
		return errNotFound
	}
	ctx, u := r.Context(), currentUser(r)
	// First, so that another user's instrument answers not_found whatever the query.
	if _, err := s.ledger.Instrument(ctx, u.ID, id); err != nil {
		return ledgerError(err)
	}
	sc, err := s.openScreen(r)
	if err != nil {
		return err
	}
	var currency string
	book, today, currency, err := s.book(r, &id) // the chart ends on the day the book is valued
	sc.today = today
	if err != nil {
		return err
	}
	chart, field, problem := screens.CheckChart(r.URL.Query(), sc.today)
	if field != "" {
		return queryError(field, problem)
	}
	dates := chart.Dates(book.First(book.In))
	// Before the holding is valued: one valuation call when its kind is plugin-valued, the chart's dates and today.
	book.Ask(dates...)
	valued := s.valueHoldings(ctx, book, currency)
	if len(valued) == 0 {
		return errNotFound
	}
	v := valued[0]
	scope, err := scopeOf(r.URL.Query()) // readHoldings has checked it
	if err != nil {
		return err
	}
	txs, _, err := s.ledger.List(ctx, u.ID, ledger.Filter{Scope: scope, InstrumentID: &id}, "", latest)
	if err != nil {
		return err
	}
	panel := s.holdingPanel(u, v.Plugin, v.Instrument.Kind)
	in := screens.HoldingScreenInput{
		Base:         screens.Base{Format: sc.f, Names: screenNames(sc.n), Unvalued: unvalued(book, valued)},
		Instrument:   v.Instrument,
		Valued:       v,
		Transactions: txs,
		Splits:       book.Splits(id),
		SplitRows:    book.SplitRows(id),
		Currency:     currency, Panel: panel}
	if v.Plugin != "" { // a plugin-valued kind has no price: its value and profit, as a place's chart has them
		in.Chart = screens.ChartData{Dates: dates, Series: book.HoldingSeries(book.In, id, currency, dates)}
	} else {
		in.Quotes = book.Quotes(id)
		first := ""
		if len(in.Quotes) > 0 {
			first = in.Quotes[0].Date
		}
		in.PriceDates = chart.Dates(first)
	}
	out, missing := screens.HoldingScreen(in)
	if missing {
		s.queueFX(ctx)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
