package feed

import (
	"os"
	"path/filepath"
	"testing"
)

const legacySessionFile = `{"handle":"0123456789abcdef","account":"work","state":"busy","since":"2026-10-23T12:00:00Z","updatedAt":"2026-10-23T12:00:00Z",
"subagents":[{"id":"a1","type":"Explore","label":"scan repo","state":"running","startedAt":"2026-10-23T12:00:00Z"}],
"pendingAgents":[{"type":"Plan","label":"plan it"}]}`

func TestSessionFileWithOldSubagentKeysStillLoadsAndMovesOn(t *testing.T) {
	s := newStore(t)
	_ = os.MkdirAll(filepath.Join(s.Dir, "sessions"), 0o700)
	if err := os.WriteFile(filepath.Join(s.Dir, "sessions", h1+".json"), []byte(legacySessionFile), 0o600); err != nil {
		t.Fatal(err)
	}

	got, ok := s.Session(h1)
	if !ok || got.State != StateBusy || got.Account != "work" {
		t.Fatalf("old file did not load: %+v %v", got, ok)
	}
	err := s.UpdateSession(h1, "work", t0, func(x *SessionState) bool { return ApplyHook(x, "Stop", HookInput{}, t0) })
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Session(h1); got.State != StateIdle {
		t.Errorf("state %s after Stop, want idle", got.State)
	}
}
