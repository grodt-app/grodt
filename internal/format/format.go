// Package format turns figures into the text a screen shows, in one of the supported number and date formats
// (api.Locales). Amounts go in as exact decimals and are rounded and written digit by digit, never through a
// float. The CLDR data comes from golang.org/x/text for currency symbols, and from the table locales, checked against
// the browser's Intl, for separators, patterns and month names: Go has no CLDR date formatting.
package format

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/shopspring/decimal"
	"golang.org/x/text/currency"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/grodt-app/grodt/internal/api"
)

// locale is how one of api.Locales writes numbers and dates, from CLDR as ICU 78 has it.
type locale struct {
	decimal, group string
	// grouping is the fewest integer digits that are grouped: 4, or 5 where CLDR's minimum grouping digits is 2.
	grouping int
	// symbolAfter puts a currency symbol after the amount, with a no-break space between; else it comes first.
	symbolAfter bool
	percent     string // written after the digits of a percentage
	months      [12]string
	// date is a fmt pattern of the medium date: [1] the day, [2] the month's name, [3] the year, [4] the month.
	date string
	// clock is a fmt pattern of the short time: [1] the hour 0-23, [2] the minute, [3] the hour 1-12, [4] AM or PM.
	clock    string
	dateTime string // between a date and its time
	// month is a fmt pattern of a month with its year: [1] the year, [2] the month's full name, of fullMonths.
	month      string
	fullMonths [12]string
}

const (
	nbsp  = " " // no-break space
	nnbsp = " " // narrow no-break space
)

var englishMonths = [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

var englishFullMonths = [12]string{"January", "February", "March", "April", "May", "June", "July", "August",
	"September", "October", "November", "December"}

var locales = map[string]locale{
	"en-GB": {decimal: ".", group: ",", grouping: 4, percent: "%",
		months: [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sept", "Oct", "Nov", "Dec"},
		date:   "%[1]d %[2]s %[3]d", clock: "%02[1]d:%02[2]d", dateTime: ", ",
		month: "%[2]s %[1]d", fullMonths: englishFullMonths},
	"en-US": {decimal: ".", group: ",", grouping: 4, percent: "%", months: englishMonths,
		date: "%[2]s %[1]d, %[3]d", clock: "%[3]d:%02[2]d %[4]s", dateTime: ", ",
		month: "%[2]s %[1]d", fullMonths: englishFullMonths},
	"fr-FR": {decimal: ",", group: nnbsp, grouping: 4, symbolAfter: true, percent: nbsp + "%",
		months: [12]string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."},
		date:   "%[1]d %[2]s %[3]d", clock: "%02[1]d:%02[2]d", dateTime: ", ",
		month: "%[2]s %[1]d", fullMonths: [12]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet",
			"août", "septembre", "octobre", "novembre", "décembre"}},
	"de-DE": {decimal: ",", group: ".", grouping: 4, symbolAfter: true, percent: nbsp + "%",
		date: "%02[1]d.%02[4]d.%[3]d", clock: "%02[1]d:%02[2]d", dateTime: ", ",
		month: "%[2]s %[1]d", fullMonths: [12]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli",
			"August", "September", "Oktober", "November", "Dezember"}},
	"hu-HU": {decimal: ",", group: nbsp, grouping: 5, symbolAfter: true, percent: "%",
		months: [12]string{"jan.", "febr.", "márc.", "ápr.", "máj.", "jún.", "júl.", "aug.", "szept.", "okt.", "nov.", "dec."},
		date:   "%[3]d. %[2]s %[1]d.", clock: "%[1]d:%02[2]d", dateTime: " ",
		month: "%[1]d. %[2]s", fullMonths: [12]string{"január", "február", "március", "április", "május", "június",
			"július", "augusztus", "szeptember", "október", "november", "december"}},
}

// Formatter writes figures in one locale. Get one with For.
type Formatter struct {
	l       locale
	printer *message.Printer // for currency symbols
}

// For returns the formatter of tag, a tag of api.Locales; any other gets api.DefaultLocale's.
func For(tag string) Formatter {
	l, ok := locales[tag]
	if !ok {
		tag, l = api.DefaultLocale, locales[api.DefaultLocale]
	}
	return Formatter{l: l, printer: message.NewPrinter(language.MustParse(tag))}
}

// FromAcceptLanguage returns the supported locale that an Accept-Language header asks for: in the header's order of
// preference, the first tag that is one of api.Locales, or failing that, the first of api.Locales in its language.
// Anything else, a missing or malformed header included, gets api.DefaultLocale. The web app's closestLocale picks
// from navigator.languages the same way.
func FromAcceptLanguage(header string) string {
	tags, _, err := language.ParseAcceptLanguage(header)
	if err != nil {
		return api.DefaultLocale
	}
	for _, t := range tags {
		if api.ValidLocale(t.String()) {
			return t.String()
		}
		base, c := t.Base()
		if c != language.Exact { // "*" or "und": Base only guesses
			continue
		}
		for _, l := range api.Locales {
			if b, _ := language.MustParse(l.Tag).Base(); b == base {
				return l.Tag
			}
		}
	}
	return api.DefaultLocale
}

// Number is d rounded half away from zero to places decimals, such as "1,234.50".
func (f Formatter) Number(d decimal.Decimal, places int32) string {
	sign, digits := f.digits(d, places, places, false)
	return sign + digits
}

// Money is amount rounded half away from zero to the minor unit of currency, a code of api.Currencies, with the
// currency's symbol: "€1,234.50", "-1 235 Ft".
func (f Formatter) Money(amount decimal.Decimal, currency string) string {
	minor := api.Minor(currency)
	return f.money(amount, currency, minor, minor, false)
}

// SignedMoney is Money with a plus sign on an amount above zero, for a gain or a change: "+€74.31". One that rounds to
// zero has no sign.
func (f Formatter) SignedMoney(amount decimal.Decimal, currency string) string {
	minor := api.Minor(currency)
	return f.money(amount, currency, minor, minor, true)
}

// Price is a unit price in currency: to 4 decimals, or the currency's minor unit when it has more, with the zeros past
// the minor unit trimmed: EUR 123.456789 is "€123.4568", EUR 12.5 "€12.50", HUF 15234.5 "15 234,5 Ft". The 8 decimals
// stored are not shown: 4 tell apart the prices of funds and of shares below a unit of their currency, as brokers show
// them, while a price that is a whole number of minor units reads like money.
func (f Formatter) Price(price decimal.Decimal, currency string) string {
	minor := api.Minor(currency)
	return f.money(price, currency, PricePlaces(currency), minor, false)
}

// SignedPrice is Price with a plus sign on a change above zero: "+€0.1235". One that rounds to zero has no sign.
func (f Formatter) SignedPrice(change decimal.Decimal, currency string) string {
	return f.money(change, currency, PricePlaces(currency), api.Minor(currency), true)
}

// PricePlaces are the decimals Price rounds to in currency: 4, or its minor unit when it has more.
func PricePlaces(currency string) int32 { return max(api.Minor(currency), 4) }

// Percent is a ratio as a percentage to 2 decimals, rounded half away from zero: 0.0421 is "4.21%" in en-GB.
func (f Formatter) Percent(ratio decimal.Decimal) string {
	sign, digits := f.digits(ratio.Shift(2), 2, 2, false)
	return sign + digits + f.l.percent
}

// SignedPercent is Percent with a plus sign on a ratio above zero, for a return: "+4.21%". One that rounds to zero has
// no sign.
func (f Formatter) SignedPercent(ratio decimal.Decimal) string {
	sign, digits := f.digits(ratio.Shift(2), 2, 2, true)
	return sign + digits + f.l.percent
}

// Points is a difference of two ratios in percentage points to 2 decimals, rounded half away from zero, with a plus
// sign above zero, for a drift from a target: 0.032 is "+3.20 pp" in en-GB, with a no-break space. One that rounds
// to zero has no sign.
func (f Formatter) Points(ratio decimal.Decimal) string {
	sign, digits := f.digits(ratio.Shift(2), 2, 2, true)
	return sign + digits + nbsp + "pp"
}

// Bytes is a size of n bytes in decimal units to a tenth, rounded half up, such as "23.4 kB" in en-GB and "23,4 kB" in
// hu-HU, or "999 B" under a kilobyte.
func (f Formatter) Bytes(n int64) string {
	if n < 1000 {
		return f.Number(decimal.NewFromInt(n), 0) + nbsp + "B"
	}
	unit, div := "GB", int64(1_000_000_000)
	if n < 999_950 {
		unit, div = "kB", 1000
	} else if n < 999_950_000 {
		unit, div = "MB", 1_000_000
	}
	tenths := (n*10 + div/2) / div
	return f.Number(decimal.New(tenths, -1), 1) + nbsp + unit
}

// Quantity is a number of units as stored, every decimal it has, with no trailing zeros: 1234.50000000 is "1,234.5".
func (f Formatter) Quantity(q decimal.Decimal) string {
	places := max(0, -q.Exponent())
	sign, digits := f.digits(q, places, 0, false)
	return sign + digits
}

// Date is a calendar date, YYYY-MM-DD as the ledger keeps it, as a medium date: "21 Nov 2026" in en-GB. Text that is
// not such a date is returned as it is.
func (f Formatter) Date(date string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return f.date(d)
}

// Month is the month of a calendar date, YYYY-MM-DD, with its year, as a list's heading: "November 2026" in en-GB,
// "2026. november" in hu-HU. Text that is not such a date is returned as it is.
func (f Formatter) Month(date string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return fmt.Sprintf(f.l.month, d.Year(), f.l.fullMonths[d.Month()-1])
}

// MonthName is the full name of the month of a calendar date, YYYY-MM-DD, alone: "December" in en-GB, "december" in
// hu-HU. Text that is not such a date is returned as it is.
func (f Formatter) MonthName(date string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return f.l.fullMonths[d.Month()-1]
}

// DateTime is an instant in the time zone loc, as a medium date and a short time: "21 Nov 2026, 14:05" in en-GB.
func (f Formatter) DateTime(t time.Time, loc *time.Location) string {
	t = t.In(loc)
	return f.date(t) + f.l.dateTime + f.clock(t)
}

// RelativeDateTime is t in the time zone loc, as DateTime writes it, with "Today", "Yesterday" or "Tomorrow" in place of
// the date when t is that day as now is: "Today, 03:30" in en-GB. The words are English in every locale, as the app's
// language is; only the date and the clock follow the locale.
func (f Formatter) RelativeDateTime(t time.Time, loc *time.Location, now time.Time) string {
	t, now = t.In(loc), now.In(loc)
	day := func(x time.Time) [3]int {
		y, m, d := x.Date()
		return [3]int{y, int(m), d}
	}
	switch day(t) {
	case day(now):
		return "Today" + f.l.dateTime + f.clock(t)
	case day(now.AddDate(0, 0, -1)):
		return "Yesterday" + f.l.dateTime + f.clock(t)
	case day(now.AddDate(0, 0, 1)):
		return "Tomorrow" + f.l.dateTime + f.clock(t)
	}
	return f.DateTime(t, loc)
}

// clock is t's short time in the locale: "14:05" in en-GB, "2:05 PM" in en-US.
func (f Formatter) clock(t time.Time) string {
	hour12, ampm := t.Hour()%12, "AM"
	if hour12 == 0 {
		hour12 = 12
	}
	if t.Hour() >= 12 {
		ampm = "PM"
	}
	return fmt.Sprintf(f.l.clock, t.Hour(), t.Minute(), hour12, ampm)
}

func (f Formatter) date(d time.Time) string {
	return fmt.Sprintf(f.l.date, d.Day(), f.l.months[d.Month()-1], d.Year(), int(d.Month()))
}

func (f Formatter) money(amount decimal.Decimal, code string, places, keep int32, signed bool) string {
	sign, digits := f.digits(amount, places, keep, signed)
	symbol := code
	if unit, err := currency.ParseISO(code); err == nil {
		symbol = f.printer.Sprint(currency.Symbol(unit))
	}
	if f.l.symbolAfter {
		return sign + digits + nbsp + symbol
	}
	// CLDR's currency spacing: a symbol that ends in a letter, such as "HUF", is kept apart from the digits.
	if last, _ := utf8.DecodeLastRuneInString(symbol); !unicode.IsSymbol(last) {
		symbol += nbsp
	}
	return sign + symbol + digits
}

// digits writes d without its sign, rounded half away from zero to places decimals, then with the trailing zeros
// trimmed down to keep decimals, in the locale's separators. sign is "-" when the rounded d is below zero, "+" when it
// is above and signed is set, else "".
func (f Formatter) digits(d decimal.Decimal, places, keep int32, signed bool) (sign, digits string) {
	d = d.Round(places)
	if d.IsNegative() {
		sign = "-"
	} else if signed && d.IsPositive() {
		sign = "+"
	}
	whole, fraction, _ := strings.Cut(d.Abs().StringFixed(places), ".")
	fraction = strings.TrimRight(fraction, "0")
	fraction += strings.Repeat("0", max(0, int(keep)-len(fraction)))
	var b strings.Builder
	for i, digit := range whole {
		if i > 0 && len(whole) >= f.l.grouping && (len(whole)-i)%3 == 0 {
			b.WriteString(f.l.group)
		}
		b.WriteRune(digit)
	}
	if fraction != "" {
		b.WriteString(f.l.decimal + fraction)
	}
	return sign, b.String()
}
