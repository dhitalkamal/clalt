package live

import (
	"testing"
	"time"
)

func TestNoLimitsAreNoReading(t *testing.T) {
	if got := mapLimits(Limits{}, false, epoch); got.ReadAt != (time.Time{}) || got.Five.Percent != 0 {
		t.Errorf("limits = %+v", got)
	}
}

func TestAWindowIsForecastFromItsPace(t *testing.T) {
	// 5h window that started 1h ago, 25% used: 125% at the reset, empty after 4h
	obs := epoch
	l := Limits{ObservedAt: obs, Five: Window{Percent: 25, ResetsAt: obs.Add(4 * time.Hour)}}
	got := mapLimits(l, true, obs).Five
	if got.Percent != 25 || got.Projected != 125 {
		t.Fatalf("window = %+v", got)
	}
	if want := obs.Add(3 * time.Hour); !got.RunsOutAt.Equal(want) {
		t.Errorf("runs out at %v, want %v", got.RunsOutAt, want)
	}
}

func TestAWindowThatEndsAtTheResetHasNoRunOut(t *testing.T) {
	obs := epoch
	l := Limits{ObservedAt: obs, Five: Window{Percent: 10, ResetsAt: obs.Add(4 * time.Hour)}}
	got := mapLimits(l, true, obs).Five
	if got.Projected != 50 || !got.RunsOutAt.IsZero() {
		t.Errorf("window = %+v", got)
	}
}

func TestNoForecastBeforeAShareOfTheWindowHasPassed(t *testing.T) {
	obs := epoch
	l := Limits{ObservedAt: obs, Five: Window{Percent: 30, ResetsAt: obs.Add(5*time.Hour - time.Minute)}}
	if got := mapLimits(l, true, obs).Five; got.Projected != 0 || got.Percent != 30 {
		t.Errorf("window = %+v", got)
	}
}

func TestAWindowThatHasResetCountsAsEmpty(t *testing.T) {
	obs := epoch.Add(-6 * time.Hour)
	l := Limits{ObservedAt: obs, Five: Window{Percent: 80, ResetsAt: obs.Add(time.Hour)}, Seven: Window{Percent: 40, ResetsAt: epoch.Add(24 * time.Hour)}}
	got := mapLimits(l, true, epoch)
	if got.Five.Percent != 0 || !got.Five.ResetsAt.IsZero() || got.Five.Projected != 0 {
		t.Errorf("five = %+v", got.Five)
	}
	if got.Seven.Percent != 40 || got.ReadAt != obs {
		t.Errorf("seven = %+v, read at %v", got.Seven, got.ReadAt)
	}
}
