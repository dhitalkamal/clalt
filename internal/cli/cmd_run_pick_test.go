package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dhitalkamal/clalt/internal/account"
	"github.com/dhitalkamal/clalt/internal/config"
	"github.com/dhitalkamal/clalt/internal/defaulthome"
)

// plainClaudeIsSignedInAs writes the cache that says ~/.claude is signed in as
// this account, by its real id.
func plainClaudeIsSignedInAs(t *testing.T, e *testEnv, label string) {
	t.Helper()
	if err := os.MkdirAll(config.ClaltDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	c := defaulthome.Cache{State: defaulthome.Matched, Account: e.account(label).Name, Email: label + "@example.com", CheckedAt: time.Now()}
	if err := defaulthome.Write(config.DefaultHomePath(), c); err != nil {
		t.Fatal(err)
	}
}

// ranAs is the folder of the account the last session ran as.
func ranAs(e *testEnv) string {
	e.t.Helper()
	_, env, _ := e.claude.session()
	return env["CLAUDE_CONFIG_DIR"]
}

func TestRunWithoutANamePicksTheOnlyAccount(t *testing.T) {
	e := newEnv(t)
	e.signIn("work", "w@example.com")

	if code := e.run("run"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	if got := ranAs(e); got != e.folder("work") {
		t.Errorf("ran as %q, want %q", got, e.folder("work"))
	}
	if msg := e.errOut.String(); !strings.Contains(msg, "using work: the only account") {
		t.Errorf("stderr does not say which account was used and why:\n%s", msg)
	}
	if strings.Contains(e.out.String(), "using") {
		t.Errorf("stdout is claude's, and it has the note: %q", e.out.String())
	}
}

func TestRunWithoutANameUsesTheOneAccountWhoseFolderRuleNamesTheFolder(t *testing.T) {
	e := newEnv(t)
	e.signIn("work", "w@example.com")
	e.signIn("home", "h@example.com")
	e.signIn("other", "o@example.com")
	workDir, homeDir := subfolder(t, "work"), subfolder(t, "home")
	e.setRules("work", account.Rules{Folders: []string{workDir}})
	e.setRules("home", account.Rules{Folders: []string{homeDir}})
	t.Chdir(homeDir)
	wd, _ := os.Getwd()

	if code := e.run("run"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	if got := ranAs(e); got != e.folder("home") {
		t.Errorf("ran as %q, want home", got)
	}
	if msg := e.errOut.String(); !strings.Contains(msg, "using home: folder rule for "+wd) {
		t.Errorf("stderr:\n%s", msg)
	}
}

func TestRunWithoutANameWithTwoFolderRulesForTheFolderAsksForAName(t *testing.T) {
	e := newEnv(t)
	e.signIn("alpha", "a@example.com")
	e.signIn("beta", "b@example.com")
	dir := subfolder(t, "shared")
	e.setRules("alpha", account.Rules{Folders: []string{dir}})
	e.setRules("beta", account.Rules{Folders: []string{dir}})
	t.Chdir(dir)

	code := e.run("run")

	msg := e.errOut.String()
	if code != 1 || e.claude.sessionStarted() {
		t.Errorf("exit %d, session started %v: %s", code, e.claude.sessionStarted(), msg)
	}
	for _, want := range []string{"alpha", "beta", "clalt run <name>"} {
		if !strings.Contains(msg, want) {
			t.Errorf("stderr lacks %q:\n%s", want, msg)
		}
	}
}

func TestRunWithoutANameUsesTheAccountPlainClaudeIsSignedInAs(t *testing.T) {
	e := newEnv(t)
	e.signIn("alpha", "a@example.com")
	e.signIn("beta", "b@example.com")
	plainClaudeIsSignedInAs(t, e, "beta")

	if code := e.run("run"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	if got := ranAs(e); got != e.folder("beta") {
		t.Errorf("ran as %q, want beta", got)
	}
	if msg := e.errOut.String(); !strings.Contains(msg, "using beta: the account plain claude is signed in as") {
		t.Errorf("stderr:\n%s", msg)
	}
}

// the account of plain claude is not used where its rules forbid the folder; the
// only account that is allowed takes over
func TestRunWithoutANameDoesNotUsePlainClaudesAccountWhereItsRulesForbidTheFolder(t *testing.T) {
	e := newEnv(t)
	e.signIn("alpha", "a@example.com")
	e.signIn("beta", "b@example.com")
	plainClaudeIsSignedInAs(t, e, "beta")
	e.setRules("beta", account.Rules{Folders: []string{subfolder(t, "elsewhere")}})
	t.Chdir(subfolder(t, "here"))

	if code := e.run("run"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	if got := ranAs(e); got != e.folder("alpha") {
		t.Errorf("ran as %q, want alpha", got)
	}
	if msg := e.errOut.String(); !strings.Contains(msg, "using alpha: the only account") {
		t.Errorf("stderr:\n%s", msg)
	}
}

func TestRunWithoutANameWithSeveralPlainAccountsAsksForAName(t *testing.T) {
	e := newEnv(t)
	e.signIn("alpha", "a@example.com")
	e.signIn("beta", "b@example.com")

	code := e.run("run")

	msg := e.errOut.String()
	if code != 1 || e.claude.sessionStarted() {
		t.Errorf("exit %d, session started %v: %s", code, e.claude.sessionStarted(), msg)
	}
	for _, want := range []string{"clalt run <name>", "clalt rules <name> --add-folder"} {
		if !strings.Contains(msg, want) {
			t.Errorf("stderr lacks %q:\n%s", want, msg)
		}
	}
}

func TestRunWithoutANameSaysWhyNoAccountCanRun(t *testing.T) {
	e := newEnv(t)
	e.signIn("work", "w@example.com")
	addAccount(t, e, "fresh")
	e.setRules("work", account.Rules{Folders: []string{subfolder(t, "elsewhere")}})
	t.Chdir(subfolder(t, "here"))

	code := e.run("run")

	msg := e.errOut.String()
	if code != 1 || e.claude.sessionStarted() {
		t.Errorf("exit %d, session started %v: %s", code, e.claude.sessionStarted(), msg)
	}
	for _, want := range []string{"work: its folder rules do not include", "fresh: is not signed in", "clalt run <name>", "clalt rules <name> --add-folder"} {
		if !strings.Contains(msg, want) {
			t.Errorf("stderr lacks %q:\n%s", want, msg)
		}
	}
}

func TestRunWithoutANameWithNoAccountsSaysHowToSignIn(t *testing.T) {
	e := newEnv(t)

	code := e.run("run")

	if code != 1 || !strings.Contains(e.errOut.String(), "clalt login <name>") {
		t.Errorf("exit %d: %s", code, e.errOut.String())
	}
}

// the folder rule decides, and claude's word on the login is only heard by the
// run that follows: another account does not take over
func TestRunWithoutANameDoesNotSkipAFolderRuleAccountThatClaudeSaysIsSignedOut(t *testing.T) {
	e := newEnv(t)
	e.signIn("alpha", "a@example.com")
	e.signIn("beta", "b@example.com")
	dir := subfolder(t, "alpha-only")
	e.setRules("alpha", account.Rules{Folders: []string{dir}})
	e.claude.signOut(e.folder("alpha"))
	t.Chdir(dir)

	code := e.run("run")

	if code != 1 || e.claude.sessionStarted() || !strings.Contains(e.errOut.String(), "clalt login alpha") {
		t.Errorf("exit %d, started %v: %s", code, e.claude.sessionStarted(), e.errOut.String())
	}
}

func TestRunWithoutANameEndsWhenEveryAccountIsSignedOutAtClaude(t *testing.T) {
	e := newEnv(t)
	e.signIn("alpha", "a@example.com")
	e.claude.signOut(e.folder("alpha"))

	code := e.run("run")

	if code != 1 || e.claude.sessionStarted() || !strings.Contains(e.errOut.String(), "clalt login alpha") {
		t.Errorf("exit %d, started %v: %s", code, e.claude.sessionStarted(), e.errOut.String())
	}
}

func TestRunWithoutANameNeverPicksARemovedAccount(t *testing.T) {
	e := newEnv(t)
	e.signIn("gone", "g@example.com")
	e.signIn("kept", "k@example.com")
	if code := e.run("remove", "gone", "--force"); code != 0 {
		t.Fatalf("remove exited %d: %s", code, e.errOut.String())
	}
	e.reset()

	if code := e.run("run"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	if got := ranAs(e); got != e.folder("kept") {
		t.Errorf("ran as %q, want kept", got)
	}
}

func TestRunWithoutANamePassesTheArgumentsAfterTheDoubleDashToClaude(t *testing.T) {
	e := newEnv(t)
	e.signIn("work", "w@example.com")

	if code := e.run("run", "--", "--model", "opus", "-p", "hi"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	if argv, _, _ := e.claude.session(); !reflect.DeepEqual(argv, []string{"--model", "opus", "-p", "hi"}) {
		t.Errorf("claude got %v", argv)
	}
}

func TestRunWithoutANameStillRefusesAFlagOfItsOwn(t *testing.T) {
	e := newEnv(t)
	e.signIn("work", "w@example.com")

	code := e.run("run", "--model", "opus")

	if code != 2 || !strings.Contains(e.errOut.String(), "unknown flag --model") || e.claude.sessionStarted() {
		t.Errorf("exit %d: %s", code, e.errOut.String())
	}
}

// the rules decide what clalt chooses. a name is a choice already made
func TestRunByNameIgnoresTheFolderRules(t *testing.T) {
	e := newEnv(t)
	e.signIn("work", "w@example.com")
	e.setRules("work", account.Rules{Folders: []string{subfolder(t, "elsewhere")}})
	t.Chdir(subfolder(t, "here"))

	if code := e.run("run", "work"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	if got := ranAs(e); got != e.folder("work") {
		t.Errorf("ran as %q", got)
	}
	if strings.Contains(e.errOut.String(), "using") {
		t.Errorf("a named run said it chose:\n%s", e.errOut.String())
	}
}

func TestRunWithoutANameDoesNotTouchTheFoldersOfTheOthers(t *testing.T) {
	e := newEnv(t)
	e.signIn("alpha", "a@example.com")
	e.signIn("beta", "b@example.com")
	dir := subfolder(t, "alpha-only")
	e.setRules("alpha", account.Rules{Folders: []string{dir}})
	t.Chdir(dir)
	before := len(e.claude.calls("status"))

	if code := e.run("run"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	// one status call to pick, and the ones a run makes for itself
	asked := e.claude.calls("status")[before:]
	for _, folder := range asked {
		if folder != e.folder("alpha") {
			t.Errorf("claude was asked about %s, which was not picked", filepath.Base(folder))
		}
	}
}

func TestHelpSaysThatRunWithoutANameUsesTheAccountSetForTheFolder(t *testing.T) {
	e := newEnv(t)

	e.run("help")

	help := e.out.String()
	for _, want := range []string{"clalt run [-- ...]", "folder rule"} {
		if !strings.Contains(help, want) {
			t.Errorf("the help is missing %q:\n%s", want, help)
		}
	}
	if strings.Contains(help, "most room") {
		t.Errorf("the help still says accounts are ranked by room:\n%s", help)
	}
}
