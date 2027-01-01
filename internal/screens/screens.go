// Package screens builds the answers of the screen endpoints from the values a handler
// loaded: the user's locale and today, their places and instruments, and the figures of the book.
// It reads no database, calls no plugin and reads no clock; a rate the screen lacks is queued by the
// handler through Queue.
package screens

import (
	"fmt"
	"slices"
	"strings"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/fx"
)

// unknown is how a screen shows a figure it does not know, such as the value of a holding with no price,
// or a figure in a currency it lacks a rate to; unknownSigned is a gain or a return so shown, neither up
// nor down.
const unknown = "–"

var unknownSigned = api.Signed{Text: unknown, Direction: "flat"}

// Names are what a screen names the user's places and instruments by.
type Names struct {
	Brokerages  []api.Choice                 // by name
	Portfolios  []api.Portfolio              // in the user's order; only the id, name, icon, currency and the flag
	Accounts    []api.Account                // by name; only the id, name, brokerage and currency
	Name        map[uuid.UUID]string         // of every account, brokerage and portfolio, by id
	BrokerageOf map[uuid.UUID]uuid.UUID      // by account
	Instruments map[uuid.UUID]api.Instrument // every instrument the ledger names, as the user sees it, by id
}

// Base is what the screens' inputs share: the formatter of the user's locale, the names of their places and
// instruments, and why a plugin could not value the instruments of the screen.
type Base struct {
	Format   format.Formatter
	Names    *Names
	Unvalued map[uuid.UUID]string // by instrument: why its plugin gave it no value, from figures.Book.Unvalued
}

// Account names an account with its brokerage: "Main · Erste".
func (n *Names) Account(id uuid.UUID) string { return n.Name[id] + " · " + n.Name[n.BrokerageOf[id]] }

// Portfolio names a portfolio label, nil being none.
func (n *Names) Portfolio(id *uuid.UUID) string {
	if id == nil {
		return "No portfolio"
	}
	return n.Name[*id]
}

// screen is one answer's screen: the formatter of the user's locale, their places and instruments, and
// what its figures added leave out. It gathers a missing rate, an unvalued holding and a holding left
// out whole, and writes the Partial line.
type screen struct {
	f        format.Formatter
	n        *Names
	missing  []fx.Missing // each pair once
	unvalued []uuid.UUID
	leftOut  []figures.LeftOut // each instrument once
	// reasons says why a plugin-valued holding has no value, from figures.Book.Unvalued, by instrument; absent
	// means no price.
	reasons map[uuid.UUID]string
}

// missingRate says whether the screen's figures lacked a rate, so that the handler queues its backfill.
func (s *screen) missingRate() bool { return len(s.missing) > 0 }

// close is the line that names what the screen's figures leave out, nil when nothing.
func (s *screen) close() *string {
	var parts []string
	for _, m := range s.missing {
		parts = append(parts, NoRate(s.f, m))
	}
	for _, id := range s.unvalued {
		if why := s.reasons[id]; why != "" { // a plugin-valued kind's
			parts = append(parts, "no value for "+s.n.Instruments[id].Name+": "+why)
			continue
		}
		parts = append(parts, "no price for "+s.n.Instruments[id].Name)
	}
	for _, l := range s.leftOut {
		parts = append(parts, s.n.Instruments[l.Instrument].Name+" left out: "+NoRate(s.f, l.Missing))
	}
	if parts == nil {
		return nil
	}
	text := "Partial: " + strings.Join(parts, "; ")
	if !strings.HasSuffix(text, ".") { // a date in hu-HU ends in one
		text += "."
	}
	return &text
}

// percent is a return, a ratio rounded to 4 decimals at the API's edge, as shown.
func (s *screen) percent(ratio decimal.Decimal) api.Signed {
	r := ratio.Round(4)
	return api.Signed{Text: s.f.SignedPercent(r), Direction: direction(r)}
}

// money is a gain in currency, rounded to its minor unit, as shown.
func (s *screen) money(d decimal.Decimal, currency string) api.Signed {
	r := d.Round(api.Minor(currency))
	return api.Signed{Text: s.f.SignedMoney(r, currency), Direction: direction(r)}
}

// note remembers the rates (missing) and the prices (unvalued) a figure lacked, and says whether it lacked any.
func (s *screen) note(missing []fx.Missing, unvalued ...uuid.UUID) bool {
	for _, m := range missing {
		if !slices.ContainsFunc(s.missing, func(o fx.Missing) bool { return o.From == m.From && o.To == m.To }) {
			s.missing = append(s.missing, m)
		}
	}
	for _, id := range unvalued {
		if !slices.Contains(s.unvalued, id) {
			s.unvalued = append(s.unvalued, id)
		}
	}
	return len(missing) > 0 || len(unvalued) > 0
}

// noteFigures remembers what a scope's figures fig leave out, as note does, and the holdings they leave out
// whole, and says whether they leave out anything.
func (s *screen) noteFigures(fig figures.Figures) bool {
	for _, l := range fig.LeftOut {
		if !slices.ContainsFunc(s.leftOut, func(o figures.LeftOut) bool { return o.Instrument == l.Instrument }) {
			s.leftOut = append(s.leftOut, l)
		}
	}
	s.note(fig.Missing, fig.Unvalued...)
	return fig.Partial()
}

// row is a row of a scope's figures in currency.
func (s *screen) row(id uuid.UUID, name, detail string, fig figures.Figures, currency string) api.ScreenRow {
	return api.ScreenRow{ID: id, Name: name, Detail: detail, Value: s.f.Money(fig.Value, currency),
		Return: s.percent(fig.Return), Partial: s.noteFigures(fig)}
}

// holding notes what the holding v's value lacks, a rate or its price, and says whether it lacks any.
func (s *screen) holding(v figures.Valued) bool {
	if v.Unvalued != "" {
		return s.note(v.Missing, v.Instrument.ID)
	}
	return s.note(v.Missing)
}

// direction is how a figure that shows as d is coloured: up, down, or flat for zero.
func direction(d decimal.Decimal) string {
	switch d.Sign() {
	case 1:
		return "up"
	case -1:
		return "down"
	}
	return "flat"
}

// amountsIn are v's amounts in currency, with the currency they are in, or the instrument's own instead when
// a rate to currency is missing: for any of its amounts, or only for its value, which it has in its own
// Nil without either; a value nil in both, as without a price, is shown as "–".
func amountsIn(v figures.Valued, currency string) (*figures.Amounts, string) {
	if v.Reporting != nil && (v.Reporting.Value != nil || v.Native == nil || v.Native.Value == nil) {
		return v.Reporting, currency
	}
	return v.Native, v.Instrument.Currency
}

// NoRate names a pair a screen lacked, with the date it first lacked it: "no EUR/HUF rate on 4 May 2026".
func NoRate(f format.Formatter, m fx.Missing) string {
	return fmt.Sprintf("no %s/%s rate on %s", m.From, m.To, f.Date(m.Date))
}
