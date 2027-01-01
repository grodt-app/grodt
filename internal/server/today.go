package server

import (
	"context"
	"time"
	_ "time/tzdata" // the IANA time zones, so that a bare container without /usr/share/zoneinfo knows them too
	"uuid"

	"github.com/grodt-app/grodt/internal/auth"
)

// today returns the user's "today" at now: the calendar date in their time zone, as YYYY-MM-DD. It returns false when
// the user has no time zone yet; the caller decides what that means. A stored zone is always valid, as PATCH /me
// checks it, so a zone that does not load counts as none.
func (u user) today(now time.Time) (string, bool) {
	if u.TimeZone == nil {
		return "", false
	}
	loc, err := time.LoadLocation(*u.TimeZone)
	if err != nil {
		return "", false
	}
	return now.In(loc).Format(time.DateOnly), true
}

// ownerToday returns the owner's today now, as user.today does from their stored time zone: "" while they have none.
// For a plugin's SDK calls, which have the owner's id only.
func (s *Server) ownerToday(ctx context.Context, owner uuid.UUID) (string, error) {
	zone, err := auth.UserTimeZone(ctx, s.db, owner)
	if err != nil {
		return "", err
	}
	today, _ := user{TimeZone: zone}.today(s.now())
	return today, nil
}
