package ledger

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	ledgerq "github.com/grodt-app/grodt/internal/ledger/q"
)

// Equity is the one instrument kind the core owns.
const Equity = "equity"

// ErrInstrumentExists: an instrument of this kind, symbol, exchange and currency exists already.
var ErrInstrumentExists = errors.New("an instrument of this kind, symbol, exchange and currency exists already")

// ErrInstrumentUsed: the owner's ledger names an instrument, so it cannot leave their list as an unused addition.
var ErrInstrumentUsed = errors.New("the owner's ledger names this instrument")

// mic is an exchange's MIC code (ISO 10383), such as XETR.
var mic = regexp.MustCompile(`^[A-Z0-9]{4}$`)

// textRule is the rule of an instrument's kind, symbol and name, as told to a client whose value breaks it.
const textRule = "Use 1 to 200 characters."

// selectInstruments reads the instruments i as the owner $1 sees them: with their own name and stock share where they
// set one, applied here so that no answer can miss them. Without one the stock share is 1 for an equity
// and 0 for any other kind (migration 0016). A kind that belongs to a plugin is valued by it, as pluginValued says.
// It also reads when owner's ledger last named each instrument and whether owner hid it; Held is not read here.
const selectInstruments = `SELECT i.id, i.kind, i.symbol, i.exchange, coalesce(o.name, i.name), i.currency,
		coalesce(o.stock_share, CASE WHEN i.kind = 'equity' THEN '1' ELSE '0' END), o.name, o.stock_share,
		` + valuedByPlugin + `,
		(SELECT max(t.date) FROM transactions t WHERE t.instrument_id = i.id AND t.owner_id = $1),
		EXISTS (SELECT 1 FROM instrument_hidden h WHERE h.instrument_id = i.id AND h.owner_id = $1)
	FROM instruments i LEFT JOIN instrument_overrides o ON o.instrument_id = i.id AND o.owner_id = $1`

func scanInstrument(row db.CollectableRow) (api.Instrument, error) {
	var i api.Instrument
	err := row.Scan(&i.ID, &i.Kind, &i.Symbol, &i.Exchange, &i.Name, &i.Currency, &i.StockShare, &i.Override.Name,
		&i.Override.StockShare, &i.ValuedByPlugin, &i.LastUsed, &i.Hidden)
	return i, err
}

// validText trims *s, and says whether it then has 1 to 200 characters and no control character.
func validText(s *string) bool {
	*s = strings.TrimSpace(*s)
	n := utf8.RuneCountInString(*s)
	return n >= 1 && n <= 200 && !strings.ContainsFunc(*s, unicode.IsControl)
}

// checkInstrument trims kind, symbol and name, which must then have 1 to 200 characters and no control character,
// and trims exchange and makes it upper case: a MIC code, required for an equity, "" for none otherwise. currency is
// a code of api.Currencies. It returns the fields that break these rules, or nil.
func checkInstrument(kind, symbol, exchange, name *string, currency string) Invalid {
	fields := Invalid{}
	for field, value := range map[string]*string{"kind": kind, "symbol": symbol, "name": name} {
		if !validText(value) {
			fields[field] = textRule
		}
	}
	*exchange = strings.ToUpper(strings.TrimSpace(*exchange))
	if !mic.MatchString(*exchange) && (*exchange != "" || *kind == Equity) {
		fields["exchange"] = "Use the exchange's MIC code: four letters or digits, such as XETR."
	}
	if _, ok := api.Currencies[currency]; !ok {
		fields["currency"] = api.CurrencyRule
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// NormalEquity returns c as AddEquity stores it (symbol and name trimmed, exchange trimmed and upper-cased), and whether AddEquity accepts it.
func NormalEquity(c api.InstrumentCandidate) (api.InstrumentCandidate, bool) {
	kind := Equity
	err := checkInstrument(&kind, &c.Symbol, &c.Exchange, &c.Name, c.Currency)
	return c, err == nil
}

// orNull is s, or nil (SQL null) for "".
func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// CreateInstrument is the one function that creates an instrument of any kind, shared by every user,
// under the rules of checkInstrument; exchange is "" for none. It returns the new instrument's id, Invalid, or
// ErrInstrumentExists when an instrument of the same kind, symbol, exchange and currency exists.
func (l *Ledger) CreateInstrument(ctx context.Context, kind, symbol, exchange, name, currency string) (uuid.UUID, error) {
	if fields := checkInstrument(&kind, &symbol, &exchange, &name, currency); fields != nil {
		return uuid.UUID{}, fields
	}
	id := uuid.NewV7()
	err := ledgerq.New().InsertInstrument(ctx, l.db, ledgerq.InsertInstrumentParams{
		ID: id, Kind: kind, Symbol: symbol, Exchange: orNull(exchange), Name: name, Currency: currency,
	})
	if db.IsUniqueViolation(err) {
		return id, ErrInstrumentExists
	}
	return id, err
}

// AddEquity is owner adding the equity of symbol, exchange and currency, as a market-data provider found it: it
// creates the shared instrument, named name, or returns the one that exists, with the name it has or
// owner's own, and from then on owner sees it. It returns Invalid under the rules of checkInstrument.
func (l *Ledger) AddEquity(ctx context.Context, owner uuid.UUID, symbol, exchange, name, currency string) (api.Instrument, error) {
	kind := Equity
	if fields := checkInstrument(&kind, &symbol, &exchange, &name, currency); fields != nil {
		return api.Instrument{}, fields
	}
	// Three statements, each seeing what others committed before it: two users adding one equity at once both get it.
	if err := ledgerq.New().InsertInstrumentIfAbsent(ctx, l.db, ledgerq.InsertInstrumentIfAbsentParams{
		ID: uuid.NewV7(), Kind: kind, Symbol: symbol, Exchange: &exchange, Name: name, Currency: currency,
	}); err != nil {
		return api.Instrument{}, err
	}
	i, err := scanInstrument(l.db.QueryRow(ctx, selectInstruments+" WHERE i.kind = $2 AND i.symbol = $3 AND i.exchange = $4 AND i.currency = $5",
		owner, kind, symbol, exchange, currency))
	if err != nil {
		return i, err
	}
	return i, ledgerq.New().AddInstrumentAddition(ctx, l.db, ledgerq.AddInstrumentAdditionParams{OwnerID: owner, InstrumentID: i.ID})
}

// KindClaim is an instrument kind that an enabled plugin's manifest declares, and that plugin.
type KindClaim struct {
	Kind, Plugin string
}

// ClaimKinds gives each kind of claims that belongs to no plugin yet to the plugin that claims it: a
// kind belongs to the first plugin enabled for it, and stays its own while it is disabled or gone. Of two claims of
// one kind, the first counts.
func (l *Ledger) ClaimKinds(ctx context.Context, claims []KindClaim) error {
	var kinds, plugins []string
	for _, c := range claims {
		if !slices.Contains(kinds, c.Kind) {
			kinds, plugins = append(kinds, c.Kind), append(plugins, c.Plugin)
		}
	}
	if len(kinds) == 0 {
		return nil
	}
	return db.BeginFunc(ctx, l.db, func(tx *db.Tx) error {
		for i, kind := range kinds {
			if err := ledgerq.New().ClaimKind(ctx, tx, ledgerq.ClaimKindParams{Kind: kind, PluginID: plugins[i]}); err != nil {
				return err
			}
		}
		return nil
	})
}

// PluginKinds returns the kinds that belong to a plugin, each valued by a call to it, with that plugin, by kind.
func (l *Ledger) PluginKinds(ctx context.Context) (map[string]string, error) {
	rows, err := ledgerq.New().InstrumentKindOwners(ctx, l.db)
	out := map[string]string{}
	for _, row := range rows {
		out[row.Kind] = row.PluginID
	}
	return out, err
}

// NotOwner is the error of a plugin that asked for an instrument of a kind that does not belong to it.
type NotOwner struct {
	Plugin, Kind string
	Claimer      string // the plugin the kind belongs to, "" when it belongs to none
}

func (e NotOwner) Error() string {
	msg := e.Plugin + " owns no instrument kind " + e.Kind
	if e.Claimer != "" {
		msg += ": " + e.Claimer + " does"
	}
	return msg
}

// CreateKindInstrument is the plugin plugin creating an instrument of a kind it owns, in a call for owner (nil for
// none), under the rules of checkInstrument: it creates the shared instrument, or returns the one of the same kind,
// symbol, exchange and currency, with the name it has; in a call for an owner, that owner sees it from then on, as one
// who added an equity (AddEquity). It returns NotOwner unless plugin owns kind, or Invalid.
func (l *Ledger) CreateKindInstrument(ctx context.Context, plugin string, owner *uuid.UUID, kind, symbol, exchange, name, currency string) (uuid.UUID, error) {
	claimer, err := ledgerq.New().KindOwner(ctx, l.db, kind)
	if errors.Is(err, db.ErrNoRows) || err == nil && claimer != plugin {
		return uuid.UUID{}, NotOwner{plugin, kind, claimer}
	} else if err != nil {
		return uuid.UUID{}, err
	}
	if fields := checkInstrument(&kind, &symbol, &exchange, &name, currency); fields != nil {
		return uuid.UUID{}, fields
	}
	// As in AddEquity: two calls at once both get the one instrument.
	if err := ledgerq.New().InsertInstrumentIfAbsent(ctx, l.db, ledgerq.InsertInstrumentIfAbsentParams{
		ID: uuid.NewV7(), Kind: kind, Symbol: symbol, Exchange: orNull(exchange), Name: name, Currency: currency,
	}); err != nil {
		return uuid.UUID{}, err
	}
	var id uuid.UUID
	if err := l.db.QueryRow(ctx, `SELECT id FROM instruments WHERE kind = $1 AND symbol = $2 AND exchange IS $3
		AND currency = $4`, kind, symbol, orNull(exchange), currency).Scan(&id); err != nil {
		return id, err
	}
	if owner != nil {
		err = ledgerq.New().AddInstrumentAddition(ctx, l.db, ledgerq.AddInstrumentAdditionParams{OwnerID: *owner, InstrumentID: id})
	}
	return id, err
}

// valuedByPlugin is the condition that the instrument i is of a kind valued by its plugin, one that belongs to a
// plugin: the one query of it, for pluginValued, check and selectInstruments.
const valuedByPlugin = "EXISTS (SELECT 1 FROM instrument_kinds k WHERE k.kind = i.kind)"

// pluginValued says whether the instrument id is of a kind valued by its plugin, read with q; false for an id that
// names no instrument. The id is parsed, so that one written in capitals is the same.
func pluginValued(ctx context.Context, q db.Querier, id string) (bool, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return false, nil
	}
	var valued bool
	err = q.QueryRow(ctx, "SELECT "+valuedByPlugin+" FROM instruments i WHERE i.id = $1", parsed).Scan(&valued)
	if errors.Is(err, db.ErrNoRows) {
		return false, nil
	}
	return valued, err
}

// seenBy is the condition that owner's ledger has used the instrument i, or owner added it.
const seenBy = `(EXISTS (SELECT 1 FROM transactions t WHERE t.instrument_id = i.id AND t.owner_id = $1)
	OR EXISTS (SELECT 1 FROM instrument_additions a WHERE a.instrument_id = i.id AND a.owner_id = $1))`

// Instruments returns the instruments owner's ledger has used or owner added, by symbol, kind, exchange and currency.
func (l *Ledger) Instruments(ctx context.Context, owner uuid.UUID) ([]api.Instrument, error) {
	rows, _ := l.db.Query(ctx, selectInstruments+" WHERE "+seenBy+" ORDER BY i.symbol, i.kind, i.exchange, i.currency", owner)
	return db.CollectRows(rows, func(row db.CollectableRow) (api.Instrument, error) { return scanInstrument(row) })
}

// Instrument returns the instrument id when owner's ledger has used it or owner added it, and ErrNotFound otherwise,
// so that no owner learns what another holds.
func (l *Ledger) Instrument(ctx context.Context, owner, id uuid.UUID) (api.Instrument, error) {
	i, err := scanInstrument(l.db.QueryRow(ctx, selectInstruments+" WHERE "+seenBy+" AND i.id = $2", owner, id))
	if errors.Is(err, db.ErrNoRows) {
		return i, ErrNotFound
	}
	return i, err
}

// SetOverride sets owner's own name and stock share for the instrument id: a field left out stays, null
// clears it back to the instrument's own. A name is trimmed and has 1 to 200 characters; a stock share is 0 to 1 with
// at most four decimals. It returns ErrNotFound unless owner sees the instrument, Invalid, or the instrument as owner
// now sees it. Overrides are owner data: the shared instrument row stays as it is.
func (l *Ledger) SetOverride(ctx context.Context, owner, id uuid.UUID, name api.Optional[string], stockShare api.Optional[decimal.Decimal]) (api.Instrument, error) {
	fields := Invalid{}
	if name.Value != nil && !validText(name.Value) {
		fields["name"] = textRule
	}
	if s := stockShare.Value; s != nil && (s.IsNegative() || s.GreaterThan(decimal.NewFromInt(1)) || !s.Equal(s.Truncate(4))) {
		fields["stockShare"] = "Use 0 to 1 with at most four decimals, such as 0.6 for 60% stocks."
	}
	if len(fields) > 0 {
		return api.Instrument{}, fields
	}
	tag, err := l.db.Exec(ctx, `INSERT INTO instrument_overrides (owner_id, instrument_id, name, stock_share)
		SELECT $1, i.id, $4, $6 FROM instruments i WHERE i.id = $2 AND `+seenBy+`
		ON CONFLICT (owner_id, instrument_id) DO UPDATE SET
			name = CASE WHEN $3 THEN excluded.name ELSE instrument_overrides.name END,
			stock_share = CASE WHEN $5 THEN excluded.stock_share ELSE instrument_overrides.stock_share END`,
		owner, id, name.Set, name.Value, stockShare.Set, stockShare.Value)
	if err != nil {
		return api.Instrument{}, err
	}
	if tag.RowsAffected() == 0 {
		return api.Instrument{}, ErrNotFound
	}
	return l.Instrument(ctx, owner, id)
}

// RemoveAddition removes owner's addition of the instrument id, which they added from a search and their ledger never
// named, and owner's hidden row for it, in one database transaction. It returns ErrInstrumentUsed when any of owner's
// transactions names the instrument, and ErrNotFound when owner had added no such instrument. The shared instrument
// stays.
func (l *Ledger) RemoveAddition(ctx context.Context, owner, id uuid.UUID) error {
	return db.BeginFunc(ctx, l.db, func(tx *db.Tx) error {
		used, err := ledgerq.New().InstrumentUsed(ctx, tx, ledgerq.InstrumentUsedParams{OwnerID: owner, InstrumentID: &id})
		if err != nil {
			return err
		}
		if used != 0 {
			return ErrInstrumentUsed
		}
		if err := ledgerq.New().DeleteInstrumentHidden(ctx, tx, ledgerq.DeleteInstrumentHiddenParams{OwnerID: owner, InstrumentID: id}); err != nil {
			return err
		}
		n, err := ledgerq.New().DeleteInstrumentAddition(ctx, tx, ledgerq.DeleteInstrumentAdditionParams{OwnerID: owner, InstrumentID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// SetHidden hides the instrument id from owner's own lists (PUT /instruments/{id}/hidden), or shows it again. It
// returns ErrNotFound unless owner sees the instrument, as SetOverride does; a second hide or show changes nothing.
// Only the owner's list reads it: no ledger row and no figure changes.
func (l *Ledger) SetHidden(ctx context.Context, owner, id uuid.UUID, hidden bool) error {
	var seen bool
	if err := l.db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM instruments i WHERE i.id = $2 AND "+seenBy+")",
		owner, id).Scan(&seen); err != nil {
		return err
	}
	if !seen {
		return ErrNotFound
	}
	if hidden {
		return ledgerq.New().AddInstrumentHidden(ctx, l.db, ledgerq.AddInstrumentHiddenParams{OwnerID: owner, InstrumentID: id})
	}
	return ledgerq.New().DeleteInstrumentHidden(ctx, l.db, ledgerq.DeleteInstrumentHiddenParams{OwnerID: owner, InstrumentID: id})
}
