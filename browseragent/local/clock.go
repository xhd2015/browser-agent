package local

import "time"

// SystemClock implements core.Clock using the standard library lazily.
type SystemClock struct{}

func (c *SystemClock) Now() time.Time                         { return time.Now() }
func (c *SystemClock) Since(t time.Time) time.Duration        { return time.Since(t) }
func (c *SystemClock) After(d time.Duration) <-chan time.Time { return time.After(d) }
