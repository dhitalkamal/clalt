package live

import (
	"time"

	"github.com/dhitalkamal/clalt/internal/dashboard"
)

const (
	fiveHours = 5 * time.Hour
	sevenDays = 7 * 24 * time.Hour
)

// mapLimits turns what the feed reported into the dashboard's limits. a window
// that has reset since the reading counts as empty, and the reading's age says
// how old the rest is.
func mapLimits(l Limits, ok bool, now time.Time) dashboard.Limits {
	if !ok {
		return dashboard.Limits{}
	}
	out := dashboard.Limits{
		Five:   mapWindow(l.Five, l.ObservedAt, fiveHours, now),
		Seven:  mapWindow(l.Seven, l.ObservedAt, sevenDays, now),
		ReadAt: l.ObservedAt,
	}
	return out
}

func mapWindow(w Window, observed time.Time, length time.Duration, now time.Time) dashboard.Window {
	if w.Unknown {
		return dashboard.Window{Unknown: true}
	}
	if !w.ResetsAt.IsZero() && !w.ResetsAt.After(now) {
		return dashboard.Window{}
	}
	out := dashboard.Window{Percent: clamp(w.Percent), ResetsAt: w.ResetsAt}
	perHour, full, ok := dashboard.PaceFill(float64(out.Percent), w.ResetsAt, observed, length)
	if !ok {
		return out
	}
	out.Projected = min(int(perHour*length.Hours()+0.5), 999)
	if out.Percent >= 100 {
		out.RunsOutAt = observed
	} else if full.Before(w.ResetsAt) {
		out.RunsOutAt = full
	}
	return out
}

func clamp(p int) int { return max(0, min(p, 100)) }
