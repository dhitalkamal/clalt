package wrapper

import "time"

// Config holds the numbers the wrapper works by. zero fields take their default.
type Config struct {
	Poll     time.Duration // how often the request file and the feed are looked at
	Settle   time.Duration // how long a session has to be idle before it counts as a pause
	Grace    time.Duration // how long claude gets to end after SIGTERM before it is killed
	KillWait time.Duration // how long a killed claude gets to be gone
}

func (c Config) withDefaults() Config {
	set := func(d *time.Duration, v time.Duration) {
		if *d == 0 {
			*d = v
		}
	}
	set(&c.Poll, 500*time.Millisecond)
	set(&c.Settle, 1500*time.Millisecond)
	set(&c.Grace, 15*time.Second)
	set(&c.KillWait, 5*time.Second)
	return c
}
