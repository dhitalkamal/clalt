package wrapper

import (
	"strings"
	"testing"
)

func TestASessionAtItsLimitIsNeverMovedWithoutARequest(t *testing.T) {
	r := newRig(t)
	r.run()
	// a paused session with another account free: still no move, since nobody asked
	r.idle()
	settle()

	if n := len(r.launch.started()); n != 1 {
		t.Errorf("claude was started %d times, want 1: nothing moves a session but a request", n)
	}
	if n := len(r.acc.calls()); n != 0 {
		t.Errorf("an account was prepared %d times with no request", n)
	}
	r.endWithoutMoving()
}

func TestARequestMovesAnIdleSessionToTheNamedAccount(t *testing.T) {
	r := newRig(t)
	r.run()
	r.request("personal")
	r.idle()

	waitFor(t, "the move", func() bool { return len(r.launch.started()) == 2 })

	if got := r.launch.started()[1].folder; got != "/f/personal" {
		t.Errorf("moved to %s, want /f/personal", got)
	}
	if got := r.noticeText(); !strings.Contains(got, "requested with clalt move") {
		t.Errorf("the notice: %q", got)
	}
}
