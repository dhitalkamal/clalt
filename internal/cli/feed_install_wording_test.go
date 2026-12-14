package cli

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// addOldClaltEntries appends the marker entries an older clalt wrote for the
// subagent events and PreToolUse to the settings file already on disk.
func addOldClaltEntries(t *testing.T, e *testEnv) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(e.settings()), &doc); err != nil {
		t.Fatal(err)
	}
	hooks, _ := doc["hooks"].(map[string]any)
	if hooks == nil {
		t.Fatal("no hooks in the settings after the first install")
	}
	for _, ev := range []string{"SubagentStart", "SubagentStop", "PreToolUse"} {
		entry := map[string]any{"hooks": []any{map[string]any{
			"type":    "command",
			"command": "[ -x '/bin/clalt' ] || exit 0; exec '/bin/clalt' hook " + ev + " clalt-feed",
		}}}
		list, _ := hooks[ev].([]any)
		hooks[ev] = append(list, entry)
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.settingsPath(), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// cleanupOnlyEnv is an install with only retired clalt hooks left to remove.
func cleanupOnlyEnv(t *testing.T) *testEnv {
	t.Helper()
	skipWindows(t, feedRefusedOnWindows)
	e := feedReady(t, feedUserFile)
	if code := e.run("feed", "install", "--yes"); code != 0 {
		t.Fatalf("first install: exit %d: %s", code, e.errOut.String())
	}
	addOldClaltEntries(t, e)
	e.reset()
	return e
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	return lines[len(lines)-1]
}

func TestFeedInstallThatOnlyRemovesOldHooksSaysSoAndReportsUpdated(t *testing.T) {
	e := cleanupOnlyEnv(t)

	if code := e.run("feed", "install", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	out := e.out.String()
	want := "this removes 3 old clalt hooks clalt no longer uses from " + e.settingsPath()
	if !strings.Contains(out, want) {
		t.Errorf("missing %q in\n%s", want, out)
	}
	if strings.Contains(out, "adds clalt's hooks") {
		t.Errorf("a cleanup-only run talks about adding hooks:\n%s", out)
	}
	if !strings.Contains(out, "updated "+e.settingsPath()+"\n") {
		t.Errorf("missing the updated line in\n%s", out)
	}
	if strings.Contains(out, "installed in ") {
		t.Errorf("a cleanup-only run says installed:\n%s", out)
	}
}

func TestFeedInstallThatOnlyRemovesOldHooksEndsItsConfirmationOnUpdated(t *testing.T) {
	e := cleanupOnlyEnv(t)

	if code := e.run("feed", "install", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	// the backup and uninstall hints follow the confirmation, so find it
	var confirm string
	for _, l := range strings.Split(e.out.String(), "\n") {
		if strings.HasPrefix(l, "updated ") || strings.HasPrefix(l, "installed in ") {
			confirm = l
		}
	}
	if confirm != "updated "+e.settingsPath() {
		t.Errorf("confirmation line = %q, want %q", confirm, "updated "+e.settingsPath())
	}
}

func TestFeedInstallThatOnlyRemovesOldHooksAnsweredNoLeavesTheFileAndAsksNothingAboutInstalling(t *testing.T) {
	e := cleanupOnlyEnv(t)
	before := e.settings()
	e.app.In = strings.NewReader("n\n")

	code := e.run("feed", "install")

	if code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}
	if e.settings() != before {
		t.Error("the settings changed though the answer was no")
	}
	out := e.out.String()
	if strings.Contains(out, "adds clalt's hooks") || strings.Contains(out, "install the feed?") || strings.Contains(out, "not installed") {
		t.Errorf("the prompt or the refusal talks about installing:\n%s", out)
	}
	if !strings.Contains(out, "this removes 3 old clalt hooks") {
		t.Errorf("the prompt does not say what it removes:\n%s", out)
	}
}

func TestFeedInstallThatAddsAndRemovesSaysBothAndEndsInstalled(t *testing.T) {
	skipWindows(t, feedRefusedOnWindows)
	e := feedReady(t, feedOlderClaltFile)

	if code := e.run("feed", "install", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	out := e.out.String()
	if !regexp.MustCompile(`this adds \d+ hooks and removes 3 old ones`).MatchString(out) {
		t.Errorf("missing the adds-and-removes sentence in\n%s", out)
	}
	if !strings.Contains(out, "installed in "+e.settingsPath()) {
		t.Errorf("missing the installed line in\n%s", out)
	}
}

func TestFeedInstallWithNothingRetiredKeepsTheAddsWording(t *testing.T) {
	skipWindows(t, feedRefusedOnWindows)
	e := feedReady(t, feedUserFile)

	if code := e.run("feed", "install", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	out := e.out.String()
	for _, want := range []string{"this adds clalt's hooks (", "installed in "} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}
