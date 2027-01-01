// Package api holds the request and response types of the HTTP API, the strict decoder for
// requests, and the generator of their TypeScript types for the web app.
//
// Every field has a json tag with its exact camelCase name. A field that may have no value is a pointer, sent as
// null; keys are never left out. Money, quantities, prices and rates are decimal.Decimal, sent as strings.
package api

import (
	"time"
	"uuid"

	"github.com/shopspring/decimal"
)

// ServerUpdate is what the Version page shows: this Grodt's version, a newer release, and the updater's state.
type ServerUpdate struct {
	Mode       string              `json:"mode"`       // "updater", "off" (no updater answers) or "compose"
	Running    string              `json:"running"`    // this Grodt's version, e.g. "v0.18.0"
	Latest     *ServerRelease      `json:"latest"`     // the newest stable release newer than Running, or null
	Checked    *string             `json:"checked"`    // when the updater last checked, as the screen shows it, or null
	CheckError *string             `json:"checkError"` // why the last check failed, or null
	Updating   bool                `json:"updating"`
	Last       *ServerUpdateResult `json:"last"`    // the last update's outcome, or null
	Command    string              `json:"command"` // the line that updates Grodt on the server; "" in mode "updater"
}

// ServerRelease is a release of Grodt: its tag with a v ("v0.18.1") and its page on GitHub.
type ServerRelease struct {
	Tag string `json:"tag"`
	URL string `json:"url"`
}

// ServerUpdateResult is how the last update ended: outcome "updated", "rolled_back" or "failed".
type ServerUpdateResult struct {
	Outcome string `json:"outcome"`
	Message string `json:"message"`
	Logs    string `json:"logs"`
	Time    string `json:"time"`
}

// Meta is the answer of GET /meta. A client checks it at start.
type Meta struct {
	ServerVersion       string   `json:"serverVersion"`
	APIVersions         []string `json:"apiVersions"`
	OldestClientVersion string   `json:"oldestClientVersion"`
}

// Health is the answer of GET /health. FailedJobs counts the jobs, per owner, whose newest run failed.
// UnavailablePlugins counts the installed plugins this server cannot run, because its cache does not hold them or it
// could not fill them. Counts only, since anyone may ask: the Plugins page and the Data and jobs page name them.
type Health struct {
	Status             string `json:"status"`
	FailedJobs         int    `json:"failedJobs"`
	UnavailablePlugins int    `json:"unavailablePlugins"`
}

// SetupStatus is the answer of GET /setup: whether the first user still has to be created.
type SetupStatus struct {
	Needed bool `json:"needed"`
}

// SetupRequest is the body of POST /setup, which creates the first user with the setup code from the server's
// console.
type SetupRequest struct {
	SetupCode string `json:"setupCode"`
	Username  string `json:"username"`
	Password  string `json:"password"`
}

// LoginRequest is the body of POST /session.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Me is the logged-in user: the answer of GET /me, PATCH /me, POST /setup and POST /session.
// HomeCurrency and TimeZone are nil until the user has chosen them. Locale, their "Number and date format", is a tag
// of Locales; the screens are formatted in it. BackupNotice is true while a restore brought
// back a backup with no passphrase (the Backups screen's restoredUnencrypted).
type Me struct {
	Username     string  `json:"username"`
	HomeCurrency *string `json:"homeCurrency"`
	TimeZone     *string `json:"timeZone"`
	Locale       string  `json:"locale"`
	BackupNotice bool    `json:"backupNotice"`
}

// MeUpdate is the body of PATCH /me. A field that is null or left out stays as it is; none can be cleared.
// HomeCurrency is a code of Currencies; TimeZone an IANA name, such as "Europe/Budapest"; Locale a tag of Locales.
type MeUpdate struct {
	Username     *string `json:"username"`
	HomeCurrency *string `json:"homeCurrency"`
	TimeZone     *string `json:"timeZone"`
	Locale       *string `json:"locale"`
}

// PasswordChange is the body of POST /me/password.
type PasswordChange struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// Brokerage is a company that holds accounts for the user: the answer of GET, POST and PATCH /brokerages, and an
// item of GET /brokerages. AccountCount is how many accounts it has.
type Brokerage struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	AccountCount int       `json:"accountCount"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// BrokerageCreate is the body of POST /brokerages. The name is trimmed, then must have 1 to 64 characters.
type BrokerageCreate struct {
	Name string `json:"name"`
}

// BrokerageUpdate is the body of PATCH /brokerages/{id}. A field that is null or left out stays as it is.
type BrokerageUpdate struct {
	Name *string `json:"name"`
}

// Account is a brokerage account: the answer of GET, POST and PATCH /accounts, and an item of GET /accounts.
// TransactionCount is how many transactions it has: the ones a delete of it deletes.
type Account struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	BrokerageID      uuid.UUID `json:"brokerageId"`
	Currency         string    `json:"currency"`
	TransactionCount int       `json:"transactionCount"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// AccountCreate is the body of POST /accounts. BrokerageID names one of the user's brokerages; Currency is a code of
// Currencies; the name is trimmed, then must have 1 to 64 characters.
type AccountCreate struct {
	Name        string `json:"name"`
	BrokerageID string `json:"brokerageId"`
	Currency    string `json:"currency"`
}

// AccountUpdate is the body of PATCH /accounts/{id}. A field that is null or left out stays as it is; a new
// BrokerageID moves the account.
type AccountUpdate struct {
	Name        *string `json:"name"`
	BrokerageID *string `json:"brokerageId"`
	Currency    *string `json:"currency"`
}

// AccountDelete is the body of DELETE /accounts/{id}, which may also be empty. An account with transactions is
// deleted with all of them only with Password, the user's password.
type AccountDelete struct {
	Password *string `json:"password"`
}

// Portfolio is a label for what the user's money is for: the answer of GET, POST and PATCH /portfolios, and an item
// of GET /portfolios. Icon is a name of PortfolioIconGroups, or nil for none. TransactionCount is how many
// transactions it labels. InnerTransfers counts its transfers whose other row is in the same account, by that row's
// portfolio: deleting it with its transactions moved to that portfolio, or kept with none, removes those transfers.
type Portfolio struct {
	ID               uuid.UUID        `json:"id"`
	Name             string           `json:"name"`
	Icon             *string          `json:"icon"`
	Currency         string           `json:"currency"`
	LongTerm         bool             `json:"longTerm"`
	TransactionCount int              `json:"transactionCount"`
	InnerTransfers   []InnerTransfers `json:"innerTransfers"`
	CreatedAt        time.Time        `json:"createdAt"`
	UpdatedAt        time.Time        `json:"updatedAt"`
}

// InnerTransfers is how many transfers (Count, pairs of rows) a portfolio has with PortfolioID, nil for no portfolio,
// inside one account.
type InnerTransfers struct {
	PortfolioID *uuid.UUID `json:"portfolioId"`
	Count       int        `json:"count"`
}

// PortfolioCreate is the body of POST /portfolios. The name is trimmed, then must have 1 to 64 characters; Currency
// is a code of Currencies; Icon, when not nil, a name of PortfolioIconGroups. A nil LongTerm is true.
type PortfolioCreate struct {
	Name     string  `json:"name"`
	Icon     *string `json:"icon"`
	Currency string  `json:"currency"`
	LongTerm *bool   `json:"longTerm"`
}

// PortfolioUpdate is the body of PATCH /portfolios/{id}. A field that is null or left out stays as it is, except
// Icon: left out it stays, null removes it.
type PortfolioUpdate struct {
	Name     *string          `json:"name"`
	Icon     Optional[string] `json:"icon"`
	Currency *string          `json:"currency"`
	LongTerm *bool            `json:"longTerm"`
}

// PortfolioDelete is the body of DELETE /portfolios/{id}, which may also be empty. A portfolio with transactions is
// deleted only with Password, the user's password, and Transactions, what becomes of them: "move" them to the
// portfolio MoveTo, another of the user's; "keep" them with no portfolio; or "delete" them.
type PortfolioDelete struct {
	Password     *string `json:"password"`
	Transactions *string `json:"transactions"`
	MoveTo       *string `json:"moveTo"`
}

// PortfolioOrder is the body of PUT /portfolios/order: the ids of all the user's portfolios, each once, in their new
// order.
type PortfolioOrder struct {
	IDs []string `json:"ids"`
}

// PlanPeriods are the periods a plan line can have, as stored and on the wire.
var PlanPeriods = []string{"weekly", "everyTwoWeeks", "twiceAMonth", "monthly", "every2Months", "every3Months",
	"every6Months", "yearly"}

// PlanLine is one line of a user's investment plan: a target amount to put into a portfolio (or into money without a
// portfolio, PortfolioID nil) every period. A line is done for a period when the ledger has a buy in that portfolio
// dated inside it.
type PlanLine struct {
	ID          uuid.UUID  `json:"id"`
	PortfolioID *uuid.UUID `json:"portfolioId"`
	Amount      Money      `json:"amount"`
	Period      string     `json:"period"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// PlanLineCreate is the body of POST /plan-lines. PortfolioID, when not nil, names one of the user's portfolios, Amount
// is above zero in a currency of Currencies, and Period is one of PlanPeriods; a nil Period means monthly.
type PlanLineCreate struct {
	PortfolioID *string `json:"portfolioId"`
	Amount      *Money  `json:"amount"`
	Period      *string `json:"period"`
}

// PlanLineUpdate is the body of PATCH /plan-lines/{id}. A field that is null or left out stays as it is, except
// PortfolioID: left out it stays, null removes it. The line it leaves must be valid as a whole.
type PlanLineUpdate struct {
	PortfolioID Optional[string] `json:"portfolioId"`
	Amount      *Money           `json:"amount"`
	Period      *string          `json:"period"`
}

// Money is an exact amount in a currency. Currency is a code of Currencies. It is sent as MarshalJSON says.
type Money struct {
	Amount   decimal.Decimal `json:"amount"`
	Currency string          `json:"currency"`
}

// Instrument is a thing that can be held and has a quantity, shared by every user: the answer of GET
// /instruments/{id} and POST /instruments, and an item of GET /instruments. Kind is "equity", the core's,
// or a plugin's. Symbol is an equity's ticker. Exchange is the MIC code of the exchange it is listed on, always set
// for an equity, nil for none. Kind, Symbol, Exchange and Currency together are unique. Currency is a code of
// Currencies: the currency of its price. Name and StockShare (the part counted as stocks, 0 to 1) are the caller's:
// their own where they set one, which Override holds, nil where not; otherwise the instrument's own name,
// and a stock share of 1 for an equity and 0 for any other kind. ValuedByPlugin says that its kind is valued by the
// plugin it belongs to: then a buy, a sell and a transfer of units of it send their amount, as its
// price need be no unit's (a bond's is a percentage of par).
type Instrument struct {
	ID             uuid.UUID          `json:"id"`
	Kind           string             `json:"kind"`
	Symbol         string             `json:"symbol"`
	Exchange       *string            `json:"exchange"`
	Name           string             `json:"name"`
	Currency       string             `json:"currency"`
	StockShare     decimal.Decimal    `json:"stockShare"`
	Override       InstrumentOverride `json:"override"`
	ValuedByPlugin bool               `json:"valuedByPlugin"`
	// LastUsed is the date (YYYY-MM-DD) of the caller's latest ledger row that names it; nil when none does.
	LastUsed *string `json:"lastUsed"`
	// Hidden says whether the caller hid it from their lists (PUT /instruments/{id}/hidden).
	Hidden bool `json:"hidden"`
	// Held is the quantity the caller holds now across all their accounts, only in GET /instruments; nil in every other answer.
	Held *decimal.Decimal `json:"held"`
}

// InstrumentOverride is the caller's own name and stock share for an instrument, each nil for none.
type InstrumentOverride struct {
	Name       *string          `json:"name"`
	StockShare *decimal.Decimal `json:"stockShare"`
}

// InstrumentUpdate is the body of PATCH /instruments/{id}, which sets the caller's own name and stock share for it:
// left out, a field stays; null clears it back to the instrument's own. Name has 1 to 200 characters after trimming;
// StockShare is 0 to 1 with at most four decimals.
type InstrumentUpdate struct {
	Name       Optional[string]          `json:"name"`
	StockShare Optional[decimal.Decimal] `json:"stockShare"`
}

// SplitWrite is the body of POST /instruments/{id}/splits and PUT /splits/{id}: a split on Date (YYYY-MM-DD), each
// OldUnits old units becoming NewUnits new ones. NewUnits and OldUnits are whole numbers from 1 to 1000000, and
// differ; the ratio is stored in lowest terms.
type SplitWrite struct {
	Date     string `json:"date"`
	NewUnits int64  `json:"newUnits"`
	OldUnits int64  `json:"oldUnits"`
}

// Split is a stock split of an instrument: the answer of POST /instruments/{id}/splits and PUT /splits/{id}.
// Status is "applied", "asking" or "unchanged"; Source is "user" or the id of the provider that reported it.
type Split struct {
	ID           uuid.UUID `json:"id"`
	InstrumentID uuid.UUID `json:"instrumentId"`
	Date         string    `json:"date"`
	NewUnits     int64     `json:"newUnits"`
	OldUnits     int64     `json:"oldUnits"`
	Status       string    `json:"status"`
	Source       string    `json:"source"`
}

// SplitFix is the answer of POST /splits/{id}/fix: Changed is how many transactions were corrected or deleted.
type SplitFix struct {
	Changed int `json:"changed"`
}

// InstrumentCandidate is an equity a market-data provider found: an item of GET /instruments/search, and the body
// of POST /instruments, which adds it. Symbol is its ticker and Exchange the MIC code of its exchange; Currency is a
// code of Currencies. No provider's code is part of it.
type InstrumentCandidate struct {
	Symbol   string `json:"symbol"`
	Exchange string `json:"exchange"`
	Currency string `json:"currency"`
	Name     string `json:"name"`
}

// InstrumentSearch is the answer of GET /instruments/search: the candidates of the first market-data provider, in
// the user's order, that found any, and that provider; Provider is nil and Items empty when none found any.
type InstrumentSearch struct {
	Provider *MarketDataProvider   `json:"provider"`
	Items    []InstrumentCandidate `json:"items"`
}

// MarketDataProvider is a market-data provider of an enabled plugin: an item of GET
// /market-data-providers. ID is "<plugin id>.<provider id>"; Name is the one its manifest gives.
type MarketDataProvider struct {
	ID       string `json:"id"`
	PluginID string `json:"pluginId"`
	Name     string `json:"name"`
}

// Quote is an item of GET /instruments/{id}/quotes: the price of one unit on Date (YYYY-MM-DD), in the instrument's
// currency, as the market-data provider ProviderID delivered it at FetchedAt.
type Quote struct {
	Date       string    `json:"date"`
	Price      Money     `json:"price"`
	ProviderID string    `json:"providerId"`
	FetchedAt  time.Time `json:"fetchedAt"`
}

// InstrumentCodes is an item of GET /provider-codes, for a user: an equity that needs a symbol (no market-data
// provider can map it), or has a provider code a user set, with those codes.
type InstrumentCodes struct {
	InstrumentID uuid.UUID      `json:"instrumentId"`
	Symbol       string         `json:"symbol"`
	Exchange     string         `json:"exchange"`
	Currency     string         `json:"currency"`
	Name         string         `json:"name"`
	NeedsSymbol  bool           `json:"needsSymbol"`
	Codes        []ProviderCode `json:"codes"`
}

// ProviderCode is a code a user set for an instrument at the market-data provider ProviderID.
type ProviderCode struct {
	ProviderID string `json:"providerId"`
	Code       string `json:"code"`
}

// ProviderCodeSet is the body of PUT /provider-codes: the code of the provider ProviderID for the equity
// InstrumentID, or "" to remove it.
type ProviderCodeSet struct {
	InstrumentID string `json:"instrumentId"`
	ProviderID   string `json:"providerId"`
	Code         string `json:"code"`
}

// ProviderOrder is the body of PUT /market-data-providers/order: the ids of all the enabled market-data providers,
// each once, in their new order.
type ProviderOrder struct {
	IDs []string `json:"ids"`
}

// Transaction is one row of the ledger: the answer of GET and POST /transactions and of PATCH /transactions/{id},
// and an item of GET /transactions. Type is one of deposit, withdrawal, buy, sell, income, fee, transferIn and transferOut; Date is
// YYYY-MM-DD; Amount is never negative and is sent exactly as stored; Settlement is cash or external; Source is
// "user" or the id of the plugin that wrote it. InstrumentID, Quantity and Price are set for a buy, a sell and a row of
// a transfer of units, Fees may be for a buy and a sell, and an income may name an instrument; each is nil otherwise. TransferID joins the two rows of a transfer, a
// transferOut and a transferIn, and Counterpart names the other one; both are nil for a row that is not part of one. A
// transfer of cash whose two rows differ in currency is an exchange: each row has its own amount, in its own currency.
type Transaction struct {
	ID           uuid.UUID        `json:"id"`
	AccountID    uuid.UUID        `json:"accountId"`
	PortfolioID  *uuid.UUID       `json:"portfolioId"`
	Type         string           `json:"type"`
	Date         string           `json:"date"`
	InstrumentID *uuid.UUID       `json:"instrumentId"`
	Quantity     *decimal.Decimal `json:"quantity"`
	Price        *decimal.Decimal `json:"price"`
	Fees         *decimal.Decimal `json:"fees"`
	Amount       Money            `json:"amount"`
	Settlement   string           `json:"settlement"`
	Source       string           `json:"source"`
	TransferID   *uuid.UUID       `json:"transferId"`
	Counterpart  *Counterpart     `json:"counterpart"`
	CreatedAt    time.Time        `json:"createdAt"`
	UpdatedAt    time.Time        `json:"updatedAt"`
}

// Counterpart is the other row of a transfer: its id, the account and portfolio (nil for none) it is in, and its
// amount in its own currency.
type Counterpart struct {
	ID          uuid.UUID  `json:"id"`
	AccountID   uuid.UUID  `json:"accountId"`
	PortfolioID *uuid.UUID `json:"portfolioId"`
	Amount      Money      `json:"amount"`
}

// Place is one side of a transfer: one of the user's accounts and, when not nil, one of their portfolios.
type Place struct {
	AccountID   string  `json:"accountId"`
	PortfolioID *string `json:"portfolioId"`
}

// TransferCreate is the body of POST /transfers: a move of cash or of units from one place to another, which differs
// from it in its account, its portfolio or both; an exchange may be in one place. It carries either cash, an amount
// greater than zero in any currency of Currencies, or units: InstrumentID names an instrument, Quantity is above zero
// and Price, the unit price the units are carried at, is zero or more; then the amount is not sent, and is
// quantity × price in the instrument's currency, rounded half away from zero to its minor unit. Units of a kind valued
// by its plugin, whose price may be no unit's (a bond's is a percentage of par), are the exception: their amount must
// be sent, zero or more in the instrument's currency, what the units moved are worth, and is kept as sent. A scope
// that holds one side counts the amount as money in or out. A transfer of units changes no cash. Date is YYYY-MM-DD
// and never after today in the user's time zone; Settlement, when sent, is cash. Both rows get the date and the
// settlement; a transfer that is not an exchange gets the amount, the instrument, quantity and price too.
//
// When ToAmount is sent the transfer is an exchange of cash in two currencies: the transferOut row gets Amount and the
// transferIn row gets ToAmount, each greater than zero in a currency of Currencies, in different currencies. It
// carries no instrument, quantity or price, and may be between one place and itself. Its amounts are kept as sent,
// with no rate stored or computed; it has no fee, as what was paid and what arrived already include any, a fee being a
// separate fee row.
type TransferCreate struct {
	From         Place            `json:"from"`
	To           Place            `json:"to"`
	Date         string           `json:"date"`
	Amount       *Money           `json:"amount"`
	ToAmount     *Money           `json:"toAmount"`
	InstrumentID *string          `json:"instrumentId"`
	Quantity     *decimal.Decimal `json:"quantity"`
	Price        *decimal.Decimal `json:"price"`
	Settlement   *string          `json:"settlement"`
}

// Transfer is the answer of POST /transfers: its two rows, joined by one TransferID.
type Transfer struct {
	Out Transaction `json:"out"`
	In  Transaction `json:"in"`
}

// TransactionBatch is the body of POST /transactions/batch: several transactions and transfers recorded together, in
// the order given, either all or none. A transfer may bring the cash a later buy uses. At most 200 items. With an
// Idempotency-Key, a repeat of the same request writes nothing and answers the same rows, each item as its first
// write answered it.
type TransactionBatch struct {
	Items []BatchItem `json:"items"`
}

// BatchItem is one item of a batch: either a transaction or a transfer, never both and never neither.
type BatchItem struct {
	Transaction *TransactionCreate `json:"transaction"`
	Transfer    *TransferCreate    `json:"transfer"`
}

// TransactionBatchAnswer is the answer of POST /transactions/batch: one answer per item, in the request's order.
type TransactionBatchAnswer struct {
	Items []BatchItemAnswer `json:"items"`
}

// BatchItemAnswer is one item's answer: the same field that was set in its request, the transaction it made or the
// transfer's pair.
type BatchItemAnswer struct {
	Transaction *Transaction `json:"transaction"`
	Transfer    *Transfer    `json:"transfer"`
}

// ImportColumns names the header of each field of an import file, "" for none.
type ImportColumns struct {
	Date       string `json:"date"`
	Type       string `json:"type"`
	Instrument string `json:"instrument"`
	Quantity   string `json:"quantity"`
	Price      string `json:"price"`
	Amount     string `json:"amount"`
	Fee        string `json:"fee"`
	Currency   string `json:"currency"`
}

// ImportMapping is how a CSV file's columns and raw values mean Grodt fields and types, kept per account. Date and
// Type are required; Instrument, Quantity and Price are required only when some type value maps to buy or sell. Types
// maps a raw type value to buy, sell, deposit, withdrawal, exchange or ignore; Instruments maps a raw instrument value
// (trimmed, upper-cased) to an instrument id; DateOrder is "dmy" or "mdy" for dates written with '/'.
type ImportMapping struct {
	Columns     ImportColumns     `json:"columns"`
	Types       map[string]string `json:"types"`
	Instruments map[string]string `json:"instruments"`
	DateOrder   string            `json:"dateOrder"`
}

// ImportRequest is the body of POST /imports/preview and POST /imports: a broker's CSV file for one of the user's
// accounts, optionally in one of their portfolios, and the mapping to read it with. A nil Mapping asks preview to use
// the account's saved mapping, else the guess; import requires one.
type ImportRequest struct {
	AccountID   string         `json:"accountId"`
	PortfolioID *string        `json:"portfolioId"`
	File        string         `json:"file"`
	Mapping     *ImportMapping `json:"mapping"`
}

// ImportUnknownInstrument is a raw instrument value some rows could not match, and how many rows named it.
type ImportUnknownInstrument struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// ImportCounts are the rows of an import preview by class: ready items, duplicates, ignored rows and rows with a
// problem.
type ImportCounts struct {
	Ready      int `json:"ready"`
	Duplicates int `json:"duplicates"`
	Ignored    int `json:"ignored"`
	Problems   int `json:"problems"`
}

// ImportRow is one row of an import preview: its 1-based file line, its status (ready, duplicate, ignored, paired, or
// the problem code), and the formatted values it has. Date is formatted as the app formats dates, Amount as money (a
// buy or sell as quantity × price + fee; an exchange as "HUF 40,000 → €100.00" on the out row's line, the in row
// paired). A value a row has not got is null.
type ImportRow struct {
	Line       int     `json:"line"`
	Status     string  `json:"status"`
	Date       *string `json:"date"`
	Type       *string `json:"type"`
	Instrument *string `json:"instrument"`
	Quantity   *string `json:"quantity"`
	Amount     *string `json:"amount"`
}

// ImportPreview is the answer of POST /imports/preview, formatted in the user's locale: the file's
// headers, its first 5 rows, the mapping used, the type column's distinct values, the instruments no row matched,
// the settlement, the planned rows and their counts. MappingErrors holds the message for each field of a mapping
// that breaks a rule, empty when it is valid; Rows and the rest are empty then. Saved says the request sent no
// mapping and the account's saved mapping was used.
type ImportPreview struct {
	Columns            []string                  `json:"columns"`
	Sample             [][]string                `json:"sample"`
	Mapping            ImportMapping             `json:"mapping"`
	MappingErrors      map[string]string         `json:"mappingErrors"`
	TypeValues         []string                  `json:"typeValues"`
	UnknownInstruments []ImportUnknownInstrument `json:"unknownInstruments"`
	Settlement         string                    `json:"settlement"`
	Rows               []ImportRow               `json:"rows"`
	Counts             ImportCounts              `json:"counts"`
	Saved              bool                      `json:"saved"`
}

// ImportAnswer is the answer of POST /imports: how many ready rows' items were written, how many rows were already in
// the ledger, how many rows with a problem were skipped, and how many were ignored.
type ImportAnswer struct {
	Imported   int `json:"imported"`
	Duplicates int `json:"duplicates"`
	Skipped    int `json:"skipped"`
	Ignored    int `json:"ignored"`
}

// TransactionCreate is the body of POST /transactions. Type is deposit, withdrawal, fee, income, buy or sell for now;
// the rows of a transfer are created only by POST /transfers.
// AccountID names one of the user's accounts and PortfolioID, when not nil, one of their portfolios. Date is
// YYYY-MM-DD and never after today in the user's time zone. Settlement is cash or external: an income, a buy and a
// sell must say which; a deposit, withdrawal or fee is always cash and may leave it out.
//
// A deposit, withdrawal, fee or income has an amount greater than zero, in any currency of Currencies, and no
// quantity, price or fees; an income may name an instrument. A buy and a sell name an instrument and have a quantity
// above zero, a price of zero or more and fees of zero or more (nil for none). Their currency is the instrument's: an
// amount sent must be in it, and is kept as sent; left out, it is quantity × price + fees for a buy and quantity ×
// price − fees for a sell, rounded half away from zero to the currency's minor unit, and must not be negative.
type TransactionCreate struct {
	Type         string           `json:"type"`
	AccountID    string           `json:"accountId"`
	PortfolioID  *string          `json:"portfolioId"`
	Date         string           `json:"date"`
	InstrumentID *string          `json:"instrumentId"`
	Quantity     *decimal.Decimal `json:"quantity"`
	Price        *decimal.Decimal `json:"price"`
	Fees         *decimal.Decimal `json:"fees"`
	Amount       *Money           `json:"amount"`
	Settlement   *string          `json:"settlement"`
}

// TransactionUpdate is the body of PATCH /transactions/{id}. A field that is null or left out stays as it is, except
// PortfolioID, InstrumentID, Quantity, Price and Fees: left out they stay, null removes them. The transaction it
// leaves must be valid as a whole, by the rules of TransactionCreate; a settlement left out is the one it had. A buy's
// or sell's amount left out stays as it was, unless the edit sends its instrument, quantity, price or fees: then it is
// computed again.
//
// An edit of a row of a transfer changes the pair: its date, amount, currency, instrument, quantity and price are
// the other row's too. Its account and portfolio are its own, and must still differ from the other row's in one of the
// two. An exchange, a transfer of cash whose two rows were in different currencies, is the exception: each row keeps
// its own amount, currency, account and portfolio, the other row following only the date, the rows may share a place,
// and the edited currency may not become the other row's. A transfer whose rows shared a currency keeps them shared,
// so an edit never turns it into an exchange. Its type cannot change, and no other row can become a transfer row. A
// transfer of cash cannot gain an instrument, nor a transfer of units lose one; a transfer of units takes no amount,
// which is computed again from its quantity and price. A transfer of units of a kind valued by its plugin is the
// exception: its amount stays unless the edit sends one, and must be sent when the edit makes it one of such a kind
// from one of another.
type TransactionUpdate struct {
	Type         *string                   `json:"type"`
	AccountID    *string                   `json:"accountId"`
	PortfolioID  Optional[string]          `json:"portfolioId"`
	Date         *string                   `json:"date"`
	InstrumentID Optional[string]          `json:"instrumentId"`
	Quantity     Optional[decimal.Decimal] `json:"quantity"`
	Price        Optional[decimal.Decimal] `json:"price"`
	Fees         Optional[decimal.Decimal] `json:"fees"`
	Amount       *Money                    `json:"amount"`
	Settlement   *string                   `json:"settlement"`
}

// Cash is the cash of one account in one currency, a sum over the ledger: an item of GET /cash. It is rounded to the
// currency's minor unit. GET /cash with portfolioId=none gives the cash outside every portfolio: the rows with no
// portfolio, of the query's other scope filters.
type Cash struct {
	AccountID uuid.UUID `json:"accountId"`
	Amount    Money     `json:"amount"`
}

// Holdings is the answer of GET /holdings: the holdings of the query's scope that hold units on AsOf, the user's today,
// by name. Currency is the scope's reporting currency: the account's on an account, the portfolio's on a portfolio,
// the user's home currency otherwise, or the one the query asked for. Incomplete names each pair of currencies, once,
// that some holding lacked a rate for.
type Holdings struct {
	AsOf       string        `json:"asOf"`
	Currency   string        `json:"currency"`
	Items      []Holding     `json:"items"`
	Incomplete []MissingRate `json:"incomplete"`
}

// HoldingDetail is the answer of GET /holdings/{instrumentId}: one holding of the query's scope on AsOf, in the
// reporting currency Currency as for Holdings, with its open lots, oldest first.
type HoldingDetail struct {
	AsOf     string  `json:"asOf"`
	Currency string  `json:"currency"`
	Holding  Holding `json:"holding"`
	Lots     []Lot   `json:"lots"`
}

// Holding is an instrument as held within a scope: the sum of its positions there. Instrument is as the caller sees
// it, with their own name. Price is the unit price it is valued at, in the instrument's currency, from the latest
// quote on or before the date (PriceSource "quote") or, with none, the latest trade's (PriceSource "trade"), of
// PriceDate; all three are nil when it has neither. An instrument
// of a kind its plugin values has no unit price: PriceSource is "plugin" when the plugin valued it, and nil, as the
// other two, when it did not. Stale says that
// the price is more than five days older than the date. Native holds the figures in the instrument's currency,
// Reporting in the reporting currency: values at the date's rate, cost, proceeds and income at their own dates'. Each
// is nil when a rate it needs is missing, and Incomplete names those pairs.
type Holding struct {
	Instrument  Instrument      `json:"instrument"`
	Quantity    decimal.Decimal `json:"quantity"`
	Price       *Money          `json:"price"`
	PriceDate   *string         `json:"priceDate"`
	PriceSource *string         `json:"priceSource"`
	Stale       bool            `json:"stale"`
	Native      *HoldingFigures `json:"native"`
	Reporting   *HoldingFigures `json:"reporting"`
	Incomplete  []MissingRate   `json:"incomplete"`
}

// HoldingFigures are a holding's money figures in one currency, each rounded to its minor unit, half away from zero,
// except AvgPrice, a price, to 8 decimals. Value is quantity × price; Cost what the units still held cost, first in,
// first out; AvgPrice cost ÷ quantity, nil with no units; Gain value − cost; RealisedGain the proceeds of its sales
// less the cost of the lots they closed; Income the income rows that name its instrument. Value and Gain are null when
// the holding has no value (no price, or none from its kind's plugin): unknown, not 0.
type HoldingFigures struct {
	Value        *Money `json:"value"`
	Cost         Money  `json:"cost"`
	AvgPrice     *Money `json:"avgPrice"`
	Gain         *Money `json:"gain"`
	RealisedGain Money  `json:"realisedGain"`
	Income       Money  `json:"income"`
}

// Lot is the units one buy or transfer in opened that are still held, in the account AccountID under the portfolio
// PortfolioID (nil for none): opened on Opened (YYYY-MM-DD), kept when a transfer moved them, at the unit price Price,
// and costing Cost, fees included, both in the instrument's currency.
type Lot struct {
	AccountID   uuid.UUID       `json:"accountId"`
	PortfolioID *uuid.UUID      `json:"portfolioId"`
	Opened      string          `json:"opened"`
	Quantity    decimal.Decimal `json:"quantity"`
	Price       Money           `json:"price"`
	Cost        Money           `json:"cost"`
}

// MissingRate is a pair of currencies with no rate within ten days before Date, so that a figure needing it was not
// computed.
type MissingRate struct {
	From string `json:"from"`
	To   string `json:"to"`
	Date string `json:"date"`
}

// Plugin is a plugin found in the plugin folder or the plugin cache, as the logged-in user sees it: an item of
// GET /plugins, and the answer of enabling or disabling it. ID is the name of its folder. Name, Version and Description
// are its manifest's, and nil when it is invalid. Installation says that it serves the whole installation and so is
// enabled once, by a user, for everyone; any other plugin is enabled by each user for themselves.
// PerUserSettings says its manifest declares settings each user sets for themselves, on the Plugins page.
//
// Status is "invalid" (Error says what is wrong with its manifest), "disabled" (not enabled by this user, or for an
// installation plugin by a user; nothing of it runs for them), or, once enabled: "running", its process runs on
// this server; "starting", this server has not started it yet; "restarting", its process exited and starts again
// soon; "failed", it could not start, and Error says why; "unconfirmed", its manifest asks for more than its
// enabling confirmed, and Added says what, so it does not run for this user until they (or, for an installation
// plugin, a user) enable it again; "needs_setup", a setting its manifest requires is unset, and a user sets it
// (PluginSettings): it runs, or starts, and is called as before, and decides itself what it can do without.
//
// Asks is what its manifest asks for, nil when it is invalid.
//
// Revision names its folder as this item shows it: its manifest and binaries. Enabling or confirming it may send
// Revision back, so that it is refused if the folder changed since.
//
// Source says where it was found: the plugin folder, the plugin cache, or both. One found in both is invalid, and
// runs neither.
//
// SDKVersion is the version of the SDK the running plugin reported at its start-up health check: nil when it does not
// run here, or reported none.
type Plugin struct {
	ID              string       `json:"id"`
	Name            *string      `json:"name"`
	Version         *string      `json:"version"`
	SDKVersion      *string      `json:"sdkVersion"`
	Description     *string      `json:"description"`
	Installation    bool         `json:"installation"`
	PerUserSettings bool         `json:"perUserSettings"`
	Status          string       `json:"status"`
	Error           *string      `json:"error"`
	Asks            *PluginAsks  `json:"asks"`
	Added           *PluginAsks  `json:"added"`
	Revision        string       `json:"revision"`
	Source          PluginSource `json:"source"`
}

// PluginSource is where a plugin was found: the plugin folder, the plugin cache, or both. Kind is "folder", "cache",
// "both" or "github"; Repo and Tag name the github.com release a cache plugin was installed from, as owner/name and
// the release's tag, and are null for every other kind. LatestTag and LatestVersion name the newest release the daily
// check found newer than the installed one, and are null when it found none or has not checked; CheckError says why it
// could not check, and TokenSet whether the install saved a token. They are null and false for every other kind.
type PluginSource struct {
	Kind          string  `json:"kind"`
	Repo          *string `json:"repo"`
	Tag           *string `json:"tag"`
	LatestTag     *string `json:"latestTag"`
	LatestVersion *string `json:"latestVersion"`
	CheckError    *string `json:"checkError"`
	TokenSet      bool    `json:"tokenSet"`
}

// PluginAsks is what a plugin's manifest asks for, by name, which enabling it confirms: its jobs,
// providers, settings, market-data providers, storage collections, instrument kinds and backup destinations, each in
// order, and whether it asks for the server's own network.
type PluginAsks struct {
	Jobs                []string `json:"jobs"`
	Providers           []string `json:"providers"`
	Settings            []string `json:"settings"`
	MarketDataProviders []string `json:"marketDataProviders"`
	Collections         []string `json:"collections"`
	InstrumentKinds     []string `json:"instrumentKinds"`
	BackupDestinations  []string `json:"backupDestinations"`
	PrivateNetwork      bool     `json:"privateNetwork"`
}

// PluginEnable is the body of POST /plugins/{id}/enable. Acknowledged must be true: the user has read the trust
// notice. Without it, the answer is confirmation_required with the notice. Revision, when sent, is the plugin item's
// revision that the user was shown; if the folder has changed since, the answer is conflict and nothing is enabled
// or confirmed.
type PluginEnable struct {
	Acknowledged *bool   `json:"acknowledged"`
	Revision     *string `json:"revision"`
}

// PluginRepoRequest is the body of POST /plugin-installs/releases: Repo, a github.com repository as owner/name or its
// address, and Token, which reads a private repository, empty for a public one.
type PluginRepoRequest struct {
	Repo  string `json:"repo"`
	Token string `json:"token"`
}

// PluginDirectory is the body of GET /plugin-directory: the plugins the server finds on GitHub.
type PluginDirectory struct {
	Items []PluginListing `json:"items"`
}

// PluginListing is one plugin in the plugin directory: the GitHub repository as owner/name, the plugin's ID from its
// manifest (empty when the manifest could not be read), its Name and Description, and its Group: one of prices, backups,
// accounts or other.
type PluginListing struct {
	Repo        string `json:"repo"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Group       string `json:"group"`
}

// PluginReleases is the answer of POST /plugin-installs/releases: the repository as Repo, normalized, and every
// release it has, prereleases included, newest first.
type PluginReleases struct {
	Repo     string          `json:"repo"`
	Releases []PluginRelease `json:"releases"`
}

// PluginRelease is one release of a repository: its Tag, the Version that tag names, its Name (GitHub's, or the tag
// when it has none) and whether it is a Prerelease.
type PluginRelease struct {
	Tag        string `json:"tag"`
	Version    string `json:"version"`
	Name       string `json:"name"`
	Prerelease bool   `json:"prerelease"`
}

// PluginPreviewRequest is the body of POST /plugin-installs/preview: Repo and Tag name the release, and Token reads
// a private repository.
type PluginPreviewRequest struct {
	Repo  string `json:"repo"`
	Tag   string `json:"tag"`
	Token string `json:"token"`
}

// PluginPreview is the answer of POST /plugin-installs/preview: Repo and Tag name the release; Version, ID, Name and
// Description are its archive's manifest's; SHA256 is the hex SHA-256 of the archive's file, which an install sends
// back; Installation and Asks are what enabling the plugin would confirm; Added is what an update asks for beyond the
// installed version and is null for a first install; Notes is the release's text.
type PluginPreview struct {
	Repo         string      `json:"repo"`
	Tag          string      `json:"tag"`
	Version      string      `json:"version"`
	SHA256       string      `json:"sha256"`
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Description  string      `json:"description"`
	Installation bool        `json:"installation"`
	Asks         PluginAsks  `json:"asks"`
	Added        *PluginAsks `json:"added"`
	Notes        string      `json:"notes"`
}

// PluginInstallRequest is the body of POST /plugin-installs: the previewed release's Repo, Tag and Token, and its
// SHA256. It takes no password: a plugin runs as Grodt's own user, so the password only stopped someone holding a
// session (decided by the owner 2027-01-01).
type PluginInstallRequest struct {
	Repo   string `json:"repo"`
	Tag    string `json:"tag"`
	Token  string `json:"token"`
	SHA256 string `json:"sha256"`
}

// PluginInstall is the answer of POST /plugin-installs: the installed plugin's ID, the release's Repo, Tag and Version,
// and whether the install saved a Token. No answer holds the token itself.
type PluginInstall struct {
	ID       string `json:"id"`
	Repo     string `json:"repo"`
	Tag      string `json:"tag"`
	Version  string `json:"version"`
	TokenSet bool   `json:"tokenSet"`
}

// PluginUpdateRequest is the body of POST /plugin-installs/{id}/preview: Tag names the release to look at.
type PluginUpdateRequest struct {
	Tag string `json:"tag"`
}

// PluginUpdateInstallRequest is the body of POST /plugin-installs/{id}/update: the previewed release's Tag and SHA256.
// An update needs no password (2026-12-13): it only moves an install the user already trusted forward.
type PluginUpdateInstallRequest struct {
	Tag    string `json:"tag"`
	SHA256 string `json:"sha256"`
}

// PluginTokenRequest is the body of PUT /plugin-installs/{id}/token: Token, which an empty one removes, and the
// user's own Password, which confirms the change.
type PluginTokenRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// PluginData is the answer of GET /plugin-installs/{id}/data for a user: how many rows removing the install with
// "Also delete its data" would delete. Documents are those with an owner, Owners how many distinct owners have any,
// and SharedDocuments those without an owner; Settings and Enablings are the plugin's rows of plugin_settings and
// plugin_enablements, of every owner.
type PluginData struct {
	Documents       int `json:"documents"`
	Owners          int `json:"owners"`
	SharedDocuments int `json:"sharedDocuments"`
	Settings        int `json:"settings"`
	Enablings       int `json:"enablings"`
}

// PluginRemoveRequest is the body of DELETE /plugin-installs/{id}: the user's own Password, which confirms the
// removal, DeleteData to delete the plugin's own data too, and ConfirmID, which must be the plugin's id when
// DeleteData is set. Neither the ledger nor anything else of the plugin's kinds is ever deleted.
type PluginRemoveRequest struct {
	Password   string `json:"password"`
	DeleteData bool   `json:"deleteData"`
	ConfirmID  string `json:"confirmId"`
}

// PluginSettings is the answer of GET and PUT /plugins/{id}/settings, for a user: the plugin's settings and the
// request limits of its providers, each in the order of its key.
type PluginSettings struct {
	Settings  []PluginSetting  `json:"settings"`
	Providers []PluginProvider `json:"providers"`
}

// PluginSetting is a setting the plugin's manifest declares, with its Label, and whether it is Secret and Required.
// Set says whether it has a value; Value is that value, and null when unset or Secret: a secret is never sent back.
type PluginSetting struct {
	Key      string  `json:"key"`
	Label    string  `json:"label"`
	Secret   bool    `json:"secret"`
	Required bool    `json:"required"`
	Set      bool    `json:"set"`
	Value    *string `json:"value"`
}

// PluginProvider is an outside provider the plugin's manifest declares, with the request limits the manifest gives
// it (Default) and those a user set instead (Override), null when none. For each window the core counts by
// Override's number when set and otherwise by Default's; null in Default is no limit.
type PluginProvider struct {
	Name     string          `json:"name"`
	Default  ProviderLimits  `json:"default"`
	Override *ProviderLimits `json:"override"`
}

// ProviderLimits are how many requests a provider allows per minute and per (UTC) day. Null is no limit in a
// manifest's, and the manifest's number in a user's override.
type ProviderLimits struct {
	PerMinute *int `json:"perMinute"`
	PerDay    *int `json:"perDay"`
}

// PluginSettingsUpdate is the body of PUT /plugins/{id}/settings. Settings sets each key it names to its value, the
// empty string unsetting it; Limits sets the Override of each provider it names, null (or both numbers null)
// removing it, so each window counts by the manifest's number again. Keys and
// providers left out are kept, so a secret need not be sent again.
type PluginSettingsUpdate struct {
	Settings map[string]string          `json:"settings"`
	Limits   map[string]*ProviderLimits `json:"limits"`
}

// Job is a job the caller may see, with the caller's runs of it: an item of GET /jobs. A user sees the system jobs
// and every user their own owner jobs. ID is the job's key for the core's
// own jobs, such as "housekeeping", and "<plugin>.<key>" for a plugin's; PluginID is null for the core's. Schedule is
// a five-field cron expression in TimeZone, an IANA name, or null for a job that runs only when started. Active is
// the run not yet finished and Last the newest finished one; each is null when there is none. NextRunAt is when the
// active run is called next, or else the job's next scheduled time; null for neither.
type Job struct {
	ID        string     `json:"id"`
	PluginID  *string    `json:"pluginId"`
	Scope     string     `json:"scope"`
	Schedule  *string    `json:"schedule"`
	TimeZone  string     `json:"timeZone"`
	NextRunAt *time.Time `json:"nextRunAt"`
	Active    *JobRun    `json:"active"`
	Last      *JobRun    `json:"last"`
}

// JobRun is a run of a job: an item of GET /jobs/{id}/runs, newest first, and the answer of POST /jobs/{id}/run.
// State is queued, running, waiting (the job was not ready: Reason says why, and RunAt until when), succeeded or
// failed. Slot is the scheduled time the run belongs to, null for one started by hand. RunAt is when it is called
// next. Attempt counts its failed calls and Calls all of them. Error is the newest failure's, kept while the run is
// retried, and the reason a failed run failed.
type JobRun struct {
	ID         uuid.UUID  `json:"id"`
	Slot       *time.Time `json:"slot"`
	State      string     `json:"state"`
	RunAt      time.Time  `json:"runAt"`
	Attempt    int        `json:"attempt"`
	Calls      int        `json:"calls"`
	Summary    *string    `json:"summary"`
	Reason     *string    `json:"reason"`
	Error      *string    `json:"error"`
	CreatedAt  time.Time  `json:"createdAt"`
	StartedAt  *time.Time `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
}

// DataStatus is the answer of GET /data-status: how fresh the stored market data is. FXDate is the latest date
// (YYYY-MM-DD) with a stored exchange rate, null before the first. Of the equities the caller's ledger names or the
// caller added, QuoteDate is the oldest of their last quote dates, null while none has a quote, and NeedsSymbol how
// many no market-data provider can map, until a user sets a provider code; both are kept for older clients, and
// Quotes has the same per kind. Stale says that the latest rate, or the last quote of an instrument the caller holds,
// is more than five days older than the caller's today (false while they have no time zone). FailedJobs counts the
// jobs the caller sees whose newest run failed.
type DataStatus struct {
	FXDate      *string      `json:"fxDate"`
	QuoteDate   *string      `json:"quoteDate"`
	NeedsSymbol int          `json:"needsSymbol"`
	Quotes      []KindQuotes `json:"quotes"`
	Stale       bool         `json:"stale"`
	FailedJobs  int          `json:"failedJobs"`
}

// KindQuotes is how fresh the quotes of one instrument kind are, among the instruments of that kind the caller's
// ledger names or the caller added: OldestDate is the oldest last quote date of those the caller holds (a positive
// quantity), null while none has a quote, and NeedsSymbol those no market-data provider can map, by symbol.
type KindQuotes struct {
	Kind        string       `json:"kind"`
	OldestDate  *string      `json:"oldestDate"`
	NeedsSymbol []Instrument `json:"needsSymbol"`
}

// Signed is a figure with a sign as a screen shows it: Text, formatted in the user's locale, and Direction, which
// colours it: up, down, or flat when it rounds to zero.
type Signed struct {
	Text      string `json:"text"`
	Direction string `json:"direction"`
}

// WealthScreen is the answer of GET /screens/wealth: everything the Wealth tab shows, computed today and formatted
// in the user's locale. Hero is the total of everything, in the home currency. Portfolios (each in its own
// currency, in the user's order) and Brokerages (in the home currency, by name) are its rows. Incomplete names what
// the screen's figures leave out, null when nothing; each figure it touches is Partial. Stale and FailedJobs are those
// of GET /data-status, for the screen's quiet line. Chart is the total over the range the query asks for (range=, or
// from= and to=; all by default), the hero's sparkline.
type WealthScreen struct {
	Hero       Hero        `json:"hero"`
	Portfolios []ScreenRow `json:"portfolios"`
	Brokerages []ScreenRow `json:"brokerages"`
	Incomplete *string     `json:"incomplete"`
	Stale      bool        `json:"stale"`
	FailedJobs int         `json:"failedJobs"`
	// NoProvider is true while no market-data provider is enabled, so equities cannot be searched.
	NoProvider bool  `json:"noProvider"`
	Chart      Chart `json:"chart"`
}

// HomeScreen is the answer of GET /screens/home: the long-term habit screen. Total, Chart, Growth and Years count only
// long-term money (a long-term portfolio's, and what is in no portfolio); Month is this month's plan.
type HomeScreen struct {
	Total      Hero          `json:"total"`
	Incomplete *string       `json:"incomplete"`
	Stale      bool          `json:"stale"`
	FailedJobs int           `json:"failedJobs"`
	NoProvider bool          `json:"noProvider"`
	Chart      Chart         `json:"chart"`
	Growth     []GrowthPoint `json:"growth"`
	Years      []GrowthYear  `json:"years"`
	Month      PlanMonth     `json:"month"`
}

// GrowthPoint is the long-term total on a day of the chart: its value, what was paid in less what was withdrawn up to
// that day (Invested), and the value less that (Growth).
type GrowthPoint struct {
	Date     string `json:"date"`
	Value    Amount `json:"value"`
	Invested Amount `json:"invested"`
	Growth   Amount `json:"growth"`
}

// GrowthYear is one year of the long-term total: Invested is what was paid in less withdrawn during the year, Growth
// the change of profit during it.
type GrowthYear struct {
	Year     string `json:"year"`
	Invested Amount `json:"invested"`
	Growth   Amount `json:"growth"`
}

// PlanMonth is this month's plan: the month's Name, whether there is a plan (HasPlan), and its Lines, open ones first.
type PlanMonth struct {
	Name    string      `json:"name"`
	HasPlan bool        `json:"hasPlan"`
	Lines   []MonthLine `json:"lines"`
}

// MonthLine is one line of this month's plan: its id, its portfolio (PortfolioID, and its name Portfolio and Icon from
// it, all null for a line with no portfolio), its Target amount as text, its Period as stored, whether it is Done, and
// SoFar the slots of the period with a buy this month (figures.LineMonth.SoFar).
type MonthLine struct {
	ID          uuid.UUID  `json:"id"`
	PortfolioID *uuid.UUID `json:"portfolioId"`
	Portfolio   *string    `json:"portfolio"`
	Icon        *string    `json:"icon"`
	Target      string     `json:"target"`
	Period      string     `json:"period"`
	Done        bool       `json:"done"`
	SoFar       int        `json:"soFar"`
}

// HoldingListScreen is the answer of GET /screens/holdings: every holding of the query's scope with units, today,
// formatted in the user's locale. ScopeName is the name of the scope's account, portfolio or brokerage,
// null for all the user's holdings. Holdings are the rows the Account screen gives for the same holdings, in the
// order the book returns them; Incomplete names what their figures leave out, null when nothing. ByValue and ByGain
// order the rows' ids by value and by gain, highest first, and AssetClasses gives each class held its ids in the rows'
// order; a holding left out of ByValue or ByGain has no value, or none in the screen's currency, and the screen lists
// it last whichever the order.
type HoldingListScreen struct {
	Holdings     []HoldingRow         `json:"holdings"`
	ScopeName    *string              `json:"scopeName"`
	Incomplete   *string              `json:"incomplete"`
	ByValue      []uuid.UUID          `json:"byValue"`
	ByGain       []uuid.UUID          `json:"byGain"`
	AssetClasses []AssetClassHoldings `json:"assetClasses"`
}

// AssetClassHoldings are the ids of the holdings that count in one asset class, in the rows' order.
type AssetClassHoldings struct {
	Class string      `json:"class"`
	IDs   []uuid.UUID `json:"ids"`
}

// Hero is the figures of a scope today above its chart: its value, and whether its figures are partial (a
// holding with no value is left out of Value and counted at its cost in the chart's change); the rest of its
// figures are the chart's on "All".
type Hero struct {
	Value   string `json:"value"`
	Partial bool   `json:"partial"`
}

// ScreenRow is a row of a screen's list: a portfolio, a brokerage or a holding (ID being its instrument's), with its
// name, a second line (Detail), its value and its return ("–", and "–" and flat, for a holding with no value, or in no
// currency the screen has a rate for). Icon is a portfolio's icon, null otherwise.
type ScreenRow struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Icon    *string   `json:"icon"`
	Detail  string    `json:"detail"`
	Value   string    `json:"value"`
	Return  Signed    `json:"return"`
	Partial bool      `json:"partial"`
}

// AccountScreen is the answer of GET /screens/account/{id}: everything the Account screen shows, today, formatted in
// the user's locale. Account is the account as GET /accounts/{id} answers it: the starting values of its
// edit sheet and of the transaction form. Brokerage is its brokerage, and Brokerages every one of the user's, by name,
// those its edit sheet can move it to. Cash is its cash per currency; Holdings what it holds, in its currency;
// Transactions its latest five. Incomplete names what the holdings' figures leave out, null when nothing. Hero is its
// figures today and Chart them over the range the query asks for, as on Home, both in its currency. Panels are the
// Account panels of the plugins the user enabled whose manifests name one, by the plugins' names.
type AccountScreen struct {
	Account      Account          `json:"account"`
	Brokerage    Choice           `json:"brokerage"`
	Brokerages   []Choice         `json:"brokerages"`
	Cash         []CashRow        `json:"cash"`
	Holdings     []HoldingRow     `json:"holdings"`
	Transactions []TransactionRow `json:"transactions"`
	Incomplete   *string          `json:"incomplete"`
	Hero         Hero             `json:"hero"`
	Chart        Chart            `json:"chart"`
	Panels       []Panel          `json:"panels"`
}

// PortfolioScreen is the answer of GET /screens/portfolio/{id}, as AccountScreen is of an account. Portfolio is as GET
// /portfolios/{id} answers it: the starting values of its edit sheet, and its counts for the delete sheet; Others are
// the user's other portfolios, in their order, which the delete sheet can move its transactions to. Its cash rows are
// named by account and brokerage; its holdings and its Allocation, today, are in its currency. Hero and Chart are as on
// the Account screen, in its currency.
type PortfolioScreen struct {
	Portfolio    Portfolio        `json:"portfolio"`
	Others       []Choice         `json:"others"`
	Allocation   Allocation       `json:"allocation"`
	Cash         []CashRow        `json:"cash"`
	Holdings     []HoldingRow     `json:"holdings"`
	Transactions []TransactionRow `json:"transactions"`
	Incomplete   *string          `json:"incomplete"`
	Hero         Hero             `json:"hero"`
	Chart        Chart            `json:"chart"`
}

// BrokerageScreen is the answer of GET /screens/brokerage/{id}. Brokerage is as GET /brokerages/{id} answers it, the
// starting value of its edit sheet; Accounts are its accounts by name, each with its currency's code as Detail. Hero
// and Chart are as on the Account screen, in the home currency, as Home's brokerage rows are; Incomplete names what
// they leave out, null when nothing.
type BrokerageScreen struct {
	Brokerage    Brokerage        `json:"brokerage"`
	Accounts     []TextRow        `json:"accounts"`
	Cash         []CashRow        `json:"cash"`
	Transactions []TransactionRow `json:"transactions"`
	Hero         Hero             `json:"hero"`
	Chart        Chart            `json:"chart"`
	Incomplete   *string          `json:"incomplete"`
}

// HoldingScreen is the answer of GET /screens/holding/{instrumentId}?{scope}: one holding in the scope of the query
// (accountId, portfolioId or brokerageId, or everything), in the scope's currency as for GET /holdings. Instrument is
// as the caller sees it, the starting values of the Instrument sheet; Listing is its symbol, exchange and currency.
// Figures are null when a rate both currencies need is missing. Price and PriceDate are null with neither a quote nor a
// trade; LastTrade says the price is the latest trade's, Stale that it is more than five days old. Lots are the open
// lots, oldest first; Transactions the latest five of the instrument in the scope. Splits are the instrument's splits
// the owner held the day before, newest first; Fraction is a fraction a reverse split left in an account that the
// owner has not kept, null when there is none. Incomplete names what the holdings' figures leave out, null when
// nothing. Chart is its price over the range the query asks for, from its quotes, starting at the first; null when it
// has none. For a kind its plugin values, which has no price, it is instead the holding's value over the range, whose
// change is its profit, as a place's chart has them. Panel is the Holding panel of the instrument's kind,
// null when it has none.
type HoldingScreen struct {
	Instrument   Instrument            `json:"instrument"`
	Listing      string                `json:"listing"`
	Figures      *HoldingScreenFigures `json:"figures"`
	Price        *string               `json:"price"`
	PriceDate    *string               `json:"priceDate"`
	LastTrade    bool                  `json:"lastTrade"`
	Stale        bool                  `json:"stale"`
	Lots         []LotRow              `json:"lots"`
	Transactions []TransactionRow      `json:"transactions"`
	Splits       []SplitRow            `json:"splits"`
	Fraction     *SplitFraction        `json:"fraction"`
	Incomplete   *string               `json:"incomplete"`
	Chart        *Chart                `json:"chart"`
	Panel        *Panel                `json:"panel"`
}

// SplitRow is a stock split of a holding on its screen: its id, Date formatted and Day YYYY-MM-DD, NewUnits and
// OldUnits and Ratio ("10:1"), Reported what a provider reported ("1253:1000", null when a user added it), and
// Status. Check is what waits for the user, null when nothing does: "asking", "adjusted", "added" or "conflict".
// Effect is how a counting split changed the quantity ("15 → 150"), null otherwise. Trades are the rows the user
// adjusted or added for it, empty when there are none.
type SplitRow struct {
	ID       uuid.UUID    `json:"id"`
	Date     string       `json:"date"`
	Day      string       `json:"day"`
	NewUnits int64        `json:"newUnits"`
	OldUnits int64        `json:"oldUnits"`
	Ratio    string       `json:"ratio"`
	Reported *string      `json:"reported"`
	Status   string       `json:"status"`
	Check    *string      `json:"check"`
	Effect   *string      `json:"effect"`
	Trades   []SplitTrade `json:"trades"`
}

// SplitTrade is a transaction a split wants adjusted or that records it: its id, Date formatted, and From and To the
// quantity and price before and after the fix ("100 at $120.89", "10 at $1,208.90"), To empty for a row that records
// the split itself.
type SplitTrade struct {
	ID   uuid.UUID `json:"id"`
	Date string    `json:"date"`
	From string    `json:"from"`
	To   string    `json:"to"`
}

// SplitFraction is a fraction a reverse split left in one of the owner's accounts, waiting to be kept or sold: the
// split's id and Day and Date, the account's id and name, its largest portfolio (nil for none), Quantity as a plain
// decimal and Text formatted.
type SplitFraction struct {
	SplitID     uuid.UUID  `json:"splitId"`
	AccountID   uuid.UUID  `json:"accountId"`
	PortfolioID *uuid.UUID `json:"portfolioId"`
	Account     string     `json:"account"`
	Day         string     `json:"day"`
	Date        string     `json:"date"`
	Quantity    string     `json:"quantity"`
	Text        string     `json:"text"`
}

// Panel is a plugin's view drawn inside a core screen: the plugin's id and name, which its
// frame shows, and the view, which the client calls with POST /plugins/{pluginId}/views/{view} and the screen's
// parameters. A Holding panel, on the Holding screen of the kinds the plugin owns, is called with instrumentId and the
// screen's scope; an Account panel, on the Account screen, with accountId. Only while the plugin is enabled for the
// user and its manifest names the view as that panel.
type Panel struct {
	PluginID string `json:"pluginId"`
	Plugin   string `json:"plugin"`
	View     string `json:"view"`
}

// PluginUI is what GET /ui answers: what the plugins the user enabled add to the web app's places: Add transaction's
// entries and the navigation's, each by the plugins' names, each plugin's by entry name.
type PluginUI struct {
	TransactionEntries []TransactionEntry `json:"transactionEntries"`
	Navigation         []NavigationEntry  `json:"navigation"`
}

// NavigationEntry is a plugin's tab in the web app's navigation, after Home and before Settings: the plugin's id and
// name, which its frame shows, the entry's name in the manifest, its label, which the tab and the heading of its
// screen show, and the view the screen draws, which the client calls with POST /plugins/{pluginId}/views/{view} and no
// parameters. The screen's address is /plugins/{pluginId}/{entry}.
type NavigationEntry struct {
	PluginID string `json:"pluginId"`
	Plugin   string `json:"plugin"`
	Entry    string `json:"entry"`
	Label    string `json:"label"`
	View     string `json:"view"`
}

// TransactionEntry is a plugin's entry in Add transaction: the plugin's id and name, which its frame shows, the
// entry's name in the manifest, its label, and the view that starts its flow, which the client calls with POST
// /plugins/{pluginId}/views/{view} and the parameters accountId, and portfolioId when it has one.
type TransactionEntry struct {
	PluginID string `json:"pluginId"`
	Plugin   string `json:"plugin"`
	Entry    string `json:"entry"`
	Label    string `json:"label"`
	View     string `json:"view"`
}

// HoldingScreenFigures are a holding's figures on its screen, in the scope's currency, or the instrument's when a rate
// is missing. Value, Cost, AvgPrice and Income also give the instrument's own currency, after " · ", when it differs.
// AvgPrice is "–" with no units; Value is "–", and Gain "–" and flat, when the holding has no value (no price, or none
// from its kind's plugin), as they are unknown. Prices are at display precision, not the 8 decimals stored.
type HoldingScreenFigures struct {
	Value        string `json:"value"`
	Quantity     string `json:"quantity"`
	Cost         string `json:"cost"`
	AvgPrice     string `json:"avgPrice"`
	Gain         Signed `json:"gain"`
	RealisedGain Signed `json:"realisedGain"`
	Income       string `json:"income"`
}

// Choice is one of the user's things a form offers to choose, or a screen links to: its id and name.
type Choice struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// TextRow is a row of a screen's list with no figures: its id (the link's target), name and second line.
type TextRow struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Detail string    `json:"detail"`
}

// CashRow is the cash of one account in one currency on a screen: the account's id and Name (with its brokerage's on a
// portfolio), the currency's code, which the client names, and the amount, formatted.
type CashRow struct {
	AccountID uuid.UUID `json:"accountId"`
	Name      string    `json:"name"`
	Currency  string    `json:"currency"`
	Value     string    `json:"value"`
}

// HoldingRow is a holding with units in a screen's list: ID is its instrument's, Detail its quantity and symbol, and
// Value and Gain are in the screen's currency, or the instrument's when a rate is missing ("–", and "–" and flat, with
// neither, or when the holding has no value: no price, or none from its kind's plugin). Stale marks a price more than
// five days old; Partial a figure that leaves something out; CheckSplit that one of the instrument's splits waits for
// the user.
type HoldingRow struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Detail     string    `json:"detail"`
	Value      string    `json:"value"`
	Gain       Signed    `json:"gain"`
	Stale      bool      `json:"stale"`
	Partial    bool      `json:"partial"`
	CheckSplit bool      `json:"checkSplit"`
}

// TransactionRow is a transaction in a screen's list: its id, its type, which the client names and draws, Detail (its
// date, its instrument's symbol, the other side of a transfer, its exchange's two amounts, "Paid out" for what was
// paid out of the account) and its Amount with the sign of its direction, or, for a transfer of units, its quantity
// and symbol. Exchange is the two amounts of an exchange, "{out amount} → {in amount}", nil for any other row.
type TransactionRow struct {
	ID       uuid.UUID `json:"id"`
	Type     string    `json:"type"`
	Detail   string    `json:"detail"`
	Amount   string    `json:"amount"`
	Exchange *string   `json:"exchange"`
}

// LotRow is an open lot on the Holding screen: the day it opened, its place (account and portfolio), its quantity,
// unit price and cost, in the instrument's currency.
type LotRow struct {
	Opened   string `json:"opened"`
	Place    string `json:"place"`
	Quantity string `json:"quantity"`
	Price    string `json:"price"`
	Cost     string `json:"cost"`
}

// Allocation is the mix of a portfolio's value, by instrument and by asset class, each a list of slices for a donut.
// By instrument, the largest come first with the cash among them, and the instruments below 3 % of the value or past
// the 7 largest fold into one "other" slice, last; by class the slices are stocks, bonds, cash and other, in that
// order. A slice of no value is left out; so is a holding valued in none of the portfolio's currency (no price, or no
// rate), which makes Partial true and is named by the screen's Incomplete line.
type Allocation struct {
	Instruments []AllocationSlice `json:"instruments"`
	Classes     []AllocationSlice `json:"classes"`
	Partial     bool              `json:"partial"`
}

// AllocationSlice is a part of a value. Key is "instrument" (ID and Name then name it, as the user sees it), "cash",
// "other", "stocks" or "bonds", which the client names. Value and Share are formatted; Ratio is the share as a decimal
// to 4 places, only to draw it.
type AllocationSlice struct {
	Key   string          `json:"key"`
	ID    *uuid.UUID      `json:"id"`
	Name  *string         `json:"name"`
	Value string          `json:"value"`
	Share string          `json:"share"`
	Ratio decimal.Decimal `json:"ratio"`
}

// List is one page of a list. NextCursor is nil on the last page.
// Items must not be nil when sent: encoding/json sends a nil slice as null.
type List[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

// ErrorResponse is the body of every error.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail describes an error. Code is stable and for programs; Message is for people. Fields is set for input
// errors, keyed by the request field's path, and nil otherwise. Shortfall is set for insufficient_cash and
// insufficient_quantity, and nil otherwise.
type ErrorDetail struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields"`
	PluginID  *string           `json:"pluginId"`
	Shortfall *Shortfall        `json:"shortfall"`
}

// Shortfall says where a refused write would leave cash or units below zero: in the account AccountID, in the
// portfolio PortfolioID (nil for none), at the end of Date (YYYY-MM-DD). For cash, Amount is how much cash would be
// short, and InstrumentID and Quantity are nil; for units, InstrumentID names the instrument, Quantity is how many
// units would be short, and Amount is nil.
type Shortfall struct {
	AccountID    uuid.UUID        `json:"accountId"`
	PortfolioID  *uuid.UUID       `json:"portfolioId"`
	Date         string           `json:"date"`
	Amount       *Money           `json:"amount"`
	InstrumentID *uuid.UUID       `json:"instrumentId"`
	Quantity     *decimal.Decimal `json:"quantity"`
}

// TransactionsScreen is the answer of GET /screens/transactions: a page of the transactions the query's filters pick
// (those of GET /transactions, and period, "year" or "12m", up to the user's today), newest first, in one group per
// month, formatted in the user's locale. A month may go on in the next page, whose first group then has
// the same title. NextCursor is the cursor of the next page, nil on the last.
type TransactionsScreen struct {
	Months     []TransactionMonth `json:"months"`
	NextCursor *string            `json:"nextCursor"`
}

// TransactionMonth is the transactions of one month, headed by Title ("November 2026").
type TransactionMonth struct {
	Title string           `json:"title"`
	Rows  []TransactionRow `json:"rows"`
}

// TransactionScreen is the answer of GET /screens/transaction/{id}: one transaction as its screen shows it, formatted
// in the user's locale. Amount is as TransactionRow's Amount; Units says that it is a transfer of units, whose amount
// is a quantity. Account names the account and its brokerage; Portfolio is nil for none; Counterpart names the other
// row of a transfer by its account, brokerage and portfolio; Instrument names the instrument by symbol and name.
// Quantity (not for a transfer of units, whose amount says it), Price and Fees are nil when it has none. Settlement
// is as stored: the client says it for an income, a buy and a sell. Form holds the starting values of its forms.
// Worth is the amount of a transfer of units of an instrument valued by its plugin, what the units moved are worth,
// such as "€410.20"; nil for any other. Exchange is as TransactionRow's Exchange.
type TransactionScreen struct {
	Type        string          `json:"type"`
	Amount      string          `json:"amount"`
	Units       bool            `json:"units"`
	Worth       *string         `json:"worth"`
	Exchange    *string         `json:"exchange"`
	Date        string          `json:"date"`
	Account     Choice          `json:"account"`
	Portfolio   *Choice         `json:"portfolio"`
	Counterpart *Choice         `json:"counterpart"`
	Instrument  *Choice         `json:"instrument"`
	Quantity    *string         `json:"quantity"`
	Price       *string         `json:"price"`
	Fees        *string         `json:"fees"`
	Settlement  string          `json:"settlement"`
	Form        TransactionForm `json:"form"`
}

// TransactionForm is what the Transaction screen's forms start from, exact: the transaction, for its edit form, and
// its instrument as the user sees it (nil for none), for the instrument sheet.
type TransactionForm struct {
	Transaction Transaction `json:"transaction"`
	Instrument  *Instrument `json:"instrument"`
}

// JobsScreen is the answer of GET /screens/jobs, the Data and jobs screen, formatted in the user's locale: Data is
// the lines that say how fresh the stored market data is (that of GET /data-status), and Jobs the jobs of GET /jobs.
// Busy says that a run is due or running, so that the client asks again soon.
type JobsScreen struct {
	Data []ScreenLine `json:"data"`
	Jobs []JobRow     `json:"jobs"`
	Busy bool         `json:"busy"`
}

// ScreenLine is a line of text a screen shows; Error marks one that asks for something to be done.
type ScreenLine struct {
	Text  string `json:"text"`
	Error bool   `json:"error"`
}

// JobRow is a job as its row shows it: ID; Scope, system or owner; State, which the client names as a badge: its
// active run's (queued, running or waiting, or retrying for a queued run that failed before), else its last run's
// (succeeded or failed), else never; Note, its schedule, next run and last result; and Error, why its active run
// waits or what it is retried after, else its last run's error, nil for none.
type JobRow struct {
	ID    string  `json:"id"`
	Scope string  `json:"scope"`
	State string  `json:"state"`
	Note  string  `json:"note"`
	Error *string `json:"error"`
}

// BackupsScreen is the answer of GET /screens/backups and PUT /backup/settings, the Backups screen of a user,
// formatted in their locale and time zone (UTC while they have none): Settings, the values its form starts from;
// Schedule, the schedule as text; Busy, while a run is due or running, so that the client asks again soon; Last, the
// newest run of the backup job that made or tried a file, nil when it never did; Next, the next scheduled backup, nil
// when automatic backups are off; Kinds, the backups summed by kind; Backups, every Grodt backup any listed location
// holds, merged by name; Locations, the local folder first, then each plugin's, as locations;
// AddableDestinations, the destinations a user can add a location of.
type BackupsScreen struct {
	Settings            BackupSettings      `json:"settings"`
	Schedule            string              `json:"schedule"`
	Busy                bool                `json:"busy"`
	Last                *BackupLast         `json:"last"`
	Next                *string             `json:"next"`
	Kinds               []BackupKindSummary `json:"kinds"`
	Backups             []BackupItem        `json:"backups"`
	Locations           []BackupLocation    `json:"locations"`
	AddableDestinations []BackupAddable     `json:"addableDestinations"`
}

// BackupLast is the newest run of the backup job that made or tried a backup: Time, when it ran, relative; Stored, how
// many locations took its file; Failed, each location that did not.
type BackupLast struct {
	Time   string          `json:"time"`
	Stored int             `json:"stored"`
	Failed []BackupFailure `json:"failed"`
}

// BackupFailure is a location that did not take a run's file: Location, its id; Name, its name; Text, why.
type BackupFailure struct {
	Location string `json:"location"`
	Name     string `json:"name"`
	Text     string `json:"text"`
}

// BackupKindSummary is one kind of backup as the Backups screen sums it: Kind, "automatic" or "manual"; Count, how
// many there are; Size, their sizes added up; Newest, the newest's time, relative.
type BackupKindSummary struct {
	Kind   string `json:"kind"`
	Count  int    `json:"count"`
	Size   string `json:"size"`
	Newest string `json:"newest"`
}

// BackupItem is a backup as the Backups screen lists it, merged by name across the locations that hold it: Name; Kind,
// "automatic" or "manual"; Version, the version a backup made before an update was made before, nil otherwise; Time,
// when it was made, relative; Size; Sealed, whether it is encrypted; Locations, the ids of the locations that hold it,
// in the screen's order.
type BackupItem struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Version   *string  `json:"version"`
	Time      string   `json:"time"`
	Size      string   `json:"size"`
	Sealed    bool     `json:"sealed"`
	Locations []string `json:"locations"`
}

// BackupSettings are the backup settings as they are: Enabled, whether the backup job runs on its schedule; Frequency,
// "daily" or "weekly"; Weekday, 1 (Monday) to 7, for weekly only; Time, HH:MM; TimeZone, an IANA name, the first
// user's (else UTC) until a user saves the settings; PassphraseSet, whether backups are encrypted;
// RestoredUnencrypted, whether a restore brought back a backup with no passphrase, until one is confirmed;
// PassphraseConfirmedAt, when the confirmed passphrase was confirmed, as a date, nil without one or for one confirmed
// before Grodt recorded it.
type BackupSettings struct {
	Enabled               bool    `json:"enabled"`
	Frequency             string  `json:"frequency"`
	Weekday               *int    `json:"weekday"`
	Time                  string  `json:"time"`
	TimeZone              string  `json:"timeZone"`
	PassphraseSet         bool    `json:"passphraseSet"`
	RestoredUnencrypted   bool    `json:"restoredUnencrypted"`
	PassphraseConfirmedAt *string `json:"passphraseConfirmedAt"`
}

// BackupSettingsUpdate is the body of PUT /backup/settings: the settings of BackupSettings but the passphrase, and
// Locations, by location id, each one's on or off and keep count; a location left out stays as it was.
type BackupSettingsUpdate struct {
	Enabled   bool                               `json:"enabled"`
	Frequency string                             `json:"frequency"`
	Weekday   *int                               `json:"weekday"`
	Time      string                             `json:"time"`
	TimeZone  string                             `json:"timeZone"`
	Locations map[string]BackupDestinationUpdate `json:"locations"`
}

// BackupPassphraseGenerate is the body of POST /backup/passphrase: the user's own Password.
type BackupPassphraseGenerate struct {
	Password string `json:"password"`
}

// BackupPassphraseGenerated answers POST /backup/passphrase, the only answer that holds a passphrase: the pending
// Passphrase, 10 words, its ID, which POST /backup/passphrase/confirm names, and when it was generated.
type BackupPassphraseGenerated struct {
	ID          uuid.UUID `json:"id"`
	Passphrase  string    `json:"passphrase"`
	GeneratedAt time.Time `json:"generatedAt"`
}

// BackupPassphraseConfirm is the body of POST /backup/passphrase/confirm: the ID of the pending passphrase, as text.
type BackupPassphraseConfirm struct {
	ID string `json:"id"`
}

// BackupPassphraseConfirmed answers POST /backup/passphrase/confirm: the Backups screen, and EarlierRunBusy, true
// when a backup was already running, which keeps the previous passphrase (the next one uses the new one).
type BackupPassphraseConfirmed struct {
	Screen         BackupsScreen `json:"screen"`
	EarlierRunBusy bool          `json:"earlierRunBusy"`
}

// BackupPassphraseReveal is the body of POST /backup/passphrase/reveal: the user's password.
type BackupPassphraseReveal struct {
	Password string `json:"password"`
}

// BackupPassphraseRevealed answers POST /backup/passphrase/reveal: the confirmed passphrase, and when it was confirmed,
// nil for one confirmed before Grodt recorded it.
type BackupPassphraseRevealed struct {
	Passphrase  string     `json:"passphrase"`
	ConfirmedAt *time.Time `json:"confirmedAt"`
}

// BackupDownload is the body of POST /backup/download: a file of the local folder, and the user's password.
type BackupDownload struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

// BackupRunStart is the optional body of POST /backup/run, Back up now: the locations to store in, by ID; none means
// every location that is on.
type BackupRunStart struct {
	Locations []string `json:"locations"`
}

// BackupDestinationUpdate is a destination's part of PUT /backup/settings: whether it takes backups, and how many of
// them it keeps, 1 to 365.
type BackupDestinationUpdate struct {
	On   bool `json:"on"`
	Keep int  `json:"keep"`
}

// BackupAddable is a destination a user can add a location of: its ID, "<plugin>.<destination>"; Name;
// PluginID; and Settings, the location settings it declares, unset.
type BackupAddable struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	PluginID string          `json:"pluginId"`
	Settings []PluginSetting `json:"settings"`
}

// BackupLocationCreate is the body of POST /backup/locations: a new location of the destination it names, with its
// Name, Keep and Settings by key. Its id, and whether it is on, are the server's.
type BackupLocationCreate struct {
	Destination string            `json:"destination"`
	Name        string            `json:"name"`
	Keep        int               `json:"keep"`
	Settings    map[string]string `json:"settings"`
}

// BackupLocationChange is the body of PUT /backup/locations/{id}: the Name, On and Keep to change, nil when one stays,
// and Settings to set by key, an empty value clearing one; nil Settings leaves them as they are.
type BackupLocationChange struct {
	Name     *string           `json:"name"`
	On       *bool             `json:"on"`
	Keep     *int              `json:"keep"`
	Settings map[string]string `json:"settings"`
}

// BackupLocation is a backup location as the Backups screen shows it: ID, the location's id, "local" for
// the local folder's and a v7 uuid for one a user added; Name, its own name or its destination's; DestinationID, the
// kind of destination it is a place of, "local" or "<plugin>.<destination>", and DestinationName, that destination's
// name; PluginID, nil for the local folder; Removable, whether the user added it, which a location of a destination
// that takes one place never is; Settings, its location settings as a plugin's settings answer them, or an empty list
// without any; State, "ready", "needs_setup", "not_running", "not_writable" or "unavailable" (on, but its plugin is
// disabled or not installed, so it is listed after the others with its StateReason, for a user to turn it off, and
// it is out of the screen's backups because its files are not listed), and StateReason, why it is not ready, nil when
// it is; On and Keep, its settings; Folder, the local folder's path on the server (BACKUP_DIR), nil for every other
// location; FilesError, why its files could not be listed, which leaves it out of the screen's backups.
type BackupLocation struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	DestinationID   string          `json:"destinationId"`
	DestinationName string          `json:"destinationName"`
	PluginID        *string         `json:"pluginId"`
	Folder          *string         `json:"folder"`
	Removable       bool            `json:"removable"`
	Settings        []PluginSetting `json:"settings"`
	State           string          `json:"state"`
	StateReason     *string         `json:"stateReason"`
	On              bool            `json:"on"`
	Keep            int             `json:"keep"`
	FilesError      *string         `json:"filesError"`
}

// BackupTest is the answer of POST /backup/locations/{id}/test: OK, or the Step that failed ("put", "list", "get",
// "compare" or "delete") with the destination's Message.
type BackupTest struct {
	OK      bool    `json:"ok"`
	Step    *string `json:"step"`
	Message *string `json:"message"`
}

// Chart is a figure of a scope over a range, as a screen draws it: at most 400 points, every day of a range
// up to 400 days, otherwise 400 evenly spaced, the first and the last day included. Change is the profit at the end
// less the profit at the start, and Return the change ÷ (the value at the start + the money paid in during the range);
// for a price chart, the last price less the first, and that ÷ the first. Parts is what the change is made of, null for
// a price chart.
type Chart struct {
	Change Signed       `json:"change"`
	Return Signed       `json:"return"`
	Points []ChartPoint `json:"points"`
	Parts  *ChartParts  `json:"parts"`
}

// ChartParts is what a chart's change is made of, as the user's text: Start is the range's first day and StartValue the
// value at its end, both null when the scope had nothing then; PaidIn and Withdrawn what was paid in and withdrawn
// after it; EndValue the value on the last day. Values count holdings with no value at their cost, as profit does, so
// that EndValue − StartValue − PaidIn + Withdrawn is the change.
type ChartParts struct {
	Start      *string `json:"start"`
	StartValue *string `json:"startValue"`
	PaidIn     string  `json:"paidIn"`
	Withdrawn  string  `json:"withdrawn"`
	EndValue   string  `json:"endValue"`
}

// ChartPoint is a point of a chart: its date as text, and its value, with its exact number to draw; a price chart's
// point has the price as Value.
type ChartPoint struct {
	Date  string `json:"date"`
	Value Amount `json:"value"`
}

// Amount is a figure with its exact number, for a client to draw, rounded as shown, beside its text.
type Amount struct {
	Amount decimal.Decimal `json:"amount"`
	Text   string          `json:"text"`
}
