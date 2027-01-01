package splits

import (
	"testing"

	"github.com/shopspring/decimal"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestRatio(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, new, old string
		wantN, wantO   int64
		wantOK         bool
	}{
		{"1.0460 to 1", "1.0460", "1", 523, 500, true},
		{"2000 to 1000", "2000", "1000", 2, 1, true},
		{"1.06828 to 1", "1.06828", "1", 26707, 25000, true},
		{"a positive decimal pair", "0.5", "0.25", 2, 1, true},
		{"zero new", "0", "1", 0, 0, false},
		{"negative old", "2", "-1", 0, 0, false},
		{"equal", "1.5", "1.5", 0, 0, false},
		{"a side over the limit", "1000000001", "1", 0, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n, o, ok := Ratio(dec(tt.new), dec(tt.old))
			if n != tt.wantN || o != tt.wantO || ok != tt.wantOK {
				t.Errorf("Ratio(%s, %s) = %d, %d, %v; want %d, %d, %v",
					tt.new, tt.old, n, o, ok, tt.wantN, tt.wantO, tt.wantOK)
			}
		})
	}
}

func TestClear(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		new, old int64
		want     bool
	}{
		{2, 1, true}, {4, 1, true}, {10, 1, true}, {20, 1, true},
		{3, 2, true}, {5, 4, true}, {4, 3, true}, {1, 8, true},
		{1, 10, true}, {2, 5, true},
		{11, 10, false}, {15, 19, false}, {6, 11, false}, {26, 25, false},
		{1253, 1000, false}, {1907, 2000, false}, {7, 8, false},
	} {
		if got := Clear(tt.new, tt.old); got != tt.want {
			t.Errorf("Clear(%d, %d) = %v, want %v", tt.new, tt.old, got, tt.want)
		}
	}
}

func TestUnits(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		q        string
		new, old int64
		want     string
	}{
		{"10 at 10:1", "10", 10, 1, "100"},
		{"10 at 1:8", "10", 1, 8, "1.25"},
		{"2 at 1:3", "2", 1, 3, "0.66666667"},
		{"zero", "0", 10, 1, "0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := Split{New: tt.new, Old: tt.old}
			if got, want := s.Units(dec(tt.q)), dec(tt.want); !got.Equal(want) {
				t.Errorf("%s units at %d:%d = %s, want %s", tt.q, tt.new, tt.old, got, want)
			}
		})
	}
}
