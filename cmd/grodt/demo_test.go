package main

import (
	"testing"
	"time"
)

func TestNowClockReadsTestNowAndRefusesABadValue(t *testing.T) {
	t.Setenv("GRODT_TEST_NOW", "2026-06-17T10:20:30Z")
	clock, err := nowClock()
	if err != nil {
		t.Fatalf("nowClock with GRODT_TEST_NOW set: %v", err)
	}
	want := time.Date(2026, 6, 17, 10, 20, 30, 0, time.UTC)
	if got := clock(); !got.Equal(want) {
		t.Errorf("the clock = %v, want %v", got, want)
	}
	t.Setenv("GRODT_TEST_NOW", "17/06/2026")
	if _, err := nowClock(); err == nil {
		t.Errorf("nowClock with a bad GRODT_TEST_NOW = nil error, want an error")
	}
	t.Setenv("GRODT_TEST_NOW", "")
	clock, err = nowClock()
	if err != nil || clock == nil {
		t.Errorf("nowClock with GRODT_TEST_NOW unset: nil=%v, err=%v; want the real clock", clock == nil, err)
	}
}
