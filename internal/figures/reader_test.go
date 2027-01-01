package figures_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/splits"
	"github.com/grodt-app/grodt/sdk"
)

// TestReadWithSplits reads a ledger holding splits in the database: an equity's counting split, a split in conflict
// whose sale after the read date decides it, and a split of an instrument of a plugin's kind, which has none.
func TestReadWithSplits(t *testing.T) {
	ctx := context.Background()
	d := dbtest.Open(t)
	owner, brokerage, account := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	share, rival, bond := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec("INSERT INTO users (id, username, password_hash) VALUES ($1, 'tester', 'not-a-real-hash')", owner)
	exec("INSERT INTO brokerages (id, owner_id, name, name_key) VALUES ($1, $2, 'Bank', 'bank')", brokerage, owner)
	exec("INSERT INTO accounts (id, owner_id, brokerage_id, name, name_key, currency) VALUES ($1, $2, $3, 'Main', 'main', 'EUR')",
		account, owner, brokerage)
	exec("INSERT INTO instruments (id, kind, symbol, exchange, name, currency) VALUES ($1, 'equity', 'S', 'XETR', 'Share', 'EUR')", share)
	exec("INSERT INTO instruments (id, kind, symbol, exchange, name, currency) VALUES ($1, 'equity', 'R', 'XETR', 'Rival', 'EUR')", rival)
	exec("INSERT INTO instrument_kinds (kind, plugin_id) VALUES ('bond', 'coins')")
	exec("INSERT INTO instruments (id, kind, symbol, name, currency) VALUES ($1, 'bond', 'B', 'Bond', 'EUR')", bond)
	insert := func(typ, date string, instrument uuid.UUID, quantity, price, amount string) {
		t.Helper()
		exec(`INSERT INTO transactions (id, owner_id, account_id, type, date, instrument_id, quantity, price, amount,
			currency, settlement, source) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'EUR', 'external', 'user')`,
			uuid.NewV7(), owner, account, typ, date, instrument, quantity, price, amount)
	}
	insert("buy", "2024-05-10", share, "10", "1200", "12000")
	insert("buy", "2021-07-01", rival, "80", "13", "1040")
	insert("sell", "2021-09-01", rival, "80", "13", "1040")
	insert("buy", "2024-05-10", bond, "3", "10", "30")
	dbtest.PutQuotes(t, d, share.String(), "2024-06-07", "2024-06-07", "1208.88", false)
	dbtest.PutQuotes(t, d, share.String(), "2024-06-10", "2024-06-10", "121.79", false)
	dbtest.PutQuotes(t, d, rival.String(), "2021-08-02", "2021-08-02", "104", false)
	addSplit := func(instrument uuid.UUID, date string, n, o int64) {
		t.Helper()
		if _, err := splits.Add(ctx, d, instrument, date, n, o, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	addSplit(share, "2024-06-10", 10, 1)
	addSplit(rival, "2021-08-02", 1, 8)
	addSplit(bond, "2024-06-10", 10, 1)

	reader := figures.Reader{
		DB: d, Ledger: ledger.New(d), Memo: &figures.Memo{},
		Value: func(context.Context, uuid.UUID, string, string, sdk.ValuationRequest) (sdk.ValuationResult, error) {
			return sdk.ValuationResult{}, nil
		},
	}
	read := func(date string) *figures.Book {
		t.Helper()
		book, err := reader.Read(ctx, owner, ledger.Scope{}, nil, date, "EUR")
		if err != nil {
			t.Fatal(err)
		}
		return book
	}
	held := func(book *figures.Book, id uuid.UUID) figures.Valued {
		t.Helper()
		for _, v := range book.Holdings(func(figures.Key) bool { return true }, "EUR") {
			if v.Instrument.ID == id {
				return v
			}
		}
		t.Fatalf("the book holds no instrument %s", id)
		return figures.Valued{}
	}
	check := func(t *testing.T, v figures.Valued, units, value string) {
		t.Helper()
		if got := v.Quantity.String(); got != units {
			t.Errorf("quantity is %s, want %s", got, units)
		}
		if v.Reporting == nil || v.Reporting.Value == nil {
			t.Errorf("value is none, want %s", value)
		} else if got := v.Reporting.Value.String(); got != value {
			t.Errorf("value is %s, want %s", got, value)
		}
	}

	t.Run("a counting split, its quotes and lots", func(t *testing.T) {
		before := read("2024-06-09")
		check(t, held(before, share), "10", "12088.8")

		after := read("2024-06-10")
		v := held(after, share)
		check(t, v, "100", "12179")
		if v.Holding == nil {
			t.Fatalf("the holding is nil")
		}
		lots := v.Holding.Lots()
		if len(lots) != 1 {
			t.Errorf("the holding has %d lots, want 1", len(lots))
		} else if l := lots[0].Lot; l.Quantity.String() != "100" || l.Price.String() != "120" ||
			l.Cost.String() != "12000" {
			t.Errorf("the lot is %s@%s cost %s, want 100@120 cost 12000", l.Quantity, l.Price, l.Cost)
		}
		h := after.Splits(share)
		if len(h.Splits) != 1 {
			t.Fatalf("the book holds %d splits of S, want 1", len(h.Splits))
		}
		if got := h.Decision.Standing[h.Splits[0].ID]; got != splits.Counts {
			t.Errorf("the split stands %q, want %q", got, splits.Counts)
		}
		quotes := after.Quotes(share)
		if len(quotes) != 2 || quotes[0].Date != "2024-06-07" || quotes[0].Price.String() != "120.888" ||
			quotes[1].Date != "2024-06-10" || quotes[1].Price.String() != "121.79" {
			t.Errorf("the quotes are %v, want 2024-06-07 120.888 and 2024-06-10 121.79", quotes)
		}
	})

	t.Run("a conflict decided by rows after the date", func(t *testing.T) {
		book := read("2021-08-03")
		h := book.Splits(rival)
		if len(h.Splits) != 1 {
			t.Fatalf("the book holds %d splits of R, want 1", len(h.Splits))
		}
		if got := h.Decision.Standing[h.Splits[0].ID]; got != splits.Conflict {
			t.Errorf("the split stands %q, want %q", got, splits.Conflict)
		}
		check(t, held(book, rival), "80", "1040")
		rows := book.SplitRows(rival)
		if len(rows) != 2 {
			t.Fatalf("the split rows are %v, want the buy and the sale after the date", rows)
		}
		if rows[0].Date != "2021-07-01" || rows[0].Change.String() != "80" ||
			rows[1].Date != "2021-09-01" || rows[1].Change.String() != "-80" {
			t.Errorf("the split rows are %v, want 80 bought on 2021-07-01 and 80 sold on 2021-09-01", rows)
		}
	})

	t.Run("a plugin's kind has no splits of the book", func(t *testing.T) {
		book := read("2024-06-10")
		if got := held(book, bond).Quantity.String(); got != "3" {
			t.Errorf("the quantity is %s, want 3", got)
		}
		if h := book.Splits(bond); len(h.Splits) != 0 {
			t.Errorf("the book holds splits of the bond: %v", h.Splits)
		}
		if rows := book.SplitRows(bond); rows != nil {
			t.Errorf("the book has split rows of the bond: %v", rows)
		}
	})
}
