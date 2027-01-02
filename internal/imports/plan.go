package imports

import (
	"strings"

	"github.com/shopspring/decimal"
)

// The statuses of a planned row: the ready ones, the ones skipped, and the problems; "paired" is the second row of an
// exchange pair, whose first row carries the item's status.
const (
	StatusReady             = "ready"
	StatusDuplicate         = "duplicate"
	StatusIgnored           = "ignored"
	StatusPaired            = "paired"
	StatusNoDate            = "no-date"
	StatusNoType            = "no-type"
	StatusNoNumber          = "no-number"
	StatusZero              = "zero"
	StatusUnknownInstrument = "unknown-instrument"
	StatusWrongCurrency     = "wrong-currency"
	StatusUnpairedExchange  = "unpaired-exchange"
	SettlementCash          = "cash"
	SettlementExternal      = "external"
)

// Instrument is one of the user's instruments as import matching sees it.
type Instrument struct {
	ID, Symbol, Currency string
}

// Existing is one of the account's existing transactions as duplicate matching sees it.
type Existing struct {
	Date, Type, InstrumentID, Quantity, Amount, Currency, TransferID string
}

// PlanContext is what Plan knows of the account and the user.
type PlanContext struct {
	Currency    string
	Instruments []Instrument
	Existing    []Existing
}

// Row is one file row as planned: its status, and the values the preview shows and the ledger write uses.
type Row struct {
	Line             int
	Status           string
	Date             string
	Type             string // the Grodt type, "ignore" for ignored, "" for an unmapped type value
	TypeValue        string
	InstrumentValue  string
	InstrumentID     string
	InstrumentSymbol string
	Quantity         string // normalized absolute value, when parsed
	Price            string
	Fee              string // normalized absolute value, "" when empty
	Amount           string // normalized absolute value for cash rows and exchange rows
	Currency         string
	Out              bool // an exchange pair's out row
	PairIndex        int  // the other row of an exchange pair, -1 for none
}

// Item is one ledger write a ready row makes.
type Item struct {
	Line         int    // the 1-based file line of its first row
	Kind         string // buy, sell, deposit, withdrawal, fee, income or exchange
	Date         string
	InstrumentID string
	Quantity     string
	Price        string
	Fee          string // buy/sell only, "" for none
	Amount       string
	Currency     string
	ToAmount     string // exchange only
	ToCurrency   string
}

// Counts are the planned rows by class.
type Counts struct {
	Ready      int
	Duplicates int
	Ignored    int
	Problems   int
}

// UnknownInstrument is a raw instrument value some rows could not match, and how many rows it named.
type UnknownInstrument struct {
	Value string
	Count int
}

// Plan is the result of planning a file's rows in file order.
type Planned struct {
	Rows               []Row
	Items              []Item
	Settlement         string
	Counts             Counts
	UnknownInstruments []UnknownInstrument
}

type prelim struct {
	line            int
	date            string
	dateOK          bool
	typeValue       string
	grodtType       string
	instrumentValue string
	instrumentKey   string
	currency        string
	qty             string
	qtyOK           bool
	price           string
	priceOK         bool
	fee             string
	feePresent      bool
	feeOK           bool
	amount          string
	amountOK        bool
	amountCellEmpty bool
}

// Plan plans each row of t with mapping m for an account as ctx says.
func Plan(t Table, m Mapping, ctx PlanContext) Planned {
	dateCol := columnOf(t.Headers, m.Columns.Date)
	typeCol := columnOf(t.Headers, m.Columns.Type)
	instCol := columnOf(t.Headers, m.Columns.Instrument)
	qtyCol := columnOf(t.Headers, m.Columns.Quantity)
	priceCol := columnOf(t.Headers, m.Columns.Price)
	amountCol := columnOf(t.Headers, m.Columns.Amount)
	feeCol := columnOf(t.Headers, m.Columns.Fee)
	currencyCol := columnOf(t.Headers, m.Columns.Currency)

	cell := func(row []string, col int) string {
		if col < 0 || col >= len(row) {
			return ""
		}
		return row[col]
	}

	ps := make([]prelim, len(t.Rows))
	for i, cells := range t.Rows {
		p := prelim{line: linesOf(t, i)}
		p.date, p.dateOK = ParseDate(cell(cells, dateCol), m.DateOrder)
		p.typeValue = strings.TrimSpace(cell(cells, typeCol))
		p.grodtType = m.Types[p.typeValue]
		p.instrumentValue = strings.TrimSpace(cell(cells, instCol))
		p.instrumentKey = strings.ToUpper(p.instrumentValue)
		p.currency = strings.ToUpper(strings.TrimSpace(cell(cells, currencyCol)))
		if p.currency == "" {
			p.currency = strings.ToUpper(ctx.Currency)
		}
		if qtyCol >= 0 {
			p.qty, p.qtyOK = NormalizeDecimal(cell(cells, qtyCol), t.DecimalComma)
		}
		if priceCol >= 0 {
			p.price, p.priceOK = NormalizeDecimal(cell(cells, priceCol), t.DecimalComma)
		}
		p.feeOK = true
		if feeCol >= 0 {
			raw := strings.TrimSpace(cell(cells, feeCol))
			if raw != "" {
				p.feePresent = true
				p.fee, p.feeOK = NormalizeDecimal(raw, t.DecimalComma)
			}
		}
		p.amountCellEmpty = strings.TrimSpace(cell(cells, amountCol)) == ""
		rawAmount := ""
		if amountCol >= 0 && strings.TrimSpace(cell(cells, amountCol)) != "" {
			rawAmount = cell(cells, amountCol)
		} else if priceCol >= 0 && strings.TrimSpace(cell(cells, priceCol)) != "" {
			rawAmount = cell(cells, priceCol)
		} else if qtyCol >= 0 && strings.TrimSpace(cell(cells, qtyCol)) != "" {
			rawAmount = cell(cells, qtyCol)
		}
		if rawAmount != "" {
			p.amount, p.amountOK = NormalizeDecimal(rawAmount, t.DecimalComma)
		}
		ps[i] = p
	}

	used := make([]bool, len(ctx.Existing))
	exchanges := exchangeGroups(ctx.Existing)
	plan := Planned{Settlement: SettlementExternal}
	for i := 0; i < len(t.Rows); i++ {
		p := ps[i]
		row := Row{Line: p.line, Date: p.date, Type: p.grodtType, TypeValue: p.typeValue,
			InstrumentValue: p.instrumentValue, Currency: p.currency, PairIndex: -1}
		if p.feePresent && p.feeOK {
			if abs, ok := absString(p.fee); ok {
				row.Fee = abs
			}
		}
		if p.qtyOK {
			if abs, ok := absString(p.qty); ok {
				row.Quantity = abs
			}
		}
		if p.priceOK {
			if abs, ok := absString(p.price); ok {
				row.Price = abs
			}
		}
		if p.amountOK {
			if abs, ok := absString(p.amount); ok {
				row.Amount = abs
			}
		}
		if p.grodtType == "ignore" || m.Instruments[p.instrumentKey] == "ignore" {
			row.Status = StatusIgnored
			plan.Rows = append(plan.Rows, row)
			continue
		}
		if !p.dateOK {
			row.Status = StatusNoDate
			plan.Rows = append(plan.Rows, row)
			continue
		}
		if p.grodtType == "" {
			row.Status = StatusNoType
			plan.Rows = append(plan.Rows, row)
			continue
		}
		feeBad := p.feePresent && !p.feeOK
		switch p.grodtType {
		case "buy", "sell":
			if !p.qtyOK || !p.priceOK || feeBad {
				row.Status = StatusNoNumber
				plan.Rows = append(plan.Rows, row)
				continue
			}
			qty, _ := decimal.NewFromString(p.qty)
			qty = qty.Abs()
			if qty.IsZero() {
				row.Status = StatusZero
				plan.Rows = append(plan.Rows, row)
				continue
			}
			row.Quantity = qty.String()
			price, _ := decimal.NewFromString(p.price)
			row.Price = price.Abs().String()
			ins, ok := matchInstrument(m, ctx, p)
			if !ok {
				row.Status = StatusUnknownInstrument
				plan.Rows = append(plan.Rows, row)
				continue
			}
			row.InstrumentID, row.InstrumentSymbol = ins.ID, ins.Symbol
			if ins.Currency != "" && !strings.EqualFold(p.currency, ins.Currency) {
				row.Status = StatusWrongCurrency
				plan.Rows = append(plan.Rows, row)
				continue
			}
			if duplicateExisting(ctx.Existing, used, p.date, p.grodtType, ins.ID, qty.String(), "", "") {
				row.Status = StatusDuplicate
				plan.Rows = append(plan.Rows, row)
				continue
			}
			row.Status = StatusReady
			plan.Rows = append(plan.Rows, row)
			plan.Items = append(plan.Items, Item{
				Line: row.Line, Kind: p.grodtType, Date: p.date, InstrumentID: ins.ID,
				Quantity: qty.String(), Price: row.Price, Fee: row.Fee, Currency: p.currency,
			})
		case "deposit", "withdrawal":
			if !p.amountOK || feeBad {
				row.Status = StatusNoNumber
				plan.Rows = append(plan.Rows, row)
				continue
			}
			amount, _ := decimal.NewFromString(p.amount)
			amount = amount.Abs()
			row.Amount = amount.String()
			if duplicateExisting(ctx.Existing, used, p.date, p.grodtType, "", "", amount.String(), p.currency) {
				row.Status = StatusDuplicate
				plan.Rows = append(plan.Rows, row)
				continue
			}
			row.Status = StatusReady
			plan.Rows = append(plan.Rows, row)
			plan.Items = append(plan.Items, Item{
				Line: row.Line, Kind: p.grodtType, Date: p.date, Amount: amount.String(), Currency: p.currency,
			})
			if p.feePresent && p.feeOK {
				fee, _ := decimal.NewFromString(p.fee)
				fee = fee.Abs()
				if !fee.IsZero() {
					plan.Items = append(plan.Items, Item{Line: row.Line, Kind: "fee", Date: p.date,
						Amount: fee.String(), Currency: p.currency})
				}
			}
		case "income":
			if !p.amountOK || feeBad {
				row.Status = StatusNoNumber
				plan.Rows = append(plan.Rows, row)
				continue
			}
			amount, _ := decimal.NewFromString(p.amount)
			amount = amount.Abs()
			if p.amountCellEmpty && p.qtyOK && p.priceOK {
				qty, _ := decimal.NewFromString(p.qty)
				price, _ := decimal.NewFromString(p.price)
				amount = qty.Abs().Mul(price.Abs())
				row.Amount = amount.String()
			}
			fee := decimal.Zero
			if p.feePresent && p.feeOK {
				fee, _ = decimal.NewFromString(p.fee)
				fee = fee.Abs()
			}
			net := amount.Sub(fee)
			if !net.IsPositive() {
				row.Status = StatusZero
				plan.Rows = append(plan.Rows, row)
				continue
			}
			instrumentID := ""
			if p.instrumentValue != "" {
				ins, ok := matchInstrument(m, ctx, p)
				if !ok {
					row.Status = StatusUnknownInstrument
					plan.Rows = append(plan.Rows, row)
					continue
				}
				row.InstrumentID, row.InstrumentSymbol = ins.ID, ins.Symbol
				instrumentID = ins.ID
			}
			if duplicateExisting(ctx.Existing, used, p.date, "income", instrumentID, "", net.String(), p.currency) {
				row.Status = StatusDuplicate
				plan.Rows = append(plan.Rows, row)
				continue
			}
			row.Status = StatusReady
			plan.Rows = append(plan.Rows, row)
			plan.Items = append(plan.Items, Item{
				Line: row.Line, Kind: "income", Date: p.date, InstrumentID: instrumentID, Amount: net.String(),
				Currency: p.currency,
			})
		case "exchange":
			if !p.amountOK || feeBad {
				row.Status = StatusNoNumber
				plan.Rows = append(plan.Rows, row)
				continue
			}
			paired := i+1 < len(ps) && pairsExchange(p, ps[i+1])
			if !paired {
				row.Status = StatusUnpairedExchange
				plan.Rows = append(plan.Rows, row)
				continue
			}
			q := ps[i+1]
			row2 := Row{Line: q.line, Date: q.date, Type: "exchange", TypeValue: q.typeValue,
				InstrumentValue: q.instrumentValue, Currency: q.currency, PairIndex: i}
			if q.feePresent && q.feeOK {
				if abs, ok := absString(q.fee); ok {
					row2.Fee = abs
				}
			}
			if abs, ok := absString(q.amount); ok {
				row2.Amount = abs
			}
			a, _ := decimal.NewFromString(p.amount)
			b, _ := decimal.NewFromString(q.amount)
			out, in := &row, &row2
			outP, inP := p, q
			if b.IsNegative() != a.IsNegative() && b.IsNegative() {
				out, in = &row2, &row
				outP, inP = q, p
			}
			row.Out, row2.Out = false, false
			out.Out = true
			row.PairIndex, row2.PairIndex = i+1, i
			row.Type, row2.Type = "exchange", "exchange"
			outAmt, _ := decimal.NewFromString(outP.amount)
			inAmt, _ := decimal.NewFromString(inP.amount)
			outAmt, inAmt = outAmt.Abs(), inAmt.Abs()
			out.Amount, in.Amount = outAmt.String(), inAmt.String()
			dup := duplicateExchange(ctx.Existing, exchanges, used, outP.date, outAmt.String(), outP.currency,
				inAmt.String(), inP.currency)
			if dup {
				out.Status = StatusDuplicate
			} else {
				out.Status = StatusReady
			}
			in.Status = StatusPaired
			plan.Rows = append(plan.Rows, row, row2)
			if !dup {
				line := row.Line
				if row2.Line < line {
					line = row2.Line
				}
				plan.Items = append(plan.Items, Item{
					Line: line, Kind: "exchange", Date: outP.date, Amount: outAmt.String(), Currency: outP.currency,
					ToAmount: inAmt.String(), ToCurrency: inP.currency,
				})
				for _, fr := range []struct {
					row Row
					p   prelim
				}{{row, p}, {row2, q}} {
					if fr.p.feePresent && fr.p.feeOK {
						fee, _ := decimal.NewFromString(fr.p.fee)
						fee = fee.Abs()
						if !fee.IsZero() {
							plan.Items = append(plan.Items, Item{Line: fr.row.Line, Kind: "fee",
								Date: fr.row.Date, Amount: fee.String(), Currency: fr.row.Currency})
						}
					}
				}
			}
			i++
		default:
			row.Status = StatusNoType
			plan.Rows = append(plan.Rows, row)
		}
	}

	unknown := map[string]int{}
	var order []string
	for _, row := range plan.Rows {
		switch row.Status {
		case StatusReady:
			plan.Counts.Ready++
		case StatusDuplicate:
			plan.Counts.Duplicates++
		case StatusIgnored:
			plan.Counts.Ignored++
		case StatusPaired:
		default:
			plan.Counts.Problems++
			if row.Status == StatusUnknownInstrument {
				if _, ok := unknown[row.InstrumentValue]; !ok {
					order = append(order, row.InstrumentValue)
				}
				unknown[row.InstrumentValue]++
			}
		}
		if row.Type == "deposit" || row.Type == "withdrawal" {
			if row.Status != StatusIgnored {
				plan.Settlement = SettlementCash
			}
		}
	}
	plan.UnknownInstruments = make([]UnknownInstrument, 0, len(order))
	for _, value := range order {
		plan.UnknownInstruments = append(plan.UnknownInstruments, UnknownInstrument{Value: value, Count: unknown[value]})
	}
	return plan
}

// linesOf is the file line of row i: Lines when the table has them, else header line 2 plus i.
func linesOf(t Table, i int) int {
	if i < len(t.Lines) && t.Lines[i] > 0 {
		return t.Lines[i]
	}
	return i + 2
}

// pairsExchange says whether q, the row after an exchange row p, is an exchange on the same date in another currency.
func pairsExchange(p, q prelim) bool {
	return q.grodtType == "exchange" && q.dateOK && q.amountOK && !(q.feePresent && !q.feeOK) &&
		q.date == p.date && !strings.EqualFold(q.currency, p.currency)
}

// matchInstrument finds the instrument of a buy or sell row: the mapping's id when set, else the one user instrument
// whose symbol equals the raw value without regard to case.
func matchInstrument(m Mapping, ctx PlanContext, p prelim) (Instrument, bool) {
	if id := m.Instruments[p.instrumentKey]; id != "" {
		for _, ins := range ctx.Instruments {
			if ins.ID == id {
				return ins, true
			}
		}
		return Instrument{}, false
	}
	var found []Instrument
	for _, ins := range ctx.Instruments {
		if strings.EqualFold(strings.TrimSpace(ins.Symbol), p.instrumentValue) {
			found = append(found, ins)
		}
	}
	if len(found) == 1 {
		return found[0], true
	}
	return Instrument{}, false
}

// duplicateExisting checks whether an unused existing transaction matches a buy, sell, deposit, withdrawal or income
// row, and marks it used when one does.
func duplicateExisting(existing []Existing, used []bool, date, typ, instrument, quantity, amount, currency string) bool {
	for i, ex := range existing {
		if used[i] || ex.TransferID != "" {
			continue
		}
		if ex.Date != date || ex.Type != typ {
			continue
		}
		if typ == "buy" || typ == "sell" {
			if ex.InstrumentID == instrument && sameDecimal(ex.Quantity, quantity) {
				used[i] = true
				return true
			}
			continue
		}
		if typ == "income" && ex.InstrumentID != instrument {
			continue
		}
		if strings.EqualFold(ex.Currency, currency) && sameDecimal(ex.Amount, amount) {
			used[i] = true
			return true
		}
	}
	return false
}

// exchangePair is an existing exchange's two rows in Existing.
type exchangePair struct{ out, in int }

// exchangeGroups finds the existing account transactions that are the two rows of one exchange, in the order first
// met.
func exchangeGroups(existing []Existing) []exchangePair {
	var order []string
	indices := map[string][]int{}
	for i, ex := range existing {
		if ex.TransferID == "" {
			continue
		}
		if _, ok := indices[ex.TransferID]; !ok {
			order = append(order, ex.TransferID)
		}
		indices[ex.TransferID] = append(indices[ex.TransferID], i)
	}
	var pairs []exchangePair
	for _, id := range order {
		rows := indices[id]
		if len(rows) != 2 {
			continue
		}
		a, b := rows[0], rows[1]
		if existing[a].Type == "transferIn" {
			a, b = b, a
		}
		if existing[a].Type != "transferOut" || existing[b].Type != "transferIn" {
			continue
		}
		pairs = append(pairs, exchangePair{out: a, in: b})
	}
	return pairs
}

// duplicateExchange checks whether an unused existing exchange pair matches the row's date and out and in amounts and
// currencies, and marks its two rows used when one does.
func duplicateExchange(existing []Existing, pairs []exchangePair, used []bool, date, outAmount, outCurrency, inAmount, inCurrency string) bool {
	for _, pair := range pairs {
		if used[pair.out] || used[pair.in] {
			continue
		}
		out, in := existing[pair.out], existing[pair.in]
		if out.Date != date || in.Date != date {
			continue
		}
		if !strings.EqualFold(out.Currency, outCurrency) || !strings.EqualFold(in.Currency, inCurrency) {
			continue
		}
		if sameDecimal(out.Amount, outAmount) && sameDecimal(in.Amount, inAmount) {
			used[pair.out], used[pair.in] = true, true
			return true
		}
	}
	return false
}

// absString parses s as a decimal and returns its absolute value as text.
func absString(s string) (string, bool) {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return "", false
	}
	return d.Abs().String(), true
}

// sameDecimal says whether a and b are numbers of the same value.
func sameDecimal(a, b string) bool {
	da, errA := decimal.NewFromString(strings.TrimSpace(a))
	db, errB := decimal.NewFromString(strings.TrimSpace(b))
	return errA == nil && errB == nil && da.Equal(db)
}
