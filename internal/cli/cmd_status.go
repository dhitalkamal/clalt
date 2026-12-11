package cli

// statusVersion is the version of the status document. other tools (deskside)
// read it, so a field is only ever added; a change that would break a reader
// gets a new version.
const statusVersion = 1

// statusAccount is one account as other tools see it: no email, org or plan,
// only what is needed to name a claude config folder.
type statusAccount struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	ConfigDir string `json:"configDir"`
	// Default is set for the account plain claude (~/.claude) is signed in as
	Default bool `json:"default"`
}

type statusDoc struct {
	Version  int             `json:"version"`
	Accounts []statusAccount `json:"accounts"`
}

// cmdStatus prints the accounts and their folders. it reads the state file
// only and never asks claude, so it is cheap enough to call often.
func (a *App) cmdStatus(args []string) error {
	if len(args) > 0 {
		return usageError{"status takes no arguments", "clalt status [--json]"}
	}
	accts, err := a.visibleAccounts()
	if err != nil {
		return err
	}
	def := a.defaultHomeAccount()
	doc := statusDoc{Version: statusVersion, Accounts: []statusAccount{}}
	for _, acc := range accts {
		row := rowFor(acc)
		doc.Accounts = append(doc.Accounts, statusAccount{ID: row.ID, Label: row.Label, ConfigDir: row.Folder, Default: row.ID == def})
	}
	if a.JSON {
		return a.emitJSON(doc)
	}
	if len(doc.Accounts) == 0 {
		a.printf("no accounts yet. sign one in with: clalt login <name>\n")
		return nil
	}
	for _, s := range doc.Accounts {
		mark := ""
		if s.Default {
			mark = " (default)"
		}
		a.printf("%s%s  %s\n", s.Label, mark, s.ConfigDir)
	}
	return nil
}
