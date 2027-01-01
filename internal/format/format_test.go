package format

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
)

// The expected text is what the browser's Intl (Node 24, ICU 78) writes for the same value, except that an amount
// that rounds to zero has no minus sign here.
func TestFormatter(t *testing.T) {
	budapest, err := time.LoadLocation("Europe/Budapest")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ locale, call, want string }{
		{"en-GB", "Money 1234.5 EUR", "€1,234.50"},
		{"en-GB", "Money -1234.5 HUF", "-HUF\u00a01,235"},
		{"en-GB", "Money 1234567.891 USD", "US$1,234,567.89"},
		{"en-GB", "Money 0.005 GBP", "£0.01"},
		{"en-GB", "Money -0.004 EUR", "€0.00"},
		{"en-GB", "Money 12 CHF", "CHF\u00a012.00"},
		{"en-GB", "Money 98765 JPY", "JP¥98,765"},
		{"en-GB", "Money 12345 HUF", "HUF\u00a012,345"},
		{"en-GB", "SignedMoney 74.31 EUR", "+€74.31"},
		{"en-GB", "SignedMoney -74.315 EUR", "-€74.32"},
		{"en-GB", "SignedMoney 0.001 EUR", "€0.00"},
		{"en-GB", "SignedMoney 1500 HUF", "+HUF\u00a01,500"},
		{"en-GB", "Price 123.456789 EUR", "€123.4568"},
		{"en-GB", "Price 12.5 EUR", "€12.50"},
		{"en-GB", "Price 15234.5 HUF", "HUF\u00a015,234.5"},
		{"en-GB", "Price 0.12345678 USD", "US$0.1235"},
		{"en-GB", "Price 1234 JPY", "JP¥1,234"},
		{"en-GB", "SignedPrice 0.12345 EUR", "+€0.1235"},
		{"en-GB", "SignedPrice -1.5 EUR", "-€1.50"},
		{"en-GB", "SignedPrice 0.00004 EUR", "€0.00"},
		{"en-GB", "Percent 0.0421", "4.21%"},
		{"en-GB", "Percent -0.12345", "-12.35%"},
		{"en-GB", "Percent 1.5", "150.00%"},
		{"en-GB", "SignedPercent 0.0421", "+4.21%"},
		{"en-GB", "SignedPercent -0.0421", "-4.21%"},
		{"en-GB", "SignedPercent 0.00004", "0.00%"},
		{"en-GB", "Quantity 1234.50000000", "1,234.5"},
		{"en-GB", "Quantity 12345", "12,345"},
		{"en-GB", "Quantity 0.00000001", "0.00000001"},
		{"en-GB", "Quantity -3", "-3"},
		{"en-GB", "Number 1234.5 2", "1,234.50"},
		{"en-GB", "Number 1234 0", "1,234"},
		{"en-GB", "Number 1234567 0", "1,234,567"},
		{"en-GB", "Date 2026-11-21", "21 Nov 2026"},
		{"en-GB", "Date 2026-09-05", "5 Sept 2026"},
		{"en-GB", "Date 2026-03-01", "1 Mar 2026"},
		{"en-GB", "DateTime 2026-11-21T13:05:00Z", "21 Nov 2026, 14:05"},
		{"en-GB", "DateTime 2026-07-01T07:09:00Z", "1 Jul 2026, 09:09"},
		{"en-GB", "DateTime 2026-01-31T23:30:00Z", "1 Feb 2026, 00:30"},
		{"en-US", "Money 1234.5 EUR", "€1,234.50"},
		{"en-US", "Money -1234.5 HUF", "-HUF\u00a01,235"},
		{"en-US", "Money 1234567.891 USD", "$1,234,567.89"},
		{"en-US", "Money 0.005 GBP", "£0.01"},
		{"en-US", "Money -0.004 EUR", "€0.00"},
		{"en-US", "Money 12 CHF", "CHF\u00a012.00"},
		{"en-US", "Money 98765 JPY", "¥98,765"},
		{"en-US", "Money 12345 HUF", "HUF\u00a012,345"},
		{"en-US", "SignedMoney 74.31 EUR", "+€74.31"},
		{"en-US", "SignedMoney -74.315 EUR", "-€74.32"},
		{"en-US", "SignedMoney 0.001 EUR", "€0.00"},
		{"en-US", "SignedMoney 1500 HUF", "+HUF\u00a01,500"},
		{"en-US", "Price 123.456789 EUR", "€123.4568"},
		{"en-US", "Price 12.5 EUR", "€12.50"},
		{"en-US", "Price 15234.5 HUF", "HUF\u00a015,234.5"},
		{"en-US", "Price 0.12345678 USD", "$0.1235"},
		{"en-US", "Price 1234 JPY", "¥1,234"},
		{"en-US", "Percent 0.0421", "4.21%"},
		{"en-US", "Percent -0.12345", "-12.35%"},
		{"en-US", "Percent 1.5", "150.00%"},
		{"en-US", "SignedPercent 0.0421", "+4.21%"},
		{"en-US", "SignedPercent -0.0421", "-4.21%"},
		{"en-US", "SignedPercent 0.00004", "0.00%"},
		{"en-US", "Quantity 1234.50000000", "1,234.5"},
		{"en-US", "Quantity 12345", "12,345"},
		{"en-US", "Quantity 0.00000001", "0.00000001"},
		{"en-US", "Quantity -3", "-3"},
		{"en-US", "Number 1234.5 2", "1,234.50"},
		{"en-US", "Number 1234 0", "1,234"},
		{"en-US", "Number 1234567 0", "1,234,567"},
		{"en-US", "Date 2026-11-21", "Nov 21, 2026"},
		{"en-US", "Date 2026-09-05", "Sep 5, 2026"},
		{"en-US", "Date 2026-03-01", "Mar 1, 2026"},
		{"en-US", "DateTime 2026-11-21T13:05:00Z", "Nov 21, 2026, 2:05 PM"},
		{"en-US", "DateTime 2026-07-01T07:09:00Z", "Jul 1, 2026, 9:09 AM"},
		{"en-US", "DateTime 2026-01-31T23:30:00Z", "Feb 1, 2026, 12:30 AM"},
		{"fr-FR", "Money 1234.5 EUR", "1\u202f234,50\u00a0€"},
		{"fr-FR", "Money -1234.5 HUF", "-1\u202f235\u00a0HUF"},
		{"fr-FR", "Money 1234567.891 USD", "1\u202f234\u202f567,89\u00a0$US"},
		{"fr-FR", "Money 0.005 GBP", "0,01\u00a0£GB"},
		{"fr-FR", "Money -0.004 EUR", "0,00\u00a0€"},
		{"fr-FR", "Money 12 CHF", "12,00\u00a0CHF"},
		{"fr-FR", "Money 98765 JPY", "98\u202f765\u00a0JPY"},
		{"fr-FR", "Money 12345 HUF", "12\u202f345\u00a0HUF"},
		{"fr-FR", "SignedMoney 74.31 EUR", "+74,31\u00a0€"},
		{"fr-FR", "SignedMoney -74.315 EUR", "-74,32\u00a0€"},
		{"fr-FR", "SignedMoney 0.001 EUR", "0,00\u00a0€"},
		{"fr-FR", "SignedMoney 1500 HUF", "+1\u202f500\u00a0HUF"},
		{"fr-FR", "Price 123.456789 EUR", "123,4568\u00a0€"},
		{"fr-FR", "Price 12.5 EUR", "12,50\u00a0€"},
		{"fr-FR", "Price 15234.5 HUF", "15\u202f234,5\u00a0HUF"},
		{"fr-FR", "Price 0.12345678 USD", "0,1235\u00a0$US"},
		{"fr-FR", "Price 1234 JPY", "1\u202f234\u00a0JPY"},
		{"fr-FR", "Percent 0.0421", "4,21\u00a0%"},
		{"fr-FR", "Percent -0.12345", "-12,35\u00a0%"},
		{"fr-FR", "Percent 1.5", "150,00\u00a0%"},
		{"fr-FR", "SignedPercent 0.0421", "+4,21\u00a0%"},
		{"fr-FR", "SignedPercent -0.0421", "-4,21\u00a0%"},
		{"fr-FR", "SignedPercent 0.00004", "0,00\u00a0%"},
		{"fr-FR", "Quantity 1234.50000000", "1\u202f234,5"},
		{"fr-FR", "Quantity 12345", "12\u202f345"},
		{"fr-FR", "Quantity 0.00000001", "0,00000001"},
		{"fr-FR", "Quantity -3", "-3"},
		{"fr-FR", "Number 1234.5 2", "1\u202f234,50"},
		{"fr-FR", "Number 1234 0", "1\u202f234"},
		{"fr-FR", "Number 1234567 0", "1\u202f234\u202f567"},
		{"fr-FR", "Date 2026-11-21", "21 nov. 2026"},
		{"fr-FR", "Date 2026-09-05", "5 sept. 2026"},
		{"fr-FR", "Date 2026-03-01", "1 mars 2026"},
		{"fr-FR", "DateTime 2026-11-21T13:05:00Z", "21 nov. 2026, 14:05"},
		{"fr-FR", "DateTime 2026-07-01T07:09:00Z", "1 juil. 2026, 09:09"},
		{"fr-FR", "DateTime 2026-01-31T23:30:00Z", "1 févr. 2026, 00:30"},
		{"de-DE", "Money 1234.5 EUR", "1.234,50\u00a0€"},
		{"de-DE", "Money -1234.5 HUF", "-1.235\u00a0HUF"},
		{"de-DE", "Money 1234567.891 USD", "1.234.567,89\u00a0$"},
		{"de-DE", "Money 0.005 GBP", "0,01\u00a0£"},
		{"de-DE", "Money -0.004 EUR", "0,00\u00a0€"},
		{"de-DE", "Money 12 CHF", "12,00\u00a0CHF"},
		{"de-DE", "Money 98765 JPY", "98.765\u00a0¥"},
		{"de-DE", "Money 12345 HUF", "12.345\u00a0HUF"},
		{"de-DE", "SignedMoney 74.31 EUR", "+74,31\u00a0€"},
		{"de-DE", "SignedMoney -74.315 EUR", "-74,32\u00a0€"},
		{"de-DE", "SignedMoney 0.001 EUR", "0,00\u00a0€"},
		{"de-DE", "SignedMoney 1500 HUF", "+1.500\u00a0HUF"},
		{"de-DE", "Price 123.456789 EUR", "123,4568\u00a0€"},
		{"de-DE", "Price 12.5 EUR", "12,50\u00a0€"},
		{"de-DE", "Price 15234.5 HUF", "15.234,5\u00a0HUF"},
		{"de-DE", "Price 0.12345678 USD", "0,1235\u00a0$"},
		{"de-DE", "Price 1234 JPY", "1.234\u00a0¥"},
		{"de-DE", "Percent 0.0421", "4,21\u00a0%"},
		{"de-DE", "Percent -0.12345", "-12,35\u00a0%"},
		{"de-DE", "Percent 1.5", "150,00\u00a0%"},
		{"de-DE", "SignedPercent 0.0421", "+4,21\u00a0%"},
		{"de-DE", "SignedPercent -0.0421", "-4,21\u00a0%"},
		{"de-DE", "SignedPercent 0.00004", "0,00\u00a0%"},
		{"de-DE", "Quantity 1234.50000000", "1.234,5"},
		{"de-DE", "Quantity 12345", "12.345"},
		{"de-DE", "Quantity 0.00000001", "0,00000001"},
		{"de-DE", "Quantity -3", "-3"},
		{"de-DE", "Number 1234.5 2", "1.234,50"},
		{"de-DE", "Number 1234 0", "1.234"},
		{"de-DE", "Number 1234567 0", "1.234.567"},
		{"de-DE", "Date 2026-11-21", "21.11.2026"},
		{"de-DE", "Date 2026-09-05", "05.09.2026"},
		{"de-DE", "Date 2026-03-01", "01.03.2026"},
		{"de-DE", "DateTime 2026-11-21T13:05:00Z", "21.11.2026, 14:05"},
		{"de-DE", "DateTime 2026-07-01T07:09:00Z", "01.07.2026, 09:09"},
		{"de-DE", "DateTime 2026-01-31T23:30:00Z", "01.02.2026, 00:30"},
		{"hu-HU", "Money 1234.5 EUR", "1234,50\u00a0EUR"},
		{"hu-HU", "Money -1234.5 HUF", "-1235\u00a0Ft"},
		{"hu-HU", "Money 1234567.891 USD", "1\u00a0234\u00a0567,89\u00a0USD"},
		{"hu-HU", "Money 0.005 GBP", "0,01\u00a0GBP"},
		{"hu-HU", "Money -0.004 EUR", "0,00\u00a0EUR"},
		{"hu-HU", "Money 12 CHF", "12,00\u00a0CHF"},
		{"hu-HU", "Money 98765 JPY", "98\u00a0765\u00a0¥"},
		{"hu-HU", "Money 12345 HUF", "12\u00a0345\u00a0Ft"},
		{"hu-HU", "SignedMoney 74.31 EUR", "+74,31\u00a0EUR"},
		{"hu-HU", "SignedMoney -74.315 EUR", "-74,32\u00a0EUR"},
		{"hu-HU", "SignedMoney 0.001 EUR", "0,00\u00a0EUR"},
		{"hu-HU", "SignedMoney 1500 HUF", "+1500\u00a0Ft"},
		{"hu-HU", "Price 123.456789 EUR", "123,4568\u00a0EUR"},
		{"hu-HU", "Price 12.5 EUR", "12,50\u00a0EUR"},
		{"hu-HU", "Price 15234.5 HUF", "15\u00a0234,5\u00a0Ft"},
		{"hu-HU", "Price 0.12345678 USD", "0,1235\u00a0USD"},
		{"hu-HU", "Price 1234 JPY", "1234\u00a0¥"},
		{"hu-HU", "SignedPrice 0.12345 EUR", "+0,1235\u00a0EUR"},
		{"hu-HU", "Percent 0.0421", "4,21%"},
		{"hu-HU", "Percent -0.12345", "-12,35%"},
		{"hu-HU", "Percent 1.5", "150,00%"},
		{"hu-HU", "SignedPercent 0.0421", "+4,21%"},
		{"hu-HU", "SignedPercent -0.0421", "-4,21%"},
		{"hu-HU", "SignedPercent 0.00004", "0,00%"},
		{"hu-HU", "Quantity 1234.50000000", "1234,5"},
		{"hu-HU", "Quantity 12345", "12\u00a0345"},
		{"hu-HU", "Quantity 0.00000001", "0,00000001"},
		{"hu-HU", "Quantity -3", "-3"},
		{"hu-HU", "Number 1234.5 2", "1234,50"},
		{"hu-HU", "Number 1234 0", "1234"},
		{"hu-HU", "Number 1234567 0", "1\u00a0234\u00a0567"},
		{"hu-HU", "Date 2026-11-21", "2026. nov. 21."},
		{"hu-HU", "Date 2026-09-05", "2026. szept. 5."},
		{"hu-HU", "Date 2026-03-01", "2026. márc. 1."},
		{"hu-HU", "DateTime 2026-11-21T13:05:00Z", "2026. nov. 21. 14:05"},
		{"hu-HU", "DateTime 2026-07-01T07:09:00Z", "2026. júl. 1. 9:09"},
		{"hu-HU", "DateTime 2026-01-31T23:30:00Z", "2026. febr. 1. 0:30"},
		// Points, a difference of shares in percentage points.
		{"en-GB", "Points 0.032", "+3.20 pp"},
		{"en-GB", "Points -0.2", "-20.00 pp"},
		{"en-GB", "Points 0.00004", "0.00 pp"},
		{"de-DE", "Points 0.032", "+3,20 pp"},
		{"hu-HU", "Points -0.05", "-5,00 pp"},
		// Bytes, a backup's size in decimal units to a tenth.
		{"en-GB", "Bytes 0", "0\u00a0B"},
		{"en-GB", "Bytes 999", "999\u00a0B"},
		{"en-GB", "Bytes 1000", "1.0\u00a0kB"},
		{"en-GB", "Bytes 23449", "23.4\u00a0kB"},
		{"en-GB", "Bytes 23450", "23.5\u00a0kB"},
		{"en-GB", "Bytes 999949", "999.9\u00a0kB"},
		{"en-GB", "Bytes 999950", "1.0\u00a0MB"},
		{"de-DE", "Bytes 1400000", "1,4\u00a0MB"},
		{"hu-HU", "Bytes 999950000", "1,0\u00a0GB"},
		{"fr-FR", "Bytes 12345678901", "12,3\u00a0GB"},
		{"en-GB", "Bytes 1234567890123", "1,234.6\u00a0GB"},
		// Month, as Intl's {month: "long", year: "numeric"}.
		{"en-GB", "Month 2026-11-21", "November 2026"},
		{"en-US", "Month 2026-05-01", "May 2026"},
		{"fr-FR", "Month 2026-02-28", "février 2026"},
		{"de-DE", "Month 2026-03-01", "März 2026"},
		{"hu-HU", "Month 2026-11-21", "2026. november"},
		{"hu-HU", "Month 2026-05-31", "2026. május"},
		{"en-GB", "MonthName 2026-12-17", "December"},
		{"hu-HU", "MonthName 2026-12-17", "december"},
		{"en-GB", "MonthName nope", "nope"},
	} {
		f := For(tc.locale)
		args := strings.Fields(tc.call)
		d := func() decimal.Decimal { return decimal.RequireFromString(args[1]) }
		var got string
		switch args[0] {
		case "Money":
			got = f.Money(d(), args[2])
		case "SignedMoney":
			got = f.SignedMoney(d(), args[2])
		case "Price":
			got = f.Price(d(), args[2])
		case "SignedPrice":
			got = f.SignedPrice(d(), args[2])
		case "Percent":
			got = f.Percent(d())
		case "SignedPercent":
			got = f.SignedPercent(d())
		case "Points":
			got = f.Points(d())
		case "Quantity":
			got = f.Quantity(d())
		case "Bytes":
			got = f.Bytes(d().IntPart())
		case "Number":
			places, _ := strconv.Atoi(args[2])
			got = f.Number(d(), int32(places))
		case "Date":
			got = f.Date(args[1])
		case "Month":
			got = f.Month(args[1])
		case "MonthName":
			got = f.MonthName(args[1])
		case "DateTime":
			at, err := time.Parse(time.RFC3339, args[1])
			if err != nil {
				t.Fatal(err)
			}
			got = f.DateTime(at, budapest)
		default:
			t.Fatalf("unknown call %q", tc.call)
		}
		if got != tc.want {
			t.Errorf("%s %s = %q, want %q", tc.locale, tc.call, got, tc.want)
		}
	}
}

func TestRelativeDateTime(t *testing.T) {
	budapest, err := time.LoadLocation("Europe/Budapest")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		locale, t, now, want string
		loc                  *time.Location
	}{
		// en-GB: today, yesterday, tomorrow, and older as the plain DateTime.
		{"en-GB", "2026-12-02T03:30:00Z", "2026-12-02T09:00:00Z", "Today, 03:30", time.UTC},
		{"en-GB", "2026-12-01T03:30:00Z", "2026-12-02T09:00:00Z", "Yesterday, 03:30", time.UTC},
		{"en-GB", "2026-12-03T03:30:00Z", "2026-12-02T09:00:00Z", "Tomorrow, 03:30", time.UTC},
		{"en-GB", "2026-11-30T03:30:00Z", "2026-12-02T09:00:00Z", "30 Nov 2026, 03:30", time.UTC},
		// The clock follows the locale, the words do not.
		{"en-US", "2026-12-02T03:30:00Z", "2026-12-02T09:00:00Z", "Today, 3:30 AM", time.UTC},
		{"hu-HU", "2026-12-02T03:30:00Z", "2026-12-02T09:00:00Z", "Today 3:30", time.UTC},
		// 23:30 UTC is the next day in Budapest, so it is today there.
		{"en-GB", "2026-12-01T23:30:00Z", "2026-12-02T10:00:00Z", "Today, 00:30", budapest},
	} {
		at, err := time.Parse(time.RFC3339, tc.t)
		if err != nil {
			t.Fatal(err)
		}
		now, err := time.Parse(time.RFC3339, tc.now)
		if err != nil {
			t.Fatal(err)
		}
		if got := For(tc.locale).RelativeDateTime(at, tc.loc, now); got != tc.want {
			t.Errorf("%s RelativeDateTime(%s, %s) = %q, want %q", tc.locale, tc.t, tc.now, got, tc.want)
		}
	}
}

func TestEveryLocaleHasData(t *testing.T) {
	for _, l := range api.Locales {
		if _, ok := locales[l.Tag]; !ok {
			t.Errorf("%s has no entry in locales", l.Tag)
		}
	}
	if len(locales) != len(api.Locales) {
		t.Errorf("locales has %d entries, api.Locales %d", len(locales), len(api.Locales))
	}
}

func TestForAnUnsupportedTagIsTheDefault(t *testing.T) {
	for _, tag := range []string{"", "xx", "en-gb", "de"} {
		if got := For(tag).Date("2026-11-21"); got != "21 Nov 2026" {
			t.Errorf("For(%q) writes a date as %q, want en-GB's", tag, got)
		}
	}
}

func TestDateLeavesTextThatIsNotADate(t *testing.T) {
	if got := For("en-GB").Date("2026-02-30"); got != "2026-02-30" {
		t.Errorf("Date(2026-02-30) = %q", got)
	}
}

func TestFromAcceptLanguage(t *testing.T) {
	for header, want := range map[string]string{
		"":                             "en-GB",
		"hu-HU,hu;q=0.9,en-US;q=0.8":   "hu-HU",
		"hu":                           "hu-HU",
		"en-US":                        "en-US",
		"en-us":                        "en-US",
		"en":                           "en-GB",
		"en-AU,en;q=0.9":               "en-GB",
		"de-AT":                        "de-DE",
		"fr-CA":                        "fr-FR",
		"ja-JP,ja;q=0.9":               "en-GB",
		"ja-JP,de;q=0.5":               "de-DE",
		"en-US;q=0.1,hu;q=0.9":         "hu-HU",
		"*":                            "en-GB",
		"not a language header ;;; ,,": "en-GB",
	} {
		if got := FromAcceptLanguage(header); got != want {
			t.Errorf("FromAcceptLanguage(%q) = %q, want %q", header, got, want)
		}
	}
}
