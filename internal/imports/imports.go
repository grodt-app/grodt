// Package imports reads a broker's CSV file, plans the ledger rows it means, and keeps the saved mapping of an account.
// The reading and planning are pure; the store is the only writer of import_mappings.
package imports

import (
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/grodt-app/grodt/internal/api"
)

// The messages of the files Read refuses, each on the field "file".
const (
	NoColumnsMessage   = "This file has no columns Grodt can read. Export a CSV from your broker."
	TooManyRowsMessage = "Import at most 5000 rows at once. Split the file."
	NoRowsMessage      = "This file has no rows."
)

// MaxRows is the most data rows an import takes.
const MaxRows = 5000

// Invalid is a refusal by field, keyed by the request field's path.
type Invalid map[string]string

func (e Invalid) Error() string { return fmt.Sprintf("invalid fields: %v", map[string]string(e)) }

// Columns names the header of each field, "" for none.
type Columns = api.ImportColumns

// Mapping is how a file's columns and raw values mean Grodt fields and types.
type Mapping = api.ImportMapping

// Table is a CSV file read: its trimmed headers, its data rows, and how they were read.
type Table struct {
	Headers      []string
	Rows         [][]string
	Lines        []int // the 1-based file line of each data row, the header being line 1
	Separator    string
	DecimalComma bool
}

var (
	commaNumber = regexp.MustCompile(`^[+-]?\d+(\.\d{3})*,\d+$`)
	pointNumber = regexp.MustCompile(`^[+-]?\d+(,\d{3})*\.\d+$`)
	commaShape  = regexp.MustCompile(`^[+-]?(?:\d+|\d{1,3}(?:\.\d{3})+)(?:,\d+)?$`)
	pointShape  = regexp.MustCompile(`^[+-]?(?:\d+|\d{1,3}(?:,\d{3})+)(?:\.\d+)?$`)

	isoDateRe     = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})(?:[T ].+)?$`)
	compactDateRe = regexp.MustCompile(`^(\d{4})(\d{2})(\d{2})$`)
	dotDateRe     = regexp.MustCompile(`^(\d{1,2})\.(\d{1,2})\.(\d{4})$`)
	dashDateRe    = regexp.MustCompile(`^(\d{1,2})-(\d{1,2})-(\d{4})$`)
	slashDateRe   = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})$`)
)

// Read reads a CSV file's text. A UTF-8 BOM is stripped, and a file that is not valid UTF-8 is read as Latin-1. The
// separator is the most frequent of ';', ',' and tab outside quotes on the header line. Blank lines are skipped and
// header names are trimmed. Its error is Invalid on "file" for a file it refuses.
func Read(file string) (Table, error) {
	text := strings.TrimPrefix(file, "\uFEFF")
	if !utf8.ValidString(text) {
		var b strings.Builder
		for _, c := range []byte(text) {
			b.WriteRune(rune(c))
		}
		text = b.String()
	}
	headerLine := ""
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			headerLine = line
			break
		}
	}
	sep := detectSeparator(headerLine)
	var records [][]string
	var lines []int
	if sep != "" {
		r := csv.NewReader(strings.NewReader(text))
		r.Comma = rune(sep[0])
		r.FieldsPerRecord = -1
		r.LazyQuotes = true
		for {
			rec, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return Table{}, Invalid{"file": NoColumnsMessage}
			}
			line, _ := r.FieldPos(0)
			trimmed := make([]string, len(rec))
			empty := true
			for i, cell := range rec {
				trimmed[i] = strings.TrimSpace(cell)
				if trimmed[i] != "" {
					empty = false
				}
			}
			if empty {
				continue
			}
			records = append(records, trimmed)
			lines = append(lines, line)
		}
	}
	if len(records) == 0 {
		return Table{}, Invalid{"file": NoColumnsMessage}
	}
	headers := records[0]
	if len(headers) < 2 {
		return Table{}, Invalid{"file": NoColumnsMessage}
	}
	width := len(headers)
	headerLineNo := lines[0]
	rows := make([][]string, 0, len(records)-1)
	rowLines := make([]int, 0, len(records)-1)
	for i := 1; i < len(records); i++ {
		cells := records[i]
		if len(cells) > width {
			cells = cells[:width]
		}
		for len(cells) < width {
			cells = append(cells, "")
		}
		rows = append(rows, cells)
		rowLines = append(rowLines, lines[i]-headerLineNo+1)
	}
	if len(rows) > MaxRows {
		return Table{}, Invalid{"file": TooManyRowsMessage}
	}
	if len(rows) == 0 {
		return Table{}, Invalid{"file": NoRowsMessage}
	}
	commaCount, pointCount := 0, 0
	for _, row := range rows {
		for _, cell := range row {
			if commaNumber.MatchString(cell) {
				commaCount++
			}
			if pointNumber.MatchString(cell) {
				pointCount++
			}
		}
	}
	return Table{
		Headers: headers, Rows: rows, Lines: rowLines, Separator: sep,
		DecimalComma: commaCount > pointCount,
	}, nil
}

// detectSeparator finds the most frequent of ';', ',' and tab outside quotes on line, "" for none.
func detectSeparator(line string) string {
	var semis, commas, tabs int
	quoted := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '"' {
			if quoted && i+1 < len(line) && line[i+1] == '"' {
				i++
			} else {
				quoted = !quoted
			}
		} else if !quoted {
			switch c {
			case ';':
				semis++
			case ',':
				commas++
			case '\t':
				tabs++
			}
		}
	}
	if semis == 0 && commas == 0 && tabs == 0 {
		return ""
	}
	if semis >= commas && semis >= tabs {
		return ";"
	}
	if commas >= tabs {
		return ","
	}
	return "\t"
}

// NormalizeDecimal reads raw as a number in the file's decimal style: surrounding spaces and a leading - or +, with
// thousands separators of the other style. It returns the number as written, without spaces or thousands separators,
// and false for anything else. A decimal-comma file reads , as the decimal point and . as the thousands separator;
// any other reads . as the decimal point and , as the thousands separator.
func NormalizeDecimal(raw string, decimalComma bool) (string, bool) {
	s := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, raw)
	s = strings.ReplaceAll(s, "−", "-")
	if s == "" {
		return "", false
	}
	if decimalComma {
		if !commaShape.MatchString(s) {
			return "", false
		}
		s = strings.ReplaceAll(s, ".", "")
		s = strings.Replace(s, ",", ".", 1)
	} else {
		if !pointShape.MatchString(s) {
			return "", false
		}
		s = strings.ReplaceAll(s, ",", "")
	}
	s = strings.TrimPrefix(s, "+")
	return s, true
}

// ParseDate reads a date in one of the formats import takes, order being "dmy" or "mdy" for dates with '/': a year
// first as YYYY-MM-DD (a time after T or a space is ignored) or YYYYMMDD, then D.M.YYYY, D-M-YYYY, D/M/YYYY or M/D/YYYY.
// It returns YYYY-MM-DD, and false for no date or one there is no such day.
func ParseDate(raw, order string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	var year, month, day int
	num := func(text string) int { n, _ := strconv.Atoi(text); return n }
	switch {
	case isoDateRe.MatchString(s):
		m := isoDateRe.FindStringSubmatch(s)
		year, month, day = num(m[1]), num(m[2]), num(m[3])
	case compactDateRe.MatchString(s):
		m := compactDateRe.FindStringSubmatch(s)
		year, month, day = num(m[1]), num(m[2]), num(m[3])
	case dotDateRe.MatchString(s):
		m := dotDateRe.FindStringSubmatch(s)
		year, month, day = num(m[3]), num(m[2]), num(m[1])
	case dashDateRe.MatchString(s):
		m := dashDateRe.FindStringSubmatch(s)
		year, month, day = num(m[3]), num(m[2]), num(m[1])
	case slashDateRe.MatchString(s):
		m := slashDateRe.FindStringSubmatch(s)
		year = num(m[3])
		if order == "mdy" {
			month, day = num(m[1]), num(m[2])
		} else {
			day, month = num(m[1]), num(m[2])
		}
	default:
		return "", false
	}
	if year < 1 || month < 1 || month > 12 || day < 1 || day > 31 {
		return "", false
	}
	// A calendar date round-trips through time.Date only when it exists.
	if !validDate(year, month, day) {
		return "", false
	}
	return fmt.Sprintf("%04d-%02d-%02d", year, month, day), true
}

// validDate says whether year-month-day is a day of the calendar.
func validDate(year, month, day int) bool {
	days := [13]int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	if month == 2 && (year%4 == 0 && (year%100 != 0 || year%400 == 0)) {
		return day <= 29
	}
	return day <= days[month]
}

// Fold lower-cases s, removes its accents and trims it.
func Fold(s string) string {
	decomposed := norm.NFD.String(s)
	var b strings.Builder
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.ToLower(strings.TrimSpace(b.String()))
}

var aliases = []struct {
	field   func(*Columns) *string
	aliases []string
}{
	{func(c *Columns) *string { return &c.Date }, []string{"datum", "date", "trade date"}},
	{func(c *Columns) *string { return &c.Type }, []string{"typ", "type", "action"}},
	{func(c *Columns) *string { return &c.Instrument }, []string{"isin", "symbol", "ticker"}},
	{func(c *Columns) *string { return &c.Quantity }, []string{"stuck", "quantity", "qty", "menge"}},
	{func(c *Columns) *string { return &c.Price }, []string{"kurs", "price"}},
	{func(c *Columns) *string { return &c.Fee }, []string{"gebuhr", "commission", "fee"}},
	{func(c *Columns) *string { return &c.Currency }, []string{"wahrung", "currency"}},
	{func(c *Columns) *string { return &c.Amount }, []string{"amount", "betrag", "total", "value", "wert"}},
}

// GuessMapping guesses a file's mapping: each column from its header's aliases (case- and accent-insensitive), the
// type values from their words, and the date order from its dates and decimal style.
func GuessMapping(t Table) Mapping {
	folded := make([]string, len(t.Headers))
	for i, h := range t.Headers {
		folded[i] = Fold(h)
	}
	var cols Columns
	for _, def := range aliases {
		for _, alias := range def.aliases {
			found := ""
			for i, h := range folded {
				if h == alias {
					found = t.Headers[i]
					break
				}
			}
			if found != "" {
				*def.field(&cols) = found
				break
			}
		}
	}
	m := Mapping{Columns: cols, Types: map[string]string{}, Instruments: map[string]string{}, DateOrder: GuessDateOrder(t)}
	for _, value := range TypeValues(t, m) {
		if typ := GuessType(value); typ != "" {
			m.Types[value] = typ
		}
	}
	return m
}

// GuessType guesses the Grodt type a raw type value means, "" when it names none.
func GuessType(raw string) string {
	switch Fold(raw) {
	case "kauf", "buy":
		return "buy"
	case "verkauf", "sell":
		return "sell"
	case "einzahlung", "deposit":
		return "deposit"
	case "auszahlung", "withdrawal":
		return "withdrawal"
	case "wechsel", "exchange":
		return "exchange"
	case "ignore":
		return "ignore"
	case "dividend", "dividends", "dividende", "ausschuttung", "income", "interest", "zinsen":
		return "income"
	default:
		return ""
	}
}

// GuessDateOrder guesses "mdy" only when some slash date's second part is above 12, or, with no part above 12, the
// file uses ',' as its separator and a decimal point; otherwise "dmy".
func GuessDateOrder(t Table) string {
	firstAbove, secondAbove := false, false
	for _, row := range t.Rows {
		for _, cell := range row {
			m := slashDateRe.FindStringSubmatch(strings.TrimSpace(cell))
			if m == nil {
				continue
			}
			a, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			if a > 12 {
				firstAbove = true
			}
			if b > 12 {
				secondAbove = true
			}
		}
	}
	if secondAbove {
		return "mdy"
	}
	if firstAbove {
		return "dmy"
	}
	if t.Separator == "," && !t.DecimalComma {
		return "mdy"
	}
	return "dmy"
}

// TypeValues returns the distinct non-empty trimmed raw values of the type column, in file order.
func TypeValues(t Table, m Mapping) []string {
	index := columnOf(t.Headers, m.Columns.Type)
	values := []string{}
	if index < 0 {
		return values
	}
	seen := map[string]bool{}
	for _, row := range t.Rows {
		value := strings.TrimSpace(row[index])
		if value != "" && !seen[value] {
			seen[value] = true
			values = append(values, value)
		}
	}
	return values
}

// InstrumentValues returns the distinct non-empty trimmed upper-cased raw values of the instrument column, in file
// order: the keys of Mapping.Instruments a file uses.
func InstrumentValues(t Table, m Mapping) []string {
	index := columnOf(t.Headers, m.Columns.Instrument)
	values := []string{}
	if index < 0 {
		return values
	}
	seen := map[string]bool{}
	for _, row := range t.Rows {
		value := strings.ToUpper(strings.TrimSpace(row[index]))
		if value != "" && !seen[value] {
			seen[value] = true
			values = append(values, value)
		}
	}
	return values
}

// ResolveMapping uses saved as it is, except a column whose header this file lacks falls back to the guess, a type
// value not in it is guessed, and a missing date order is guessed. A nil saved mapping is GuessMapping(t).
func ResolveMapping(t Table, saved *Mapping) Mapping {
	guess := GuessMapping(t)
	if saved == nil {
		return guess
	}
	out := *saved
	cols := saved.Columns
	has := map[string]bool{}
	for _, h := range t.Headers {
		has[h] = true
	}
	fallback := func(value *string, guessed string) {
		if *value != "" && !has[*value] {
			*value = guessed
		}
	}
	fallback(&cols.Date, guess.Columns.Date)
	fallback(&cols.Type, guess.Columns.Type)
	fallback(&cols.Instrument, guess.Columns.Instrument)
	fallback(&cols.Quantity, guess.Columns.Quantity)
	fallback(&cols.Price, guess.Columns.Price)
	fallback(&cols.Amount, guess.Columns.Amount)
	fallback(&cols.Fee, guess.Columns.Fee)
	fallback(&cols.Currency, guess.Columns.Currency)
	out.Columns = cols
	out.Types = map[string]string{}
	for k, v := range saved.Types {
		if v != "" {
			out.Types[k] = v
		}
	}
	for _, value := range TypeValues(t, out) {
		if out.Types[value] == "" {
			if typ := GuessType(value); typ != "" {
				out.Types[value] = typ
			}
		}
	}
	out.Instruments = map[string]string{}
	for k, v := range saved.Instruments {
		out.Instruments[k] = v
	}
	if out.DateOrder == "" {
		out.DateOrder = GuessDateOrder(t)
	}
	if out.DateOrder == "" {
		out.DateOrder = "dmy"
	}
	return out
}

// CheckMapping checks m against the headers of t: the required columns are chosen, a chosen header is in the file,
// each type value mapped is one of the six Grodt types, and the date order is "dmy" or "mdy". It returns the message
// for each field that breaks a rule, empty when the mapping is valid.
func CheckMapping(t Table, m Mapping) Invalid {
	fields := Invalid{}
	has := map[string]bool{}
	for _, h := range t.Headers {
		has[h] = true
	}
	checkColumn := func(field, header, label string, required bool) {
		key := "mapping.columns." + field
		if header == "" {
			if required {
				fields[key] = "Choose the " + label + " column."
			}
			return
		}
		if !has[header] {
			fields[key] = "This file has no column named " + header + "."
		}
	}
	buySell := false
	for _, typ := range m.Types {
		if typ == "buy" || typ == "sell" {
			buySell = true
			break
		}
	}
	checkColumn("date", m.Columns.Date, "Date", true)
	checkColumn("type", m.Columns.Type, "Type", true)
	checkColumn("instrument", m.Columns.Instrument, "Instrument", buySell)
	checkColumn("quantity", m.Columns.Quantity, "Quantity", buySell)
	checkColumn("price", m.Columns.Price, "Price", buySell)
	checkColumn("amount", m.Columns.Amount, "Amount", false)
	checkColumn("fee", m.Columns.Fee, "Fee", false)
	checkColumn("currency", m.Columns.Currency, "Currency", false)
	for _, typ := range m.Types {
		switch typ {
		case "buy", "sell", "deposit", "withdrawal", "exchange", "income", "ignore":
		default:
			fields["mapping.types"] = "Choose buy, sell, deposit, withdrawal, exchange, income or ignore for each type."
		}
	}
	if m.DateOrder != "dmy" && m.DateOrder != "mdy" {
		fields["mapping.dateOrder"] = "Choose day first or month first."
	}
	return fields
}

// columnOf returns the index of header in headers, -1 for "" or none.
func columnOf(headers []string, header string) int {
	if header == "" {
		return -1
	}
	for i, h := range headers {
		if h == header {
			return i
		}
	}
	return -1
}
