package xstate

import (
	"context"
	"sync"
	"time"
)

// A Clock decides when a delayed effect fires. The engine never reads wall time
// itself, so a test can drive delays without sleeping.
type Clock interface {
	// After returns a channel that receives once d has passed on this clock.
	After(d time.Duration) <-chan time.Time
}

// RealClock uses the wall clock.
type RealClock struct{}

// After waits on a real timer.
func (RealClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// SimulatedClock fires timers only when Advance is called, which makes a delayed
// transition deterministic: nothing happens between the call that schedules it and
// the call that advances time.
type SimulatedClock struct {
	mu      sync.Mutex
	now     time.Time
	timers  []simulatedTimer
	counter int
}

type simulatedTimer struct {
	due  time.Time
	fire chan time.Time
}

// NewSimulatedClock returns a clock at zero, ready to be advanced.
func NewSimulatedClock() *SimulatedClock {
	return &SimulatedClock{now: time.Unix(0, 0)}
}

// After registers a timer due d from now.
func (c *SimulatedClock) After(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	if d <= 0 {
		ch <- c.now
		return ch
	}
	c.mu.Lock()
	c.counter++
	c.timers = append(c.timers, simulatedTimer{due: c.now.Add(d), fire: ch})
	c.mu.Unlock()
	return ch
}

// Advance moves the clock and fires every timer that is now due, on the caller's
// goroutine.
func (c *SimulatedClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	due := make([]simulatedTimer, 0, len(c.timers))
	pending := c.timers[:0]
	for _, timer := range c.timers {
		if !timer.due.After(c.now) {
			due = append(due, timer)
			continue
		}
		pending = append(pending, timer)
	}
	c.timers = pending
	now := c.now
	c.mu.Unlock()
	for _, timer := range due {
		select {
		case timer.fire <- now:
		default:
		}
	}
}

// Now reports the clock's time.
func (c *SimulatedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// waitClock blocks on the clock, or stops when the context ends.
func waitClock(ctx context.Context, clock Clock, d time.Duration) error {
	select {
	case <-clock.After(d):
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}
