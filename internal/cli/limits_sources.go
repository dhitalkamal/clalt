package cli

import (
	"github.com/dhitalkamal/clalt/internal/config"
	"github.com/dhitalkamal/clalt/internal/feed"
	"github.com/dhitalkamal/clalt/internal/limits"
	"github.com/dhitalkamal/clalt/internal/registry"
)

// limitsAccounts lists the accounts clalt shows, by name and label.
type limitsAccounts struct{ app *App }

func (l limitsAccounts) Accounts() ([]limits.Account, error) {
	accts, err := l.app.visibleAccounts()
	if err != nil {
		return nil, err
	}
	out := make([]limits.Account, 0, len(accts))
	for _, acc := range accts {
		out = append(out, limits.Account{ID: acc.Name, Label: acc.Label()})
	}
	return out, nil
}

// limitsSources is this machine's accounts, feed readings and live sessions.
func (a *App) limitsSources() limits.Sources {
	store := feed.Store{Dir: config.FeedDir()}
	return limits.Sources{
		Accounts: limitsAccounts{app: a},
		Readings: limits.Feed{Store: store},
		Live:     limits.Sessions{Registry: registry.Registry{Dir: config.SessionsDir()}, Feed: store, Now: a.clock},
		Now:      a.clock,
	}
}
