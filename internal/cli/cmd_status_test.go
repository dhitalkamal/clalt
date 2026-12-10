package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// clalt status --json is the one thing other tools (deskside) read about the
// accounts: a versioned document with labels and folders, no emails, and it
// must not ask claude, so it stays fast.
func TestStatusJSONIsVersionOneWithLabelsAndFoldersButNoEmails(t *testing.T) {
	e := newEnv(t)
	e.signIn("work", "me@example.com")
	e.signIn("home", "you@example.com")
	before := len(e.claude.calls("status"))

	if code := e.run("status", "--json"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}
	var doc struct {
		Version  int `json:"version"`
		Accounts []struct {
			ID, Label, ConfigDir string
			Default              bool
		} `json:"accounts"`
	}
	if err := json.Unmarshal(e.out.Bytes(), &doc); err != nil {
		t.Fatalf("%v: %s", err, e.out.String())
	}
	if doc.Version != 1 || len(doc.Accounts) != 2 {
		t.Fatalf("doc = %s", e.out.String())
	}
	got := map[string]string{}
	for _, a := range doc.Accounts {
		got[a.Label] = a.ConfigDir
	}
	if got["work"] != e.folder("work") || got["home"] != e.folder("home") {
		t.Errorf("folders = %v", got)
	}
	if strings.Contains(e.out.String(), "@example.com") {
		t.Errorf("status leaks an email: %s", e.out.String())
	}
	if len(e.claude.calls("status")) != before {
		t.Error("status asked claude")
	}
}

func TestStatusWithNoAccountsIsAnEmptyList(t *testing.T) {
	e := newEnv(t)
	if code := e.run("status", "--json"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if got := strings.TrimSpace(e.out.String()); !strings.Contains(got, `"version": 1`) || !strings.Contains(got, `"accounts": []`) {
		t.Errorf("out = %s", got)
	}
}

func TestStatusTakesNoArguments(t *testing.T) {
	e := newEnv(t)
	if code := e.run("status", "extra"); code != 2 {
		t.Errorf("exit %d", code)
	}
}
