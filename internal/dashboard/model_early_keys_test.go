package dashboard

import (
	"context"
	"testing"
)

func TestKeysPressedBeforeTheFirstLoadAreAppliedInOrderWhenItLands(t *testing.T) {
	act := &fakeActions{}
	src := &fakeSource{snap: fiveSnapshot()}
	m := newModel(context.Background(), src, act, testOptions())
	m = Resize(m, 100, 30).(model)

	// no snapshot yet: these used to be lost as "No account selected."
	pressed, _ := Press(m, "j", "enter")
	m = pressed.(model)
	if got := act.log(); len(got) != 0 {
		t.Fatalf("nothing can run before the first load: %v", got)
	}

	loaded := RunCmd(m.loadCmd(), Patience)
	shown, cmd := upd(m, loaded)
	if !shown.busy {
		t.Error("the kept enter should start the launch as soon as the first load lands")
	}
	Settle(shown, cmd)
	if got := act.log(); len(got) != 1 || got[0] != "run a2" {
		t.Errorf("j then enter should run account a2 once the data is there: %v", got)
	}
}
