package wrapper

import (
	"testing"
	"time"
)

var clock = time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)

func TestDefaultsFillWhatIsZeroAndKeepWhatIsSet(t *testing.T) {
	c := Config{}.withDefaults()
	if c.Poll != 500*time.Millisecond || c.Settle != 1500*time.Millisecond || c.Grace != 15*time.Second ||
		c.KillWait != 5*time.Second {
		t.Errorf("defaults = %+v", c)
	}
	if c := (Config{Grace: time.Second, Poll: time.Second}).withDefaults(); c.Grace != time.Second || c.Poll != time.Second {
		t.Errorf("set values were replaced: %+v", c)
	}
}
