package splits

import (
	"testing"
	"uuid"
)

func TestPrice(t *testing.T) {
	t.Parallel()
	id := uuid.NewV7()
	split := Split{ID: id, Date: "2024-06-10", New: 10, Old: 1, Status: Applied}
	decision := func(st Standing, id uuid.UUID) Decision {
		return Decision{Standing: map[uuid.UUID]Standing{id: st}}
	}
	for _, tt := range []struct {
		name       string
		price      string
		priced, on string
		standing   Standing
		want       string
	}{
		{"counts on the priced day before the split", "1208.88", "2024-06-07", "2024-06-07", Counts, "1208.88"},
		{"counts on the day after the split", "1208.88", "2024-06-07", "2024-06-10", Counts, "120.888"},
		{"adjusted before the split on the same day", "1208.88", "2024-06-07", "2024-06-07", Adjusted, "120.888"},
		{"adjusted before the split on the day after", "1208.88", "2024-06-07", "2024-06-10", Adjusted, "120.888"},
		{"conflict before the split", "1208.88", "2024-06-07", "2024-06-07", Conflict, "1208.88"},
		{"conflict before the split viewed after", "1208.88", "2024-06-07", "2024-06-10", Conflict, "1208.88"},
		{"conflict on the split day", "121.79", "2024-06-10", "2024-06-10", Conflict, "1217.9"},
		{"added before the split", "1208.88", "2024-06-07", "2024-06-10", Added, "120.888"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := Price(dec(tt.price), tt.priced, tt.on, []Split{split}, decision(tt.standing, id))
			if want := dec(tt.want); !got.Equal(want) {
				t.Errorf("Price(%s, %s, %s) = %s, want %s", tt.price, tt.priced, tt.on, got, want)
			}
		})
	}

	t.Run("two splits multiply", func(t *testing.T) {
		a, b := uuid.NewV7(), uuid.NewV7()
		splits := []Split{
			{ID: a, Date: "2024-03-01", New: 4, Old: 1, Status: Applied},
			{ID: b, Date: "2024-06-10", New: 10, Old: 1, Status: Applied},
		}
		d := Decision{Standing: map[uuid.UUID]Standing{a: Counts, b: Counts}}
		got := Price(dec("1000"), "2024-02-01", "2024-06-11", splits, d)
		if want := dec("25"); !got.Equal(want) {
			t.Errorf("Price with two splits = %s, want %s", got, want)
		}
	})

	t.Run("unchanged when no split applies", func(t *testing.T) {
		price := dec("1208.8800")
		got := Price(price, "2024-06-07", "2024-06-07", []Split{split}, decision(Counts, id))
		if got.String() != price.String() {
			t.Errorf("Price with no split applying = %q, want unchanged %q", got.String(), price.String())
		}
	})
}

func TestTradePrice(t *testing.T) {
	t.Parallel()
	id := uuid.NewV7()
	split := Split{ID: id, Date: "2024-06-10", New: 10, Old: 1, Status: Applied}
	for _, tt := range []struct {
		name       string
		standing   Standing
		traded, on string
		want       string
	}{
		{"counts before the split on the split day", Counts, "2024-06-07", "2024-06-10", "120.888"},
		{"added before the split on the split day", Added, "2024-06-07", "2024-06-10", "120.888"},
		{"counts on the priced day before the split", Counts, "2024-06-07", "2024-06-07", "1208.88"},
		{"adjusted does not touch a trade", Adjusted, "2024-06-07", "2024-06-10", "1208.88"},
		{"conflict does not touch a trade", Conflict, "2024-06-10", "2024-06-10", "1208.88"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := Decision{Standing: map[uuid.UUID]Standing{id: tt.standing}}
			got := TradePrice(dec("1208.88"), tt.traded, tt.on, []Split{split}, d)
			if want := dec(tt.want); !got.Equal(want) {
				t.Errorf("TradePrice(%s, %s, %s) = %s, want %s", tt.traded, tt.on, tt.standing, got, want)
			}
		})
	}
}
