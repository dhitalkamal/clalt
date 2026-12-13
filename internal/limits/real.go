package limits

import (
	"time"

	"github.com/dhitalkamal/clalt/internal/feed"
	"github.com/dhitalkamal/clalt/internal/registry"
)

// extFresh is how recently a plain claude session must have reported to count
// as live: it has no wrapper whose death would show, only the feed.
const extFresh = 6 * time.Hour

// Feed reads the limits the statusline recorded in the feed.
type Feed struct{ Store feed.Store }

// Reading is the feed's last reading of the account.
func (f Feed) Reading(accountID string) (Reading, bool) {
	l, ok := f.Store.Limits(accountID)
	if !ok || (l.FiveHour == nil && l.SevenDay == nil) {
		return Reading{}, false
	}
	return Reading{FiveHour: win(l.FiveHour), SevenDay: win(l.SevenDay), ReadAt: l.ObservedAt}, true
}

func win(w *feed.Window) *Window {
	if w == nil {
		return nil
	}
	return &Window{UsedPct: w.UsedPct, ResetsAt: w.ResetsAt}
}

// Sessions finds the live sessions of this machine: clalt run sessions whose
// wrapper is alive and has not ended, and plain claude sessions that reported
// lately. Now is time.Now when nil.
type Sessions struct {
	Registry registry.Registry
	Feed     feed.Store
	Now      func() time.Time
}

// Live names the accounts with a live session. it only reads.
func (s Sessions) Live() (map[string]bool, error) {
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	entries, _, err := s.Registry.Scan()
	if err != nil {
		return nil, err
	}
	live := map[string]bool{}
	for _, e := range entries {
		if !e.Alive {
			continue
		}
		// a wrapper the feed has not heard of yet is starting, which is live
		if st, ok := s.Feed.Session(e.Handle); ok && st.State == feed.StateEnded {
			continue
		}
		live[e.Account] = true
	}
	all, err := s.Feed.Sessions()
	if err != nil {
		return live, nil
	}
	for _, st := range all {
		if !feed.IsExt(st.Handle) || st.State == feed.StateEnded || now().Sub(st.UpdatedAt) > extFresh {
			continue
		}
		live[st.Account] = true
	}
	return live, nil
}
