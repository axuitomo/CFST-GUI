package scheduler

import (
	"testing"
	"time"
)

func TestNextSchedulerRunPreservesWallClockAcrossDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("timezone data unavailable: %v", err)
	}
	// Spring forward: 2026-03-08 is a 23-hour day in America/New_York.
	springNow := time.Date(2026, time.March, 7, 10, 0, 0, 0, loc)
	gotSpring := NextSchedulerRun(springNow, time.Time{}, SchedulerTimingConfig{
		Enabled:    true,
		DailyTimes: []string{"09:00"},
	})
	wantSpring := time.Date(2026, time.March, 8, 9, 0, 0, 0, loc)
	if !gotSpring.Equal(wantSpring) {
		t.Fatalf("spring-forward next = %v, want %v", gotSpring, wantSpring)
	}

	// Fall back: 2026-11-01 is a 25-hour day in America/New_York.
	fallNow := time.Date(2026, time.October, 31, 10, 0, 0, 0, loc)
	gotFall := NextSchedulerRun(fallNow, time.Time{}, SchedulerTimingConfig{
		Enabled:    true,
		DailyTimes: []string{"09:00"},
	})
	wantFall := time.Date(2026, time.November, 1, 9, 0, 0, 0, loc)
	if !gotFall.Equal(wantFall) {
		t.Fatalf("fall-back next = %v, want %v", gotFall, wantFall)
	}
}
