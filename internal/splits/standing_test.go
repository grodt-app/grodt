package splits

import (
	"testing"
	"uuid"
)

func TestTradeEntered(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name                string
		trade               Trade
		quantity, price     string
		wantQuantity, wantP string
	}{
		{"10:1", Trade{New: 10, Old: 1}, "100", "120.89", "10", "1208.9"},
		{"40:1", Trade{New: 40, Old: 1}, "40", "18.78", "1", "751.2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			quantity, price := tt.trade.Entered(dec(tt.quantity), dec(tt.price))
			if !quantity.Equal(dec(tt.wantQuantity)) || !price.Equal(dec(tt.wantP)) {
				t.Errorf("Entered(%s, %s) = %s, %s; want %s, %s", tt.quantity, tt.price, quantity, price,
					tt.wantQuantity, tt.wantP)
			}
		})
	}
}

func counting(ids ...uuid.UUID) func(uuid.UUID) bool {
	set := map[uuid.UUID]bool{}
	for _, id := range ids {
		set[id] = true
	}
	return func(id uuid.UUID) bool { return set[id] }
}

func TestShort(t *testing.T) {
	t.Parallel()
	account, portfolio, other := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	buy := func(date, change string) Row {
		return Row{ID: uuid.NewV7(), Account: account, Portfolio: portfolio, Date: date, Change: dec(change)}
	}
	buyIn := func(pf uuid.UUID, date, change string) Row {
		return Row{ID: uuid.NewV7(), Account: account, Portfolio: pf, Date: date, Change: dec(change)}
	}
	normal := uuid.NewV7()
	forward := Split{ID: normal, Date: "2024-06-10", New: 10, Old: 1, Status: Applied}
	reverseID := uuid.NewV7()
	reverse := Split{ID: reverseID, Date: "2024-06-10", New: 1, Old: 8, Status: Applied}
	bought := buy("2024-01-02", "10")
	soldAfter := buy("2024-07-03", "-50")

	for _, tt := range []struct {
		name   string
		splits []Split
		rows   []Row
		counts func(uuid.UUID) bool
		want   *Shortfall
	}{
		{
			name: "a forward split counting", splits: []Split{forward},
			rows: []Row{bought, soldAfter}, counts: counting(normal),
		},
		{
			name: "a forward split not counting", splits: []Split{forward},
			rows: []Row{bought, soldAfter}, counts: counting(),
			want: &Shortfall{Account: account, Portfolio: portfolio, Date: "2024-07-03", Quantity: dec("40")},
		},
		{
			name: "a sale on the split's own day uses the new units", splits: []Split{forward},
			rows:   []Row{bought, buy("2024-06-10", "-100")},
			counts: counting(normal),
		},
		{
			name: "a reverse split", splits: []Split{reverse},
			rows:   []Row{buy("2024-01-02", "80"), buy("2024-07-03", "-80")},
			counts: counting(reverseID),
			want:   &Shortfall{Account: account, Portfolio: portfolio, Date: "2024-07-03", Quantity: dec("70")},
		},
		{
			name: "two portfolios are separate positions", splits: []Split{forward},
			rows:   []Row{buyIn(portfolio, "2024-01-02", "10"), buyIn(other, "2024-07-03", "-50")},
			counts: counting(normal),
			want:   &Shortfall{Account: account, Portfolio: other, Date: "2024-07-03", Quantity: dec("50")},
		},
		{
			name: "a position with no rows is never short", splits: []Split{forward},
			rows: nil, counts: counting(normal),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := Short(tt.splits, tt.rows, tt.counts)
			if tt.want == nil {
				if got != nil {
					t.Fatalf("Short() = %+v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("Short() = nil, want %+v", tt.want)
			}
			if got.Account != tt.want.Account || got.Portfolio != tt.want.Portfolio || got.Date != tt.want.Date || !got.Quantity.Equal(tt.want.Quantity) {
				t.Errorf("Short() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
