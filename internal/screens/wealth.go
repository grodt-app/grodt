package screens

import (
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
)

// WealthInput is what Wealth is built from: the user's formatter, their places and instruments, the figures of
// each scope it shows, and what it says about their data.
type WealthInput struct {
	Base
	Currency   string            // the home currency, which the hero and brokerages are in
	Hero       figures.Figures   // the total: every portfolio, and the rows without one
	Portfolios []figures.Figures // each portfolio's, in Names.Portfolios' order
	Brokerages []figures.Figures // each brokerage's, in Names.Brokerages' order
	Chart      ChartData
	Stale      bool
	FailedJobs int
	NoProvider bool
}

// Wealth answers Wealth: the total, and the value and return of every portfolio and brokerage, today. It also says
// whether a rate was missing, so that the handler queues its backfill.
func Wealth(input WealthInput) (api.WealthScreen, bool) {
	s := &screen{f: input.Format, n: input.Names, reasons: input.Unvalued}
	out := api.WealthScreen{Portfolios: []api.ScreenRow{}, Brokerages: []api.ScreenRow{},
		Stale: input.Stale, FailedJobs: input.FailedJobs, NoProvider: input.NoProvider}
	out.Hero = s.hero(input.Hero, input.Currency)
	out.Chart = s.chartOf(input.Chart.Dates, input.Chart.Series, input.Currency)
	for i, p := range input.Names.Portfolios {
		row := s.row(p.ID, p.Name, p.Currency, input.Portfolios[i], p.Currency)
		row.Icon = p.Icon
		out.Portfolios = append(out.Portfolios, row)
	}
	accounts := map[uuid.UUID]int{} // by brokerage
	for _, a := range input.Names.Accounts {
		accounts[a.BrokerageID]++
	}
	for i, b := range input.Names.Brokerages {
		detail := s.f.Number(decimal.NewFromInt(int64(accounts[b.ID])), 0) + " accounts"
		switch accounts[b.ID] {
		case 0:
			detail = "No accounts"
		case 1:
			detail = "1 account"
		}
		out.Brokerages = append(out.Brokerages, s.row(b.ID, b.Name, detail, input.Brokerages[i], input.Currency))
	}
	out.Incomplete = s.close()
	return out, s.missingRate()
}
