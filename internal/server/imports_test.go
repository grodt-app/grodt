package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// callImport calls a handler of package server as the user u for a POST of path with body JSON, and returns its
// recorder and API error.
func callImport(t *testing.T, s *Server, u user, handler func(http.ResponseWriter, *http.Request) error, path string, body any, key string) (*httptest.ResponseRecorder, *apiError) {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(encoded)))
	r = asUser(r, u)
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder()
	err = handler(rec, r)
	var e *apiError
	if err != nil {
		if !errors.As(err, &e) {
			t.Fatalf("%s = %v, want an API error", path, err)
		}
		return rec, e
	}
	return rec, nil
}

// allowVWCE adds dbtest.VWCE to Adam's instrument list.
func allowVWCE(t *testing.T, d *db.DB) {
	t.Helper()
	dbtest.Exec(t, d, "INSERT INTO instrument_additions (owner_id, instrument_id) VALUES ($1, $2) ON CONFLICT DO NOTHING",
		dbtest.Adam, dbtest.VWCE)
}

// simpleMapping is the mapping of a CSV with the headers Date, Type, Symbol, Quantity, Price, Amount, Fee, Currency.
func simpleMapping() *api.ImportMapping {
	return &api.ImportMapping{
		Columns: api.ImportColumns{Date: "Date", Type: "Type", Instrument: "Symbol", Quantity: "Quantity",
			Price: "Price", Amount: "Amount", Fee: "Fee", Currency: "Currency"},
		Types: map[string]string{"Buy": "buy", "Sell": "sell", "Deposit": "deposit", "Withdrawal": "withdrawal",
			"Exchange": "exchange"},
		Instruments: map[string]string{},
		DateOrder:   "dmy",
	}
}

func decodePreview(t *testing.T, rec *httptest.ResponseRecorder) api.ImportPreview {
	t.Helper()
	var out api.ImportPreview
	if rec.Code != http.StatusOK {
		t.Fatalf("preview status = %d %s, want 200", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding preview %s: %v", rec.Body, err)
	}
	return out
}

func decodeAnswer(t *testing.T, rec *httptest.ResponseRecorder) api.ImportAnswer {
	t.Helper()
	var out api.ImportAnswer
	if rec.Code != http.StatusCreated {
		t.Fatalf("import status = %d %s, want 201", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding answer %s: %v", rec.Body, err)
	}
	return out
}

func TestImportPreviewOfBrokerEn(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	allowVWCE(t, d)
	file, err := os.ReadFile(filepath.Join("..", "imports", "testdata", "broker-en.csv"))
	if err != nil {
		t.Fatal(err)
	}
	rec, e := callImport(t, s, adam(), s.postImportPreview, "/api/v1/imports/preview",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: string(file)}, "")
	if e != nil {
		t.Fatalf("preview = %+v, want 200", e)
	}
	out := decodePreview(t, rec)
	if len(out.Columns) != 7 || len(out.Sample) != 5 || strings.Join(out.Sample[0], ",") !=
		"2025-03-14,BUY,VWCE,4,112.40,1.00,EUR" {
		t.Errorf("columns %v sample %v", out.Columns, out.Sample)
	}
	if out.Mapping.Columns.Date != "Trade Date" || out.Mapping.Columns.Type != "Action" ||
		out.Mapping.Columns.Instrument != "Symbol" || out.Mapping.DateOrder != "mdy" ||
		out.Mapping.Types["BUY"] != "buy" || out.Mapping.Types["SELL"] != "sell" {
		t.Errorf("mapping = %+v", out.Mapping)
	}
	if strings.Join(out.TypeValues, ",") != "BUY,SELL" || out.Settlement != "external" {
		t.Errorf("type values %v settlement %q", out.TypeValues, out.Settlement)
	}
	if len(out.Rows) != 12 || out.Counts != (api.ImportCounts{Ready: 12}) {
		t.Fatalf("rows %d counts %+v, want 12 ready", len(out.Rows), out.Counts)
	}
	row := out.Rows[0]
	if row.Line != 2 || row.Status != "ready" || row.Date == nil || *row.Date != "14 Mar 2025" ||
		row.Type == nil || *row.Type != "buy" || row.Instrument == nil || *row.Instrument != "VWCE" ||
		row.Quantity == nil || *row.Quantity != "4" || row.Amount == nil || *row.Amount != "€450.60" {
		t.Errorf("row 0 = %+v", row)
	}
}

func TestImportPreviewOfAnotherUsersAccountIsNotFound(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	allowVWCE(t, d)
	rec, e := callImport(t, s, adam(), s.postImportPreview, "/api/v1/imports/preview",
		api.ImportRequest{AccountID: dbtest.EveEveryday.String(), File: "Date,Type\n2024-01-15,Deposit\n"}, "")
	_ = rec
	if e == nil || e.status != http.StatusNotFound || e.detail.Code != "not_found" {
		t.Errorf("preview of Eve's account = %+v, want 404 not_found", e)
	}
}

func TestImportWritesReadyRowsAndRepeatsAsDuplicates(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	allowVWCE(t, d)
	file := "Date,Type,Symbol,Quantity,Price,Amount,Fee,Currency\n" +
		"2026-01-05,Deposit,,,,1000,,EUR\n" +
		"2026-01-06,Buy,VWCE,2,100,,1,EUR\n"
	body := api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file, Mapping: simpleMapping()}
	rec, e := callImport(t, s, adam(), s.postImport, "/api/v1/imports", body, "first")
	if e != nil {
		t.Fatalf("import = %+v, want 201", e)
	}
	if answer := decodeAnswer(t, rec); answer != (api.ImportAnswer{Imported: 2}) {
		t.Errorf("answer = %+v, want 2 imported", answer)
	}
	if rows := dbtest.Strings(t, d, "SELECT type || ' ' || settlement FROM transactions ORDER BY date"); strings.Join(rows, ",") != "deposit cash,buy cash" {
		t.Errorf("written rows = %v, want deposit cash and buy cash", rows)
	}
	if amount := dbtest.Strings(t, d, "SELECT amount FROM transactions WHERE type = 'buy'"); amount[0] != "201" {
		t.Errorf("buy amount = %q, want 201", amount[0])
	}

	_, e = callImport(t, s, adam(), s.postImport, "/api/v1/imports", body, "second")
	if e == nil || e.status != http.StatusUnprocessableEntity || e.detail.Code != "validation_failed" ||
		e.detail.Fields["file"] != "Nothing in this file is new to import." {
		t.Errorf("repeat import = %+v, want 422 on file with the all-duplicates message", e)
	}
	if rows := dbtest.Strings(t, d, "SELECT count(*) FROM transactions"); rows[0] != "2" {
		t.Errorf("%s rows after the repeat, want 2", rows[0])
	}
}

func TestImportWritesIncome(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	allowVWCE(t, d)
	file := "Date,Type,Symbol,Quantity,Price,Amount,Fee,Currency\n" +
		"2026-01-06,Buy,VWCE,2,100,,1,EUR\n" +
		"2026-01-29,Dividend,VWCE,,,3.5,0.5,EUR\n" +
		"2026-01-30,Dividend,,,,1.25,,EUR\n"
	mapping := simpleMapping()
	mapping.Types["Dividend"] = "income"
	body := api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file, Mapping: mapping}
	rec, e := callImport(t, s, adam(), s.postImport, "/api/v1/imports", body, "income")
	if e != nil {
		t.Fatalf("import = %+v, want 201", e)
	}
	if answer := decodeAnswer(t, rec); answer != (api.ImportAnswer{Imported: 3}) {
		t.Errorf("answer = %+v, want 3 imported", answer)
	}
	if rows := dbtest.Strings(t, d, "SELECT type || ' ' || settlement FROM transactions ORDER BY date, rowid"); strings.Join(rows, ",") !=
		"buy external,income external,income external" {
		t.Errorf("written rows = %v, want buy external, income external and income external", rows)
	}
	if rows := dbtest.Strings(t, d, "SELECT coalesce(instrument_id, 'NULL') || ' ' || amount FROM transactions WHERE type = 'income' ORDER BY date, rowid"); strings.Join(rows, ",") !=
		dbtest.VWCE.String()+" 3,NULL 1.25" {
		t.Errorf("income rows = %v, want VWCE 3 and no-instrument 1.25", rows)
	}
	if rows := dbtest.Strings(t, d, "SELECT count(*) FROM transactions WHERE type = 'fee'"); rows[0] != "0" {
		t.Errorf("%s fee rows, want none", rows[0])
	}

	_, e = callImport(t, s, adam(), s.postImport, "/api/v1/imports", body, "income-repeat")
	if e == nil || e.status != http.StatusUnprocessableEntity || e.detail.Code != "validation_failed" ||
		e.detail.Fields["file"] != "Nothing in this file is new to import." {
		t.Errorf("repeat import = %+v, want 422 on file with the all-duplicates message", e)
	}
	if rows := dbtest.Strings(t, d, "SELECT count(*) FROM transactions"); rows[0] != "3" {
		t.Errorf("%s rows after the repeat, want 3", rows[0])
	}
}

func TestImportSkipsProblemRows(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	allowVWCE(t, d)
	file := "Date,Type,Symbol,Quantity,Price,Amount,Fee,Currency\n" +
		"2026-01-05,Deposit,,,,1000,,EUR\n" +
		"2026-01-06,Buy,VWCE,2,100,,1,EUR\n" +
		"not-a-date,Buy,VWCE,2,100,,1,EUR\n"
	body := api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file, Mapping: simpleMapping()}
	rec, e := callImport(t, s, adam(), s.postImport, "/api/v1/imports", body, "skips")
	if e != nil {
		t.Fatalf("import with a problem row = %+v, want 201", e)
	}
	if answer := decodeAnswer(t, rec); answer != (api.ImportAnswer{Imported: 2, Skipped: 1}) {
		t.Errorf("answer = %+v, want 2 imported and 1 skipped", answer)
	}
	if rows := dbtest.Strings(t, d, "SELECT type || ' ' || settlement FROM transactions ORDER BY date"); strings.Join(rows, ",") != "deposit cash,buy cash" {
		t.Errorf("written rows = %v, want deposit cash and buy cash", rows)
	}
	if rows := dbtest.Strings(t, d, "SELECT count(*) FROM import_mappings"); rows[0] != "1" {
		t.Errorf("%s mappings after the import, want 1", rows[0])
	}
}

func TestImportRefusesWhenNothingIsReady(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	file := "Date,Type,Symbol,Quantity,Price,Amount,Fee,Currency\n" +
		"2026-01-05,Deposit,,,,1000,,EUR\n"
	body := api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file, Mapping: simpleMapping()}
	if _, e := callImport(t, s, adam(), s.postImport, "/api/v1/imports", body, "first"); e != nil {
		t.Fatalf("first import = %+v, want 201", e)
	}
	_, e := callImport(t, s, adam(), s.postImport, "/api/v1/imports", body, "all-duplicates")
	if e == nil || e.status != http.StatusUnprocessableEntity || e.detail.Code != "validation_failed" ||
		e.detail.Fields["file"] != "Nothing in this file is new to import." {
		t.Errorf("all-duplicate import = %+v, want 422 on file with duplicates message", e)
	}
	problemFile := "Date,Type,Symbol,Quantity,Price,Amount,Fee,Currency\n" +
		"not-a-date,Deposit,,,,1000,,EUR\n"
	_, e = callImport(t, s, adam(), s.postImport, "/api/v1/imports",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: problemFile, Mapping: simpleMapping()}, "all-problems")
	if e == nil || e.status != http.StatusUnprocessableEntity || e.detail.Code != "validation_failed" ||
		e.detail.Fields["file"] != "Nothing in this file can be imported." {
		t.Errorf("all-problem import = %+v, want 422 on file with cannot-import message", e)
	}
	if rows := dbtest.Strings(t, d, "SELECT count(*) FROM transactions"); rows[0] != "1" {
		t.Errorf("%s rows after the refusals, want only the first import's", rows[0])
	}
}

func TestImportShortfallAnswersItsRow(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	allowVWCE(t, d)
	file := "Date,Type,Symbol,Quantity,Price,Amount,Fee,Currency\n" +
		"2026-01-05,Deposit,,,,100,,EUR\n" +
		"2026-01-06,Buy,VWCE,2,100,,0,EUR\n"
	body := api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file, Mapping: simpleMapping()}
	_, e := callImport(t, s, adam(), s.postImport, "/api/v1/imports", body, "")
	if e == nil || e.status != http.StatusUnprocessableEntity || e.detail.Code != "validation_failed" {
		t.Fatalf("shortfall = %+v, want 422 validation_failed", e)
	}
	message := e.detail.Fields["rows.3"]
	if message == "" || message != e.detail.Message || !strings.Contains(message, "Not enough cash") {
		t.Errorf("shortfall fields %v message %q, want rows.3 with the ledger's shortfall message", e.detail.Fields, e.detail.Message)
	}
	if rows := dbtest.Strings(t, d, "SELECT count(*) FROM transactions"); rows[0] != "0" {
		t.Errorf("%s rows after the shortfall, want none: the import is all or nothing", rows[0])
	}
	if rows := dbtest.Strings(t, d, "SELECT count(*) FROM import_mappings"); rows[0] != "0" {
		t.Errorf("%s mappings after the shortfall, want none", rows[0])
	}
}

func TestImportSavesAndReusesTheMapping(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	allowVWCE(t, d)
	file := "When,Kind,Ticker,Qty,Px,Ccy\n2026-01-05,Einlage,,,1000,EUR\n"
	mapping := &api.ImportMapping{
		Columns: api.ImportColumns{Date: "When", Type: "Kind", Instrument: "Ticker", Quantity: "Qty", Price: "Px",
			Currency: "Ccy"},
		Types:       map[string]string{"Einlage": "deposit"},
		Instruments: map[string]string{},
		DateOrder:   "dmy",
	}
	rec, e := callImport(t, s, adam(), s.postImportPreview, "/api/v1/imports/preview",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file}, "")
	if e != nil {
		t.Fatalf("preview without a saved mapping = %+v, want 200", e)
	}
	if out := decodePreview(t, rec); out.Saved {
		t.Errorf("preview without a saved mapping = %+v, want saved false", out)
	}
	rec, e = callImport(t, s, adam(), s.postImport, "/api/v1/imports",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file, Mapping: mapping}, "")
	if e != nil {
		t.Fatalf("import = %+v, want 201", e)
	}
	if answer := decodeAnswer(t, rec); answer != (api.ImportAnswer{Imported: 1}) {
		t.Errorf("answer = %+v, want 1 imported", answer)
	}
	rec, e = callImport(t, s, adam(), s.postImportPreview, "/api/v1/imports/preview",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file}, "")
	if e != nil {
		t.Fatalf("preview with the saved mapping = %+v, want 200", e)
	}
	out := decodePreview(t, rec)
	if !out.Saved {
		t.Errorf("preview = %+v, want saved true", out)
	}
	if out.Mapping.Columns.Date != "When" || out.Mapping.Columns.Type != "Kind" ||
		out.Mapping.Types["Einlage"] != "deposit" || out.Mapping.DateOrder != "dmy" {
		t.Errorf("preview mapping = %+v, want the saved mapping", out.Mapping)
	}
	if len(out.Rows) != 1 || out.Rows[0].Status != "duplicate" || out.Counts != (api.ImportCounts{Duplicates: 1}) {
		t.Errorf("preview rows = %+v counts %+v, want the saved-mapping deposit as duplicate", out.Rows, out.Counts)
	}
	rec, e = callImport(t, s, adam(), s.postImportPreview, "/api/v1/imports/preview",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file, Mapping: mapping}, "")
	if e != nil {
		t.Fatalf("preview with an explicit mapping = %+v, want 200", e)
	}
	if out := decodePreview(t, rec); out.Saved {
		t.Errorf("preview with an explicit mapping = %+v, want saved false", out)
	}
}

func TestImportPreviewIgnoresAnInstrumentMappedToIgnore(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	allowVWCE(t, d)
	file := "Date,Type,Symbol,Quantity,Price,Amount,Fee,Currency\n" +
		"2026-01-05,Buy,NOPE,1,10,,,EUR\n"
	mapping := simpleMapping()
	mapping.Instruments = map[string]string{"NOPE": "ignore"}
	rec, e := callImport(t, s, adam(), s.postImportPreview, "/api/v1/imports/preview",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file, Mapping: mapping}, "")
	if e != nil {
		t.Fatalf("preview with an ignored instrument = %+v, want 200", e)
	}
	out := decodePreview(t, rec)
	if len(out.Rows) != 1 || out.Rows[0].Status != "ignored" || out.Counts != (api.ImportCounts{Ignored: 1}) ||
		len(out.UnknownInstruments) != 0 {
		t.Errorf("preview = %+v, want one ignored row and no unknown instruments", out)
	}
}

func TestImportUsesTheChosenInstrumentOnTheNextPreview(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	allowVWCE(t, d)
	file := "Datum;Typ;ISIN;Stück;Kurs;Gebühr;Währung\n15.01.2025;Kauf;XX0000000001;1;100,00;0,00;EUR\n"
	rec, e := callImport(t, s, adam(), s.postImportPreview, "/api/v1/imports/preview",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file}, "")
	if e != nil {
		t.Fatalf("first preview = %+v, want 200", e)
	}
	first := decodePreview(t, rec)
	if len(first.UnknownInstruments) != 1 || first.UnknownInstruments[0] != (api.ImportUnknownInstrument{Value: "XX0000000001", Count: 1}) ||
		first.Rows[0].Status != "unknown-instrument" {
		t.Fatalf("first preview = %+v, want the ISIN unknown", first)
	}
	mapping := first.Mapping
	mapping.Instruments = map[string]string{"XX0000000001": dbtest.VWCE.String(), "OTHER": dbtest.AAPL.String()}
	rec, e = callImport(t, s, adam(), s.postImport, "/api/v1/imports",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file, Mapping: &mapping}, "")
	if e != nil {
		t.Fatalf("import with the chosen instrument = %+v, want 201", e)
	}
	if answer := decodeAnswer(t, rec); answer != (api.ImportAnswer{Imported: 1}) {
		t.Errorf("answer = %+v, want 1 imported", answer)
	}
	rec, e = callImport(t, s, adam(), s.postImportPreview, "/api/v1/imports/preview",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file}, "")
	if e != nil {
		t.Fatalf("next preview = %+v, want 200", e)
	}
	next := decodePreview(t, rec)
	if len(next.UnknownInstruments) != 0 || next.Rows[0].Status != "duplicate" ||
		next.Mapping.Instruments["XX0000000001"] != dbtest.VWCE.String() {
		t.Errorf("next preview = %+v, want the chosen instrument saved and the row a duplicate", next)
	}
	if _, ok := next.Mapping.Instruments["OTHER"]; ok {
		t.Errorf("saved instruments = %v, want only the entry the file used", next.Mapping.Instruments)
	}
	if len(next.Rows) > 0 && next.Rows[0].Instrument == nil {
		t.Errorf("next row = %+v, want its instrument symbol", next.Rows[0])
	}
}

func TestImportPreviewAndImportRefuseABadMapping(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	file := "Date,Type\n2026-01-05,Deposit\n"
	mapping := &api.ImportMapping{Columns: api.ImportColumns{Date: "", Type: "Type"},
		Types: map[string]string{"Deposit": "deposit"}, Instruments: map[string]string{}, DateOrder: "dmy"}
	rec, e := callImport(t, s, adam(), s.postImportPreview, "/api/v1/imports/preview",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file, Mapping: mapping}, "")
	if e != nil {
		t.Fatalf("preview with a bad mapping = %+v, want 200 with mappingErrors", e)
	}
	out := decodePreview(t, rec)
	if out.MappingErrors["mapping.columns.date"] != "Choose the Date column." || len(out.Rows) != 0 ||
		len(out.Columns) != 2 || len(out.Sample) != 1 || out.Mapping.Columns.Type != "Type" {
		t.Errorf("preview = %+v, want columns, sample, mappingErrors and no rows", out)
	}
	_, e = callImport(t, s, adam(), s.postImport, "/api/v1/imports",
		api.ImportRequest{AccountID: dbtest.AdamMain.String(), File: file, Mapping: mapping}, "")
	if e == nil || e.status != http.StatusUnprocessableEntity || e.detail.Code != "validation_failed" ||
		e.detail.Fields["mapping.columns.date"] != "Choose the Date column." {
		t.Errorf("import with a bad mapping = %+v, want 422 on mapping.columns.date", e)
	}
	if rows := dbtest.Strings(t, d, "SELECT count(*) FROM transactions"); rows[0] != "0" {
		t.Errorf("%s rows after the bad mapping, want none", rows[0])
	}
}

func TestImportRefusesAnotherUsersAccountOrPortfolio(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	file := "Date,Type,Symbol,Quantity,Price,Amount,Fee,Currency\n" +
		"2026-01-05,Deposit,,,,1000,,EUR\n"
	t.Run("another user's account", func(t *testing.T) {
		t.Parallel()
		_, e := callImport(t, s, adam(), s.postImport, "/api/v1/imports",
			api.ImportRequest{AccountID: dbtest.EveEveryday.String(), File: file, Mapping: simpleMapping()}, "")
		if e == nil || e.status != http.StatusNotFound || e.detail.Code != "not_found" {
			t.Errorf("import into Eve's account = %+v, want 404 not_found", e)
		}
	})
	t.Run("another user's portfolio", func(t *testing.T) {
		t.Parallel()
		_, e := callImport(t, s, adam(), s.postImport, "/api/v1/imports",
			api.ImportRequest{AccountID: dbtest.AdamMain.String(), PortfolioID: new(dbtest.EveSavings.String()),
				File: file, Mapping: simpleMapping()}, "")
		if e == nil || e.status != http.StatusNotFound || e.detail.Code != "not_found" {
			t.Errorf("import into Eve's portfolio = %+v, want 404 not_found", e)
		}
	})
	if rows := dbtest.Strings(t, d, "SELECT count(*) FROM transactions"); rows[0] != "0" {
		t.Errorf("%s rows after the refusals, want none", rows[0])
	}
}
