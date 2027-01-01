package server

import (
	"net/http"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/screens"
)

// The screen endpoints of the ledger's screens, Transactions and Transaction, and of Data and jobs.

// getTransactionsScreen answers the Transactions screen: a page of the transactions that the filters of GET
// /transactions pick, or period ("year" or "12m", up to the user's today) instead of from and to, in month groups.
func (s *Server) getTransactionsScreen(w http.ResponseWriter, r *http.Request) error {
	sc, err := s.openScreen(r)
	if err != nil {
		return err
	}
	if q := r.URL.Query(); q.Has("period") {
		if err := sc.dated(); err != nil {
			return err
		}
		from, problem := screens.CheckPeriod(q.Get("period"), sc.today)
		if problem != "" {
			return queryError("period", problem)
		}
		q.Set("from", from)
		q.Set("to", sc.today)
		r.URL.RawQuery = q.Encode()
	}
	items, next, err := s.listTransactionsPage(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, screens.Transactions(screens.TransactionsInput{
		Base: screens.Base{Format: sc.f, Names: screenNames(sc.n)}, Items: items, NextCursor: next}))
	return nil
}

// getTransactionScreen answers the Transaction screen of one of the user's transactions; any other answers
// not_found.
func (s *Server) getTransactionScreen(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	tx, err := s.ledger.Get(r.Context(), currentUser(r).ID, id)
	if err := ledgerError(err); err != nil {
		return err
	}
	sc, err := s.openScreen(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, screens.Transaction(screens.TransactionInput{
		Base: screens.Base{Format: sc.f, Names: screenNames(sc.n)}, Transaction: tx}))
	return nil
}

// getJobsScreen answers Data and jobs: how fresh the stored market data is, and every job the user may see, with
// its times in their time zone (UTC while they have none).
func (s *Server) getJobsScreen(w http.ResponseWriter, r *http.Request) error {
	u := currentUser(r)
	status, err := s.dataStatus(r.Context(), u)
	var list []api.Job
	if err == nil {
		list, err = s.jobs.List(r.Context(), u.ID)
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, screens.Jobs(screens.JobsInput{Base: screens.Base{Format: format.For(u.Locale)}, TimeZone: u.TimeZone,
		Status: status, Jobs: list, Now: s.now()}))
	return nil
}
