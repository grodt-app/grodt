package server

import (
	"net/http"
	"slices"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/places"
	"github.com/grodt-app/grodt/internal/screens"
)

// Screen endpoints: GET /screens/{screen}, one per screen of a client, answer everything the screen shows,
// computed and formatted in the user's locale. Each reads the ledger once into a figures.Book and asks it for every
// scope the screen shows; package screens builds the answer.

// screen is one request's screen: its user, the formatter of their locale, the names of their places and
// instruments, and their today.
type screen struct {
	u     user
	f     format.Formatter
	n     *names
	today string // "" while the user has no time zone
}

// openScreen opens the screen r asks for, for its user.
func (s *Server) openScreen(r *http.Request) (*screen, error) {
	u := currentUser(r)
	n, err := s.readNames(r.Context(), u.ID)
	if err != nil {
		return nil, err
	}
	today, _ := u.today(s.now())
	return &screen{u: u, f: format.For(u.Locale), n: n, today: today}, nil
}

// dated says whether the user has a today, which figures are computed to. Its error is errNoTimeZone when not.
func (s *screen) dated() error {
	if s.today == "" {
		return errNoTimeZone
	}
	return nil
}

// everything is what a screen over all of the user's money starts from: the screen, its home currency, the book
// of everything to today, the data status and the market-data providers.
func (s *Server) everything(r *http.Request) (*screen, string, *figures.Book, api.DataStatus, int, error) {
	sc, err := s.openScreen(r)
	if err != nil {
		return nil, "", nil, api.DataStatus{}, 0, err
	}
	if err := sc.dated(); err != nil {
		return nil, "", nil, api.DataStatus{}, 0, err
	}
	home, err := s.reportingCurrencyFor(r, ledger.Scope{})
	if err != nil {
		return nil, "", nil, api.DataStatus{}, 0, err
	}
	currencies := []string{home}
	for _, p := range sc.n.portfolios {
		currencies = append(currencies, p.Currency)
	}
	book, err := s.reader.Read(r.Context(), sc.u.ID, ledger.Scope{}, nil, sc.today, currencies...)
	var status api.DataStatus
	if err == nil {
		status, err = s.dataStatus(r.Context(), sc.u)
	}
	if err != nil {
		return nil, "", nil, api.DataStatus{}, 0, err
	}
	providers, err := s.marketDataProviders(r.Context())
	if err != nil {
		return nil, "", nil, api.DataStatus{}, 0, err
	}
	return sc, home, book, status, len(providers), nil
}

// getWealthScreen answers Wealth: the total, and the value and return of every portfolio and brokerage, today.
func (s *Server) getWealthScreen(w http.ResponseWriter, r *http.Request) error {
	sc, home, book, status, providers, err := s.everything(r)
	if err != nil {
		return err
	}
	chart, field, problem := screens.CheckChart(r.URL.Query(), sc.today)
	if field != "" {
		return queryError(field, problem)
	}
	worth := func(figures.Key) bool { return true }
	first := book.First(worth)
	dates := chart.Dates(first)
	book.Ask(dates...) // one valuation call per plugin-valued kind
	portfolios := make([]figures.Figures, len(sc.n.portfolios))
	for i, p := range sc.n.portfolios {
		portfolios[i] = book.Figures(func(k figures.Key) bool { return k.Portfolio == p.ID }, p.Currency)
	}
	brokerages := make([]figures.Figures, len(sc.n.brokerages))
	for i, b := range sc.n.brokerages {
		brokerages[i] = book.Figures(func(k figures.Key) bool { return sc.n.brokerageOf[k.Account] == b.ID }, home)
	}
	holdings := book.Holdings(func(figures.Key) bool { return true }, home)
	out, missing := screens.Wealth(screens.WealthInput{
		Base:       screens.Base{Format: sc.f, Names: screenNames(sc.n), Unvalued: unvalued(book, holdings)},
		Currency:   home,
		Hero:       book.Figures(worth, home),
		Portfolios: portfolios,
		Brokerages: brokerages,
		Chart:      screens.ChartData{Dates: dates, Series: book.Series(worth, home, dates)},
		Stale:      status.Stale, FailedJobs: status.FailedJobs, NoProvider: providers == 0 && !s.demo,
	})
	if missing {
		s.queueFX(r.Context()) // the backfill of a missing rate
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// getHomeScreen answers Home: the long-term total, its growth, year by year and this month's plan.
func (s *Server) getHomeScreen(w http.ResponseWriter, r *http.Request) error {
	sc, home, book, status, providers, err := s.everything(r)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(*sc.u.TimeZone)
	if err != nil {
		return err
	}
	planLines, err := places.PlanLines(r.Context(), s.db, sc.u.ID)
	if err != nil {
		return err
	}
	lines := make([]figures.PlanLine, len(planLines))
	for i, line := range planLines {
		lines[i] = figures.PlanLine{Portfolio: uuid.UUID{}, Period: line.Period,
			Made: line.CreatedAt.In(loc).Format(time.DateOnly)}
		if line.PortfolioID != nil {
			lines[i].Portfolio = *line.PortfolioID
		}
	}
	longTerm := map[uuid.UUID]bool{}
	for _, p := range sc.n.portfolios {
		longTerm[p.ID] = p.LongTerm
	}
	worth := func(k figures.Key) bool { return k.Portfolio == (uuid.UUID{}) || longTerm[k.Portfolio] }
	first := book.First(worth)
	dates := figures.Dates(figures.Start("ALL", sc.today, first), sc.today)
	yearEnds := figures.YearEnds(first, sc.today)
	book.Ask(slices.Concat(dates, yearEnds)...)
	holdings := book.Holdings(worth, home)
	out, missing := screens.Home(screens.HomeInput{
		Base:       screens.Base{Format: sc.f, Names: screenNames(sc.n), Unvalued: unvalued(book, holdings)},
		Currency:   home,
		Total:      book.Figures(worth, home),
		Chart:      screens.ChartData{Dates: dates, Series: book.Series(worth, home, dates)},
		YearEnds:   yearEnds,
		YearSeries: book.Series(worth, home, yearEnds),
		Lines:      planLines,
		Month:      book.PlanMonth(lines),
		Today:      sc.today,
		Stale:      status.Stale, FailedJobs: status.FailedJobs, NoProvider: providers == 0 && !s.demo,
	})
	if missing {
		s.queueFX(r.Context()) // the backfill of a missing rate
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// screenNames are the names of a user's places and instruments as package screens takes them.
func screenNames(n *names) *screens.Names {
	return &screens.Names{Brokerages: n.brokerages, Portfolios: n.portfolios, Accounts: n.accounts,
		Name: n.name, BrokerageOf: n.brokerageOf, Instruments: n.instruments}
}

// unvalued is why a plugin could not value each instrument of valued, as figures.Book.Unvalued says it, for
// screens.Base.Unvalued; nil when it says none.
func unvalued(book *figures.Book, valued []figures.Valued) map[uuid.UUID]string {
	var out map[uuid.UUID]string
	for _, v := range valued {
		if why := book.Unvalued(v.Instrument.ID); why != "" {
			if out == nil {
				out = map[uuid.UUID]string{}
			}
			out[v.Instrument.ID] = why
		}
	}
	return out
}
