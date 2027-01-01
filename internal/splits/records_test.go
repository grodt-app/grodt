package splits

import (
	"testing"
	"uuid"
)

func TestRecords(t *testing.T) {
	t.Parallel()
	forward := Split{ID: uuid.NewV7(), Date: "2024-06-10", New: 10, Old: 1, Status: Applied}
	reverse := Split{ID: uuid.NewV7(), Date: "2024-06-10", New: 1, Old: 8, Status: Applied}
	same := Split{ID: uuid.NewV7(), Date: "2024-06-10", New: 1, Old: 1, Status: Applied}
	row := func(date, change, price string, transfer bool) Row {
		return Row{ID: uuid.NewV7(), Account: uuid.NewV7(), Date: date, Change: dec(change), Price: ptrDec(price),
			Transfer: transfer}
	}
	for _, tt := range []struct {
		name  string
		split Split
		row   Row
		want  bool
	}{
		{"a forward split's price-0 buy", forward, row("2024-06-10", "90", "0", false), true},
		{"one day before", forward, row("2024-06-09", "90", "0", false), true},
		{"fourteen days after", forward, row("2024-06-24", "90", "0", false), true},
		{"two days before", forward, row("2024-06-08", "90", "0", false), false},
		{"fifteen days after", forward, row("2024-06-25", "90", "0", false), false},
		{"a price above 0", forward, row("2024-06-10", "90", "1", false), false},
		{"no price", forward, Row{ID: uuid.NewV7(), Date: "2024-06-10", Change: dec("90")}, false},
		{"a transfer", forward, row("2024-06-10", "90", "0", true), false},
		{"a sale for a forward split", forward, row("2024-06-10", "-90", "0", false), false},
		{"a reverse split's price-0 sale", reverse, row("2024-06-10", "-70", "0", false), true},
		{"a buy for a reverse split", reverse, row("2024-06-10", "70", "0", false), false},
		{"an unchanged ratio", same, row("2024-06-10", "90", "0", false), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.split.Records(tt.row); got != tt.want {
				t.Errorf("Records() = %v, want %v", got, tt.want)
			}
		})
	}
}
