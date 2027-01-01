package wire

import (
	"encoding/json"
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// The wire messages are the plugin contract: after the freeze, apiVersion 1 changes only by addition, so a
// change to what one of these values marshals to is a break, unless it only adds lines.

// update rewrites the golden files from the values below, for a change that is allowed.
var update = flag.Bool("update", false, "rewrite the golden files")

var (
	goldenTime    = time.Date(2026, 11, 29, 10, 30, 0, 0, time.UTC)
	goldenOwner   = "o1"
	goldenDate    = "2026-11-29"
	goldenDecimal = decimal.RequireFromString("12.34")
	goldenMoney   = Money{Amount: goldenDecimal, Currency: "EUR"}
	goldenFilter  = TransactionFilter{AccountID: "a1", InstrumentID: "i1", From: goldenDate, To: goldenDate}

	goldenLot = Lot{Transaction: "t1", Key: "k1", Opened: goldenDate, Since: goldenDate, Quantity: goldenDecimal,
		Price: goldenDecimal, Cost: goldenDecimal, Closes: []LotClose{{Date: goldenDate, Quantity: goldenDecimal}}}
	goldenPosition = Position{InstrumentID: "i1", Symbol: "N1", Currency: "EUR", AccountID: "a1",
		PortfolioID: "p1", Lots: []Lot{goldenLot}}
	goldenTransaction = Transaction{ID: "t1", Key: "k1", UserModified: true, Type: "buy", AccountID: "a1",
		PortfolioID: "p1", Date: goldenDate, InstrumentID: "i1", Quantity: &goldenDecimal, Price: &goldenDecimal,
		Fees: &goldenDecimal, Amount: goldenMoney, Settlement: "cash", Note: "n", CreatedAt: goldenTime,
		UpdatedAt: goldenTime}
	goldenHeld = HeldInstrument{InstrumentID: "i1", Kind: "fixed-rate", Symbol: "N1", Currency: "EUR",
		FirstHeld: goldenDate, LastHeld: goldenDate}
	goldenAccount = AccountSummary{ID: "a1", Name: "Account", Currency: "EUR", BrokerageID: "b1", Brokerage: "Broker"}
	goldenHolding = HoldingFigures{InstrumentID: "i1", Kind: "fixed-rate", Symbol: "N1", Name: "Note",
		Currency: "EUR", Quantity: goldenDecimal, Value: &goldenDecimal, Cost: &goldenDecimal, Unvalued: "no price"}
	goldenDateFigures = DateFigures{Date: goldenDate, Value: goldenDecimal, Cash: goldenDecimal,
		CashByCurrency: []CurrencyCash{{Currency: "EUR", Amount: goldenDecimal, Value: &goldenDecimal}},
		Holdings:       []HoldingFigures{goldenHolding}, Partial: true, LeftOut: []string{"no price for Note"}}
	goldenFigures    = AccountFigures{Account: goldenAccount, Currency: "EUR", Dates: []DateFigures{goldenDateFigures}}
	goldenMovedUnits = MovedUnits{InstrumentID: "i1", Kind: "fixed-rate", Symbol: "N1", Name: "Note", Currency: "EUR",
		Quantity: goldenDecimal, Cost: goldenDecimal, CostValue: &goldenDecimal, Unconverted: "no rate"}
	goldenMoneyRow = MoneyRow{ID: "r1", Date: goldenDate, Type: "deposit", PaidIn: true, Amount: goldenMoney,
		Value: &goldenDecimal, Unconverted: "no rate", OtherAccount: &goldenAccount, Units: &goldenMovedUnits}
	goldenPaidIn = PaidInAndWithdrawn{Account: goldenAccount, Currency: "EUR", From: goldenDate, To: goldenDate,
		Rows: []MoneyRow{goldenMoneyRow}, Partial: true, LeftOut: []string{"no rate"}}
	goldenOperation = BatchOperation{Op: "createTransaction", Key: "k1", ID: "t1",
		Transaction: &NewTransaction{Type: "buy", AccountID: "a1", PortfolioID: "p1", Date: goldenDate,
			InstrumentID: "i1", Quantity: &goldenDecimal, Price: &goldenDecimal, Fees: &goldenDecimal,
			Amount: &goldenMoney, Settlement: "cash", Note: "n"},
		Collection: "purchases", DocumentKey: "d1", Document: json.RawMessage(`{"k":1}`)}
	goldenResult  = Result{Duplicate: true, DeletedByOwner: true, Transaction: &goldenTransaction}
	goldenRefusal = Refusal{Operation: 1, Key: "k1", Code: "invalid", Reason: "r",
		Fields: map[string]string{"type": "no such type"}}
)

// messages is every exported message struct of wire.go, by name: a value with every field non-zero, and the golden file
// its JSON must match.
var messages = []struct {
	name  string
	value any
}{
	{"CallRequest", CallRequest{Token: "t0ken", Core: 1, Handler: "routes/whoami", Body: json.RawMessage(`{"k":1}`)}},
	{"CoreRequest", CoreRequest{Token: "t0ken", Method: "owner", Body: json.RawMessage(`{"k":1}`)}},
	{"HealthRequest", HealthRequest{Core: 1}},
	{"Health", Health{Calls: 2, Abandoned: 1, CPU: time.Minute, SDK: "v1.2.3"}},
	{"Owner", Owner{Owner: &goldenOwner}},
	{"SettingRequest", SettingRequest{Key: "apiKey"}},
	{"Setting", Setting{Value: "value"}},
	{"TakeRequest", TakeRequest{Provider: "feed"}},
	{"Take", Take{OK: true, RetryAt: &goldenTime}},
	{"JobRequest", JobRequest{Cursor: json.RawMessage(`{"page":2}`), Args: json.RawMessage(`{"k":1}`)}},
	{"JobResult", JobResult{Result: "continue", Summary: "s", Cursor: json.RawMessage(`{"page":2}`),
		After: time.Minute, RetryAt: goldenTime, Reason: "r"}},
	{"EnqueueRequest", EnqueueRequest{Job: "interest", Args: json.RawMessage(`{"k":1}`)}},
	{"Enqueued", Enqueued{Run: "r1", Created: true}},
	{"StoragePut", StoragePut{Collection: "purchases", Key: "k1", Document: json.RawMessage(`{"k":1}`)}},
	{"StorageKey", StorageKey{Collection: "purchases", Key: "k1"}},
	{"StorageGot", StorageGot{Found: true, Document: json.RawMessage(`{"k":1}`)}},
	{"StorageDeleted", StorageDeleted{Deleted: true}},
	{"StorageQuery", StorageQuery{Collection: "purchases",
		Where:   []StorageFilter{{Field: "date", Op: "gte", Value: json.RawMessage(`"2026-01-01"`)}},
		OrderBy: "date", Desc: true, Limit: 10, Cursor: "c1"}},
	{"StorageFilter", StorageFilter{Field: "date", Op: "gte", Value: json.RawMessage(`"2026-01-01"`)}},
	{"StoragePage", StoragePage{
		Documents: []StorageDocument{{Key: "k1", Document: json.RawMessage(`{"k":1}`)}}, Next: "c2"}},
	{"StorageDocument", StorageDocument{Key: "k1", Document: json.RawMessage(`{"k":1}`)}},
	{"StorageCount", StorageCount{Count: 2}},
	{"HistoryRequest", HistoryRequest{Code: "AAPL", From: "2026-01-01"}},
	{"History", History{
		Quotes:  []Quote{{Date: "2026-11-28", Price: decimal.RequireFromString("12.34")}},
		RetryAt: &goldenTime, Reason: "r"}},
	{"HistorySplits", History{
		Quotes: []Quote{{Date: "2026-11-28", Price: decimal.RequireFromString("12.34")}},
		Splits: &[]Split{{Date: "2026-11-28", New: decimal.RequireFromString("10"), Old: decimal.RequireFromString("1")}}}},
	{"Quote", Quote{Date: "2026-11-28", Price: decimal.RequireFromString("12.34")}},
	{"Split", Split{Date: "2026-11-28", New: decimal.RequireFromString("10"), Old: decimal.RequireFromString("1")}},
	{"InstrumentRequest", InstrumentRequest{Kind: "fixed-rate", Symbol: "N1", Exchange: "XETRA",
		Currency: "EUR", Name: "Note"}},
	{"Instrument", Instrument{ID: "i1"}},
	{"BackupFileRequest", BackupFileRequest{Name: "grodt-backup-20261125T033000Z.db.gz.age", Path: "/tmp/x",
		Location: map[string]string{"bucket": "household"}}},
	{"BackupListRequest", BackupListRequest{Location: map[string]string{"bucket": "household"}}},
	{"BackupFile", BackupFile{Name: "grodt-backup-20261125T033000Z.db.gz.age", Size: 1024, Time: goldenTime}},
	{"Money", goldenMoney},
	{"NewTransaction", NewTransaction{Type: "buy", AccountID: "a1", PortfolioID: "p1", Date: goldenDate,
		InstrumentID: "i1", Quantity: &goldenDecimal, Price: &goldenDecimal, Fees: &goldenDecimal,
		Amount: &goldenMoney, Settlement: "cash", Note: "n"}},
	{"Transaction", goldenTransaction},
	{"TransactionFilter", goldenFilter},
	{"TransactionsRequest", TransactionsRequest{TransactionFilter: goldenFilter, Cursor: "c1", Limit: 10}},
	{"TransactionsPage", TransactionsPage{Transactions: []Transaction{goldenTransaction}, Next: "c2"}},
	{"Position", goldenPosition},
	{"Lot", goldenLot},
	{"LotClose", LotClose{Date: goldenDate, Quantity: goldenDecimal}},
	{"OpenPosition", OpenPosition{Position: goldenPosition, Quantity: goldenDecimal}},
	{"PositionsRequest", PositionsRequest{Date: goldenDate}},
	{"PositionsAnswer", PositionsAnswer{Positions: []OpenPosition{{Position: goldenPosition,
		Quantity: goldenDecimal}}}},
	{"HeldInstrument", goldenHeld},
	{"HeldInstrumentsAnswer", HeldInstrumentsAnswer{Instruments: []HeldInstrument{goldenHeld}}},
	{"AccountFiguresRequest", AccountFiguresRequest{AccountID: "a1", Currency: "EUR",
		Dates: []string{goldenDate}}},
	{"AccountFiguresAnswer", AccountFiguresAnswer{NotFound: true, Figures: &goldenFigures}},
	{"AccountFigures", goldenFigures},
	{"AccountSummary", goldenAccount},
	{"DateFigures", goldenDateFigures},
	{"CurrencyCash", CurrencyCash{Currency: "EUR", Amount: goldenDecimal, Value: &goldenDecimal}},
	{"HoldingFigures", goldenHolding},
	{"PaidInAndWithdrawnRequest", PaidInAndWithdrawnRequest{AccountID: "a1", Currency: "EUR", From: goldenDate,
		To: goldenDate}},
	{"PaidInAndWithdrawnAnswer", PaidInAndWithdrawnAnswer{NotFound: true, Rows: &goldenPaidIn}},
	{"PaidInAndWithdrawn", goldenPaidIn},
	{"MoneyRow", goldenMoneyRow},
	{"MovedUnits", goldenMovedUnits},
	{"TodayAnswer", TodayAnswer{Today: goldenDate}},
	{"TimeZoneAnswer", TimeZoneAnswer{TimeZone: "Europe/Budapest"}},
	{"BatchOperation", goldenOperation},
	{"BatchRequest", BatchRequest{Operations: []BatchOperation{goldenOperation}}},
	{"BatchAnswer", BatchAnswer{Results: []Result{goldenResult}, Refused: &goldenRefusal}},
	{"Result", goldenResult},
	{"Refusal", goldenRefusal},
}

// TestMessagesKeepTheirJSONShape marshals each message and compares it with its golden file: a difference is a change
// to the wire contract, which after the freeze apiVersion 1 allows only as an addition.
func TestMessagesKeepTheirJSONShape(t *testing.T) {
	for _, m := range messages {
		t.Run(m.name, func(t *testing.T) {
			got, err := json.MarshalIndent(m.value, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", m.name+".json")
			if *update {
				if err := os.WriteFile(path, append(got, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(want) != string(got)+"\n" {
				t.Errorf("%s: the message's JSON changed (after the freeze, only additions are allowed)\nwant:\n%s\ngot:\n%s",
					m.name, want, got)
			}
		})
	}
}

// TestEveryMessageHasAGolden fails naming any exported struct type of wire.go that has no entry in messages, so that a
// new message cannot be added without its golden file.
func TestEveryMessageHasAGolden(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "wire.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	covered := map[string]bool{}
	for _, m := range messages {
		covered[m.name] = true
	}
	found := 0
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			typ := spec.(*ast.TypeSpec)
			if !typ.Name.IsExported() {
				continue
			}
			if _, ok := typ.Type.(*ast.StructType); !ok {
				continue
			}
			found++
			if !covered[typ.Name.Name] {
				t.Errorf("%s is an exported struct type of wire.go with no golden file: add it to messages", typ.Name.Name)
			}
		}
	}
	if found == 0 {
		t.Fatal("wire.go declares no exported struct type")
	}
}
