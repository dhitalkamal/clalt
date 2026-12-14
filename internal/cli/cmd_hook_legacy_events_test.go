package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dhitalkamal/clalt/internal/config"
	"github.com/dhitalkamal/clalt/internal/feed"
)

// rawSession is the feed session file as written to disk, so the checks hold
// whether or not the struct still has the old fields.
func rawSession(t *testing.T, handle string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(config.FeedDir(), "sessions", handle+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestHookLegacySubagentEventsAreSilentNoOpsThatRecordNothing(t *testing.T) {
	for _, step := range []struct{ name, event, payload string }{
		{"start", "SubagentStart", `{"session_id":"c1","agent_id":"a1","agent_type":"Explore"}`},
		{"stop", "SubagentStop", `{"session_id":"c1","agent_id":"a1","agent_type":"Explore","agent_transcript_path":"/t","last_assistant_message":"TOPSECRET"}`},
		{"agent call", "PreToolUse", `{"session_id":"c1","tool_name":"Agent","tool_input":{"description":"scan repo","subagent_type":"Explore","prompt":"TOPSECRET"}}`},
	} {
		t.Run(step.name, func(t *testing.T) {
			e := newEnv(t)
			h := liveHandle(t)
			e.hook("SessionStart", `{"session_id":"c1","cwd":"/w"}`)

			code := e.hook(step.event, step.payload)

			if code != 0 || e.out.Len() != 0 || e.errOut.Len() != 0 {
				t.Fatalf("exit %d out %q err %q", code, e.out.String(), e.errOut.String())
			}
			raw := rawSession(t, h)
			for _, key := range []string{`"subagents"`, `"pendingAgents"`, "TOPSECRET", "scan repo"} {
				if strings.Contains(raw, key) {
					t.Errorf("session file has %s:\n%s", key, raw)
				}
			}
			if st, _ := feedStore().Session(h); st.State != feed.StateIdle {
				t.Errorf("state %s, want idle", st.State)
			}
		})
	}
}

func TestHookKeepsPromptAndReplyTextOutOfTheSessionFile(t *testing.T) {
	e := newEnv(t)
	h := liveHandle(t)
	e.hook("SessionStart", `{"session_id":"c1","cwd":"/w"}`)

	e.hook("UserPromptSubmit", `{"session_id":"c1","prompt":"TOPSECRET"}`)
	e.hook("Stop", `{"session_id":"c1","last_assistant_message":"TOPSECRET"}`)

	if raw := rawSession(t, h); strings.Contains(raw, "TOPSECRET") {
		t.Errorf("session file has the text:\n%s", raw)
	}
}
