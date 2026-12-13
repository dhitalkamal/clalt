// Package limits builds the per account view of the plan limits that the mcp
// server reports: each account's 5h and 7d windows from the feed and when the
// 5h window fills at the current pace.
package limits

import (
	"math"
	"sort"
	"time"

	"github.com/dhitalkamal/clalt/internal/dashboard"
)

// Account is one clalt account, by its id and label.
type Account struct {
	ID    string
	Label string
}

// Window is one rate limit window of an account.
type Window struct {
	UsedPct  float64
	ResetsAt time.Time
}

// Reading is what the feed knows of an account. a nil window is unknown, which
// is not 0 percent. a zero ReadAt means there is no reading at all.
type Reading struct {
	FiveHour *Window
	SevenDay *Window
	ReadAt   time.Time
}

// AccountSource lists the accounts.
type AccountSource interface {
	Accounts() ([]Account, error)
}

// ReadingSource gives an account's last reading, false when there is none.
type ReadingSource interface {
	Reading(accountID string) (Reading, bool)
}

// LiveSource names the accounts that have a session which is not over.
type LiveSource interface {
	Live() (map[string]bool, error)
}

// Sources is everything Build reads. Live may be nil, which forecasts nothing;
// Now is time.Now when nil.
type Sources struct {
	Accounts AccountSource
	Readings ReadingSource
	Live     LiveSource
	Now      func() time.Time
}

// AccountOut is an account with its limits, by label only.
type AccountOut struct {
	ID     string    `json:"id"`
	Label  string    `json:"label"`
	Limits LimitsOut `json:"limits"`
	// Forecast is when the 5h window fills at the current pace, see forecastOf.
	Forecast ForecastOut `json:"forecast"`
}

// LimitsOut holds the two windows, null when unknown, and when they were read.
type LimitsOut struct {
	FiveHour *WindowOut `json:"fiveHour"`
	SevenDay *WindowOut `json:"sevenDay"`
	ReadAt   *time.Time `json:"readAt"`
}

// WindowOut is one rate limit window.
type WindowOut struct {
	UsedPct  float64   `json:"usedPct"`
	ResetsAt time.Time `json:"resetsAt"`
}

// ForecastOut says when an account reaches its 5h limit at the pace of the
// window so far. FiveHourAt is null when there is no live session, no recent
// reading, too little data, or the window resets first.
type ForecastOut struct {
	FiveHourAt     *time.Time `json:"fiveHourAt"`
	PacePctPerHour float64    `json:"pacePctPerHour"`
}

const (
	fiveHours = 5 * time.Hour
	// a reading older than this says too little about the pace right now
	maxReadAge = 30 * time.Minute
)

// Build reads the sources once and returns the accounts sorted by label, then
// id. names are cleaned and never carry an email; the list is never nil.
func Build(src Sources) ([]AccountOut, error) {
	now := time.Now
	if src.Now != nil {
		now = src.Now
	}
	accts, err := src.Accounts.Accounts()
	if err != nil {
		return nil, err
	}
	live := map[string]bool{}
	if src.Live != nil {
		if live, err = src.Live.Live(); err != nil {
			return nil, err
		}
	}
	t := now()
	out := make([]AccountOut, 0, len(accts))
	for _, a := range accts {
		o := AccountOut{ID: NoEmail(clean(a.ID, maxName)), Label: NoEmail(clean(a.Label, maxName))}
		if r, ok := src.Readings.Reading(a.ID); ok {
			o.Limits = limitsOut(r, t)
			o.Forecast = forecastOf(r, live[a.ID], t)
		}
		out = append(out, o)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Label != out[j].Label {
			return out[i].Label < out[j].Label
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// limitsOut drops a window that has reset since it was read: its figure
// describes a window that is over.
func limitsOut(r Reading, now time.Time) LimitsOut {
	out := LimitsOut{FiveHour: windowOut(r.FiveHour, now), SevenDay: windowOut(r.SevenDay, now)}
	if !r.ReadAt.IsZero() {
		at := r.ReadAt
		out.ReadAt = &at
	}
	return out
}

func windowOut(w *Window, now time.Time) *WindowOut {
	if w == nil || !w.ResetsAt.After(now) {
		return nil
	}
	return &WindowOut{UsedPct: w.UsedPct, ResetsAt: w.ResetsAt}
}

// forecastOf uses the dashboard's pace math. live says the account has a
// session that is not over: with none the pace is not going to continue.
func forecastOf(r Reading, live bool, now time.Time) ForecastOut {
	w := r.FiveHour
	if !live || w == nil || r.ReadAt.IsZero() || now.Sub(r.ReadAt) > maxReadAge || !w.ResetsAt.After(now) {
		return ForecastOut{}
	}
	perHour, full, ok := dashboard.PaceFill(w.UsedPct, w.ResetsAt, r.ReadAt, fiveHours)
	if !ok || !full.Before(w.ResetsAt) {
		return ForecastOut{}
	}
	if full.Before(now) {
		full = now
	}
	return ForecastOut{FiveHourAt: &full, PacePctPerHour: math.Round(perHour*10) / 10}
}
