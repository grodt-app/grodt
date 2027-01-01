package ledger

import (
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
)

// TestTradeAmount checks the exact cash amount of a buy and a sell: quantity × price + fees for a buy, quantity ×
// price − fees for a sell, in the instrument's currency. Rounding is the edge's, so the amount stays as exact as the
// decimals it is computed from.
func TestTradeAmount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		typ             string
		quantity, price string
		fees            *string
		want            string
	}{
		{"a buy adds its fees", Buy, "2", "100.125", ptr("1.5"), "201.75"},
		{"a buy is exact before it is rounded", Buy, "5", "0.025", nil, "0.125"},
		{"a buy at a large price adds its fees", Buy, "10", "1234.5", ptr("10"), "12355"},
		{"a share received for nothing", Buy, "1", "0", nil, "0"},
		{"a buy of a price and fees of two decimals", Buy, "1", "99.99", ptr("0.01"), "100"},
		{"a sell takes its fees out", Sell, "1", "120", ptr("2"), "118"},
		{"a sell is exact before it is rounded", Sell, "1", "1000.4", nil, "1000.4"},
		{"a sell whose fees are all it brings in", Sell, "1", "1", ptr("1"), "0"},
		{"a buy of more decimals than the currency has", Buy, "1", "99999999999999999999.12345678", nil,
			"99999999999999999999.12345678"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var fees *decimal.Decimal
			if tt.fees != nil {
				fees = dec(*tt.fees)
			}
			got := tradeAmount(tt.typ, *dec(tt.quantity), *dec(tt.price), fees)
			if want := decimal.RequireFromString(tt.want); !got.Equal(want) {
				t.Errorf("tradeAmount(%s, %s, %s, %v) = %s, want %s", tt.typ, tt.quantity, tt.price, tt.fees, got, tt.want)
			}
		})
	}
}

// TestCashChange checks a row's effect on the cash of its account in its currency, and whether it moves cash at all: a
// row settled in cash, but not a transfer of units, moves it, in for a deposit, an income, a sell and a transfer in,
// and out for the others.
func TestCashChange(t *testing.T) {
	t.Parallel()
	instrument := uuid.MustParse("019a0000-0000-7000-8000-000000000003")
	tests := []struct {
		name     string
		typ      string
		amount   string
		currency string
		settle   string
		names    bool // names an instrument, so a transfer of them moves no cash
		want     string
		moves    bool
	}{
		{"a deposit brings money in", Deposit, "100", "EUR", SettlementCash, false, "100", true},
		{"a withdrawal takes money out", Withdrawal, "30", "EUR", SettlementCash, false, "-30", true},
		{"a fee takes money out", Fee, "5.5", "EUR", SettlementCash, false, "-5.5", true},
		{"a cash income brings money in", Income, "10", "EUR", SettlementCash, false, "10", true},
		{"an external income moves no cash", Income, "1000", "EUR", SettlementExternal, false, "0", false},
		{"a cash buy takes money out", Buy, "201.75", "EUR", SettlementCash, true, "-201.75", true},
		{"an external buy moves no cash", Buy, "300", "EUR", SettlementExternal, true, "0", false},
		{"a cash sell brings money in", Sell, "118", "EUR", SettlementCash, true, "118", true},
		{"an external sell moves no cash", Sell, "299", "EUR", SettlementExternal, true, "0", false},
		{"a cash transfer in brings money in", TransferIn, "1", "EUR", SettlementCash, false, "1", true},
		{"a cash transfer out takes money out", TransferOut, "1", "EUR", SettlementCash, false, "-1", true},
		{"a transfer in of units moves no cash", TransferIn, "100.01", "EUR", SettlementCash, true, "0", false},
		{"a transfer out of units moves no cash", TransferOut, "100.01", "EUR", SettlementCash, true, "0", false},
		{"an amount keeps its exact decimals", Deposit, "0.10", "EUR", SettlementCash, false, "0.1", true},
		{"an amount of twenty significant digits is exact", Deposit, "99999999999999999999.12345678", "USD", SettlementCash, false,
			"99999999999999999999.12345678", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			x := api.Transaction{Type: tt.typ, Settlement: tt.settle,
				Amount: api.Money{Amount: decimal.RequireFromString(tt.amount), Currency: tt.currency}}
			if tt.names {
				x.InstrumentID = &instrument
			}
			got, moves := CashChange(x)
			if moves != tt.moves || !got.Equal(decimal.RequireFromString(tt.want)) {
				t.Errorf("CashChange(%s %s %s) = %s %v, want %s %v", tt.typ, tt.amount, tt.currency, got, moves, tt.want, tt.moves)
			}
		})
	}
}

// TestQuantityChange checks a unit row's effect on its position: a buy and a transfer in add, a sell and a transfer out
// take away, exactly.
func TestQuantityChange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		typ      string
		quantity string
		want     string
	}{
		{"a buy brings units in", Buy, "10", "10"},
		{"a sell takes units out", Sell, "6", "-6"},
		{"a transfer in brings units in", TransferIn, "3", "3"},
		{"a transfer out takes units out", TransferOut, "2", "-2"},
		{"units keep their exact decimals", TransferOut, "10.00000001", "-10.00000001"},
		{"no units", Sell, "0", "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := QuantityChange(tt.typ, *dec(tt.quantity))
			if want := decimal.RequireFromString(tt.want); !got.Equal(want) {
				t.Errorf("QuantityChange(%s, %s) = %s, want %s", tt.typ, tt.quantity, got, tt.want)
			}
		})
	}
}

// TestUnitTransfer checks which rows are a transfer of units, which move no cash: a transfer row that names an
// instrument.
func TestUnitTransfer(t *testing.T) {
	t.Parallel()
	instrument := uuid.MustParse("019a0000-0000-7000-8000-000000000003")
	tests := []struct {
		name     string
		typ      string
		naming   bool
		transfer bool
	}{
		{"a transfer in of units", TransferIn, true, true},
		{"a transfer out of units", TransferOut, true, true},
		{"a transfer in of cash", TransferIn, false, false},
		{"a transfer out of cash", TransferOut, false, false},
		{"a buy is no transfer", Buy, true, false},
		{"a sell is no transfer", Sell, true, false},
		{"a deposit is no transfer", Deposit, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			x := api.Transaction{Type: tt.typ}
			if tt.naming {
				x.InstrumentID = &instrument
			}
			if got := UnitTransfer(x); got != tt.transfer {
				t.Errorf("UnitTransfer(%s, instrument %v) = %v, want %v", tt.typ, tt.naming, got, tt.transfer)
			}
		})
	}
}
