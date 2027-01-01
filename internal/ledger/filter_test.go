package ledger

import (
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
)

// TestCheckFilter checks a page request's types, dates, cursor and limit, a function of values: the page List takes,
// its limit, and the message for each query parameter that breaks a rule.
func TestCheckFilter(t *testing.T) {
	t.Parallel()
	account := uuid.MustParse("019a0000-0000-7000-8000-000000000001")
	instrument := uuid.MustParse("019a0000-0000-7000-8000-000000000003")
	cursor := cursorAfter(api.Transaction{Date: "2026-01-05",
		CreatedAt: time.Date(2026, 1, 5, 12, 30, 0, 0, time.UTC), ID: uuid.MustParse("019a0000-0000-7000-8000-000000000002")})
	tests := []struct {
		name   string
		req    PageRequest
		want   Page
		fields map[string]string
	}{
		{
			name: "a page with no filters",
			req:  PageRequest{},
			want: Page{Limit: 50},
		},
		{
			name: "a page of one row",
			req:  PageRequest{Limit: "1", LimitSet: true},
			want: Page{Limit: 1},
		},
		{
			name: "a page of two hundred rows",
			req:  PageRequest{Limit: "200", LimitSet: true},
			want: Page{Limit: 200},
		},
		{
			name: "the types of the list",
			req:  PageRequest{Types: []string{Deposit, Sell, TransferIn}},
			want: Page{Filter: Filter{Types: []string{Deposit, Sell, TransferIn}}, Limit: 50},
		},
		{
			name:   "a type is lower case",
			req:    PageRequest{Types: []string{"Deposit"}},
			want:   Page{},
			fields: map[string]string{"type": "is not a transaction type."},
		},
		{
			name:   "a type is a transaction's",
			req:    PageRequest{Types: []string{Deposit, "transfer"}},
			want:   Page{},
			fields: map[string]string{"type": "is not a transaction type."},
		},
		{
			name: "a period from and to",
			req:  PageRequest{From: "2026-01-01", To: "2026-12-31", FromSet: true, ToSet: true},
			want: Page{Filter: Filter{From: "2026-01-01", To: "2026-12-31"}, Limit: 50},
		},
		{
			name:   "a from date is a calendar date",
			req:    PageRequest{From: "2026-02-30", FromSet: true},
			want:   Page{},
			fields: map[string]string{"from": "is not a date as YYYY-MM-DD."},
		},
		{
			name:   "a from date sent is not left out",
			req:    PageRequest{FromSet: true},
			want:   Page{},
			fields: map[string]string{"from": "is not a date as YYYY-MM-DD."},
		},
		{
			name:   "a to date is a calendar date",
			req:    PageRequest{To: "yesterday", ToSet: true},
			want:   Page{},
			fields: map[string]string{"to": "is not a date as YYYY-MM-DD."},
		},
		{
			name:   "a limit is a number",
			req:    PageRequest{Limit: "x", LimitSet: true},
			want:   Page{},
			fields: map[string]string{"limit": "is not a number from 1 to 200."},
		},
		{
			name:   "a limit is not zero",
			req:    PageRequest{Limit: "0", LimitSet: true},
			want:   Page{},
			fields: map[string]string{"limit": "is not a number from 1 to 200."},
		},
		{
			name:   "a limit is not negative",
			req:    PageRequest{Limit: "-1", LimitSet: true},
			want:   Page{},
			fields: map[string]string{"limit": "is not a number from 1 to 200."},
		},
		{
			name:   "a limit is at most two hundred",
			req:    PageRequest{Limit: "201", LimitSet: true},
			want:   Page{},
			fields: map[string]string{"limit": "is not a number from 1 to 200."},
		},
		{
			name:   "a limit is not a fraction",
			req:    PageRequest{Limit: "1.5", LimitSet: true},
			want:   Page{},
			fields: map[string]string{"limit": "is not a number from 1 to 200."},
		},
		{
			name:   "a limit sent is not left out",
			req:    PageRequest{LimitSet: true},
			want:   Page{},
			fields: map[string]string{"limit": "is not a number from 1 to 200."},
		},
		{
			name: "a cursor of the list",
			req:  PageRequest{Cursor: cursor},
			want: Page{Limit: 50},
		},
		{
			name:   "a cursor of another list",
			req:    PageRequest{Cursor: "x"},
			want:   Page{},
			fields: map[string]string{"cursor": "is not a cursor of this list."},
		},
		{
			name: "the scope and the instrument are already decoded",
			req:  PageRequest{Scope: Scope{AccountID: &account}, InstrumentID: &instrument},
			want: Page{Filter: Filter{Scope: Scope{AccountID: &account}, InstrumentID: &instrument}, Limit: 50},
		},
		{
			name: "each field that breaks a rule is told",
			req:  PageRequest{Types: []string{"nope"}, From: "2026-1-1", FromSet: true, Limit: "0", LimitSet: true, Cursor: "x"},
			want: Page{},
			fields: map[string]string{
				"type": "is not a transaction type.", "from": "is not a date as YYYY-MM-DD.",
				"limit": "is not a number from 1 to 200.", "cursor": "is not a cursor of this list.",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			page, fields := CheckFilter(tt.req)
			if !maps.Equal(fields, tt.fields) {
				t.Errorf("fields %v, want %v", fields, tt.fields)
			}
			if !reflect.DeepEqual(page, tt.want) {
				t.Errorf("page %+v, want %+v", page, tt.want)
			}
		})
	}
}

// TestCheckKey checks the rule of an Idempotency-Key: at most 255 bytes.
func TestCheckKey(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		key  string
		want string
	}{
		{"no key", "", ""},
		{"a key of one byte", "k", ""},
		{"a key of 255 bytes", strings.Repeat("k", 255), ""},
		{"a key of 256 bytes", strings.Repeat("k", 256), "The Idempotency-Key header has more than 255 characters."},
		{"a key of 128 characters of two bytes each", strings.Repeat("ő", 128), "The Idempotency-Key header has more than 255 characters."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := CheckKey(tt.key); got != tt.want {
				t.Fatalf("CheckKey = %q, want %q", got, tt.want)
			}
		})
	}
}
