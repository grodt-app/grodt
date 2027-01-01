// Package ledger is the only writer of the transactions and instruments tables: it checks, creates, edits, deletes,
// filters and pages transactions, sums them into cash, guards cash and quantities, and creates and reads instruments.
// It also keeps each owner's own name and stock share for an instrument, owner data that it reads with them.
// It also deletes an account or a portfolio that has transactions, so that their rows change in the same database
// transaction, and keeps, in owner_deleted_rows, the key of each row a plugin created that the owner deleted, which
// then stays deleted. Nothing it returns is stored as a balance; cash is computed from the rows on
// every call. All arithmetic is exact (decimal.Decimal in Go, on decimals stored as text); rounding for display is the
// API's business.
package ledger

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	ledgerq "github.com/grodt-app/grodt/internal/ledger/q"
	"github.com/grodt-app/grodt/internal/splits"
)

// Ledger reads and writes one database's transactions.
type Ledger struct {
	db *db.DB
	// Now is the ledger's clock; nil means time.Now.
	Now func() time.Time
}

// New returns the ledger of db.
func New(d *db.DB) *Ledger { return &Ledger{db: d} }

// now is the ledger's clock: Now, or time.Now while it is nil.
func (l *Ledger) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

var (
	// ErrNotFound: no transaction with this id belongs to the owner, or the owner's ledger has used no instrument with
	// this id.
	ErrNotFound = errors.New("not found")
	// ErrNoSuchAccount: the account named is not one of the owner's.
	ErrNoSuchAccount = errors.New("no such account")
	// ErrNoSuchPortfolio: the portfolio named is not one of the owner's.
	ErrNoSuchPortfolio = errors.New("no such portfolio")
	// ErrNoSuchInstrument: the instrument a transaction names does not exist.
	ErrNoSuchInstrument = errors.New("no such instrument")
)

// Invalid is a request that breaks the ledger's rules: a message for each field that does, keyed by the request
// field's path.
type Invalid map[string]string

func (e Invalid) Error() string { return "the transaction is not valid" }

// Shortfall is a write a guard refuses: the cash guard when it would leave the cash of an account, a portfolio label
// or none, and a currency below zero at the end of a day (Amount is set); the quantity guard when it would leave a
// position so (InstrumentID and Quantity are set). Account and Brokerage name the account; Portfolio names the
// portfolio, nil for none; Instrument names a position's instrument as "SYMBOL (Name)", with the owner's own name
// for it if they set one. SplitEdit marks a shortfall of a split edit, whose Error asks to check the split and the
// trades before and after it rather than to record a buy. Its Error is a sentence for the user.
type Shortfall struct {
	api.Shortfall
	Account, Brokerage string
	Portfolio          *string
	Instrument         string
	SplitEdit          bool
}

func (s *Shortfall) Error() string {
	if s.Quantity == nil {
		where := "in its cash without a portfolio"
		if s.Portfolio != nil {
			where = "in portfolio " + *s.Portfolio
		}
		return fmt.Sprintf("Not enough cash: account %s at %s would be %s short %s at the end of %s. "+
			"Record a deposit by that day first.", s.Account, s.Brokerage, s.Amount, where, s.Date)
	}
	where, units := "in its position without a portfolio", "units"
	if s.Portfolio != nil {
		where = "in portfolio " + *s.Portfolio
	}
	if s.Quantity.Equal(decimal.NewFromInt(1)) {
		units = "unit"
	}
	last := "Record a buy by that day first."
	if s.SplitEdit {
		last = "Check the split, or your trades before and after it."
	}
	return fmt.Sprintf("Not enough units: account %s at %s would be %s %s of %s short %s at the end of %s. %s",
		s.Account, s.Brokerage, s.Quantity, units, s.Instrument, where, s.Date, last)
}

// Cash is the exact cash of one account in one currency.
type Cash struct {
	AccountID uuid.UUID
	Amount    api.Money
}

const (
	// columns are a row's, then its counterpart: the other row of its transfer, read when the statement starts.
	columns = `id, account_id, portfolio_id, type, date, instrument_id, quantity,
		price, fees, amount, currency, settlement, source, transfer_id,
		(SELECT json_object('id', o.id, 'accountId', o.account_id, 'portfolioId', o.portfolio_id,
			'amount', json_object('amount', o.amount, 'currency', o.currency)) FROM transactions o
			WHERE o.transfer_id = transactions.transfer_id AND o.id <> transactions.id),
		created_at, updated_at`
)

func scan(row db.CollectableRow) (api.Transaction, error) {
	var t api.Transaction
	var counterpart json.RawMessage
	err := row.Scan(&t.ID, &t.AccountID, &t.PortfolioID, &t.Type, &t.Date, &t.InstrumentID, &t.Quantity, &t.Price,
		&t.Fees, &t.Amount.Amount, &t.Amount.Currency, &t.Settlement, &t.Source, &t.TransferID, &counterpart,
		&t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	// The other row of a transfer comes as JSON text, NULL for none: the handle decodes no JSON itself.
	if counterpart != nil {
		t.Counterpart = new(api.Counterpart)
		if err = json.Unmarshal(counterpart, t.Counterpart); err != nil {
			return t, err
		}
	}
	return t, nil
}

// ids are the parsed ids of a transaction that check passed.
type ids struct {
	account               uuid.UUID
	portfolio, instrument *uuid.UUID
}

// facts is what check read of the ledger before decide decided: the instrument the transaction names, its id, its
// currency and whether its kind is valued by its plugin. Instrument is nil when the transaction
// names no instrument, or names one that is not an id or does not exist.
type facts struct {
	Instrument   *uuid.UUID
	Currency     string
	PluginValued bool
}

// check checks req, a new transaction or an edited one whole, against the ledger's rules: it reads req's instrument
// with q, then decide decides. See decide.
func check(ctx context.Context, q db.Querier, req *api.TransactionCreate, today string, transfer bool) (ids, error) {
	facts, err := readFacts(ctx, q, *req)
	if err != nil {
		return ids{}, err
	}
	return decide(req, today, transfer, facts)
}

// readFacts reads what decide needs of the instrument req names: its id, its currency and whether its kind is valued by
// its plugin. It reads nothing, and returns the zero facts, for a transaction that names no instrument or names one
// that is not an id, which decide refuses as ErrNoSuchInstrument.
func readFacts(ctx context.Context, q db.Querier, req api.TransactionCreate) (facts, error) {
	var f facts
	if req.InstrumentID == nil {
		return f, nil
	}
	id, err := uuid.Parse(*req.InstrumentID)
	if err != nil {
		return f, nil
	}
	err = q.QueryRow(ctx, "SELECT currency, "+valuedByPlugin+" FROM instruments i WHERE id = $1", id).Scan(&f.Currency, &f.PluginValued)
	if errors.Is(err, db.ErrNoRows) {
		return facts{}, nil
	} else if err != nil {
		return facts{}, err
	}
	f.Instrument = &id
	return f, nil
}

// decide checks req, a new transaction or an edited one whole, against the ledger's rules, with today (YYYY-MM-DD) the
// owner's today and facts what check read of its instrument. transfer says that req is a row of a transfer, whose type
// (transferIn or transferOut) its caller has settled; any other req must not have a transfer type. A transfer row with
// an instrument, or without an amount and with a quantity or a price, moves units, and is checked as a buy is, without
// fees; any other moves cash. A buy, a sell or a transfer of units of a kind valued by its plugin must have an amount;
// a transfer of units of any other kind must not. It sets the settlement of a type that is always
// cash, sets the amount of a buy or a sell that has none and of a transfer of units of a kind not valued by its
// plugin, and returns the ids it names. It returns Invalid, ErrNoSuchAccount, ErrNoSuchPortfolio or
// ErrNoSuchInstrument for a transaction it refuses.
func decide(req *api.TransactionCreate, today string, transfer bool, facts facts) (ids, error) {
	fields := Invalid{}
	trade := req.Type == Buy || req.Type == Sell
	units := trade || transfer && (req.InstrumentID != nil || req.Amount == nil && (req.Quantity != nil || req.Price != nil))
	a := "A " + req.Type
	if req.Type == Income {
		a = "An income"
	} else if transfer {
		a = "A transfer"
	}
	switch {
	case !transfer && !trade && req.Type != Deposit && req.Type != Withdrawal && req.Type != Fee && req.Type != Income:
		fields["type"] = "Only a deposit, a withdrawal, a fee, an income, a buy or a sell can be recorded here; " +
			"a transfer is recorded as one, with both its rows."
	case req.Settlement != nil && *req.Settlement != SettlementCash && *req.Settlement != SettlementExternal:
		fields["settlement"] = "Use cash or external."
	case req.Type == Income && req.Settlement == nil:
		fields["settlement"] = "Say whether the income was kept as cash in the account (cash) or paid out (external)."
	case trade && req.Settlement == nil:
		fields["settlement"] = "Say whether the " + req.Type + " was settled from or to the account's cash (cash) or outside it (external)."
	case !trade && req.Type != Income && req.Settlement != nil && *req.Settlement != SettlementCash:
		fields["settlement"] = a + " always settles in cash."
	case req.Settlement == nil:
		req.Settlement = new(SettlementCash)
	}
	if !api.IsDate(req.Date) {
		fields["date"] = "Use a calendar date, as YYYY-MM-DD."
	} else if req.Date > today {
		fields["date"] = "Use today or an earlier date."
	}
	if units {
		if req.InstrumentID == nil {
			fields["instrumentId"] = a + " names its instrument."
		}
		switch {
		case req.Quantity == nil:
			fields["quantity"] = a + " has a quantity."
		case !req.Quantity.IsPositive():
			fields["quantity"] = "Must be greater than zero."
		}
		switch {
		case req.Price == nil:
			fields["price"] = a + " has a unit price."
		case req.Price.IsNegative():
			fields["price"] = "Must be zero or more."
		}
		if transfer && req.Fees != nil {
			fields["fees"] = "A transfer has no fees."
		} else if req.Fees != nil && req.Fees.IsNegative() {
			fields["fees"] = "Must be zero or more."
		}
		if req.Amount != nil && req.Amount.Amount.IsNegative() {
			fields["amount.amount"] = "Must be zero or more."
		}
	} else {
		if req.InstrumentID != nil && req.Type != Income {
			fields["instrumentId"] = a + " has no instrument."
		}
		for field, value := range map[string]*decimal.Decimal{"quantity": req.Quantity, "price": req.Price, "fees": req.Fees} {
			if value != nil {
				fields[field] = a + " has no " + field + "."
			}
		}
		if req.Amount == nil || !req.Amount.Amount.IsPositive() {
			fields["amount.amount"] = "Must be greater than zero."
		} else if _, ok := api.Currencies[req.Amount.Currency]; !ok {
			fields["amount.currency"] = api.CurrencyRule
		}
	}
	var got ids
	if len(fields) > 0 {
		return got, fields
	}
	var err error
	if got.account, err = uuid.Parse(req.AccountID); err != nil {
		return got, ErrNoSuchAccount
	}
	if req.PortfolioID != nil {
		id, err := uuid.Parse(*req.PortfolioID)
		if err != nil {
			return got, ErrNoSuchPortfolio
		}
		got.portfolio = &id
	}
	if req.InstrumentID == nil {
		return got, nil
	}
	if facts.Instrument == nil {
		return got, ErrNoSuchInstrument
	}
	got.instrument = facts.Instrument
	if !units {
		return got, nil
	}
	switch {
	case req.Amount == nil && facts.PluginValued: // its price need be no unit's, as a bond's is a percentage of par
		switch {
		case transfer:
			return got, Invalid{"amount": "A holding valued by its plugin needs the amount the units moved are worth."}
		case req.Type == Buy:
			return got, Invalid{"amount": "A holding valued by its plugin needs the amount paid."}
		}
		return got, Invalid{"amount": "A holding valued by its plugin needs the amount received."}
	case transfer && req.Amount != nil && !facts.PluginValued:
		return got, Invalid{"amount.amount": unitsAmount}
	}
	if req.Amount != nil {
		if req.Amount.Currency != facts.Currency {
			return got, Invalid{"amount.currency": a + " is in its instrument's currency, " + facts.Currency + "."}
		}
		return got, nil
	}
	amount := tradeAmount(req.Type, *req.Quantity, *req.Price, req.Fees)
	if amount.IsNegative() {
		return got, Invalid{"fees": "The fees are more than the sale brings in."}
	}
	req.Amount = &api.Money{Amount: amount.Round(api.Minor(facts.Currency)), Currency: facts.Currency}
	return got, nil
}

// tradeAmount is the exact cash amount of a buy or a sell (typ) of quantity at price with fees (nil for none):
// quantity × price + fees for a buy, quantity × price − fees for a sell. The caller rounds it.
func tradeAmount(typ string, quantity, price decimal.Decimal, fees *decimal.Decimal) decimal.Decimal {
	amount := quantity.Mul(price)
	if fees == nil {
		return amount
	}
	if typ == Buy {
		return amount.Add(*fees)
	}
	return amount.Sub(*fees)
}

// foreignKey is err, or ErrNoSuchAccount, ErrNoSuchPortfolio or ErrNoSuchInstrument when err is a write naming an
// account or a portfolio that is not the owner's, or an instrument that does not exist. It finds which of the row's
// ids the write broke, read with q in the same transaction.
func foreignKey(ctx context.Context, q db.Querier, owner, accountID uuid.UUID, portfolioID, instrumentID *uuid.UUID, err error) error {
	if !db.IsForeignKeyViolation(err) {
		return err
	}
	var one int
	accountErr := q.QueryRow(ctx, "SELECT 1 FROM accounts WHERE id = $1 AND owner_id = $2", accountID, owner).Scan(&one)
	if errors.Is(accountErr, db.ErrNoRows) {
		return ErrNoSuchAccount
	} else if accountErr != nil {
		return err
	}
	if portfolioID != nil {
		portfolioErr := q.QueryRow(ctx, "SELECT 1 FROM portfolios WHERE id = $1 AND owner_id = $2", *portfolioID, owner).Scan(&one)
		if errors.Is(portfolioErr, db.ErrNoRows) {
			return ErrNoSuchPortfolio
		} else if portfolioErr != nil {
			return err
		}
	}
	if instrumentID != nil {
		if _, instrumentErr := ledgerq.New().InstrumentExists(ctx, q, *instrumentID); errors.Is(instrumentErr, db.ErrNoRows) {
			return ErrNoSuchInstrument
		} else if instrumentErr != nil {
			return err
		}
	}
	return err
}

// Create records req for owner as written by the user, with today (YYYY-MM-DD) the owner's today, and returns it.
// When idempotencyKey is not "" and owner has already created a transaction with it, Create creates nothing and
// returns that one, unchecked by the guards. It returns Invalid, ErrNoSuchAccount, ErrNoSuchPortfolio,
// ErrNoSuchInstrument or *Shortfall for a request it refuses, and then has changed nothing.
func (l *Ledger) Create(ctx context.Context, owner uuid.UUID, today, idempotencyKey string, req api.TransactionCreate) (t api.Transaction, err error) {
	err = l.Write(ctx, owner, User, func(w *Writer) error {
		t, _, err = w.Create(ctx, today, idempotencyKey, req)
		return err
	})
	return t, err
}

// User is the source of the user's own writes; any other source is the id of the plugin that wrote the row.
const User = "user"

var (
	// ErrOtherSource: a plugin's update or delete of a transaction that another source wrote.
	ErrOtherSource = errors.New("the transaction was written by another source")
	// ErrUserModified: a plugin's update or delete of a transaction of its own that the owner edited, which it leaves
	// as it is.
	ErrUserModified = errors.New("the owner edited the transaction")
	// ErrDeletedByOwner: a plugin's create under the key of a transaction of its own that the owner deleted, which
	// stays deleted (decided by the owner, 2026-11-22).
	ErrDeletedByOwner = errors.New("the owner deleted the plugin's transaction with this key")
)

// Writer writes one owner's ledger for one source, the user or a plugin, in one write transaction; SQLite runs one at
// a time: Ledger.Write makes one. Every write of the user and of a plugin goes through its Create, Transfer,
// Update and Delete, and the user's deletes of an account or a portfolio with their transactions through its
// DeleteAccount and DeletePortfolio, so all are checked by the same rules and guards in one write transaction, each
// write against the ledger as the writes before it in the transaction left it. Tx is that database transaction, in
// which a plugin's batch writes its documents too.
type Writer struct {
	l      *Ledger
	tx     *db.Tx
	owner  uuid.UUID
	source string
}

// Tx is the writer's database transaction.
func (w *Writer) Tx() *db.Tx { return w.tx }

// Write runs fn with a Writer of owner's ledger for source (User or a plugin's id), in one write transaction; SQLite
// runs one at a time. It commits when fn returns nil and rolls back otherwise, returning fn's error.
func (l *Ledger) Write(ctx context.Context, owner uuid.UUID, source string, fn func(w *Writer) error) error {
	tx, err := l.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(&Writer{l: l, tx: tx, owner: owner, source: source}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ByKey returns the writer's source's transaction of the owner that was created with key, and whether there is one.
func (w *Writer) ByKey(ctx context.Context, key string) (api.Transaction, bool, error) {
	t, err := scan(w.tx.QueryRow(ctx, "SELECT "+columns+" FROM transactions WHERE owner_id = $1 AND source = $2 AND idempotency_key = $3",
		w.owner, w.source, key))
	if errors.Is(err, db.ErrNoRows) {
		return t, false, nil
	}
	return t, err == nil, err
}

// Create records req for the owner as written by the writer's source, with today (YYYY-MM-DD) the owner's today, and
// returns it. When key is not "" and the source has already created a transaction of the owner with it, Create
// creates nothing and returns that one, unchecked by the guards, as a duplicate. For a plugin, a key under which the
// owner deleted its transaction stays used: Create creates nothing, whatever req is, and returns ErrDeletedByOwner. It
// returns Invalid, ErrNoSuchAccount, ErrNoSuchPortfolio, ErrNoSuchInstrument or *Shortfall for a request it refuses.
func (w *Writer) Create(ctx context.Context, today, key string, req api.TransactionCreate) (t api.Transaction, duplicate bool, err error) {
	if w.source != User && key != "" {
		deleted, err := ledgerq.New().DeletedRowExists(ctx, w.tx, ledgerq.DeletedRowExistsParams{OwnerID: w.owner, PluginID: w.source, Key: key})
		switch {
		case err != nil:
			return t, false, err
		case deleted != 0:
			return t, false, ErrDeletedByOwner
		}
	}
	got, err := check(ctx, w.tx, &req, today, false)
	if err != nil {
		return t, false, err
	}
	var k *string
	if key != "" {
		k = &key
	}
	t, err = scan(w.tx.QueryRow(ctx, `
		INSERT INTO transactions (id, owner_id, account_id, portfolio_id, type, date, instrument_id, quantity, price, fees,
			amount, currency, settlement, source, idempotency_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		ON CONFLICT (owner_id, source, idempotency_key) DO NOTHING
		RETURNING `+columns,
		uuid.NewV7(), w.owner, got.account, got.portfolio, req.Type, req.Date, got.instrument, req.Quantity,
		req.Price, req.Fees, req.Amount.Amount.String(), req.Amount.Currency, *req.Settlement, w.source, k))
	switch {
	case err == nil:
		return t, false, w.l.guard(ctx, w.tx, w.owner, []api.Transaction{t}, req.Date)
	case errors.Is(err, db.ErrNoRows) && k != nil: // the key is taken: answer the transaction that took it
		t, _, err = w.ByKey(ctx, key)
		return t, true, err
	}
	return t, false, foreignKey(ctx, w.tx, w.owner, got.account, got.portfolio, got.instrument, err)
}

// ErrKeyTaken: the Idempotency-Key of a transfer was used for a transaction that is not one.
var ErrKeyTaken = errors.New("the key was used for another request")

// Transfer records req, a move of cash or of units, for owner as written by the user, with today (YYYY-MM-DD) the
// owner's today: a transferOut from req.From and a transferIn to req.To, joined by a new transfer id, in one database
// transaction. Units carry no amount, but units of a kind valued by its plugin must: what they are worth.
// Each row is checked as Create checks one; the guards check both places. When idempotencyKey is not ""
// and owner has already created a transfer with it, Transfer creates nothing and returns that one, unchecked by the
// guards. It returns Invalid, ErrNoSuchAccount, ErrNoSuchPortfolio, ErrNoSuchInstrument, *Shortfall or ErrKeyTaken for
// a request it refuses, and then has changed nothing.
func (l *Ledger) Transfer(ctx context.Context, owner uuid.UUID, today, idempotencyKey string, req api.TransferCreate) (t api.Transfer, err error) {
	err = l.Write(ctx, owner, User, func(w *Writer) error {
		t, err = w.Transfer(ctx, today, idempotencyKey, req)
		return err
	})
	return t, err
}

// Transfer records req for the owner as written by the writer's source, as Ledger.Transfer does. When key is not ""
// and the source has already created a transfer of the owner with it, it creates nothing and returns that one.
func (w *Writer) Transfer(ctx context.Context, today, key string, req api.TransferCreate) (t api.Transfer, err error) {
	tx, owner := w.tx, w.owner
	// An exchange moves cash in two currencies: toAmount is what arrives, with no instrument, quantity or price.
	if req.ToAmount != nil {
		fields := Invalid{}
		for field, set := range map[string]bool{"instrumentId": req.InstrumentID != nil, "quantity": req.Quantity != nil, "price": req.Price != nil} {
			if set {
				fields[field] = exchangeCash
			}
		}
		if len(fields) > 0 {
			return t, fields
		}
	}
	// Units of a kind valued by its plugin carry their amount, what they are worth; any other carry none.
	valued := valuedOnce(ctx, tx)
	byPlugin := false
	if req.Amount != nil && req.InstrumentID != nil {
		if byPlugin, err = valuedText(valued, *req.InstrumentID); err != nil {
			return t, err
		}
	}
	if req.Amount != nil && !byPlugin {
		fields := Invalid{}
		for field, set := range map[string]bool{"instrumentId": req.InstrumentID != nil, "quantity": req.Quantity != nil, "price": req.Price != nil} {
			if set {
				fields[field] = cashOrUnits
			}
		}
		if len(fields) > 0 {
			return t, fields
		}
	}
	sides := [2]api.TransactionCreate{}
	var got [2]ids
	for i, place := range []api.Place{req.From, req.To} {
		amount := req.Amount
		if i == 1 && req.ToAmount != nil {
			amount = req.ToAmount
		}
		sides[i] = api.TransactionCreate{Type: TransferOut, AccountID: place.AccountID, PortfolioID: place.PortfolioID,
			Date: req.Date, InstrumentID: req.InstrumentID, Quantity: req.Quantity, Price: req.Price, Amount: amount,
			Settlement: req.Settlement}
		if i == 1 {
			sides[i].Type = TransferIn
		}
		if got[i], err = check(ctx, tx, &sides[i], today, true); err != nil {
			if i == 1 && req.ToAmount != nil {
				if fields, ok := err.(Invalid); ok {
					renamed := Invalid{}
					for key, text := range fields {
						switch key {
						case "amount.amount":
							renamed["toAmount.amount"] = text
						case "amount.currency":
							renamed["toAmount.currency"] = text
						default:
							renamed[key] = text
						}
					}
					return t, renamed
				}
			}
			return t, err
		}
	}
	if req.ToAmount != nil && sides[0].Amount.Currency == sides[1].Amount.Currency {
		return t, Invalid{"toAmount.currency": sameCurrencies}
	}
	if req.ToAmount == nil && got[0].account == got[1].account && sameID(got[0].portfolio, got[1].portfolio) {
		return t, Invalid{"to": sameSides}
	}
	var k *string
	if key != "" {
		k = &key
	}
	transferID := uuid.NewV7()
	collect := func(sql string, args ...any) ([]api.Transaction, error) {
		rows, _ := tx.Query(ctx, sql, args...)
		return db.CollectRows(rows, func(row db.CollectableRow) (api.Transaction, error) { return scan(row) })
	}
	for i, side := range sides {
		// The key goes on the transferOut, which stands for the transfer.
		var rowKey *string
		if i == 0 {
			rowKey = k
		}
		n, err := ledgerq.New().InsertTransferRow(ctx, tx, ledgerq.InsertTransferRowParams{
			ID: uuid.NewV7(), OwnerID: owner, AccountID: got[i].account, PortfolioID: got[i].portfolio,
			Type: side.Type, Date: side.Date, InstrumentID: got[i].instrument,
			Quantity: decimalPtr(side.Quantity), Price: decimalPtr(side.Price),
			Amount: db.Decimal{Decimal: side.Amount.Amount}, Currency: side.Amount.Currency, Settlement: *side.Settlement,
			TransferID: &transferID, Source: w.source, IdempotencyKey: rowKey,
		})
		if err != nil {
			return t, foreignKey(ctx, tx, owner, got[i].account, got[i].portfolio, got[i].instrument, err)
		}
		if n == 0 { // the key is taken: answer the transfer that took it
			pair, err := collect("SELECT "+columns+` FROM transactions WHERE owner_id = $1 AND transfer_id =
				(SELECT transfer_id FROM transactions WHERE owner_id = $1 AND source = $2 AND idempotency_key = $3)`,
				owner, w.source, key)
			if err == nil && len(pair) != 2 {
				err = ErrKeyTaken
			}
			if err != nil {
				return t, err
			}
			return pairOf(pair), nil
		}
	}
	pair, err := collect("SELECT "+columns+" FROM transactions WHERE owner_id = $1 AND transfer_id = $2", owner, transferID)
	if err != nil {
		return t, err
	}
	if err := w.l.guard(ctx, tx, owner, pair, req.Date); err != nil {
		return t, err
	}
	return pairOf(pair), nil
}

const (
	// cashOrUnits refuses a transfer that carries both cash and units, of a kind not valued by its plugin.
	cashOrUnits = "A transfer moves either cash (an amount) or units (an instrument, a quantity and a price), not both."
	// unitsAmount refuses an amount sent for a transfer of units of a kind not valued by its plugin.
	unitsAmount = "A transfer of units has no amount to send: it is its quantity × its price."
	// exchangeCash refuses an exchange with an instrument, a quantity or a price.
	exchangeCash = "An exchange moves cash: it has no instrument, quantity or price."
	// sameCurrencies refuses an exchange whose two amounts are in the same currency.
	sameCurrencies = "An exchange needs two different currencies."
)

// pairOf is the two rows of a transfer, in either order, as a Transfer.
func pairOf(rows []api.Transaction) api.Transfer {
	if rows[0].Type == TransferIn {
		return api.Transfer{Out: rows[1], In: rows[0]}
	}
	return api.Transfer{Out: rows[0], In: rows[1]}
}

// decimalPtr is d as the database package's decimal, or nil for none.
func decimalPtr(d *decimal.Decimal) *db.Decimal {
	if d == nil {
		return nil
	}
	return &db.Decimal{Decimal: *d}
}

// Update changes owner's transaction id as req says, as an edit by the user, with today (YYYY-MM-DD) the owner's today,
// and returns it, as Writer.Update does. It has changed nothing when it returns an error.
func (l *Ledger) Update(ctx context.Context, owner, id uuid.UUID, today string, req api.TransactionUpdate) (t api.Transaction, err error) {
	err = l.Write(ctx, owner, User, func(w *Writer) error {
		t, err = w.Update(ctx, id, today, req)
		return err
	})
	return t, err
}

// Update changes the owner's transaction id as req says, as an edit by the writer's source, with today (YYYY-MM-DD)
// the owner's today, and returns it. The transaction it leaves is checked whole, as Create checks a new one, and the
// guards check both the groups it was in and the ones it is in, from the earlier of its old and new dates. A buy's or
// sell's amount stays, unless req sends none and changes its type, instrument, quantity, price or fees: then it is
// computed again, but for a buy or a sale of a kind valued by its plugin that was one before the edit too, whose amount
// stays (review C1); one that was not, such as an equity's buy or an income, needs the amount sent. An edit
// of a row of a transfer changes the other row's date, instrument, quantity, price and amount to match; a
// transfer of cash stays one of cash and a transfer of units one of units, whose amount is always computed again, but
// for an instrument of a kind valued by its plugin, whose amount stays unless req sends one. The
// user's edit of a row a plugin wrote marks it user-modified; a plugin may change only a row it wrote that the owner
// has not edited (own). It returns ErrNotFound, ErrOtherSource, ErrUserModified, Invalid, ErrNoSuchAccount,
// ErrNoSuchPortfolio, ErrNoSuchInstrument or *Shortfall for an edit it refuses.
func (w *Writer) Update(ctx context.Context, id uuid.UUID, today string, req api.TransactionUpdate) (t api.Transaction, err error) {
	tx, owner := w.tx, w.owner
	// Each instrument's kind is read at most once: an edit can ask for the same instrument more than once.
	valued := valuedOnce(ctx, tx)
	old, err := w.own(ctx, id)
	if err != nil {
		return t, err
	}
	edited := api.TransactionCreate{Type: old.Type, AccountID: old.AccountID.String(), Date: old.Date,
		Quantity: old.Quantity, Price: old.Price, Fees: old.Fees, Amount: &old.Amount, Settlement: &old.Settlement}
	if old.PortfolioID != nil {
		edited.PortfolioID = new(old.PortfolioID.String())
	}
	if old.InstrumentID != nil {
		edited.InstrumentID = new(old.InstrumentID.String())
	}
	if req.Type != nil {
		edited.Type = *req.Type
	}
	if req.AccountID != nil {
		edited.AccountID = *req.AccountID
	}
	if req.PortfolioID.Set {
		edited.PortfolioID = req.PortfolioID.Value
	}
	if req.Date != nil {
		edited.Date = *req.Date
	}
	if req.InstrumentID.Set {
		edited.InstrumentID = req.InstrumentID.Value
	}
	if req.Quantity.Set {
		edited.Quantity = req.Quantity.Value
	}
	if req.Price.Set {
		edited.Price = req.Price.Value
	}
	if req.Fees.Set {
		edited.Fees = req.Fees.Value
	}
	if req.Amount != nil {
		edited.Amount = req.Amount
	} else if (edited.Type == Buy || edited.Type == Sell) &&
		(req.Type != nil || req.InstrumentID.Set || req.Quantity.Set || req.Price.Set || req.Fees.Set) {
		// The amount of a plugin-valued kind is the cash paid, which quantity × price does not give (review C1): kept,
		// but only when the row already was a buy or a sale of such a kind, whose amount is that cash. Any other amount,
		// an equity's or an income's, is not: check computes it again, or refuses a plugin-valued kind's.
		keep, err := tradeOfValued(old.Type, old.InstrumentID, valued)
		if err == nil && keep {
			keep = false // and is still one, as edited is a buy or a sale
			if edited.InstrumentID != nil {
				keep, err = valuedText(valued, *edited.InstrumentID)
			}
		}
		if err != nil {
			return t, err
		}
		if !keep {
			edited.Amount = nil
		}
	}
	if req.Settlement != nil {
		edited.Settlement = req.Settlement
	}
	if old.TransferID != nil && edited.Type != old.Type {
		return t, Invalid{"type": "A transfer's rows keep their types."}
	}
	if old.TransferID != nil && (old.InstrumentID == nil) != (edited.InstrumentID == nil) {
		return t, Invalid{"instrumentId": "A transfer of cash stays one of cash, and a transfer of units one of units: " +
			"delete it and record a new one."}
	}
	if old.TransferID != nil && old.InstrumentID != nil {
		// A transfer of units has no amount of its own, computed again from its quantity and price, unless its kind is
		// valued by its plugin: then its amount is what the units are worth, kept unless the edit sends one, and needed
		// when it becomes one of such a kind.
		byPlugin, err := valuedText(valued, *edited.InstrumentID)
		if err != nil {
			return t, err
		}
		was := byPlugin
		if byPlugin && req.InstrumentID.Set {
			if was, err = valued(old.InstrumentID); err != nil {
				return t, err
			}
		}
		switch {
		case !byPlugin && req.Amount != nil:
			return t, Invalid{"amount.amount": unitsAmount}
		case !byPlugin, !was && req.Amount == nil:
			edited.Amount = nil
		}
	}
	got, err := check(ctx, tx, &edited, today, old.TransferID != nil)
	if err != nil {
		return t, err
	}
	var other api.Transaction
	exchange := false
	if old.Counterpart != nil {
		other, err = scan(tx.QueryRow(ctx, "SELECT "+columns+" FROM transactions WHERE id = $1 AND owner_id = $2",
			old.Counterpart.ID, owner))
		if err != nil {
			return t, err
		}
		exchange = old.InstrumentID == nil && other.Amount.Currency != old.Amount.Currency
		if exchange {
			if edited.Amount.Currency == other.Amount.Currency {
				return t, Invalid{"amount.currency": sameCurrencies}
			}
		} else if got.account == other.AccountID && sameID(got.portfolio, other.PortfolioID) {
			return t, Invalid{"accountId": sameSides}
		}
	}
	t, err = w.updateRow(ctx, id, got, edited)
	if err != nil {
		return api.Transaction{}, foreignKey(ctx, tx, owner, got.account, got.portfolio, got.instrument, err)
	}
	rows := []api.Transaction{old, t}
	if old.Counterpart != nil {
		var edit api.Transaction
		if exchange {
			// An exchange's rows keep their own amounts and currencies: the counterpart follows only the date.
			edit, err = w.updateExchangeRow(ctx, other.ID, edited)
		} else {
			// The pair shares its date, instrument, quantity, price, amount and currency.
			edit, err = w.updateTransferRow(ctx, other.ID, edited, got.instrument)
		}
		if err != nil {
			return api.Transaction{}, err
		}
		rows = append(rows, other, edit)
	}
	if err := w.l.guard(ctx, tx, owner, rows, min(old.Date, edited.Date)); err != nil {
		return api.Transaction{}, err
	}
	return t, nil
}

// updateRow writes owner's row id with the fields of edited and got, marking a plugin's row user-modified for the
// user's write and stamping updated_at, and returns the row as it is now.
func (w *Writer) updateRow(ctx context.Context, id uuid.UUID, got ids, edited api.TransactionCreate) (api.Transaction, error) {
	return scan(w.tx.QueryRow(ctx, `
		UPDATE transactions SET account_id = $3, portfolio_id = $4, type = $5, date = $6, instrument_id = $7,
			quantity = $8, price = $9, fees = $10, amount = $11, currency = $12, settlement = $13,
			user_modified = user_modified OR $14 = $15 AND source <> $15, updated_at = $16
		WHERE id = $1 AND owner_id = $2
		RETURNING `+columns,
		id, w.owner, got.account, got.portfolio, edited.Type, edited.Date, got.instrument, edited.Quantity,
		edited.Price, edited.Fees, edited.Amount.Amount.String(), edited.Amount.Currency,
		*edited.Settlement, w.source, User, w.l.now()))
}

// updateTransferRow writes owner's other row id of a transfer with the shared fields of edited, as Update changes the
// other row, marking a plugin's row user-modified for the user's write and stamping updated_at.
func (w *Writer) updateTransferRow(ctx context.Context, id uuid.UUID, edited api.TransactionCreate, instrument *uuid.UUID) (api.Transaction, error) {
	return scan(w.tx.QueryRow(ctx, `
		UPDATE transactions SET date = $3, instrument_id = $4, quantity = $5, price = $6, amount = $7, currency = $8,
			user_modified = user_modified OR $9 = $10 AND source <> $10, updated_at = $11
		WHERE id = $1 AND owner_id = $2
		RETURNING `+columns,
		id, w.owner, edited.Date, instrument, edited.Quantity, edited.Price,
		edited.Amount.Amount.String(), edited.Amount.Currency, w.source, User, w.l.now()))
}

// updateExchangeRow writes owner's other row id of an exchange with the date of edited, and nothing else, as Update
// changes the other row, marking a plugin's row user-modified for the user's write and stamping updated_at.
func (w *Writer) updateExchangeRow(ctx context.Context, id uuid.UUID, edited api.TransactionCreate) (api.Transaction, error) {
	return scan(w.tx.QueryRow(ctx, `
		UPDATE transactions SET date = $3,
			user_modified = user_modified OR $4 = $5 AND source <> $5, updated_at = $6
		WHERE id = $1 AND owner_id = $2
		RETURNING `+columns,
		id, w.owner, edited.Date, w.source, User, w.l.now()))
}

// tradeOfValued says whether a row of type typ naming instrument (nil for none) is a buy or a sale of a kind valued by
// its plugin, read through valued.
func tradeOfValued(typ string, instrument *uuid.UUID, valued func(id *uuid.UUID) (bool, error)) (bool, error) {
	if typ != Buy && typ != Sell || instrument == nil {
		return false, nil
	}
	return valued(instrument)
}

// valuedOnce is a memo of pluginValued for one write: it reads whether an instrument id is of a kind valued by its
// plugin the first time it sees the id, and answers that read for every later call with it.
func valuedOnce(ctx context.Context, q db.Querier) func(id *uuid.UUID) (bool, error) {
	seen := map[uuid.UUID]bool{}
	return func(id *uuid.UUID) (bool, error) {
		if valued, ok := seen[*id]; ok {
			return valued, nil
		}
		valued, err := pluginValued(ctx, q, id.String())
		if err != nil {
			return false, err
		}
		seen[*id] = valued
		return valued, nil
	}
}

// valuedText is the memo's answer for an instrument id as written: false for text that names no instrument, as
// pluginValued says.
func valuedText(valued func(id *uuid.UUID) (bool, error), id string) (bool, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return false, nil
	}
	return valued(&parsed)
}

// own returns the owner's transaction id for the writer's source to change: any of the owner's for the user, and for a
// plugin only one it wrote that the owner has not edited. It returns ErrNotFound, ErrOtherSource or ErrUserModified
// for one the source may not change.
func (w *Writer) own(ctx context.Context, id uuid.UUID) (api.Transaction, error) {
	old, err := w.Get(ctx, id)
	switch {
	case err != nil:
		return old.Transaction, err
	case w.source != User && old.Source != w.source:
		return old.Transaction, ErrOtherSource
	case w.source != User && old.UserModified:
		return old.Transaction, ErrUserModified
	}
	return old.Transaction, nil
}

// Get returns the owner's transaction id, with its key and whether the owner edited it, or ErrNotFound.
func (w *Writer) Get(ctx context.Context, id uuid.UUID) (Own, error) {
	var o Own
	var err error
	o.Transaction, err = scan(plusOne{w.tx.QueryRow(ctx, "SELECT "+columns+", idempotency_key, user_modified FROM transactions WHERE id = $1 AND owner_id = $2",
		id, w.owner), []any{&o.Key, &o.UserModified}})
	if errors.Is(err, db.ErrNoRows) {
		return o, ErrNotFound
	}
	return o, err
}

// sameSides refuses a transfer between a place and itself.
const sameSides = "A transfer moves cash or units to another account, another portfolio or both."

// sameID says whether a and b are both nil or the same id.
func sameID(a, b *uuid.UUID) bool { return a == b || a != nil && b != nil && *a == *b }

// Delete deletes owner's transaction id as the user, as Writer.Delete does. It has deleted nothing when it returns an
// error.
func (l *Ledger) Delete(ctx context.Context, owner, id uuid.UUID) error {
	return l.Write(ctx, owner, User, func(w *Writer) error { return w.Delete(ctx, id) })
}

// Delete deletes the owner's transaction id as the writer's source, and the other row of its transfer when it is part
// of one. The guards check the groups they were in from its date. A plugin may delete only a row it wrote that the
// owner has not edited (own). The user's delete of a row a plugin created keeps its key in owner_deleted_rows
// (rememberDeleted). It returns ErrNotFound, ErrOtherSource, ErrUserModified or *Shortfall for a delete it refuses.
func (w *Writer) Delete(ctx context.Context, id uuid.UUID) error {
	if _, err := w.own(ctx, id); err != nil {
		return err
	}
	rows, err := w.deleteRows(ctx, id)
	if err != nil {
		return err
	}
	return w.l.guard(ctx, w.tx, w.owner, rows, rows[0].Date)
}

// deleteRows deletes owner's transaction id and, when it is part of a transfer, the other row, remembering the keys of
// the plugin rows the user deletes, and returns the rows as they were.
func (w *Writer) deleteRows(ctx context.Context, id uuid.UUID) ([]api.Transaction, error) {
	tx, owner := w.tx, w.owner
	if err := w.rememberDeleted(ctx, "id = $3", id); err != nil {
		return nil, err
	}
	old, err := scan(tx.QueryRow(ctx, "DELETE FROM transactions WHERE id = $1 AND owner_id = $2 RETURNING "+columns, id, owner))
	if err != nil {
		return nil, err
	}
	rows := []api.Transaction{old}
	if old.Counterpart != nil {
		if err := w.rememberDeleted(ctx, "id = $3", old.Counterpart.ID); err != nil {
			return nil, err
		}
		other, err := scan(tx.QueryRow(ctx, "DELETE FROM transactions WHERE id = $1 AND owner_id = $2 RETURNING "+columns,
			old.Counterpart.ID, owner))
		if err != nil {
			return nil, err
		}
		rows = append(rows, other)
	}
	return rows, nil
}

// rememberDeleted records, for the user's writer, that the owner is deleting their rows that where picks, just before
// the delete in the writer's transaction: the key of each row a plugin created goes into owner_deleted_rows, so that
// the plugin's create under it writes nothing from then on, and the row stays deleted (decided by the owner,
// 2026-11-22). where is a condition on transactions whose parameters, args, are $3 onwards. A plugin's own delete is
// not recorded, so its key stays free.
func (w *Writer) rememberDeleted(ctx context.Context, where string, args ...any) error {
	if w.source != User {
		return nil
	}
	_, err := w.tx.Exec(ctx, `
		INSERT INTO owner_deleted_rows (owner_id, plugin_id, key)
		SELECT owner_id, source, idempotency_key FROM transactions
		WHERE owner_id = $1 AND source <> $2 AND idempotency_key IS NOT NULL AND `+where+`
		ON CONFLICT DO NOTHING`, append([]any{w.owner, User}, args...)...)
	return err
}

// DeleteAccount deletes owner's account id with every transaction in it, in one write transaction; SQLite runs one at
// a time. The other row of a transfer with a row in it stays where it is, with its transfer id, and from then on counts
// as cash or units that came from or went outside, and is edited and deleted alone. The guards need no check: the
// account's groups go whole, and every other group keeps all its rows. It returns ErrNotFound when owner has no such
// account, and then has deleted nothing.
func (l *Ledger) DeleteAccount(ctx context.Context, owner, id uuid.UUID) error {
	return l.Write(ctx, owner, User, func(w *Writer) error { return w.DeleteAccount(ctx, id) })
}

// ErrUserOnly: a plugin's delete of an account or a portfolio, which only the user deletes.
var ErrUserOnly = errors.New("only the user deletes an account or a portfolio")

// DeleteAccount deletes the owner's account id with every transaction in it, as Ledger.DeleteAccount does. Only the
// user's writer may: it returns ErrUserOnly for a plugin's.
func (w *Writer) DeleteAccount(ctx context.Context, id uuid.UUID) error {
	if w.source != User {
		return ErrUserOnly
	}
	if err := w.rememberDeleted(ctx, "account_id = $3", id); err != nil {
		return err
	}
	if err := ledgerq.New().DeleteTransactionsOfAccount(ctx, w.tx, ledgerq.DeleteTransactionsOfAccountParams{OwnerID: w.owner, AccountID: id}); err != nil {
		return err
	}
	n, err := ledgerq.New().DeleteAccount(ctx, w.tx, ledgerq.DeleteAccountParams{OwnerID: w.owner, ID: id})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeletePortfolio deletes owner's portfolio id, in one write transaction; SQLite runs one at a time. Unless move, it
// deletes the portfolio's transactions as DeleteAccount deletes an account's. With move, it labels them with to,
// nil for no portfolio, and first removes the transfers between the portfolio and to inside one account, both rows,
// which would move nothing; the guards then check the groups the rows joined, though two groups never below zero
// sum to one never below zero. It returns ErrNotFound when owner has no such portfolio and Invalid on moveTo when
// to is not another of owner's portfolios, and then has changed nothing.
func (l *Ledger) DeletePortfolio(ctx context.Context, owner, id uuid.UUID, move bool, to *uuid.UUID) error {
	return l.Write(ctx, owner, User, func(w *Writer) error { return w.DeletePortfolio(ctx, id, move, to) })
}

// DeletePortfolio deletes the owner's portfolio id, as Ledger.DeletePortfolio does. Only the user's writer may: it
// returns ErrUserOnly for a plugin's.
func (w *Writer) DeletePortfolio(ctx context.Context, id uuid.UUID, move bool, to *uuid.UUID) error {
	tx, owner := w.tx, w.owner
	if w.source != User {
		return ErrUserOnly
	}
	if !move {
		if err := w.rememberDeleted(ctx, "portfolio_id = $3", id); err != nil {
			return err
		}
		if err := ledgerq.New().DeleteTransactionsOfPortfolio(ctx, tx, ledgerq.DeleteTransactionsOfPortfolioParams{OwnerID: owner, PortfolioID: &id}); err != nil {
			return err
		}
		n, err := ledgerq.New().DeletePortfolio(ctx, tx, ledgerq.DeletePortfolioParams{OwnerID: owner, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return nil
	}
	if to != nil {
		// One write transaction at a time: no other write can delete it before this commits.
		err := tx.QueryRow(ctx, "SELECT id FROM portfolios WHERE id = $1 AND owner_id = $2 AND id <> $3",
			to, owner, id).Scan(new(uuid.UUID))
		if errors.Is(err, db.ErrNoRows) {
			return Invalid{"moveTo": "Choose another of your portfolios."}
		} else if err != nil {
			return err
		}
	}
	if err := ledgerq.New().DeleteTransfersBetweenPortfolios(ctx, tx, ledgerq.DeleteTransfersBetweenPortfoliosParams{
		OwnerID: owner, PortfolioID: &id, To: to,
	}); err != nil {
		return err
	}
	rows, _ := tx.Query(ctx, `
		UPDATE transactions SET portfolio_id = $3, user_modified = user_modified OR source <> $4, updated_at = $5
		WHERE owner_id = $1 AND portfolio_id = $2 RETURNING `+columns, owner, id, to, User, w.l.now())
	moved, err := db.CollectRows(rows, func(row db.CollectableRow) (api.Transaction, error) { return scan(row) })
	if err != nil {
		return err
	}
	n, err := ledgerq.New().DeletePortfolio(ctx, tx, ledgerq.DeletePortfolioParams{OwnerID: owner, ID: id})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	if len(moved) == 0 {
		return nil
	}
	from := moved[0].Date
	for _, t := range moved {
		from = min(from, t.Date)
	}
	return w.l.guard(ctx, tx, owner, moved, from)
}

// group is one group a guard sums over: an account, a portfolio label (nil for none) and Key, a currency for the cash
// guard and an instrument's id for the quantity guard (a position). shortest passes the groups to its query as JSON,
// each with the keys a, p and k.
type group struct {
	AccountID   uuid.UUID  `json:"a"`
	PortfolioID *uuid.UUID `json:"p"`
	Key         string     `json:"k"`
}

// place is one guard's group: an account, a portfolio label (the zero UUID for none, as figures.Key has it) and the
// key.
type place struct {
	account, portfolio uuid.UUID
	key                string
}

// placeOf is g as the guard's one comparable place.
func placeOf(g group) place {
	p := place{account: g.AccountID, key: g.Key}
	if g.PortfolioID != nil {
		p.portfolio = *g.PortfolioID
	}
	return p
}

// guardKind is what makes one guard's read its own: the row's column that is its group's key, the column it sums, the
// rows that move it, how a row signs its change, and whether its shortfall is a quantity of an instrument rather than
// an amount of cash.
type guardKind struct {
	key, column, rows string
	sign              func(typ string, value decimal.Decimal) decimal.Decimal
	quantity          bool
}

var (
	// cashGuard is the cash guard's read: the cash rows' amount, keyed by currency.
	cashGuard = guardKind{key: "currency", column: "amount", rows: cashRows, sign: cashSign}
	// unitGuard is the quantity guard's read: the unit rows' quantity, keyed by instrument.
	unitGuard = guardKind{key: "instrument_id", column: "quantity", rows: UnitRows, sign: QuantityChange, quantity: true}
)

// guard runs both guards in tx after a write, in the same write transaction: the cash guard over the cash of each of
// rows' account, portfolio label and currency, then the quantity guard over each of rows' positions. A write passes it
// the rows it touched, as they were and as they are, and the earliest date it touched. For a position of an instrument
// with an applied split, the quantity guard checks the instrument whole: every unit row of the owner in tx against the
// same rows read through l.db, the last committed state before this write, with splits.CheckWrite. It returns a
// *Shortfall for the earliest day, from (YYYY-MM-DD) onward, at whose end one of them is below zero, the cash guard's
// first, then by change.before's order, and nil when there is none.
func (l *Ledger) guard(ctx context.Context, tx *db.Tx, owner uuid.UUID, rows []api.Transaction, from string) error {
	var cash, positions []group
	for _, r := range rows {
		cash = append(cash, group{r.AccountID, r.PortfolioID, r.Amount.Currency})
		if r.InstrumentID != nil {
			positions = append(positions, group{r.AccountID, r.PortfolioID, r.InstrumentID.String()})
		}
	}
	s, err := shortest(ctx, tx, owner, cash, from, cashGuard)
	if err != nil {
		return err
	}
	if s != nil {
		return s
	}
	if len(positions) == 0 {
		return nil
	}
	splitOf, err := appliedSplits(ctx, tx, positions)
	if err != nil {
		return err
	}
	var plain, split []group
	for _, g := range positions {
		if len(splitOf[g.Key]) > 0 {
			split = append(split, g)
		} else {
			plain = append(plain, g)
		}
	}
	var candidates []*Shortfall
	var plainShort *Shortfall
	if len(plain) > 0 {
		s, err = shortest(ctx, tx, owner, plain, from, unitGuard)
		if err != nil {
			return err
		}
		if s != nil {
			plainShort = s
			candidates = append(candidates, s)
		}
	}
	if len(split) > 0 {
		kept, err := splits.Kept(ctx, tx, owner)
		if err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{}
		for _, g := range split {
			instrument, err := uuid.Parse(g.Key)
			if err != nil {
				return err
			}
			if seen[instrument] {
				continue
			}
			seen[instrument] = true
			quote, err := splits.Quotes(ctx, tx, instrument)
			if err != nil {
				return err
			}
			after, err := readSplitRows(ctx, tx, owner, instrument)
			if err != nil {
				return err
			}
			before, err := readSplitRows(ctx, l.db, owner, instrument)
			if err != nil {
				return err
			}
			if sf := splits.CheckWrite(splitOf[g.Key], before, after, quote, kept); sf != nil {
				candidates = append(candidates, splitShortfall(instrument, sf))
			}
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	pick := candidates[0]
	for _, s := range candidates[1:] {
		if shortfallBefore(s, pick) {
			pick = s
		}
	}
	if pick != plainShort {
		if err := nameShortfall(ctx, tx, owner, pick); err != nil {
			return err
		}
	}
	return pick
}

// appliedSplits returns, by the instruments' ids as text, the splits of the touched positions' instruments that have an
// applied split, all their splits ascending by date.
func appliedSplits(ctx context.Context, q db.Querier, positions []group) (map[string][]splits.Split, error) {
	seen := map[string]bool{}
	var ids []uuid.UUID
	for _, g := range positions {
		if seen[g.Key] {
			continue
		}
		seen[g.Key] = true
		id, err := uuid.Parse(g.Key)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	byInstrument, err := splits.Of(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	out := map[string][]splits.Split{}
	for id, list := range byInstrument {
		for _, s := range list {
			if s.Status == splits.Applied {
				out[id.String()] = list
				break
			}
		}
	}
	return out, nil
}

// splitRowColumns are the transaction columns that scanUnitRow reads into an instrument id and a splits.Row.
const splitRowColumns = `instrument_id, id, account_id, portfolio_id, type, date, quantity, price`

// scanUnitRow scans a row of splitRowColumns as its instrument id and splits.Row.
func scanUnitRow(row db.CollectableRow) (uuid.UUID, splits.Row, error) {
	var instrument uuid.UUID
	var r splits.Row
	var portfolio *uuid.UUID
	var typ string
	var quantity decimal.Decimal
	if err := row.Scan(&instrument, &r.ID, &r.Account, &portfolio, &typ, &r.Date, &quantity, &r.Price); err != nil {
		return instrument, r, err
	}
	if portfolio != nil {
		r.Portfolio = *portfolio
	}
	r.Change = QuantityChange(typ, quantity)
	r.Transfer = typ == TransferIn || typ == TransferOut
	return instrument, r, nil
}

// readSplitRows reads every unit row of owner's instrument through q in replay order: date, then creation, then id.
func readSplitRows(ctx context.Context, q db.Querier, owner, instrument uuid.UUID) ([]splits.Row, error) {
	rows, _ := q.Query(ctx, `SELECT `+splitRowColumns+` FROM transactions
		WHERE owner_id = $1 AND instrument_id = $2 AND `+UnitRows+` ORDER BY date, created_at, id`, owner, instrument)
	return db.CollectRows(rows, func(row db.CollectableRow) (splits.Row, error) {
		_, r, err := scanUnitRow(row)
		return r, err
	})
}

// splitShortfall is the splits package's shortfall as this package's for instrument.
func splitShortfall(instrument uuid.UUID, sf *splits.Shortfall) *Shortfall {
	s := &Shortfall{Shortfall: api.Shortfall{
		AccountID: sf.Account, Date: sf.Date, InstrumentID: &instrument, Quantity: new(decimal.Decimal),
	}}
	*s.Quantity = sf.Quantity
	if sf.Portfolio != (uuid.UUID{}) {
		portfolio := sf.Portfolio
		s.PortfolioID = &portfolio
	}
	return s
}

// shortfallBefore says whether a comes before b in change.before's order.
func shortfallBefore(a, b *Shortfall) bool {
	key := func(s *Shortfall) string {
		if s.InstrumentID == nil {
			return ""
		}
		return s.InstrumentID.String()
	}
	ca := change{Account: a.AccountID, Portfolio: a.PortfolioID, Key: key(a), Date: a.Date}
	cb := change{Account: b.AccountID, Portfolio: b.PortfolioID, Key: key(b), Date: b.Date}
	return ca.before(cb)
}

// shortest is the guards' read, decision and naming: changesOf reads owner's rows in groups, shortfallOf decides, and
// nameShortfall fills the names. It returns nil when no group is short.
func shortest(ctx context.Context, tx *db.Tx, owner uuid.UUID, groups []group, from string, kind guardKind) (*Shortfall, error) {
	changes, err := changesOf(ctx, tx, owner, groups, kind)
	if err != nil {
		return nil, err
	}
	s, err := shortfallOf(changes, from, kind.quantity)
	if err != nil || s == nil {
		return nil, err
	}
	if err := nameShortfall(ctx, tx, owner, s); err != nil {
		return nil, err
	}
	return s, nil
}

// nameShortfall fills s's account, brokerage and portfolio names, and its instrument's name for a quantity shortfall.
func nameShortfall(ctx context.Context, tx *db.Tx, owner uuid.UUID, s *Shortfall) error {
	portfolio := uuid.UUID{} // nil: no portfolio, and no row of portfolios has the nil id
	if s.PortfolioID != nil {
		portfolio = *s.PortfolioID
	}
	row, err := ledgerq.New().ShortfallPlace(ctx, tx, ledgerq.ShortfallPlaceParams{AccountID: s.AccountID, PortfolioID: portfolio})
	if err != nil {
		return err
	}
	s.Account, s.Brokerage, s.Portfolio = row.Account, row.Brokerage, row.Portfolio
	if s.InstrumentID != nil {
		i, err := scanInstrument(tx.QueryRow(ctx, selectInstruments+" WHERE i.id = $2", owner, *s.InstrumentID))
		if err != nil {
			return err
		}
		s.Instrument = i.Symbol + " (" + i.Name + ")"
	}
	return nil
}

// shortfallOf is the guards' decision over changes, the rows their read loaded from from: the earliest day on or after
// from at whose end one group's total is below zero, as a *Shortfall with the group, the day and, for the cash guard,
// the amount short in its currency, or for the quantity guard (quantity), the position's instrument and quantity. It
// reads nothing and names nothing: the caller reads the account's, the brokerage's, the portfolio's and the
// instrument's names. It returns nil when no group is short.
func shortfallOf(changes []change, from string, quantity bool) (*Shortfall, error) {
	ok, at, short := firstShortfall(changes, from)
	if !ok {
		return nil, nil
	}
	s := &Shortfall{}
	s.AccountID, s.PortfolioID, s.Date = at.Account, at.Portfolio, at.Date
	if quantity {
		instrument, err := uuid.Parse(at.Key)
		if err != nil {
			return nil, err
		}
		s.InstrumentID, s.Quantity = &instrument, &short
		return s, nil
	}
	s.Amount = &api.Money{Amount: short, Currency: at.Key}
	return s, nil
}

// changesOf is the guards' one read: owner's rows that pass the condition kind.rows and are in one of groups, whose Key
// is the row's column kind.key as text, with each row's type and its column kind.column. It signs each row's change with
// kind.sign. A group listed twice is read once. It decides nothing.
func changesOf(ctx context.Context, tx *db.Tx, owner uuid.UUID, groups []group, kind guardKind) ([]change, error) {
	// A group listed twice would read its rows twice and double the sums: each group is listed once.
	seen := make(map[place]struct{}, len(groups))
	unique := make([]group, 0, len(groups))
	for _, g := range groups {
		p := placeOf(g)
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		unique = append(unique, g)
	}
	groupsJSON, err := json.Marshal(unique)
	if err != nil {
		return nil, err
	}
	read, err := tx.Query(ctx, shortestQuery(kind.key, kind.column, kind.rows), owner, json.RawMessage(groupsJSON))
	if err != nil {
		return nil, err
	}
	return db.CollectRows(read, func(row db.CollectableRow) (change, error) {
		var c change
		var typ string
		var value decimal.Decimal
		if err := row.Scan(&c.Account, &c.Portfolio, &c.Key, &c.Date, &typ, &value); err != nil {
			return c, err
		}
		c.Delta = kind.sign(typ, value)
		return c, nil
	})
}

// shortestQuery is the guards' one read: the rows in groups, $2, driven from the groups with json_each, so that SQLite
// reads each group's rows through transactions_account instead of every row of the owner. The groups are read through a
// one-column subquery because json_each has a type column of its own, and rows names the rows' type. Everything else
// stays in changesOf's Go code.
func shortestQuery(key, column, rows string) string {
	return `
		SELECT t.account_id, t.portfolio_id, t.` + key + `, t.date, t.type, t.` + column + `
		FROM (SELECT value FROM json_each($2)) g
		CROSS JOIN transactions t INDEXED BY transactions_account
			ON t.account_id = json_extract(g.value, '$.a') AND t.owner_id = $1
			AND t.portfolio_id IS json_extract(g.value, '$.p') AND t.` + key + ` = json_extract(g.value, '$.k')
		WHERE ` + rows
}

// change is one row's effect on one group: its account, portfolio label (nil for none), Key (a currency or an
// instrument's id), its date (YYYY-MM-DD) and Delta, the exact change to the group's cash or units, already signed.
type change struct {
	Account   uuid.UUID
	Portfolio *uuid.UUID
	Key, Date string
	Delta     decimal.Decimal
}

// firstShortfall is the guards' choice, in Go. It adds each group's deltas per day and keeps the running total over
// every day in date order, the days before from (YYYY-MM-DD) counting towards it, and looks only at days on or after
// from: a day whose total at its end is below zero is a shortfall, short being minus that total. Of all the groups'
// shortfalls it returns the earliest date, then the account id, then the portfolio (none first), then the key, all
// compared as text; at is that group and day. It returns false when no group is short.
func firstShortfall(rows []change, from string) (found bool, at change, short decimal.Decimal) {
	days := map[place]map[string]decimal.Decimal{}
	for _, r := range rows {
		k := place{account: r.Account, key: r.Key}
		if r.Portfolio != nil {
			k.portfolio = *r.Portfolio
		}
		if days[k] == nil {
			days[k] = map[string]decimal.Decimal{}
		}
		days[k][r.Date] = days[k][r.Date].Add(r.Delta)
	}
	for k, totals := range days {
		dates := make([]string, 0, len(totals))
		for date := range totals {
			dates = append(dates, date)
		}
		slices.Sort(dates)
		total := decimal.Zero
		for _, date := range dates {
			total = total.Add(totals[date])
			if date < from || !total.IsNegative() {
				continue
			}
			c := change{Account: k.account, Key: k.key, Date: date}
			if k.portfolio != (uuid.UUID{}) {
				portfolio := k.portfolio
				c.Portfolio = &portfolio
			}
			if !found || c.before(at) {
				found, at, short = true, c, total.Neg()
			}
			break // the group's earliest short day: any later one is later
		}
	}
	return found, at, short
}

// before says whether c comes first of two shortfalls: by date, then account id, then portfolio (none first), then key,
// all compared as text.
func (c change) before(o change) bool {
	if c.Date != o.Date {
		return c.Date < o.Date
	}
	if a, b := c.Account.String(), o.Account.String(); a != b {
		return a < b
	}
	switch {
	case c.Portfolio == nil && o.Portfolio != nil:
		return true
	case c.Portfolio != nil && o.Portfolio == nil:
		return false
	case c.Portfolio != nil && *c.Portfolio != *o.Portfolio:
		return c.Portfolio.String() < o.Portfolio.String()
	}
	return c.Key < o.Key
}

// Get returns owner's transaction id, or ErrNotFound.
func (l *Ledger) Get(ctx context.Context, owner, id uuid.UUID) (api.Transaction, error) {
	t, err := scan(l.db.QueryRow(ctx, "SELECT "+columns+" FROM transactions WHERE id = $1 AND owner_id = $2", id, owner))
	if errors.Is(err, db.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// The transaction types and settlement values, as stored: the schema's CHECK lists (internal/db/migrations) and
// TestTypesAndSettlementsAreTheSchemas keep them together.
const (
	Deposit     = "deposit"
	Withdrawal  = "withdrawal"
	Buy         = "buy"
	Sell        = "sell"
	Income      = "income"
	Fee         = "fee"
	TransferIn  = "transferIn"
	TransferOut = "transferOut"

	SettlementCash     = "cash"
	SettlementExternal = "external"
)

// Types are the transaction types, as stored.
var Types = []string{Deposit, Withdrawal, Buy, Sell, Income, Fee, TransferIn, TransferOut}

// Settlements are the settlement values, as stored.
var Settlements = []string{SettlementCash, SettlementExternal}

// What each type of row moves: the queries filter the rows in SQL, and the change each makes is summed in Go, exact,
// for the guards, Cash and the figures. TestCashIsTheSameInTheLedgerAndTheFigures (internal/figures) fails when the
// cash ones disagree.
const (
	// cashRows are the rows that move cash, followed by the cash guard and Cash: the rows settled in cash, except a
	// transfer of units (UnitTransfer). A transfer row without an instrument moves cash.
	cashRows = "settlement = 'cash' AND NOT (instrument_id IS NOT NULL AND type IN ('transferIn', 'transferOut'))"
	// UnitRows are the rows that move units.
	UnitRows = "type IN ('buy', 'sell', 'transferIn', 'transferOut')"
)

// QuantityChange is a row's effect on its position, for UnitRows: the types that bring units in add, the others take
// them out. A row without an instrument is in no position, so a cash transfer moves none.
func QuantityChange(typ string, quantity decimal.Decimal) decimal.Decimal {
	if typ == Buy || typ == TransferIn {
		return quantity
	}
	return quantity.Neg()
}

// cashSign is a row's effect on cash in Go, CashChange's rule, for the guards and Cash.
func cashSign(typ string, amount decimal.Decimal) decimal.Decimal {
	if CashIn(typ) {
		return amount
	}
	return amount.Neg()
}

// CashIn says whether a row of type typ brings money in (a deposit, an income, a sell or a transfer in) rather than
// taking it out; whether it moves cash at all is CashChange's business.
func CashIn(typ string) bool {
	return typ == Deposit || typ == Income || typ == Sell || typ == TransferIn
}

// UnitTransfer says whether t is a row of a transfer of units, which moves no cash.
func UnitTransfer(t api.Transaction) bool {
	return (t.Type == TransferIn || t.Type == TransferOut) && t.InstrumentID != nil
}

// CashChange is t's effect on the cash of its account in its currency, and whether it moves cash at all: cashRows in
// SQL, and CashIn's rule in Go.
func CashChange(t api.Transaction) (decimal.Decimal, bool) {
	switch {
	case t.Settlement != SettlementCash || UnitTransfer(t):
		return decimal.Zero, false
	case CashIn(t.Type):
		return t.Amount.Amount, true
	}
	return t.Amount.Amount.Neg(), true
}

// Scope narrows transactions to an account, to the accounts of a brokerage and to a portfolio label, each only when it
// is not nil, combined with AND. NoPortfolio narrows them to those with no portfolio, combined with the others. An id
// that is not the owner's matches nothing.
type Scope struct {
	AccountID, BrokerageID, PortfolioID *uuid.UUID
	NoPortfolio                         bool
}

// Filter picks transactions: those in Scope, naming InstrumentID when it is not nil, of one of Types (any type when
// empty), dated From to To (YYYY-MM-DD, both inclusive; open when "").
type Filter struct {
	Scope
	InstrumentID *uuid.UUID
	Types        []string
	From, To     string
}

// ErrBadCursor: a cursor that List did not make.
var ErrBadCursor = errors.New("not a cursor of this list")

// PageRequest is a page of transactions as a request asks for it: the filters the handler decoded (the scope and the
// instrument) and the raw values of the others, with whether each was sent, so that a date or a limit sent empty is
// refused as one that is not.
type PageRequest struct {
	Scope          Scope
	InstrumentID   *uuid.UUID
	Types          []string
	From, To       string
	FromSet, ToSet bool
	Cursor         string
	Limit          string
	LimitSet       bool
}

// Page is a checked page request: the filter List takes and the limit of its page.
type Page struct {
	Filter Filter
	Limit  int
}

// CheckFilter checks a page request's types, dates, cursor and limit, returning the page List takes and the message for
// each query parameter that breaks a rule, keyed by the parameter's name: nil when they are all valid. A page holds 50
// rows unless it asks for 1 to 200.
func CheckFilter(r PageRequest) (Page, map[string]string) {
	fields := map[string]string{}
	for _, typ := range r.Types {
		if !slices.Contains(Types, typ) {
			fields["type"] = "is not a transaction type."
			break
		}
	}
	if r.FromSet && !api.IsDate(r.From) {
		fields["from"] = "is not a date as YYYY-MM-DD."
	}
	if r.ToSet && !api.IsDate(r.To) {
		fields["to"] = "is not a date as YYYY-MM-DD."
	}
	limit := 50
	if r.LimitSet {
		n, err := strconv.Atoi(r.Limit)
		if err != nil || n < 1 || n > 200 {
			fields["limit"] = "is not a number from 1 to 200."
		} else {
			limit = n
		}
	}
	if r.Cursor != "" {
		if _, _, _, err := readCursor(r.Cursor); err != nil {
			fields["cursor"] = "is not a cursor of this list."
		}
	}
	page := Page{Filter: Filter{Scope: r.Scope, InstrumentID: r.InstrumentID, Types: r.Types, From: r.From, To: r.To}, Limit: limit}
	if len(fields) > 0 {
		return Page{}, fields
	}
	return page, fields
}

// CheckKey returns the message for an Idempotency-Key that breaks the rule, and "" for one that does not: a key of at
// most 255 bytes.
func CheckKey(key string) string {
	if len(key) > 255 {
		return "The Idempotency-Key header has more than 255 characters."
	}
	return ""
}

// where is a query's conditions, numbering their arguments.
type where struct {
	sql  string
	args []any
}

// and adds cond, whose ?s take args in turn.
func (w *where) and(cond string, args ...any) {
	for _, arg := range args {
		w.args = append(w.args, arg)
		cond = strings.Replace(cond, "?", "$"+strconv.Itoa(len(w.args)), 1)
	}
	w.sql += " AND " + cond
}

// in is the conditions of owner's transactions in s.
func (s Scope) in(owner uuid.UUID) *where {
	w := &where{sql: "owner_id = $1", args: []any{owner}}
	if s.AccountID != nil {
		w.and("account_id = ?", *s.AccountID)
	}
	if s.BrokerageID != nil {
		w.and("account_id IN (SELECT id FROM accounts WHERE brokerage_id = ? AND owner_id = ?)", *s.BrokerageID, owner)
	}
	if s.PortfolioID != nil {
		w.and("portfolio_id = ?", *s.PortfolioID)
	}
	if s.NoPortfolio {
		w.and("portfolio_id IS NULL")
	}
	return w
}

// The cursor after a row is its position in List's order, which is unique: its date, creation instant and id. Base64
// keeps it opaque, so that clients do not build one.
func cursorAfter(t api.Transaction) string {
	return base64.RawURLEncoding.EncodeToString([]byte(t.Date + " " + t.CreatedAt.Format(time.RFC3339Nano) + " " + t.ID.String()))
}

func readCursor(cursor string) (date string, created time.Time, id uuid.UUID, err error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	parts := strings.Split(string(raw), " ")
	if err != nil || len(parts) != 3 {
		return date, created, id, ErrBadCursor
	}
	created, errCreated := time.Parse(time.RFC3339Nano, parts[1])
	id, errID := uuid.Parse(parts[2])
	if !api.IsDate(parts[0]) || errCreated != nil || errID != nil {
		return date, created, id, ErrBadCursor
	}
	return parts[0], created, id, nil
}

// List returns at most limit of owner's transactions that f picks, newest first: by date, then by creation. It starts
// after cursor, a next of an earlier call, or at the start for "". next is the cursor of the page after this one, nil
// on the last. Keyset paging: a row added, edited or deleted between pages moves no other row, so a client paging
// through neither skips nor repeats a row that was there throughout. It returns ErrBadCursor for a cursor it did not
// make.
func (l *Ledger) List(ctx context.Context, owner uuid.UUID, f Filter, cursor string, limit int) (items []api.Transaction, next *string, err error) {
	own, next, err := page(ctx, l, owner, f, "", cursor, limit)
	if own != nil {
		items = make([]api.Transaction, len(own))
		for i, o := range own {
			items[i] = o.Transaction
		}
	}
	return items, next, err
}

// Own is a transaction as the plugin that wrote it sees it: with Key, the idempotency key it was created with, and
// UserModified, set once the owner edited it.
type Own struct {
	api.Transaction
	Key          *string
	UserModified bool
}

// Own returns a page of owner's transactions that source wrote and f picks, as List does.
func (l *Ledger) Own(ctx context.Context, owner uuid.UUID, source string, f Filter, cursor string, limit int) (items []Own, next *string, err error) {
	return page(ctx, l, owner, f, source, cursor, limit)
}

// page is List's and Own's query, of the rows that source wrote unless it is "".
func page(ctx context.Context, l *Ledger, owner uuid.UUID, f Filter, source, cursor string, limit int) (items []Own, next *string, err error) {
	w := f.in(owner)
	if source != "" {
		w.and("source = ?", source)
	}
	if f.InstrumentID != nil {
		w.and("instrument_id = ?", *f.InstrumentID)
	}
	if len(f.Types) > 0 {
		w.and("type IN (SELECT value FROM json_each(?))", f.Types)
	}
	if f.From != "" {
		w.and("date >= ?", f.From)
	}
	if f.To != "" {
		w.and("date <= ?", f.To)
	}
	if cursor != "" {
		date, created, id, err := readCursor(cursor)
		if err != nil {
			return nil, nil, err
		}
		w.and("(date, created_at, id) < (?, ?, ?)", date, created, id)
	}
	// One more than asked for tells whether there is a next page.
	rows, _ := l.db.Query(ctx, "SELECT "+columns+", idempotency_key, user_modified FROM transactions WHERE "+w.sql+
		" ORDER BY date DESC, created_at DESC, id DESC LIMIT "+strconv.Itoa(limit+1), w.args...)
	items, err = db.CollectRows(rows, func(row db.CollectableRow) (Own, error) {
		var o Own
		var err error
		o.Transaction, err = scan(plusOne{row, []any{&o.Key, &o.UserModified}})
		return o, err
	})
	if err != nil || len(items) <= limit {
		return items, nil, err
	}
	items = items[:limit]
	return items, new(cursorAfter(items[limit-1].Transaction)), nil
}

// Cash returns the exact cash of each of owner's accounts in each currency it has transactions in, of the
// transactions in s only, by account and then currency, both as text. The rows are the ones that move cash, summed in
// Go.
func (l *Ledger) Cash(ctx context.Context, owner uuid.UUID, s Scope) ([]Cash, error) {
	w := s.in(owner)
	rows, _ := l.db.Query(ctx, "SELECT account_id, currency, type, amount FROM transactions WHERE "+w.sql+" AND "+cashRows,
		w.args...)
	type accountCurrency struct {
		account  uuid.UUID
		currency string
	}
	sums := map[accountCurrency]decimal.Decimal{}
	var accountID uuid.UUID
	var currency, typ string
	var amount decimal.Decimal
	if _, err := db.ForEachRow(rows, []any{&accountID, &currency, &typ, &amount}, func() error {
		k := accountCurrency{accountID, currency}
		sums[k] = sums[k].Add(cashSign(typ, amount))
		return nil
	}); err != nil {
		return nil, err
	}
	keys := make([]accountCurrency, 0, len(sums))
	for k := range sums {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b accountCurrency) int {
		if c := strings.Compare(a.account.String(), b.account.String()); c != 0 {
			return c
		}
		return strings.Compare(a.currency, b.currency)
	})
	var out []Cash
	for _, k := range keys {
		out = append(out, Cash{AccountID: k.account, Amount: api.Money{Amount: sums[k], Currency: k.currency}})
	}
	return out, nil
}

// Held returns, per instrument, the quantity owner holds after their last ledger row, across all their accounts and
// portfolios: for an instrument with a split, the sum is History.Total of its rows; the others are the units their unit
// rows move, summed in Go, exact. The quantity guard keeps every position at zero or more, so an instrument's sum is
// positive exactly when one of the figures' positions holds units; only those are in it.
func Held(ctx context.Context, q db.Querier, owner uuid.UUID) (map[uuid.UUID]decimal.Decimal, error) {
	rows, _ := q.Query(ctx, `SELECT `+splitRowColumns+` FROM transactions
		WHERE owner_id = $1 AND instrument_id IS NOT NULL AND `+UnitRows+` ORDER BY date, created_at, id`, owner)
	type heldRow struct {
		instrument uuid.UUID
		row        splits.Row
	}
	items, err := db.CollectRows(rows, func(row db.CollectableRow) (heldRow, error) {
		instrument, r, err := scanUnitRow(row)
		return heldRow{instrument: instrument, row: r}, err
	})
	if err != nil {
		return nil, err
	}
	byInstrument := map[uuid.UUID][]splits.Row{}
	sums := map[uuid.UUID]decimal.Decimal{}
	for _, it := range items {
		byInstrument[it.instrument] = append(byInstrument[it.instrument], it.row)
		sums[it.instrument] = sums[it.instrument].Add(it.row.Change)
	}
	histories, err := splits.Decided(ctx, q, owner, byInstrument)
	if err != nil {
		return nil, err
	}
	for id, sum := range sums {
		if h, ok := histories[id]; ok {
			sum = h.Total(byInstrument[id], "")
		}
		if !sum.IsPositive() {
			delete(sums, id)
			continue
		}
		sums[id] = sum
	}
	return sums, nil
}

// Replayed returns owner's transactions naming instrument (all of them when nil), in the order figures replay them:
// by date, then creation, then id; and for each whether s picks it. Rows outside s are returned too, because a lot
// that a transfer brought into s keeps the date and cost it had where it was opened.
func (l *Ledger) Replayed(ctx context.Context, owner uuid.UUID, s Scope, instrument *uuid.UUID) ([]api.Transaction, []bool, error) {
	in := s.in(owner)
	all := &where{sql: "owner_id = $1", args: in.args} // the same arguments, so in.sql's placeholders hold
	if instrument != nil {
		all.and("instrument_id = ?", *instrument)
	}
	rows, _ := l.db.Query(ctx, "SELECT "+columns+", coalesce("+in.sql+", false) FROM transactions WHERE "+all.sql+
		" ORDER BY date, created_at, id", all.args...)
	var picked []bool
	items, err := db.CollectRows(rows, func(row db.CollectableRow) (api.Transaction, error) {
		var p bool
		t, err := scan(plusOne{row, []any{&p}})
		picked = append(picked, p)
		return t, err
	})
	return items, picked, err
}

// plusOne is a row with more columns than scan reads, scanned into extra.
type plusOne struct {
	db.CollectableRow
	extra []any
}

func (r plusOne) Scan(dest ...any) error { return r.CollectableRow.Scan(append(dest, r.extra...)...) }
