package dashboard

import (
	"context"
	"testing"
)

func TestEveryKeyThatQuitsQuitsAtOnceBeforeTheFirstLoad(t *testing.T) {
	m := newModel(context.Background(), &fakeSource{snap: fiveSnapshot()}, &fakeActions{}, testOptions())
	m = Resize(m, 100, 30).(model)

	// no modal can be open before the first load, so q always means quit
	for _, k := range []string{"q", "ctrl+c"} {
		if _, cmd := Press(m, k); !Quits(cmd) {
			t.Errorf("%q should quit before the first load, not wait for it", k)
		}
	}
}

func TestOnlyTheFirstSixteenKeysPressedBeforeTheFirstLoadAreKept(t *testing.T) {
	// j then k moves down and back, so n of them leave the selection on a1
	// (even n) or a2 (odd n) however many are kept; enter then runs it
	run := func(moves int) []string {
		act := &fakeActions{}
		src := &fakeSource{snap: fiveSnapshot()}
		m := newModel(context.Background(), src, act, testOptions())
		m = Resize(m, 100, 30).(model)

		var keys []string
		for i := 0; i < moves; i++ {
			keys = append(keys, []string{"j", "k"}[i%2])
		}
		pressed, _ := Press(m, append(keys, "enter")...)
		m = pressed.(model)

		loaded := RunCmd(m.loadCmd(), Patience)
		shown, cmd := upd(m, loaded)
		Settle(shown, cmd)
		return act.log()
	}

	// 15 moves then enter: the enter is the 16th key, still kept
	if got := run(15); len(got) != 1 || got[0] != "run a2" {
		t.Fatalf("an enter that is the 16th key should still be kept and run a2: %v", got)
	}
	// 16 moves then enter: the enter is the 17th key, dropped
	if got := run(16); len(got) != 0 {
		t.Errorf("an enter that is the 17th key should be dropped, but it ran: %v", got)
	}
}
