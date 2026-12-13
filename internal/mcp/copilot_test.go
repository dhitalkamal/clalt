package mcp

import (
	"testing"

	"github.com/dhitalkamal/clalt/internal/office"
)

// withCopilot is fake() plus one Copilot session.
func withCopilot() Backend {
	b := fake()
	snap, _ := b.Snapshot()
	snap.Sessions = append(snap.Sessions, office.SessionOut{
		Handle: "cp-abc", Account: "~copilot", Tool: "copilot", Project: "site", State: "busy", StartedAt: t0, Subagents: []office.Subagent{},
	})
	b.Snapshot = func() (office.Snapshot, error) { return snap, nil }
	return b
}

func TestSessionsSayTheirTool(t *testing.T) {
	list := payload(t, call(t, withCopilot(), "sessions", `{}`))["sessions"].([]any)
	tools := map[string]any{}
	for _, s := range list {
		m := s.(map[string]any)
		tools[m["handle"].(string)] = m["tool"]
	}
	if tools["cp-abc"] != "copilot" || tools["h1"] != "claude" {
		t.Errorf("%v", tools)
	}
}
