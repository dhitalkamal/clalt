package cli

import (
	"runtime"
	"testing"
)

func TestFeedSettingsNoLongerInstallsTheSubagentEvents(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("posix quoting")
	}
	raw, err := feedSettings("/bin/clalt", nil)
	if err != nil {
		t.Fatal(err)
	}
	p := parseSettings(t, raw)

	for _, event := range []string{"SubagentStart", "SubagentStop", "PreToolUse"} {
		if _, ok := p.Hooks[event]; ok {
			t.Errorf("%s is still installed", event)
		}
	}
}

func TestFeedInstallWritesNoSubagentEntriesIntoSettings(t *testing.T) {
	skipWindows(t, feedRefusedOnWindows)
	e := feedReady(t, feedUserFile)

	if code := e.run("feed", "install", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	p := parseSettings(t, e.settings())
	for _, event := range []string{"SubagentStart", "SubagentStop", "PreToolUse"} {
		if _, ok := p.Hooks[event]; ok {
			t.Errorf("%s was written into settings", event)
		}
	}
	if _, ok := p.Hooks["SessionStart"]; !ok {
		t.Error("the other events are gone too")
	}
}
