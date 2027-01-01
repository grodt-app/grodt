package ledger

import (
	"errors"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
)

// ptr is a pointer to v, for a request's nullable fields.
func ptr[T any](v T) *T { return &v }

// dec is s as a decimal, for a request's exact fields.
func dec(s string) *decimal.Decimal { return ptr(decimal.RequireFromString(s)) }

// The ids and the day of the requests below: not one's own, as Check reads no ledger.
const (
	checkAccount   = "019a0000-0000-7000-8000-000000000001"
	checkPortfolio = "019a0000-0000-7000-8000-000000000002"
	checkEquity    = "019a0000-0000-7000-8000-000000000003"
	checkToday     = "2026-01-05"
)

// checkEquityID is checkEquity parsed, and checkFacts what the read answers for it: a plain equity in EUR, its kind not
// valued by its plugin.
var (
	checkEquityID = uuid.MustParse(checkEquity)
	checkFacts    = facts{Instrument: &checkEquityID, Currency: "EUR"}
	// checkPluginFacts is checkFacts for a kind valued by its plugin.
	checkPluginFacts = facts{Instrument: &checkEquityID, Currency: "EUR", PluginValued: true}
)

// checkBuy is a valid buy of one share of checkEquity at 10 EUR, settled in cash.
func checkBuy() api.TransactionCreate {
	return api.TransactionCreate{Type: Buy, AccountID: checkAccount, Date: checkToday, InstrumentID: ptr(checkEquity),
		Quantity: dec("1"), Price: dec("10"), Settlement: ptr(SettlementCash)}
}

// checkDeposit is a valid deposit of 10 EUR.
func checkDeposit() api.TransactionCreate {
	return api.TransactionCreate{Type: Deposit, AccountID: checkAccount, Date: checkToday,
		Amount: &api.Money{Amount: decimal.RequireFromString("10"), Currency: "EUR"}}
}

// checkIncome is a valid income of 10 EUR, kept as cash.
func checkIncome() api.TransactionCreate {
	return api.TransactionCreate{Type: Income, AccountID: checkAccount, Date: checkToday,
		Amount: &api.Money{Amount: decimal.RequireFromString("10"), Currency: "EUR"}, Settlement: ptr(SettlementCash)}
}

// TestCheck checks the ledger's rules of a transaction, a function of values: each field a request breaks, and the
// message for it, and the settlement a type that is always cash gets when it sends none.
func TestCheck(t *testing.T) {
	t.Parallel()
	type rule struct {
		name    string
		req     api.TransactionCreate
		change  func(*api.TransactionCreate)
		facts   facts
		field   string
		message string
	}
	rules := []rule{
		// A buy or a sell: its units, its settlement and its amount in its instrument's currency.
		{"a buy names its instrument", checkBuy(), func(r *api.TransactionCreate) { r.InstrumentID = nil }, checkFacts,
			"instrumentId", "A buy names its instrument."},
		{"a sell names its instrument", checkBuy(), func(r *api.TransactionCreate) { r.Type = Sell; r.InstrumentID = nil }, checkFacts,
			"instrumentId", "A sell names its instrument."},
		{"a buy has a quantity", checkBuy(), func(r *api.TransactionCreate) { r.Quantity = nil }, checkFacts,
			"quantity", "A buy has a quantity."},
		{"a buy's quantity is above zero", checkBuy(), func(r *api.TransactionCreate) { r.Quantity = dec("0") }, checkFacts,
			"quantity", "Must be greater than zero."},
		{"a buy's quantity is not negative", checkBuy(), func(r *api.TransactionCreate) { r.Quantity = dec("-1") }, checkFacts,
			"quantity", "Must be greater than zero."},
		{"a buy has a price", checkBuy(), func(r *api.TransactionCreate) { r.Price = nil }, checkFacts,
			"price", "A buy has a unit price."},
		{"a buy's price is not negative", checkBuy(), func(r *api.TransactionCreate) { r.Price = dec("-0.01") }, checkFacts,
			"price", "Must be zero or more."},
		{"a buy's fees are not negative", checkBuy(), func(r *api.TransactionCreate) { r.Fees = dec("-1") }, checkFacts,
			"fees", "Must be zero or more."},
		{"a buy says how it settled", checkBuy(), func(r *api.TransactionCreate) { r.Settlement = nil }, checkFacts,
			"settlement", "Say whether the buy was settled from or to the account's cash (cash) or outside it (external)."},
		{"a sell says how it settled", checkBuy(), func(r *api.TransactionCreate) { r.Type = Sell; r.Settlement = nil }, checkFacts,
			"settlement", "Say whether the sell was settled from or to the account's cash (cash) or outside it (external)."},
		{"a settlement is cash or external", checkBuy(), func(r *api.TransactionCreate) { r.Settlement = ptr("bank") }, checkFacts,
			"settlement", "Use cash or external."},
		{"a settlement is lower case", checkBuy(), func(r *api.TransactionCreate) { r.Settlement = ptr("Cash") }, checkFacts,
			"settlement", "Use cash or external."},
		{"a buy's amount is in its instrument's currency", checkBuy(), func(r *api.TransactionCreate) {
			r.Amount = &api.Money{Amount: decimal.RequireFromString("10"), Currency: "USD"}
		}, checkFacts, "amount.currency", "A buy is in its instrument's currency, EUR."},
		{"a buy's amount is not negative", checkBuy(), func(r *api.TransactionCreate) {
			r.Amount = &api.Money{Amount: decimal.RequireFromString("-10"), Currency: "EUR"}
		}, checkFacts, "amount.amount", "Must be zero or more."},
		{"a sell's fees are not more than it brings in", checkBuy(), func(r *api.TransactionCreate) {
			r.Type, r.Fees = Sell, dec("10.01")
		}, checkFacts, "fees", "The fees are more than the sale brings in."},

		// A deposit, a withdrawal, a fee or an income: their type, their amount and no units.
		{"a recorded transaction is not a transfer", checkDeposit(), func(r *api.TransactionCreate) { r.Type = TransferIn }, facts{},
			"type", "Only a deposit, a withdrawal, a fee, an income, a buy or a sell can be recorded here; " +
				"a transfer is recorded as one, with both its rows."},
		{"a type is lower case", checkDeposit(), func(r *api.TransactionCreate) { r.Type = "Deposit" }, facts{},
			"type", "Only a deposit, a withdrawal, a fee, an income, a buy or a sell can be recorded here; " +
				"a transfer is recorded as one, with both its rows."},
		{"a type is known", checkDeposit(), func(r *api.TransactionCreate) { r.Type = "" }, facts{},
			"type", "Only a deposit, a withdrawal, a fee, an income, a buy or a sell can be recorded here; " +
				"a transfer is recorded as one, with both its rows."},
		{"a deposit settles in cash", checkDeposit(), func(r *api.TransactionCreate) { r.Settlement = ptr(SettlementExternal) }, facts{},
			"settlement", "A deposit always settles in cash."},
		{"a withdrawal settles in cash", checkDeposit(), func(r *api.TransactionCreate) {
			r.Type, r.Settlement = Withdrawal, ptr(SettlementExternal)
		}, facts{}, "settlement", "A withdrawal always settles in cash."},
		{"a fee settles in cash", checkDeposit(), func(r *api.TransactionCreate) {
			r.Type, r.Settlement = Fee, ptr(SettlementExternal)
		}, facts{}, "settlement", "A fee always settles in cash."},
		{"an income says how it settled", checkIncome(), func(r *api.TransactionCreate) { r.Settlement = nil }, facts{},
			"settlement", "Say whether the income was kept as cash in the account (cash) or paid out (external)."},
		{"an income's settlement is cash or external", checkIncome(), func(r *api.TransactionCreate) { r.Settlement = ptr("Cash") }, facts{},
			"settlement", "Use cash or external."},
		{"an income's settlement is not blank", checkIncome(), func(r *api.TransactionCreate) { r.Settlement = ptr("") }, facts{},
			"settlement", "Use cash or external."},
		{"an amount is above zero", checkDeposit(), func(r *api.TransactionCreate) {
			r.Amount.Amount = decimal.RequireFromString("0")
		}, facts{}, "amount.amount", "Must be greater than zero."},
		{"an amount is sent", checkDeposit(), func(r *api.TransactionCreate) { r.Amount = nil }, facts{},
			"amount.amount", "Must be greater than zero."},
		{"a currency is one of the list", checkDeposit(), func(r *api.TransactionCreate) { r.Amount.Currency = "XYZ" }, facts{},
			"amount.currency", "Choose a currency of the list."},
		{"a currency is in capitals", checkDeposit(), func(r *api.TransactionCreate) { r.Amount.Currency = "eur" }, facts{},
			"amount.currency", "Choose a currency of the list."},
		{"a deposit has no instrument", checkDeposit(), func(r *api.TransactionCreate) { r.InstrumentID = ptr(checkEquity) }, facts{},
			"instrumentId", "A deposit has no instrument."},
		{"a deposit has no quantity", checkDeposit(), func(r *api.TransactionCreate) { r.Quantity = dec("1") }, facts{},
			"quantity", "A deposit has no quantity."},
		{"a deposit has no price", checkDeposit(), func(r *api.TransactionCreate) { r.Price = dec("1") }, facts{},
			"price", "A deposit has no price."},
		{"a deposit has no fees", checkDeposit(), func(r *api.TransactionCreate) { r.Fees = dec("1") }, facts{},
			"fees", "A deposit has no fees."},
		{"an income has no quantity", checkIncome(), func(r *api.TransactionCreate) { r.Quantity = dec("1") }, facts{},
			"quantity", "An income has no quantity."},
		{"an income has no price", checkIncome(), func(r *api.TransactionCreate) { r.Price = dec("1") }, facts{},
			"price", "An income has no price."},
		{"an income has no fees", checkIncome(), func(r *api.TransactionCreate) { r.Fees = dec("1") }, facts{},
			"fees", "An income has no fees."},

		// The date is a calendar day, today or earlier.
		{"a date is a calendar date", checkDeposit(), func(r *api.TransactionCreate) { r.Date = "2024-02-30" }, facts{},
			"date", "Use a calendar date, as YYYY-MM-DD."},
		{"a date is sent", checkDeposit(), func(r *api.TransactionCreate) { r.Date = "" }, facts{},
			"date", "Use a calendar date, as YYYY-MM-DD."},
		{"a date is not in the future", checkDeposit(), func(r *api.TransactionCreate) { r.Date = "2026-01-06" }, facts{},
			"date", "Use today or an earlier date."},

		// A kind valued by its plugin must send the amount the units are worth.
		{"a buy of a plugin-valued kind sends its amount paid", checkBuy(), func(r *api.TransactionCreate) {
			r.Amount = nil
		}, checkPluginFacts, "amount",
			"A holding valued by its plugin needs the amount paid."},
		{"a sell of a plugin-valued kind sends its amount received", checkBuy(), func(r *api.TransactionCreate) {
			r.Type, r.Amount = Sell, nil
		}, checkPluginFacts, "amount",
			"A holding valued by its plugin needs the amount received."},
	}
	for _, tt := range rules {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := tt.req
			if tt.change != nil {
				tt.change(&req)
			}
			_, err := decide(&req, checkToday, false, tt.facts)
			var invalid Invalid
			if !errors.As(err, &invalid) {
				t.Fatalf("Check = %v, want the field %q refused", err, tt.field)
			}
			if len(invalid) != 1 {
				t.Errorf("Check refused %v, want only the field %q", invalid, tt.field)
			}
			if got := invalid[tt.field]; got != tt.message {
				t.Errorf("%s = %q, want %q", tt.field, got, tt.message)
			}
		})
	}

	// A transfer of units, checked as a buy is, without fees.
	transfers := []rule{
		{"a transfer has no fees", checkBuy(), func(r *api.TransactionCreate) {
			r.Type, r.Fees = TransferOut, dec("1")
		}, checkFacts, "fees", "A transfer has no fees."},
		{"a transfer of units has no amount", checkBuy(), func(r *api.TransactionCreate) {
			r.Type, r.Amount = TransferOut, &api.Money{Amount: decimal.RequireFromString("10"), Currency: "EUR"}
		}, checkFacts, "amount.amount", unitsAmount},
		{"a transfer of a plugin-valued kind sends the amount the units are worth", checkBuy(), func(r *api.TransactionCreate) {
			r.Type, r.Amount = TransferOut, nil
		}, checkPluginFacts, "amount",
			"A holding valued by its plugin needs the amount the units moved are worth."},
	}
	for _, tt := range transfers {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := tt.req
			tt.change(&req)
			_, err := decide(&req, checkToday, true, tt.facts)
			var invalid Invalid
			if !errors.As(err, &invalid) {
				t.Fatalf("Check = %v, want the field %q refused", err, tt.field)
			}
			if len(invalid) != 1 {
				t.Errorf("Check refused %v, want only the field %q", invalid, tt.field)
			}
			if got := invalid[tt.field]; got != tt.message {
				t.Errorf("%s = %q, want %q", tt.field, got, tt.message)
			}
		})
	}

	// A type that is always cash gets it when the request sends none; an income, a buy and a sell say theirs.
	defaults := []struct {
		name   string
		req    api.TransactionCreate
		change func(*api.TransactionCreate)
		want   string
	}{
		{"a deposit", checkDeposit(), nil, SettlementCash},
		{"a withdrawal", checkDeposit(), func(r *api.TransactionCreate) { r.Type = Withdrawal }, SettlementCash},
		{"a fee", checkDeposit(), func(r *api.TransactionCreate) { r.Type = Fee }, SettlementCash},
		{"an external income", checkIncome(), func(r *api.TransactionCreate) { r.Settlement = ptr(SettlementExternal) }, SettlementExternal},
		{"a cash buy", checkBuy(), nil, SettlementCash},
		{"an external sell", checkBuy(), func(r *api.TransactionCreate) { r.Type, r.Settlement = Sell, ptr(SettlementExternal) }, SettlementExternal},
	}
	for _, tt := range defaults {
		t.Run("settlement: "+tt.name, func(t *testing.T) {
			t.Parallel()
			req := tt.req
			if tt.change != nil {
				tt.change(&req)
			}
			if _, err := decide(&req, checkToday, false, checkFacts); err != nil {
				t.Fatalf("Check = %v, want it taken", err)
			}
			if req.Settlement == nil || *req.Settlement != tt.want {
				t.Fatalf("settlement %v, want %s", req.Settlement, tt.want)
			}
		})
	}

	// What is not a field: an id that is not one, an account or a portfolio that is not the owner's, and an instrument
	// that does not exist are refusals of their own.
	refusals := []struct {
		name   string
		req    api.TransactionCreate
		change func(*api.TransactionCreate)
		facts  facts
		want   error
	}{
		{"an account that is not an id", checkDeposit(), func(r *api.TransactionCreate) { r.AccountID = "not-an-id" }, facts{},
			ErrNoSuchAccount},
		{"a portfolio that is not an id", checkDeposit(), func(r *api.TransactionCreate) { r.PortfolioID = ptr("not-an-id") }, facts{},
			ErrNoSuchPortfolio},
		{"an instrument that is not an id", checkBuy(), func(r *api.TransactionCreate) { r.InstrumentID = ptr("not-an-id") }, facts{},
			ErrNoSuchInstrument},
		{"an instrument that does not exist", checkBuy(), nil, facts{}, ErrNoSuchInstrument},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := tt.req
			if tt.change != nil {
				tt.change(&req)
			}
			if _, err := decide(&req, checkToday, false, tt.facts); !errors.Is(err, tt.want) {
				t.Fatalf("Check = %v, want %v", err, tt.want)
			}
		})
	}
}
