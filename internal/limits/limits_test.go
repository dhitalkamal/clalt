package limits

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dhitalkamal/clalt/internal/feed"
	"github.com/dhitalkamal/clalt/internal/registry"
)

var t0 = time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)

type staticAccounts []Account

func (s staticAccounts) Accounts() ([]Account, error) { return s, nil }

type staticReadings map[string]Reading

func (s staticReadings) Reading(id string) (Reading, bool) { r, ok := s[id]; return r, ok }

type staticLive map[string]bool

func (s staticLive) Live() (map[string]bool, error) { return s, nil }

// a five hour window with the given use and reset time
func win5(pct float64, resets time.Time) *Window { return &Window{UsedPct: pct, ResetsAt: resets} }

// fixture is a registry and a feed inside a temp dir.
type fixture struct {
	t    *testing.T
	reg  registry.Registry
	feed feed.Store
	accs []Account
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	return &fixture{
		t:    t,
		reg:  registry.Registry{Dir: filepath.Join(root, "sessions")},
		feed: feed.Store{Dir: filepath.Join(root, "feed")},
		accs: []Account{{ID: "work", Label: "work"}, {ID: "personal", Label: "personal"}},
	}
}

func (f *fixture) record(handle, account string, pid int) {
	f.t.Helper()
	err := f.reg.Create(registry.Record{Handle: handle, Account: account, Cwd: "/p/app", WrapperPID: pid, PID: pid, StartedAt: t0.Add(-time.Hour)})
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) state(handle, account string, st feed.State, at time.Time) {
	f.t.Helper()
	err := f.feed.UpdateSession(handle, account, at, func(s *feed.SessionState) bool { s.State = st; return true })
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) build() []AccountOut {
	f.t.Helper()
	now := func() time.Time { return t0 }
	out, err := Build(Sources{
		Accounts: staticAccounts(f.accs), Readings: Feed{Store: f.feed},
		Live: Sessions{Registry: f.reg, Feed: f.feed, Now: now}, Now: now,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func byID(list []AccountOut) map[string]AccountOut {
	by := map[string]AccountOut{}
	for _, a := range list {
		by[a.ID] = a
	}
	return by
}

func TestForecastHitsTheLimitAtTheAveragePace(t *testing.T) {
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	resets := now.Add(2 * time.Hour) // window started 3h ago
	// 75 percent in 3h is 25 per hour: 25 left is 1h
	f := forecastOf(Reading{FiveHour: win5(75, resets), ReadAt: now}, true, now)
	if f.FiveHourAt == nil || !f.FiveHourAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("fiveHourAt = %v, want in 1h", f.FiveHourAt)
	}
	if f.PacePctPerHour != 25 {
		t.Errorf("pace = %v, want 25", f.PacePctPerHour)
	}
}

func TestForecastIsNullWhenThereIsNothingToForecast(t *testing.T) {
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	resets := now.Add(2 * time.Hour)
	cases := map[string]struct {
		r    Reading
		live bool
	}{
		"no live session":     {Reading{FiveHour: win5(75, resets), ReadAt: now}, false},
		"no five hour window": {Reading{ReadAt: now}, true},
		"never read":          {Reading{FiveHour: win5(75, resets)}, true},
		"stale reading":       {Reading{FiveHour: win5(75, resets), ReadAt: now.Add(-time.Hour)}, true},
		"nothing used":        {Reading{FiveHour: win5(0, resets), ReadAt: now}, true},
		"will not fill":       {Reading{FiveHour: win5(10, resets), ReadAt: now}, true},
		"window just began":   {Reading{FiveHour: win5(3, now.Add(5*time.Hour-time.Minute)), ReadAt: now}, true},
	}
	for name, c := range cases {
		if f := forecastOf(c.r, c.live, now); f.FiveHourAt != nil || f.PacePctPerHour != 0 {
			t.Errorf("%s: forecast %+v, want empty", name, f)
		}
	}
}

func TestForecastNeverPointsIntoThePast(t *testing.T) {
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	// read 10 minutes ago at 99 percent after 3h: it filled since
	r := Reading{FiveHour: win5(99.5, now.Add(2*time.Hour)), ReadAt: now.Add(-10 * time.Minute)}
	if f := forecastOf(r, true, now); f.FiveHourAt == nil || f.FiveHourAt.Before(now) {
		t.Errorf("fiveHourAt = %v, want now at the earliest", f.FiveHourAt)
	}
}

func TestBuildForecastsOnlyAnAccountWithALiveSession(t *testing.T) {
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)
	out, err := Build(Sources{
		Accounts: staticAccounts{{ID: "work", Label: "WORK"}, {ID: "idle", Label: "IDLE"}},
		Readings: staticReadings{
			"work": {FiveHour: win5(75, now.Add(2*time.Hour)), ReadAt: now},
			"idle": {FiveHour: win5(75, now.Add(2*time.Hour)), ReadAt: now},
		},
		Live: staticLive{"work": true},
		Now:  func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	by := byID(out)
	if by["work"].Forecast.FiveHourAt == nil {
		t.Error("work has a live session and a pace, want a forecast")
	}
	if by["idle"].Forecast.FiveHourAt != nil {
		t.Error("idle has no session, want no forecast")
	}
}

func TestAccountsAreSortedByLabelThenIDAndEncodeAsAList(t *testing.T) {
	f := newFixture(t)
	f.accs = []Account{{ID: "b", Label: "same"}, {ID: "z", Label: "alpha"}, {ID: "a", Label: "same"}}
	out := f.build()
	if len(out) != 3 || out[0].ID != "z" || out[1].ID != "a" || out[2].ID != "b" {
		t.Errorf("order = %+v", out)
	}
	f.accs = nil
	raw, _ := json.Marshal(f.build())
	if string(raw) != "[]" {
		t.Errorf("no accounts must encode as [], got %s", raw)
	}
}

func TestLimitsAreNullWhenUnknownAndFilledWhenKnown(t *testing.T) {
	f := newFixture(t)
	reset := t0.Add(2 * time.Hour)
	if err := f.feed.MergeLimits("work", &feed.Window{UsedPct: 41.5, ResetsAt: reset}, nil, t0); err != nil {
		t.Fatal(err)
	}
	out := f.build()
	by := byID(out)
	w := by["work"].Limits
	if w.FiveHour == nil || w.FiveHour.UsedPct != 41.5 || !w.FiveHour.ResetsAt.Equal(reset) {
		t.Errorf("work five hour = %+v", w.FiveHour)
	}
	if w.SevenDay != nil || w.ReadAt == nil {
		t.Errorf("work seven day must be null (unknown, not 0) and readAt set: %+v", w)
	}
	p := by["personal"].Limits
	if p.FiveHour != nil || p.SevenDay != nil || p.ReadAt != nil {
		t.Errorf("personal has no reading at all: %+v", p)
	}
	raw, _ := json.Marshal(out)
	if !strings.Contains(string(raw), `"sevenDay":null`) || !strings.Contains(string(raw), `"readAt":null`) {
		t.Errorf("unknown must encode as null: %s", raw)
	}
}

func TestAWindowThatHasResetIsUnknown(t *testing.T) {
	f := newFixture(t)
	if err := f.feed.MergeLimits("work", &feed.Window{UsedPct: 90, ResetsAt: t0.Add(-time.Minute)}, nil, t0.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if w := byID(f.build())["work"].Limits.FiveHour; w != nil {
		t.Errorf("a window that reset since the reading must not show the old figure: %+v", w)
	}
}

func TestAnEmailLookingLabelOrIdIsCutAtTheAt(t *testing.T) {
	f := newFixture(t)
	f.accs = []Account{{ID: "me@example.com", Label: "me@example.com"}, {ID: "x", Label: "@corp"}}
	out := f.build()
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "@") || strings.Contains(string(raw), "example.com") {
		t.Errorf("accounts have an email-looking value: %s", raw)
	}
	labels := map[string]bool{}
	for _, a := range out {
		labels[a.Label] = true
	}
	if !labels["me"] || !labels["account"] {
		t.Errorf("accounts %+v", out)
	}
}

func TestARunningWrapperMakesItsAccountLive(t *testing.T) {
	f := newFixture(t)
	f.record("0123456789abcdef", "work", os.Getpid())
	live, err := Sessions{Registry: f.reg, Feed: f.feed, Now: func() time.Time { return t0 }}.Live()
	if err != nil {
		t.Fatal(err)
	}
	if !live["work"] || live["personal"] {
		t.Errorf("live = %v, want work only", live)
	}
}

func TestAnEndedOrStaleSessionIsNotLive(t *testing.T) {
	f := newFixture(t)
	f.record("0123456789abcdef", "work", os.Getpid())
	f.state("0123456789abcdef", "work", feed.StateEnded, t0)
	f.state("ext-aaaa-1111", "personal", feed.StateBusy, t0.Add(-7*time.Hour))
	f.state("ext-bbbb-2222", "other", feed.StateBusy, t0.Add(-time.Minute))
	live, err := Sessions{Registry: f.reg, Feed: f.feed, Now: func() time.Time { return t0 }}.Live()
	if err != nil {
		t.Fatal(err)
	}
	if live["work"] || live["personal"] || !live["other"] {
		t.Errorf("live = %v, want only the fresh plain claude session's account", live)
	}
}

func TestEveryNameIsCleanedAndCapped(t *testing.T) {
	f := newFixture(t)
	f.accs = []Account{{ID: "wo\x1b[31mrk\x00", Label: "wo\x1b]0;pwned\x07rk\u202e\n" + strings.Repeat("x", 500)}}
	out := f.build()
	raw, _ := json.Marshal(out)
	for _, bad := range []string{"\\u001b", "\\u0007", "\\u202e", "\\u0000", "\\n", "pwned"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("accounts contain %q: %s", bad, raw)
		}
	}
	if n := len([]rune(out[0].Label)); n > maxName {
		t.Errorf("label not capped: %d characters", n)
	}
}

func TestADeadWrapperIsNotLive(t *testing.T) {
	f := newFixture(t)
	f.record("fedcba9876543210", "work", 999999999)
	live, err := Sessions{Registry: f.reg, Feed: f.feed, Now: func() time.Time { return t0 }}.Live()
	if err != nil {
		t.Fatal(err)
	}
	if live["work"] {
		t.Errorf("live = %v, a session whose wrapper is gone is not live", live)
	}
}
