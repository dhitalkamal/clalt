package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/dhitalkamal/clalt/internal/account"
	"github.com/dhitalkamal/clalt/internal/rules"
)

// resolveForFolder picks the account to run in cwd, and returns the line for
// stderr that says why. it never ranks: a folder rule decides, else the account
// plain claude is signed in as, else the only one that could serve the folder.
// nameHint is how the caller's command takes an account name, for the advice.
func (a *App) resolveForFolder(cwd, nameHint string) (account.Account, string, error) {
	accts, err := a.visibleAccounts()
	if err != nil {
		return account.Account{}, "", err
	}
	if len(accts) == 0 {
		return account.Account{}, "", errors.New("there are no accounts yet. sign one in with: clalt login <name>")
	}
	allRules, err := a.Store.AllRules()
	if err != nil {
		return account.Account{}, "", err
	}
	signedIn := func(acc account.Account) bool {
		return !acc.Meta.SignedInAt.IsZero() && acc.Meta.Email != ""
	}

	var ruled, allowed []account.Account
	for _, acc := range accts {
		if !signedIn(acc) {
			continue
		}
		folders := allRules[acc.Name].Folders
		if !rules.Allows(folders, cwd) {
			continue
		}
		allowed = append(allowed, acc)
		if len(folders) > 0 {
			ruled = append(ruled, acc)
		}
	}

	switch len(ruled) {
	case 1:
		return ruled[0], fmt.Sprintf("using %s: folder rule for %s", clean(ruled[0].Label()), clean(cwd)), nil
	case 0:
	default:
		names := make([]string, len(ruled))
		for i, acc := range ruled {
			names[i] = clean(acc.Label())
		}
		return account.Account{}, "", fmt.Errorf("more than one account has a folder rule for %s: %s. choose one with %s",
			clean(cwd), strings.Join(names, ", "), nameHint)
	}

	if id := a.defaultHomeAccount(); id != "" {
		for _, acc := range allowed {
			if acc.Name == id {
				return acc, fmt.Sprintf("using %s: the account plain claude is signed in as", clean(acc.Label())), nil
			}
		}
	}
	if len(allowed) == 1 {
		return allowed[0], fmt.Sprintf("using %s: the only account", clean(allowed[0].Label())), nil
	}

	why := make([]string, len(accts))
	for i, acc := range accts {
		label := clean(acc.Label())
		switch {
		case !signedIn(acc):
			why[i] = label + ": is not signed in"
		case !rules.Allows(allRules[acc.Name].Folders, cwd):
			why[i] = label + ": its folder rules do not include " + clean(cwd)
		default:
			why[i] = label + ": allowed here"
		}
	}
	return account.Account{}, "", fmt.Errorf("no account can be picked for %s: %s. choose one with %s, or allow a folder with: clalt rules <name> --add-folder %s",
		clean(cwd), strings.Join(why, "; "), nameHint, clean(cwd))
}

// notReady asks claude whether the account is signed in as the person it was
// set up for, and says what is wrong when it is not, with how to fix it.
func (a *App) notReady(acc account.Account) string {
	folder, err := folderFor(acc)
	if err != nil {
		return clean(err.Error())
	}
	st, err := liveStatus(folder)
	if err != nil {
		return "could not check the sign-in: " + clean(err.Error())
	}
	if ok, why, text := checkSignIn(st, folder, acc.Meta); !ok {
		return text + ". " + loginAdvice(why, shown(acc))
	}
	return ""
}
