package screens

import (
	"fmt"
	"strings"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/ledger"
)

// The screens of the ledger: Transactions, Transaction, and Data and jobs.

// CheckPeriod is the first day of period, "year" or "12m", that ends today (YYYY-MM-DD, both): 1 January, or the
// day after the same date a year before, so that a 29 February the year before lacks rolls over to 1 March. It
// returns the message of a period it does not know, "" for one it does.
func CheckPeriod(period, today string) (from, problem string) {
	switch period {
	case "year":
		return today[:4] + "-01-01", ""
	case "12m":
		d, _ := time.Parse(time.DateOnly, today)
		return d.AddDate(0, 0, 1).AddDate(-1, 0, 0).Format(time.DateOnly), ""
	}
	return "", `is not "year" or "12m".`
}

// TransactionsInput is what Transactions is built from: a page of the transactions the query's filters pick.
type TransactionsInput struct {
	Base
	Items      []api.Transaction
	NextCursor *string
}

// Transactions answers the Transactions screen: a page of transactions, newest first, in one group per month.
func Transactions(in TransactionsInput) api.TransactionsScreen {
	s := &screen{f: in.Format, n: in.Names}
	out := api.TransactionsScreen{Months: []api.TransactionMonth{}, NextCursor: in.NextCursor}
	for _, tx := range in.Items {
		if title := s.f.Month(tx.Date); len(out.Months) == 0 || out.Months[len(out.Months)-1].Title != title {
			out.Months = append(out.Months, api.TransactionMonth{Title: title})
		}
		m := &out.Months[len(out.Months)-1]
		m.Rows = append(m.Rows, s.transaction(tx))
	}
	return out
}

// TransactionInput is what Transaction is built from: one of the user's transactions.
type TransactionInput struct {
	Base
	Transaction api.Transaction
}

// Transaction answers the Transaction screen of one transaction.
func Transaction(in TransactionInput) api.TransactionScreen {
	s := &screen{f: in.Format, n: in.Names}
	f, n := s.f, s.n
	tx := in.Transaction
	out := api.TransactionScreen{Type: tx.Type, Amount: s.amount(tx), Units: ledger.UnitTransfer(tx), Exchange: s.exchange(tx),
		Date: f.Date(tx.Date), Account: api.Choice{ID: tx.AccountID, Name: n.Account(tx.AccountID)}, Settlement: tx.Settlement,
		Form: api.TransactionForm{Transaction: tx}}
	if tx.PortfolioID != nil {
		out.Portfolio = &api.Choice{ID: *tx.PortfolioID, Name: n.Portfolio(tx.PortfolioID)}
	}
	if c := tx.Counterpart; c != nil && !(c.AccountID == tx.AccountID && sameID(c.PortfolioID, tx.PortfolioID)) {
		out.Counterpart = &api.Choice{ID: c.ID, Name: n.Account(c.AccountID) + " · " + n.Portfolio(c.PortfolioID)}
	}
	if tx.InstrumentID != nil {
		i := n.Instruments[*tx.InstrumentID]
		out.Instrument = &api.Choice{ID: i.ID, Name: i.Symbol + " · " + i.Name}
		out.Form.Instrument = &i
		if out.Units && i.ValuedByPlugin {
			out.Worth = new(f.Money(tx.Amount.Amount, tx.Amount.Currency))
		}
		if tx.Price != nil {
			out.Price = new(f.Price(*tx.Price, i.Currency))
		}
		if tx.Fees != nil {
			out.Fees = new(f.Money(*tx.Fees, i.Currency))
		}
	}
	if tx.Quantity != nil && !out.Units {
		out.Quantity = new(f.Quantity(*tx.Quantity))
	}
	return out
}

// JobsInput is what Jobs is built from: how fresh the stored market data is, the jobs the user may see, and their
// time zone and clock.
type JobsInput struct {
	Base
	TimeZone *string
	Status   api.DataStatus
	Jobs     []api.Job
	Now      time.Time
}

// Jobs answers Data and jobs: how fresh the stored market data is, and every job the user may see, with its times
// in their time zone (UTC while they have none).
func Jobs(in JobsInput) api.JobsScreen {
	f := in.Format
	loc := time.UTC
	if in.TimeZone != nil {
		if l, err := time.LoadLocation(*in.TimeZone); err == nil {
			loc = l
		}
	}
	status := in.Status
	out := api.JobsScreen{Data: []api.ScreenLine{{Text: "No exchange rates stored yet"}}, Jobs: []api.JobRow{}}
	if status.FXDate != nil {
		out.Data[0].Text = "Exchange rates up to " + f.Date(*status.FXDate)
	}
	for _, q := range status.Quotes {
		kind := q.Kind
		if kind == ledger.Equity {
			kind = "Equities"
		}
		line := kind + " you hold: no prices stored yet"
		if q.OldestDate != nil {
			line = kind + " you hold: prices up to " + f.Date(*q.OldestDate)
		}
		out.Data = append(out.Data, api.ScreenLine{Text: line})
		if len(q.NeedsSymbol) > 0 {
			symbols := make([]string, len(q.NeedsSymbol))
			for k, i := range q.NeedsSymbol {
				symbols[k] = i.Symbol
				if i.Exchange != nil {
					symbols[k] += " · " + *i.Exchange
				}
			}
			out.Data = append(out.Data, api.ScreenLine{Error: true, Text: kind + " needing a symbol: " +
				strings.Join(symbols, ", ") +
				". No market-data provider can find their prices until a provider code is set on the Plugins page."})
		}
	}
	now := in.Now
	for _, j := range in.Jobs {
		row := api.JobRow{ID: j.ID, Scope: j.Scope, State: "never"}
		note := []string{"Only when started"}
		if j.Schedule != nil {
			note[0] = fmt.Sprintf("Schedule %s (%s)", *j.Schedule, j.TimeZone)
		}
		if j.NextRunAt != nil {
			note = append(note, "Next run "+f.DateTime(*j.NextRunAt, loc))
		}
		if last := j.Last; last != nil {
			row.State, row.Error = last.State, last.Error
			if last.FinishedAt != nil {
				result := map[string]string{jobs.StateSucceeded: "Succeeded", jobs.StateFailed: "Failed"}[last.State]
				if last.Summary != nil && *last.Summary != "" {
					result += ". " + *last.Summary
				}
				note = append(note, "Last run "+f.DateTime(*last.FinishedAt, loc)+": "+result)
			}
		}
		if a := j.Active; a != nil {
			row.State, row.Error = a.State, nil
			if a.State == jobs.StateQueued && a.Attempt > 0 {
				row.State = "retrying"
			}
			if a.State == jobs.StateWaiting {
				reason := ""
				if a.Reason != nil {
					reason = *a.Reason
				}
				row.Error = new("Waiting until " + f.DateTime(a.RunAt, loc) + ": " + reason)
			} else if a.Error != nil {
				row.Error = new("Failed, trying again " + f.DateTime(a.RunAt, loc) + ": " + *a.Error)
			}
			out.Busy = out.Busy || a.State == jobs.StateRunning || !a.RunAt.After(now)
		}
		row.Note = strings.Join(note, ". ")
		out.Jobs = append(out.Jobs, row)
	}
	return out
}
