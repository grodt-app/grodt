// Package wire is how the core and a plugin's SDK talk: go-plugin over gRPC, with hand-written
// service descriptors whose every message is a protobuf BytesValue holding JSON, so that the schema is defined once,
// in Go, and not again in .proto files. Plugin authors use package sdk, not this.
//
// Two services:
//   - grodt.Plugin, served by the plugin: Call (a CallRequest, answered with the handler's JSON result) and Health
//     (a HealthRequest, answered with a Health).
//   - grodt.Core, served by the core on go-plugin's broker under the id the first HealthRequest and each CallRequest
//     name: Call (a CoreRequest, answered with the JSON result of that core method). Its token binds it to the plugin
//     and owner of one running call; the core refuses any other.
package wire

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hashicorp/go-plugin"
	"github.com/shopspring/decimal"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// APIVersion is the plugin-API major version, also go-plugin's protocol version: a plugin built for another one is
// refused at the handshake.
const APIVersion = 2

// Handshake is go-plugin's handshake between the core and a plugin. The cookie only tells a plugin binary run by
// hand that it was not started by the core.
var Handshake = plugin.HandshakeConfig{
	ProtocolVersion:  APIVersion,
	MagicCookieKey:   "GRODT_PLUGIN",
	MagicCookieValue: "started-by-the-grodt-core",
}

// Name is the one plugin each plugin process serves, in go-plugin's plugin set.
const Name = "grodt"

const (
	PluginService = "grodt.Plugin"
	CoreService   = "grodt.Core"
)

// CallRequest is a call from the core to a plugin's Handler, such as "routes/whoami", with Body as its argument.
// Token binds the plugin's SDK calls during this call to it; Core is the broker id on which grodt.Core is served.
type CallRequest struct {
	Token   string          `json:"token"`
	Core    uint32          `json:"core"`
	Handler string          `json:"handler"`
	Body    json.RawMessage `json:"body"`
}

// CoreRequest is an SDK call from a plugin to the core's Method, with the Token of the call it is made in.
type CoreRequest struct {
	Token  string          `json:"token"`
	Method string          `json:"method"`
	Body   json.RawMessage `json:"body"`
}

// HealthRequest is the core's health check. The first one, as the process starts, names in Core the broker id on which
// grodt.Core is served, so that the SDK dials it at once: go-plugin forgets an id nobody dials within 5 s.
type HealthRequest struct {
	Core uint32 `json:"core,omitempty"`
}

// Health is a plugin's answer to Health: how many calls it is running, how many of them the core gave up on (their
// context is done: the call timed out), the CPU time its process has used so far, and the version of the SDK module it
// was built from, "" when unknown (a replace, or no build information).
type Health struct {
	Calls     int           `json:"calls"`
	Abandoned int           `json:"abandoned"`
	CPU       time.Duration `json:"cpu"`
	SDK       string        `json:"sdk,omitempty"`
}

// Owner is the answer of the core method "owner": the owner the call is for, nil in a call for the installation.
type Owner struct {
	Owner *string `json:"owner"`
}

// SettingRequest is the body of the core method "setting": the key of a setting the plugin's manifest declares.
type SettingRequest struct {
	Key string `json:"key"`
}

// Setting is the answer of "setting": the setting's value as a user set it now, "" when unset.
type Setting struct {
	Value string `json:"value"`
}

// TakeRequest is the body of the core method "take": a provider the plugin's manifest declares.
type TakeRequest struct {
	Provider string `json:"provider"`
}

// Take is the answer of "take": OK when one request was counted within the provider's limits, and otherwise
// RetryAt, when the limit that was reached allows one again.
type Take struct {
	OK      bool       `json:"ok"`
	RetryAt *time.Time `json:"retryAt"`
}

// JobRequest is the body of a call of a plugin's job handler, "jobs/<key>": the cursor the run's last call left and
// the arguments the run was started with, both JSON, and null for none.
type JobRequest struct {
	Cursor json.RawMessage `json:"cursor"`
	Args   json.RawMessage `json:"args"`
}

// JobResult is a job handler's answer. Result is "done", with Summary; "continue", with Cursor and After, the wait
// before the next call; or "notready", with RetryAt and Reason.
type JobResult struct {
	Result  string          `json:"result"`
	Summary string          `json:"summary,omitempty"`
	Cursor  json.RawMessage `json:"cursor,omitempty"`
	After   time.Duration   `json:"after,omitempty"`
	RetryAt time.Time       `json:"retryAt"`
	Reason  string          `json:"reason,omitempty"`
}

// EnqueueRequest is the body of the core method "enqueue": a job of the plugin's own, by key, and the arguments of
// the run, JSON.
type EnqueueRequest struct {
	Job  string          `json:"job"`
	Args json.RawMessage `json:"args"`
}

// Enqueued is the answer of "enqueue": the run queued, or the job's active run, and which.
type Enqueued struct {
	Run     string `json:"run"`
	Created bool   `json:"created"`
}

// StoragePut is the body of the core method "storage.put": a document, a JSON object, to keep under Key in the
// plugin's Collection, replacing the one there.
type StoragePut struct {
	Collection string          `json:"collection"`
	Key        string          `json:"key"`
	Document   json.RawMessage `json:"document"`
}

// StorageKey is the body of the core methods "storage.get" and "storage.delete": the document under Key in Collection.
type StorageKey struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
}

// StorageGot is the answer of "storage.get": the document, when Found.
type StorageGot struct {
	Found    bool            `json:"found"`
	Document json.RawMessage `json:"document,omitempty"`
}

// StorageDeleted is the answer of "storage.delete": whether there was a document to delete.
type StorageDeleted struct {
	Deleted bool `json:"deleted"`
}

// StorageQuery is the body of the core methods "storage.query" and "storage.count", which counts what Where finds
// and needs nothing more: the documents of Collection that every filter of Where finds, in the order of the indexed
// field OrderBy ("" for their keys), descending when Desc, at most Limit of them (0 for 100), from Cursor on ("" for
// the first page).
type StorageQuery struct {
	Collection string          `json:"collection"`
	Where      []StorageFilter `json:"where,omitempty"`
	OrderBy    string          `json:"orderBy,omitempty"`
	Desc       bool            `json:"desc,omitempty"`
	Limit      int             `json:"limit,omitempty"`
	Cursor     string          `json:"cursor,omitempty"`
}

// StorageFilter compares the indexed field Field with Value, a JSON string (a decimal may be a JSON number too) of the
// field's type: Op is "eq", "lt", "lte", "gt" or "gte".
type StorageFilter struct {
	Field string          `json:"field"`
	Op    string          `json:"op"`
	Value json.RawMessage `json:"value"`
}

// StoragePage is the answer of "storage.query": the documents found, and Next, the cursor of the page after, "" when
// there is none.
type StoragePage struct {
	Documents []StorageDocument `json:"documents"`
	Next      string            `json:"next"`
}

// StorageDocument is a document with its key.
type StorageDocument struct {
	Key      string          `json:"key"`
	Document json.RawMessage `json:"document"`
}

// StorageCount is the answer of "storage.count".
type StorageCount struct {
	Count int `json:"count"`
}

// HistoryRequest is the body of a market-data provider's call "market-data/<provider>/history": the provider's
// Code for an instrument, and From, the first day wanted (YYYY-MM-DD), or "" for all the days the provider has.
type HistoryRequest struct {
	Code string `json:"code"`
	From string `json:"from"`
}

// History is the answer of "market-data/<provider>/history": the quotes, or, when a limit is reached or the outside
// service throttles, RetryAt, when to ask again, and Reason, with no quotes and no splits. Splits is nil when the
// provider does not report splits (only when RetryAt is not set), and a pointer to a list, empty when there are none,
// when it does.
type History struct {
	Quotes  []Quote    `json:"quotes"`
	RetryAt *time.Time `json:"retryAt,omitempty"`
	Reason  string     `json:"reason,omitempty"`
	Splits  *[]Split   `json:"splits,omitempty"`
}

// Quote is the price of one unit of an instrument on Date (YYYY-MM-DD), in the instrument's currency and its main
// unit (GBP, not GBp), sent as a decimal string, never through a float. It is the close as traded that day, never
// adjusted for later splits.
type Quote struct {
	Date  string          `json:"date"`
	Price decimal.Decimal `json:"price"`
}

// Split is one stock split. From the start of Date (YYYY-MM-DD, the first day it trades at the new price), each Old
// units are New units: a 10:1 split is New 10, Old 1.
type Split struct {
	Date string          `json:"date"`
	New  decimal.Decimal `json:"new"`
	Old  decimal.Decimal `json:"old"`
}

// InstrumentRequest is the body of the core method "instrument": an instrument of a kind the plugin owns, which the
// core creates, or finds when one of its kind, symbol, exchange ("" for none) and currency exists.
type InstrumentRequest struct {
	Kind     string `json:"kind"`
	Symbol   string `json:"symbol"`
	Exchange string `json:"exchange"`
	Currency string `json:"currency"`
	Name     string `json:"name"`
}

// Instrument is the answer of "instrument": the instrument's id.
type Instrument struct {
	ID string `json:"id"`
}

// BackupFileRequest is the body of a backup destination's calls "backup-destinations/<destination>/put", ".../get"
// and ".../delete": Name, the file's name, a plain file name such as grodt-backup-20261125T033000Z.db.gz.age,
// and, for put and get, Path, an absolute path in the core's TMPDIR, which the plugin shares: put reads the file there,
// get writes it there. No file crosses the RPC channel.
type BackupFileRequest struct {
	// Location are the settings of the backup location the call is for, by key, when the destination declares location
	// settings; absent otherwise.
	Location map[string]string `json:"location,omitempty"`
	Name     string            `json:"name"`
	Path     string            `json:"path,omitempty"`
}

// BackupListRequest is the body of a backup destination's call "backup-destinations/<destination>/list": the
// settings of the backup location the call is for, by key. An older core sends no body, which is the same as no
// location.
type BackupListRequest struct {
	Location map[string]string `json:"location,omitempty"`
}

// BackupFile is a file a backup destination holds, as its call "backup-destinations/<destination>/list" answers each:
// its Name, its Size in bytes, and Time, when it was stored.
type BackupFile struct {
	Name string    `json:"name"`
	Size int64     `json:"size"`
	Time time.Time `json:"time"`
}

// The ledger's messages: the owner's rows and the figures of an account, which the plugin writes and reads through the
// core. Money, a transaction, a position, the figures and a batch's results are what a plugin's own code works with,
// and package sdk aliases them: sdk.Money is this Money.

// Money is an exact amount in a currency, a code such as "HUF". It never passes through a float.
type Money struct {
	Amount   decimal.Decimal `json:"amount"`
	Currency string          `json:"currency"`
}

// NewTransaction is a transaction as the plugin writes it, under the rules of the core's POST /api/v1/transactions:
// Type is "deposit", "withdrawal", "fee", "income", "buy" or "sell" (a plugin writes no transfer); Date is
// YYYY-MM-DD, never after the owner's today in their time zone; PortfolioID and InstrumentID are "" for none, and an
// income may name an instrument; a buy or a sell has its Quantity and its Price, and an Amount, which the core
// computes from them when it is nil, except for a kind valued by its plugin, which must give it; any other type has an
// Amount and no instrument, quantity, price or fees. Settlement is "cash" or "external", "" for the core's default
// (cash; an income, a buy and a sell must say).
type NewTransaction struct {
	Type         string           `json:"type"`
	AccountID    string           `json:"accountId"`
	PortfolioID  string           `json:"portfolioId,omitempty"`
	Date         string           `json:"date"`
	InstrumentID string           `json:"instrumentId,omitempty"`
	Quantity     *decimal.Decimal `json:"quantity,omitempty"`
	Price        *decimal.Decimal `json:"price,omitempty"`
	Fees         *decimal.Decimal `json:"fees,omitempty"`
	Amount       *Money           `json:"amount,omitempty"`
	Settlement   string           `json:"settlement,omitempty"`
	// Deprecated: Grodt keeps no notes since v0.22.0. A note sent is ignored.
	Note string `json:"note,omitempty"`
}

// Transaction is a transaction the plugin wrote, as it is now: its id, the Key it was created under (that of its
// create operation), and UserModified, set once the owner edited it, from when on the plugin can no longer update or
// delete it. Amount is exact, as stored; PortfolioID and InstrumentID are "" for none, the decimals nil for none.
type Transaction struct {
	ID           string           `json:"id"`
	Key          string           `json:"key"`
	UserModified bool             `json:"userModified"`
	Type         string           `json:"type"`
	AccountID    string           `json:"accountId"`
	PortfolioID  string           `json:"portfolioId"`
	Date         string           `json:"date"`
	InstrumentID string           `json:"instrumentId"`
	Quantity     *decimal.Decimal `json:"quantity"`
	Price        *decimal.Decimal `json:"price"`
	Fees         *decimal.Decimal `json:"fees"`
	Amount       Money            `json:"amount"`
	Settlement   string           `json:"settlement"`
	// Deprecated: always "" since Grodt v0.22.0.
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// TransactionFilter picks the plugin's own transactions: those in AccountID, naming InstrumentID, dated From to To
// (YYYY-MM-DD, both included), each only when it is not "".
type TransactionFilter struct {
	AccountID    string `json:"accountId,omitempty"`
	InstrumentID string `json:"instrumentId,omitempty"`
	From         string `json:"from,omitempty"`
	To           string `json:"to,omitempty"`
}

// TransactionsRequest is the body of the core method "ledger.transactions": a filter and a page of at most Limit
// rows (1 to 1000) after Cursor ("" for the first).
type TransactionsRequest struct {
	TransactionFilter
	Cursor string `json:"cursor,omitempty"`
	Limit  int    `json:"limit"`
}

// TransactionsPage is the answer of "ledger.transactions": the rows, newest first, and Next, the cursor of the page
// after, "" on the last.
type TransactionsPage struct {
	Transactions []Transaction `json:"transactions"`
	Next         string        `json:"next"`
}

// Position is one instrument in one account under one portfolio label (PortfolioID "" for none), with every lot it
// has held up to the last date, the oldest first: by opening date, then in the order of the rows that opened them.
// Symbol and Currency are the instrument's; every amount is in its currency.
type Position struct {
	InstrumentID string `json:"instrumentId"`
	Symbol       string `json:"symbol"`
	Currency     string `json:"currency"`
	AccountID    string `json:"accountId"`
	PortfolioID  string `json:"portfolioId"`
	Lots         []Lot  `json:"lots"`
}

// Lot is the units one buy or transfer in opened (Transaction is that row's id, Opened its date), as they came into
// the position on Since: Opened, or the date of a transfer that moved them here, which keeps their opening date, price
// and cost. Quantity is the units that came, at the unit price Price, costing Cost (fees included: the amount paid
// for them). Closes are the sales and transfers out that took units from it here, in date order.
//
// Key is the key the row Transaction was created under (Batch.CreateTransaction) when a batch of this plugin created
// it, so that the plugin finds what it put in the same batch under the same key, such as a purchase's details; it is
// "" for a row the owner or another plugin wrote. A lot that a transfer moved keeps its buy's key, as it keeps its
// Transaction.
type Lot struct {
	Transaction string          `json:"transaction"`
	Key         string          `json:"key"`
	Opened      string          `json:"opened"`
	Since       string          `json:"since"`
	Quantity    decimal.Decimal `json:"quantity"`
	Price       decimal.Decimal `json:"price"`
	Cost        decimal.Decimal `json:"cost"`
	Closes      []LotClose      `json:"closes"`
}

// LotClose is the units of a lot that a sale or a transfer out took on Date.
type LotClose struct {
	Date     string          `json:"date"`
	Quantity decimal.Decimal `json:"quantity"`
}

// QuantityAt is the units of l held at the end of date (YYYY-MM-DD): none before Since.
func (l Lot) QuantityAt(date string) decimal.Decimal {
	if date < l.Since {
		return decimal.Zero
	}
	q := l.Quantity
	for _, c := range l.Closes {
		if c.Date <= date {
			q = q.Sub(c.Quantity)
		}
	}
	return q
}

// QuantityAt is the units p holds at the end of date (YYYY-MM-DD).
func (p Position) QuantityAt(date string) decimal.Decimal {
	q := decimal.Zero
	for _, l := range p.Lots {
		q = q.Add(l.QuantityAt(date))
	}
	return q
}

// OpenPosition is a position of an instrument of one of the plugin's own kinds that holds units at the end of a date,
// as Call.Positions answers it: Quantity is the units it holds then, and Lots only its lots that still hold units
// then, each as a valuation call sends it, with what closed part of it up to the date; Lot.QuantityAt(date) is what
// each still holds, and their sum is Quantity.
type OpenPosition struct {
	Position
	Quantity decimal.Decimal `json:"quantity"`
}

// PositionsRequest is the body of the core method "ledger.positions": a date, YYYY-MM-DD.
type PositionsRequest struct {
	Date string `json:"date"`
}

// PositionsAnswer is the answer of "ledger.positions".
type PositionsAnswer struct {
	Positions []OpenPosition `json:"positions"`
}

// HeldInstrument is an instrument of one of the plugin's own kinds that the owner has held, as Call.HeldInstruments
// answers it: FirstHeld is the date units of it first came into one of the owner's positions (YYYY-MM-DD), and
// LastHeld the date the last of them left, or "" while the owner still holds some. Between the two the owner may have
// held none for a while; Call.Positions says what they held on a date.
type HeldInstrument struct {
	InstrumentID string `json:"instrumentId"`
	Kind         string `json:"kind"`
	Symbol       string `json:"symbol"`
	Currency     string `json:"currency"`
	FirstHeld    string `json:"firstHeld"`
	LastHeld     string `json:"lastHeld"`
}

// HeldInstrumentsAnswer is the answer of the core method "ledger.heldInstruments".
type HeldInstrumentsAnswer struct {
	Instruments []HeldInstrument `json:"instruments"`
}

// AccountFiguresRequest is the body of the core method "ledger.accountFigures": an account of the owner, a currency
// (an ISO 4217 code the core knows, such as "HUF") and 1 to MaxFigureDates dates, YYYY-MM-DD.
type AccountFiguresRequest struct {
	AccountID string   `json:"accountId"`
	Currency  string   `json:"currency"`
	Dates     []string `json:"dates"`
}

// AccountFiguresAnswer is the answer of "ledger.accountFigures": NotFound when the owner has no such account, the
// figures otherwise.
type AccountFiguresAnswer struct {
	NotFound bool            `json:"notFound,omitempty"`
	Figures  *AccountFigures `json:"figures,omitempty"`
}

// AccountFigures are an account's figures on the dates Call.AccountFigures asked for, in the currency it asked for:
// the account, and Dates, one for each date asked, in the order asked.
type AccountFigures struct {
	Account  AccountSummary `json:"account"`
	Currency string         `json:"currency"`
	Dates    []DateFigures  `json:"dates"`
}

// AccountSummary names an account of the owner, such as the one whose figures AccountFigures are, or the other
// account of a MoneyRow's transfer: its id, name and currency, and its brokerage's id and name.
type AccountSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Currency    string `json:"currency"`
	BrokerageID string `json:"brokerageId"`
	Brokerage   string `json:"brokerage"`
}

// DateFigures are an account's figures at the end of Date, every amount exact and in AccountFigures.Currency, as the
// core's figures define them: Value is the holdings' value plus the cash,
// each converted at Date's rate; Cash is the cash in total, and CashByCurrency what makes it up, by currency. Holdings
// are those with units then, of every kind, by name, then symbol.
//
// An unvalued holding (no price, no value from its kind's plugin, or no rate to the currency on Date) is left out of
// Value, and a cash whose currency has no rate on Date out of Cash and Value. Partial says that something was left
// out, and LeftOut names each thing, a sentence for the owner, already formatted in their locale as the core's screens
// write theirs, such as "no EUR/HUF rate on 20 Nov 2026" or "no price for XYZ Corp": a plugin shows it as
// it is, and does not parse it.
type DateFigures struct {
	Date           string           `json:"date"`
	Value          decimal.Decimal  `json:"value"`
	Cash           decimal.Decimal  `json:"cash"`
	CashByCurrency []CurrencyCash   `json:"cashByCurrency"`
	Holdings       []HoldingFigures `json:"holdings"`
	Partial        bool             `json:"partial"`
	LeftOut        []string         `json:"leftOut"`
}

// CurrencyCash is an account's cash in one currency on a date: Amount in Currency, and Value, the same converted at
// the date's rate, nil without that rate.
type CurrencyCash struct {
	Currency string           `json:"currency"`
	Amount   decimal.Decimal  `json:"amount"`
	Value    *decimal.Decimal `json:"value"`
}

// HoldingFigures is a holding of an account with units on a date: its instrument (id, kind, symbol, name as the owner
// sees it, and currency) and Quantity; Value, the holding's value at the date's rate, nil when it is unvalued, and
// Unvalued why, a sentence for the owner as LeftOut's are, such as "no price"; and Cost, what its units still held cost, first in, first out, each lot at the
// rate of the day of the row that opened it, nil when one of those rates is missing.
type HoldingFigures struct {
	InstrumentID string           `json:"instrumentId"`
	Kind         string           `json:"kind"`
	Symbol       string           `json:"symbol"`
	Name         string           `json:"name"`
	Currency     string           `json:"currency"`
	Quantity     decimal.Decimal  `json:"quantity"`
	Value        *decimal.Decimal `json:"value"`
	Cost         *decimal.Decimal `json:"cost"`
	Unvalued     string           `json:"unvalued"`
}

// PaidInAndWithdrawnRequest is the body of the core method "ledger.paidInAndWithdrawn": an account of the owner, a
// currency (an ISO 4217 code the core knows, such as "HUF") and two dates, YYYY-MM-DD, From not after To.
type PaidInAndWithdrawnRequest struct {
	AccountID string `json:"accountId"`
	Currency  string `json:"currency"`
	From      string `json:"from"`
	To        string `json:"to"`
}

// PaidInAndWithdrawnAnswer is the answer of "ledger.paidInAndWithdrawn": NotFound when the owner has no such account,
// the rows otherwise.
type PaidInAndWithdrawnAnswer struct {
	NotFound bool                `json:"notFound,omitempty"`
	Rows     *PaidInAndWithdrawn `json:"rows,omitempty"`
}

// PaidInAndWithdrawn are an account's rows paid in and withdrawn from From to To, both included, as
// Call.PaidInAndWithdrawn returns them: the account, and Rows, in the order the core replays them (by date, then as
// they were written), each converted to Currency.
//
// A row whose amount, or the cost of the units it moved, has no rate to Currency is listed without that conversion.
// Partial says that something was left out, and LeftOut names each missing rate once, a sentence for the owner,
// already formatted in their locale as the core's screens write theirs, such as "no EUR/HUF rate on 4 May
// 2026": a plugin shows it as it is, and does not parse it.
type PaidInAndWithdrawn struct {
	Account  AccountSummary `json:"account"`
	Currency string         `json:"currency"`
	From     string         `json:"from"`
	To       string         `json:"to"`
	Rows     []MoneyRow     `json:"rows"`
	Partial  bool           `json:"partial"`
	LeftOut  []string       `json:"leftOut"`
}

// MoneyRow is a row of an account's ledger that the core's figures count as money paid into the account or withdrawn
// from it, whoever wrote it: its ID, Date and
// Type ("deposit", "buy", "transferIn", "withdrawal", "sell", "income" or "transferOut"), and PaidIn, true for money
// that came into the account and false for money that left it, withdrawn. Amount is the row's own amount; Value is the same in the currency asked, at
// the rate of Date, nil without that rate, and Unconverted then says so, a sentence as PaidInAndWithdrawn.LeftOut's
// are, such as "no EUR/HUF rate on 4 May 2026".
//
// OtherAccount is the other account of a transfer, nil for any other row and for a transfer whose other row is gone
// with its account. Units is what a transfer of units moved, nil for any other row.
type MoneyRow struct {
	ID           string           `json:"id"`
	Date         string           `json:"date"`
	Type         string           `json:"type"`
	PaidIn       bool             `json:"paidIn"`
	Amount       Money            `json:"amount"`
	Value        *decimal.Decimal `json:"value"`
	Unconverted  string           `json:"unconverted"`
	OtherAccount *AccountSummary  `json:"otherAccount"`
	Units        *MovedUnits      `json:"units"`
}

// MovedUnits are the units a transfer moved: their instrument (id, kind, symbol, name as the owner sees it, and
// currency) and Quantity; Cost, what they cost in the instrument's currency, from the lots the transfer moved, first
// in, first out, part of a lot at its share of the lot's cost; and CostValue, the same in the currency asked, each lot
// at the rate of the day of the row that opened it, as the core's figures convert a cost, nil when one of those rates
// is missing, and Unconverted then names the earliest, a sentence as PaidInAndWithdrawn.LeftOut's are. A transfer whose other row is gone with its account moved units
// at its own amount.
type MovedUnits struct {
	InstrumentID string           `json:"instrumentId"`
	Kind         string           `json:"kind"`
	Symbol       string           `json:"symbol"`
	Name         string           `json:"name"`
	Currency     string           `json:"currency"`
	Quantity     decimal.Decimal  `json:"quantity"`
	Cost         decimal.Decimal  `json:"cost"`
	CostValue    *decimal.Decimal `json:"costValue"`
	Unconverted  string           `json:"unconverted"`
}

// TodayAnswer is the answer of the core method "ledger.today": the owner's today in their time zone, YYYY-MM-DD, ""
// while they have no time zone.
type TodayAnswer struct {
	Today string `json:"today"`
}

// TimeZoneAnswer is the answer of the core method "ledger.timeZone": the owner's time zone, an IANA name such as
// "Europe/Budapest", "" while they have none.
type TimeZoneAnswer struct {
	TimeZone string `json:"timeZone"`
}

// BatchOperation is one operation of a batch, as the core takes it (the body of the core method "batch" is
// {"operations": [...]}). Op is "createTransaction" (with Transaction), "updateTransaction" (ID and Transaction, the
// whole row as it should be), "deleteTransaction" (ID), "putDocument" (Collection, DocumentKey and Document, a JSON
// object) or "deleteDocument" (Collection and DocumentKey). A transaction write has its Key; a document write has none,
// and the core refuses one that does. Use Batch's methods rather than build one.
type BatchOperation struct {
	Op          string          `json:"op"`
	Key         string          `json:"key"`
	ID          string          `json:"id,omitempty"`
	Transaction *NewTransaction `json:"transaction,omitempty"`
	Collection  string          `json:"collection,omitempty"`
	DocumentKey string          `json:"documentKey,omitempty"`
	Document    json.RawMessage `json:"document,omitempty"`
}

// BatchRequest is the body of the core method "batch".
type BatchRequest struct {
	Operations []BatchOperation `json:"operations"`
}

// BatchAnswer is the answer of "batch": a result per operation, in order, or what refused the batch.
type BatchAnswer struct {
	Results []Result `json:"results,omitempty"`
	Refused *Refusal `json:"refused,omitempty"`
}

// Result is what one operation of a committed batch did: Duplicate when it wrote nothing, as its key said it was
// done already; DeletedByOwner when it is a create that wrote nothing as the owner deleted the plugin's row with its
// key, which stays deleted (it is not a refusal, so the batch's other operations are written). Transaction is, for a
// create, the transaction it wrote, or for a duplicate the one that has its key; for an update that was written, the
// transaction as it is now; nil otherwise, as for a create the owner deleted.
type Result struct {
	Duplicate      bool         `json:"duplicate"`
	DeletedByOwner bool         `json:"deletedByOwner,omitempty"`
	Transaction    *Transaction `json:"transaction,omitempty"`
}

// Refusal is the error of a batch the core refused, and so wrote none of: Operation is the index of the operation it
// refused, Key that operation's key, Code what refused it, and Reason why, a sentence. Fields names each field of the
// transaction that broke a rule, by its JSON path, with why. Codes:
//
//   - "invalid": the transaction breaks a rule of the ledger, such as a date after the owner's today (Fields);
//   - "insufficient_cash", "insufficient_quantity": a guard, as for the owner's own write;
//   - "not_found": no such transaction of the owner, or no such account, portfolio or instrument;
//   - "not_own": the transaction was not written by this plugin;
//   - "user_modified": the owner edited the transaction, so the plugin leaves it as it is;
//   - "key_reused": the key was used for another operation, earlier or in this batch;
//   - "no_owner": a transaction write in a call for no owner, which has no ledger;
//   - "no_time_zone": the owner has no time zone yet, so no today;
//   - "storage": a document write that plugin storage refuses;
//   - "too_many": a batch of more than 1000 operations, refused at the first one past them.
type Refusal struct {
	Operation int               `json:"operation"`
	Key       string            `json:"key"`
	Code      string            `json:"code"`
	Reason    string            `json:"reason"`
	Fields    map[string]string `json:"fields,omitempty"`
}

func (r *Refusal) Error() string {
	return fmt.Sprintf("the batch was refused at operation %d (%s): %s", r.Operation, r.Key, r.Reason)
}

// Method handles one method of a service: JSON in, JSON out. A gRPC status error keeps its code.
type Method func(ctx context.Context, in []byte) ([]byte, error)

// Register serves methods, by name, as the service named service on s.
func Register(s *grpc.Server, service string, methods map[string]Method) {
	sd := grpc.ServiceDesc{ServiceName: service, HandlerType: (*any)(nil)}
	for name, m := range methods {
		info := &grpc.UnaryServerInfo{FullMethod: "/" + service + "/" + name}
		handle := func(ctx context.Context, req any) (any, error) {
			out, err := m(ctx, req.(*wrapperspb.BytesValue).GetValue())
			if err != nil {
				return nil, err
			}
			return wrapperspb.Bytes(out), nil
		}
		sd.Methods = append(sd.Methods, grpc.MethodDesc{MethodName: name,
			Handler: func(_ any, ctx context.Context, dec func(any) error, intercept grpc.UnaryServerInterceptor) (any, error) {
				in := new(wrapperspb.BytesValue)
				if err := dec(in); err != nil {
					return nil, err
				}
				if intercept == nil {
					return handle(ctx, in)
				}
				return intercept(ctx, in, info, handle)
			}})
	}
	s.RegisterService(&sd, nil)
}

// Invoke calls service's method over conn with in and returns its answer.
func Invoke(ctx context.Context, conn *grpc.ClientConn, service, method string, in []byte) ([]byte, error) {
	out := new(wrapperspb.BytesValue)
	if err := conn.Invoke(ctx, "/"+service+"/"+method, wrapperspb.Bytes(in), out); err != nil {
		return nil, err
	}
	return out.GetValue(), nil
}
