// Package cron reads five-field cron expressions, such as "0 22 * * 1-5", and finds their times. The manifest reader
// checks a job's schedule with it, and the core's scheduler finds a job's slots with it, so both read a schedule the
// same way.
//
// The fields are minute (0-59), hour (0-23), day of the month (1-31), month (1-12 or JAN-DEC) and day of the week
// (0-7 or SUN-SAT; 0 and 7 are Sunday). Each is "*" or a comma-separated list of a number, a range "a-b", and either
// with a step "/n"; "*/n" steps over the whole field. As in Vixie cron, when neither day field starts with "*" a day
// matches either of them; otherwise it must match both.
package cron

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule is a parsed cron expression.
type Schedule struct {
	minute, hour, dom, month, dow uint64 // bit n set: value n matches
	anyDay                        bool   // a day field starts with "*": a day must match both fields
}

var fields = []struct {
	name     string
	min, max int
	names    []string // names[i] is the value min+i
}{
	{"minute", 0, 59, nil},
	{"hour", 0, 23, nil},
	{"day of the month", 1, 31, nil},
	{"month", 1, 12, []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"}},
	{"day of the week", 0, 7, []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}},
}

// Parse reads a five-field cron expression. It refuses one that never matches, such as "0 0 31 2 *".
func Parse(expr string) (*Schedule, error) {
	parts := strings.Fields(expr)
	if len(parts) != 5 {
		return nil, fmt.Errorf("%d fields, not 5", len(parts))
	}
	var bits [5]uint64
	for i, part := range parts {
		b, err := parseField(part, i)
		if err != nil {
			return nil, fmt.Errorf("%s %q: %w", fields[i].name, part, err)
		}
		bits[i] = b
	}
	if bits[4]&(1<<7) != 0 { // 7 is Sunday too
		bits[4] |= 1
	}
	s := &Schedule{minute: bits[0], hour: bits[1], dom: bits[2], month: bits[3], dow: bits[4],
		anyDay: strings.HasPrefix(parts[2], "*") || strings.HasPrefix(parts[4], "*")}
	if s.Next(time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)).IsZero() {
		return nil, errors.New("no day matches it")
	}
	return s, nil
}

func parseField(part string, i int) (uint64, error) {
	f := fields[i]
	var bits uint64
	for _, item := range strings.Split(part, ",") {
		rng, step, hasStep := strings.Cut(item, "/")
		lo, hi := f.min, f.max
		if rng != "*" {
			a, b, isRange := strings.Cut(rng, "-")
			var err error
			if lo, err = value(a, f.min, f.max, f.names); err != nil {
				return 0, err
			}
			hi = lo
			if isRange {
				if hi, err = value(b, f.min, f.max, f.names); err != nil {
					return 0, err
				}
				if hi < lo {
					return 0, fmt.Errorf("the range %s ends before it starts", rng)
				}
			} else if hasStep { // "5/15" is 5 to the end, every 15
				hi = f.max
			}
		}
		n := 1
		if hasStep {
			var err error
			if n, err = strconv.Atoi(step); err != nil || n < 1 {
				return 0, fmt.Errorf("the step %q is not a whole number above 0", step)
			}
		}
		for v := lo; v <= hi; v += n {
			bits |= 1 << v
			if n > hi-v {
				break
			}
		}
	}
	return bits, nil
}

func value(s string, min, max int, names []string) (int, error) {
	for i, name := range names {
		if strings.EqualFold(s, name) {
			return min + i, nil
		}
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < min || v > max {
		return 0, fmt.Errorf("%q is not a value from %d to %d", s, min, max)
	}
	return v, nil
}

func (s *Schedule) dayMatches(t time.Time) bool {
	dom, dow := s.dom&(1<<t.Day()) != 0, s.dow&(1<<t.Weekday()) != 0
	if s.anyDay {
		return dom && dow
	}
	return dom || dow
}

// mismatch says which field the wall-clock minute of t does not match, 0 when it matches: 1 month, 2 day, 3 hour,
// 4 minute.
func (s *Schedule) mismatch(t time.Time) int {
	switch {
	case s.month&(1<<t.Month()) == 0:
		return 1
	case !s.dayMatches(t):
		return 2
	case s.hour&(1<<t.Hour()) == 0:
		return 3
	case s.minute&(1<<t.Minute()) == 0:
		return 4
	}
	return 0
}

// The search gives up after this many years without a match, which only a schedule that never matches reaches.
const searchYears = 8

// Next returns the first time after t that matches, in t's location, or the zero time if none does. Wall-clock
// minutes that a change to summer time skips never match.
func (s *Schedule) Next(t time.Time) time.Time {
	t = t.Truncate(time.Minute).Add(time.Minute) // offsets are whole minutes, so this is a wall-clock minute too
	limit := t.AddDate(searchYears, 0, 0)
	for t.Before(limit) {
		y, m, d := t.Date()
		next := t
		switch s.mismatch(t) {
		case 0:
			return t
		case 1:
			next = time.Date(y, m+1, 1, 0, 0, 0, 0, t.Location())
		case 2:
			next = time.Date(y, m, d+1, 0, 0, 0, 0, t.Location())
		case 3:
			next = time.Date(y, m, d, t.Hour()+1, 0, 0, 0, t.Location())
		}
		if !next.After(t) { // the minute field, or a wall-clock time that a clock change made ambiguous
			next = t.Add(time.Minute)
		}
		t = next
	}
	return time.Time{}
}

// Prev returns the last time at or before t that matches, in t's location, or the zero time if none does.
func (s *Schedule) Prev(t time.Time) time.Time {
	t = t.Truncate(time.Minute)
	limit := t.AddDate(-searchYears, 0, 0)
	for t.After(limit) {
		y, m, d := t.Date()
		prev := t
		switch s.mismatch(t) {
		case 0:
			return t
		case 1: // the last minute of the month before
			prev = time.Date(y, m, 1, 0, 0, 0, 0, t.Location()).Add(-time.Minute)
		case 2:
			prev = time.Date(y, m, d, 0, 0, 0, 0, t.Location()).Add(-time.Minute)
		case 3:
			prev = time.Date(y, m, d, t.Hour(), 0, 0, 0, t.Location()).Add(-time.Minute)
		}
		if !prev.Before(t) {
			prev = t.Add(-time.Minute)
		}
		t = prev
	}
	return time.Time{}
}
