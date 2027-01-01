package server

import (
	"testing"
	"time"
)

func TestToday(t *testing.T) {
	zone := func(s string) *string { return &s }
	for _, c := range []struct {
		zone *string
		now  string // RFC 3339
		want string // "" for none
	}{
		{nil, "2026-11-20T12:00:00Z", ""},
		{zone("UTC"), "2026-11-20T23:59:59Z", "2026-11-20"},
		{zone("UTC"), "2026-11-21T00:00:00Z", "2026-11-21"},
		// Budapest is UTC+1 in winter: its midnight is 23:00 UTC.
		{zone("Europe/Budapest"), "2026-11-20T22:59:59Z", "2026-11-20"},
		{zone("Europe/Budapest"), "2026-11-20T23:00:00Z", "2026-11-21"},
		// and UTC+2 in summer.
		{zone("Europe/Budapest"), "2026-07-01T21:59:59Z", "2026-07-01"},
		{zone("Europe/Budapest"), "2026-07-01T22:00:00Z", "2026-07-02"},
		// West of UTC the date is behind it.
		{zone("America/New_York"), "2026-11-21T04:59:59Z", "2026-11-20"},
		{zone("America/New_York"), "2026-11-21T05:00:00Z", "2026-11-21"},
		{zone("Pacific/Kiritimati"), "2026-11-20T10:00:00Z", "2026-11-21"}, // UTC+14
		{zone("Pacific/Pago_Pago"), "2026-11-20T10:00:00Z", "2026-11-19"},  // UTC-11
		// The same instant given in another offset is the same day.
		{zone("Asia/Tokyo"), "2026-11-20T08:30:00-07:00", "2026-11-21"},
		{zone("Not/AZone"), "2026-11-20T12:00:00Z", ""},
	} {
		now, err := time.Parse(time.RFC3339, c.now)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := user{TimeZone: c.zone}.today(now)
		if ok != (c.want != "") || got != c.want {
			t.Errorf("today in %v at %s = %q, %v; want %q", c.zone, c.now, got, ok, c.want)
		}
	}
}
