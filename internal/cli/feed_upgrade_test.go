package cli

import (
	"strings"
	"testing"
)

// what an older clalt wrote: its marker entries on the subagent events and on
// PreToolUse, next to the user's own hooks on the same events.
const feedOlderClaltFile = `{
  "hooks": {
    "SessionStart": [{"hooks": [{"type": "command", "command": "[ -x '/bin/clalt' ] || exit 0; exec '/bin/clalt' hook SessionStart clalt-feed"}]}],
    "SubagentStart": [
      {"hooks": [{"type": "command", "command": "say sub"}]},
      {"hooks": [{"type": "command", "command": "[ -x '/bin/clalt' ] || exit 0; exec '/bin/clalt' hook SubagentStart clalt-feed"}]}
    ],
    "SubagentStop": [{"hooks": [{"type": "command", "command": "[ -x '/bin/clalt' ] || exit 0; exec '/bin/clalt' hook SubagentStop clalt-feed"}]}],
    "PreToolUse": [
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "echo pre"}]},
      {"matcher": "Agent|Task", "hooks": [{"type": "command", "command": "[ -x '/bin/clalt' ] || exit 0; exec '/bin/clalt' hook PreToolUse clalt-feed"}]}
    ],
    "Stop": [{"hooks": [{"type": "command", "command": "say done"}]}]
  }
}
`

func (p parsedSettings) commands(event string) []string {
	var out []string
	for _, g := range p.Hooks[event] {
		for _, h := range g.Hooks {
			out = append(out, h.Command)
		}
	}
	return out
}

func TestFeedInstallOverAnOlderClaltDropsItsSubagentEntriesAndKeepsTheUsers(t *testing.T) {
	skipWindows(t, feedRefusedOnWindows)
	e := feedReady(t, feedOlderClaltFile)

	if code := e.run("feed", "install", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, e.errOut.String())
	}

	p := parseSettings(t, e.settings())
	for _, event := range []string{"SubagentStart", "SubagentStop", "PreToolUse"} {
		for _, c := range p.commands(event) {
			if strings.Contains(c, "clalt-feed") {
				t.Errorf("a clalt entry is left under %s: %s", event, c)
			}
		}
	}
	if got := p.commands("SubagentStart"); len(got) != 1 || got[0] != "say sub" {
		t.Errorf("the user's SubagentStart hooks = %q, want [say sub]", got)
	}
	if got := p.commands("PreToolUse"); len(got) != 1 || got[0] != "echo pre" {
		t.Errorf("the user's PreToolUse hooks = %q, want [echo pre]", got)
	}
	if _, ok := p.Hooks["SubagentStop"]; ok {
		t.Error("SubagentStop is still a key though it only held clalt's entry")
	}

	ours := 0
	for _, c := range p.commands("SessionStart") {
		if strings.Contains(c, "clalt-feed") {
			ours++
		}
	}
	if ours != 1 {
		t.Errorf("SessionStart has %d clalt entries, want 1", ours)
	}
	if !strings.Contains(strings.Join(p.commands("Stop"), "\n"), "say done") {
		t.Errorf("the user's Stop hook is gone: %q", p.commands("Stop"))
	}
}
