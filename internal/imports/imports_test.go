package imports

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func readSample(t *testing.T, name string) Table {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	table, err := Read(string(b))
	if err != nil {
		t.Fatalf("Read(%s) = %v", name, err)
	}
	return table
}

func wantFileError(t *testing.T, err error, message string) {
	t.Helper()
	var fields Invalid
	if !errors.As(err, &fields) || fields["file"] != message {
		t.Errorf("Read = %v, want a file error %q", err, message)
	}
}

func TestReadSeparatorsAndQuoting(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, file, sep string
		headers         []string
		rows            [][]string
	}{
		{"semicolons", "Datum;Typ\n15.01.2024;Kauf\n", ";", []string{"Datum", "Typ"},
			[][]string{{"15.01.2024", "Kauf"}}},
		{"commas", "Date,Type\n2024-01-15,Buy\n", ",", []string{"Date", "Type"},
			[][]string{{"2024-01-15", "Buy"}}},
		{"tab", "Date\tType\n2024-01-15\tBuy\n", "\t", []string{"Date", "Type"},
			[][]string{{"2024-01-15", "Buy"}}},
		{"semicolon inside a quoted field", "Datum;Typ\n15.01.2024;\"Kauf;Teil\"\n", ";", []string{"Datum", "Typ"},
			[][]string{{"15.01.2024", "Kauf;Teil"}}},
		{"quoted newline inside a field", "Datum;Typ\n15.01.2024;\"Kauf\nTeil\"\n", ";", []string{"Datum", "Typ"},
			[][]string{{"15.01.2024", "Kauf\nTeil"}}},
		{"UTF-8 BOM", "\uFEFFDatum;Typ\n15.01.2024;Kauf\n", ";", []string{"Datum", "Typ"},
			[][]string{{"15.01.2024", "Kauf"}}},
		{"trimmed headers and cells and skipped blank lines", "\n Datum ; Typ \n\n 15.01.2024 ; Kauf \n", ";",
			[]string{"Datum", "Typ"}, [][]string{{"15.01.2024", "Kauf"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table, err := Read(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			if table.Separator != tc.sep || strings.Join(table.Headers, "|") != strings.Join(tc.headers, "|") ||
				len(table.Rows) != len(tc.rows) || len(table.Rows[0]) != len(tc.rows[0]) {
				t.Fatalf("Read = %+v, want separator %q, headers %v, rows %v", table, tc.sep, tc.headers, tc.rows)
			}
			for i := range tc.rows {
				if strings.Join(table.Rows[i], "|") != strings.Join(tc.rows[i], "|") {
					t.Errorf("row %d = %v, want %v", i, table.Rows[i], tc.rows[i])
				}
			}
		})
	}
}

func TestReadLatin1(t *testing.T) {
	t.Parallel()
	raw := []byte("Datum;Geb\xfchr\n15.01.2024;1,00\n")
	table, err := Read(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if table.Headers[1] != "Gebühr" {
		t.Errorf("header = %q, want Gebühr", table.Headers[1])
	}
	if !table.DecimalComma {
		t.Errorf("DecimalComma = false, want true")
	}
}

func TestReadRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, file, message string
	}{
		{"empty file", "", NoColumnsMessage},
		{"header only", "Datum;Typ\n", NoRowsMessage},
		{"one column", "Datum\n15.01.2024\n", NoColumnsMessage},
		{"broken PDF", "%PDF-1.7\n1 0 obj\n", NoColumnsMessage},
		{"5001 rows", "A,B\n" + strings.Repeat("1,2\n", MaxRows+1), TooManyRowsMessage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Read(tc.file)
			if err == nil {
				t.Fatal("Read = nil, want a refusal")
			}
			wantFileError(t, err, tc.message)
		})
	}
}

func TestReadAccepts5000Rows(t *testing.T) {
	t.Parallel()
	table, err := Read("A,B\n" + strings.Repeat("1,2\n", MaxRows))
	if err != nil || len(table.Rows) != MaxRows {
		t.Fatalf("Read 5000 rows = %d rows, %v; want 5000", len(table.Rows), err)
	}
}

func TestNormalizeDecimal(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		raw          string
		decimalComma bool
		want         string
		ok           bool
	}{
		{"1.234,56", true, "1234.56", true},
		{"1,234.56", false, "1234.56", true},
		{"12,5", true, "12.5", true},
		{"-3", false, "-3", true},
		{"abc", false, "", false},
		{"100.10", false, "100.10", true},
		{" +1 234,50 ", true, "1234.50", true},
		{"12,5", true, "12.5", true},
		{"", false, "", false},
		{"1..2", true, "", false},
		{"1.2.3,4", true, "", false},
		{"12.34,5", true, "", false},
		{"1.234.567,89", true, "1234567.89", true},
		{"1,,2", false, "", false},
		{"12,34.5", false, "", false},
		{"1,234,567.89", false, "1234567.89", true},
		{".5", false, "", false},
		{"5.", false, "", false},
	} {
		got, ok := NormalizeDecimal(tc.raw, tc.decimalComma)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeDecimal(%q, %t) = %q, %t; want %q, %t", tc.raw, tc.decimalComma, got, ok, tc.want, tc.ok)
		}
	}
}

func TestParseDate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		raw, order, want string
		ok               bool
	}{
		{"2024-01-15", "dmy", "2024-01-15", true},
		{"2024-01-15T10:23:11Z", "dmy", "2024-01-15", true},
		{"2024-01-15 10:23:11", "dmy", "2024-01-15", true},
		{"20240115", "dmy", "2024-01-15", true},
		{"15.1.2024", "dmy", "2024-01-15", true},
		{"15-01-2024", "dmy", "2024-01-15", true},
		{"03/04/2024", "dmy", "2024-04-03", true},
		{"03/04/2024", "mdy", "2024-03-04", true},
		{"31.02.2024", "dmy", "", false},
		{"", "dmy", "", false},
	} {
		got, ok := ParseDate(tc.raw, tc.order)
		if got != tc.want || ok != tc.ok {
			t.Errorf("ParseDate(%q, %q) = %q, %t; want %q, %t", tc.raw, tc.order, got, ok, tc.want, tc.ok)
		}
	}
}

func TestGuessDateOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		t    Table
		want string
	}{
		{"second part above 12 is mdy", Table{Separator: ";", Rows: [][]string{{"03/25/2024"}, {"03/04/2024"}}}, "mdy"},
		{"first part above 12 is dmy", Table{Separator: ";", Rows: [][]string{{"31/01/2024"}}}, "dmy"},
		{"slash date ambiguous with comma separator and point decimal is mdy",
			Table{Separator: ",", Rows: [][]string{{"03/04/2024"}}}, "mdy"},
		{"slash date ambiguous with semicolon is dmy", Table{Separator: ";", Rows: [][]string{{"03/04/2024"}}}, "dmy"},
		{"no slash date with comma separator and point decimal is mdy",
			Table{Separator: ",", Rows: [][]string{{"2024-01-15"}}}, "mdy"},
		{"no slash date with semicolon is dmy", Table{Separator: ";", Rows: [][]string{{"2024-01-15"}}}, "dmy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := GuessDateOrder(tc.t); got != tc.want {
				t.Errorf("GuessDateOrder = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGuessMappingOnSamples(t *testing.T) {
	t.Parallel()
	t.Run("broker-de", func(t *testing.T) {
		t.Parallel()
		table := readSample(t, "broker-de.csv")
		if !table.DecimalComma || table.Separator != ";" {
			t.Fatalf("read separator %q, decimal comma %t; want ; and true", table.Separator, table.DecimalComma)
		}
		m := GuessMapping(table)
		want := Columns{Date: "Datum", Type: "Typ", Instrument: "ISIN", Quantity: "Stück", Price: "Kurs",
			Amount: "", Fee: "Gebühr", Currency: "Währung"}
		if m.Columns != want {
			t.Errorf("columns = %+v, want %+v", m.Columns, want)
		}
		if m.DateOrder != "dmy" || m.Types["Kauf"] != "buy" || m.Types["Verkauf"] != "sell" ||
			m.Types["Einzahlung"] != "deposit" || m.Types["Wechsel"] != "exchange" {
			t.Errorf("mapping = %+v, want dmy and the German type words", m)
		}
	})
	t.Run("broker-en", func(t *testing.T) {
		t.Parallel()
		table := readSample(t, "broker-en.csv")
		if table.DecimalComma {
			t.Fatal("DecimalComma = true, want false")
		}
		m := GuessMapping(table)
		want := Columns{Date: "Trade Date", Type: "Action", Instrument: "Symbol", Quantity: "Quantity",
			Price: "Price", Amount: "", Fee: "Commission", Currency: "Currency"}
		if m.Columns != want {
			t.Errorf("columns = %+v, want %+v", m.Columns, want)
		}
		if m.DateOrder != "mdy" || m.Types["BUY"] != "buy" || m.Types["SELL"] != "sell" {
			t.Errorf("mapping = %+v, want mdy and BUY/SELL", m)
		}
	})
}

func TestGuessTypeAndAliases(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{
		"Kauf": "buy", "buy": "buy", "Verkauf": "sell", "Einzahlung": "deposit", "Auszahlung": "withdrawal",
		"Wechsel": "exchange", "Ignore": "ignore", "ignore": "ignore",
		"Dividend": "income", "dividends": "income", "Dividende": "income", "Ausschüttung": "income",
		"Income": "income", "Interest": "income", "Zinsen": "income", "sonstiges": "",
	} {
		if got := GuessType(raw); got != want {
			t.Errorf("GuessType(%q) = %q, want %q", raw, got, want)
		}
	}
	table, err := Read("Datum;Betrag\n15.01.2024;10\n")
	if err != nil {
		t.Fatal(err)
	}
	if m := GuessMapping(table); m.Columns.Amount != "Betrag" {
		t.Errorf("amount column = %q, want Betrag", m.Columns.Amount)
	}
}

func TestResolveMappingFallsBackAndGuessesNewTypes(t *testing.T) {
	t.Parallel()
	table, err := Read("Date;Type;Symbol\n2024-01-15;Buy;VWCE\n")
	if err != nil {
		t.Fatal(err)
	}
	saved := &Mapping{
		Columns:     Columns{Date: "Datum", Type: "Type", Instrument: "Symbol"},
		Types:       map[string]string{"Old": "sell"},
		Instruments: map[string]string{"OLD": "old-id"},
		DateOrder:   "dmy",
	}
	m := ResolveMapping(table, saved)
	if m.Columns.Date != "Date" || m.Columns.Type != "Type" || m.Columns.Instrument != "Symbol" ||
		m.Columns.Quantity != "" || m.Columns.Price != "" {
		t.Errorf("columns = %+v, want missing Date guessed and unmapped Quantity/Price empty", m.Columns)
	}
	if m.Types["Old"] != "sell" || m.Types["Buy"] != "buy" {
		t.Errorf("types = %v, want saved Old kept and Buy guessed", m.Types)
	}
	if m.Instruments["OLD"] != "old-id" || m.DateOrder != "dmy" {
		t.Errorf("mapping = %+v, want saved instrument and date order", m)
	}
}

func TestCheckMapping(t *testing.T) {
	t.Parallel()
	table := Table{Headers: []string{"Date", "Type", "Symbol", "Quantity", "Price", "Fee", "Currency"}}
	valid := Mapping{
		Columns: Columns{Date: "Date", Type: "Type", Instrument: "Symbol", Quantity: "Quantity", Price: "Price",
			Fee: "Fee", Currency: "Currency"},
		Types: map[string]string{"Buy": "buy"}, Instruments: map[string]string{}, DateOrder: "dmy",
	}
	with := func(change func(*Mapping)) Mapping {
		m := Mapping{Columns: valid.Columns, Types: map[string]string{"Buy": "buy"},
			Instruments: map[string]string{}, DateOrder: "dmy"}
		change(&m)
		return m
	}
	for _, tc := range []struct {
		name    string
		m       Mapping
		field   string
		message string
	}{
		{"choose the date column", with(func(m *Mapping) { m.Columns.Date = "" }),
			"mapping.columns.date", "Choose the Date column."},
		{"choose the type column", with(func(m *Mapping) { m.Columns.Type = "" }),
			"mapping.columns.type", "Choose the Type column."},
		{"choose the instrument column for buy or sell", with(func(m *Mapping) { m.Columns.Instrument = "" }),
			"mapping.columns.instrument", "Choose the Instrument column."},
		{"choose the quantity column for buy or sell", with(func(m *Mapping) { m.Columns.Quantity = "" }),
			"mapping.columns.quantity", "Choose the Quantity column."},
		{"choose the price column for buy or sell", with(func(m *Mapping) { m.Columns.Price = "" }),
			"mapping.columns.price", "Choose the Price column."},
		{"a column the file lacks", with(func(m *Mapping) { m.Columns.Fee = "Gebühr" }),
			"mapping.columns.fee", "This file has no column named Gebühr."},
		{"a type value outside the six", with(func(m *Mapping) { m.Types["Buy"] = "trade" }),
			"mapping.types", "Choose buy, sell, deposit, withdrawal, exchange, income or ignore for each type."},
		{"a date order not dmy or mdy", with(func(m *Mapping) { m.DateOrder = "ymd" }),
			"mapping.dateOrder", "Choose day first or month first."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := CheckMapping(table, tc.m)
			if len(got) != 1 || got[tc.field] != tc.message {
				t.Errorf("CheckMapping = %v, want %s = %q", got, tc.field, tc.message)
			}
		})
	}
	t.Run("a valid mapping passes", func(t *testing.T) {
		t.Parallel()
		if got := CheckMapping(table, valid); len(got) != 0 {
			t.Errorf("CheckMapping = %v, want no errors", got)
		}
	})
	t.Run("a mapping with a type mapped to income is valid", func(t *testing.T) {
		t.Parallel()
		m := with(func(m *Mapping) { m.Types["Dividend"] = "income" })
		if got := CheckMapping(table, m); len(got) != 0 {
			t.Errorf("CheckMapping = %v, want no errors", got)
		}
	})
	t.Run("a cash-only mapping needs no instrument, quantity or price", func(t *testing.T) {
		t.Parallel()
		m := Mapping{Columns: Columns{Date: "Date", Type: "Type"}, Types: map[string]string{"Deposit": "deposit"},
			Instruments: map[string]string{}, DateOrder: "dmy"}
		if got := CheckMapping(table, m); len(got) != 0 {
			t.Errorf("CheckMapping = %v, want no errors", got)
		}
	})
}
