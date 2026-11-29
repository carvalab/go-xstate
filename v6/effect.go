package xstate

import (
	"context"
	"errors"
	"fmt"
)

// Effect is work a transition asked for that cannot finish inside the call. It
// is the settlement contract of this engine, written down before async logic
// lands:
//
//   - a transition never waits for an effect;
//   - an effect's completion is an event, and it is delivered at the next call
//     boundary (the next Send, Settle, or WaitFor), never in the middle of the
//     call that started it;
//   - GetSnapshot never delivers anything, so a snapshot cannot change under a
//     caller who is only reading it.
//
// Why the rule is this strict: a Go effect runs on a goroutine. A version that
// lets it settle during Send makes "the snapshot after Send" a race, and a
// JavaScript trace recorded synchronously then cannot be replayed. The v5 engine
// approximates the JavaScript microtask order with a one-millisecond window, and
// that window is lost on a loaded machine.
type Effect struct {
	// Kind names the effect for a trace: "async", "delay", "emit", "sendTo".
	Kind string
	// Run starts the work and returns the event that completes it. It must not
	// touch the actor.
	Run func(ctx context.Context) (Event, error)
}

// Describe renders the effect for a log or a test failure.
func (e Effect) Describe() string {
	if e.Kind == "" {
		return "effect"
	}
	return e.Kind
}

// Effects returns the effects started by the current snapshot, in order.
func (s *Snapshot) Effects() []Effect { return append([]Effect(nil), s.effects...) }

// Async returns an action that starts fn when it runs. The event fn returns is
// delivered at the next call boundary. An error is delivered as an
// "xstate.error" event with the message under "error".
func Async(kind string, fn func(ctx context.Context) (Event, error)) Action {
	if kind == "" {
		kind = "async"
	}
	return func(s *Snapshot, _ Event) {
		s.effects = append(s.effects, Effect{Kind: kind, Run: fn})
	}
}

// AsyncError is the event an effect failure becomes.
func AsyncError(err error) Event {
	return Event{"type": "xstate.error", "error": err.Error()}
}

// ErrSettled is returned by WaitFor when the context ends first.
var ErrSettled = errors.New("xstate: the actor did not settle in time")

// startEffects starts every effect the snapshot carries and clears the list, so
// each effect starts once.
func (a *Actor) startEffects() {
	effects := a.snapshot.effects
	if len(effects) == 0 {
		return
	}
	a.snapshot.effects = nil
	for _, effect := range effects {
		if effect.Run == nil {
			continue
		}
		a.mu.Lock()
		if a.stopped {
			a.mu.Unlock()
			return
		}
		a.outstanding++
		a.mu.Unlock()
		go func(e Effect) {
			event, err := e.Run(context.Background())
			if err != nil {
				event = AsyncError(err)
			}
			a.mu.Lock()
			if !a.stopped && event != nil {
				a.pending = append(a.pending, event)
			}
			a.outstanding--
			a.mu.Unlock()
			a.signal()
		}(effect)
	}
}

// deliverPending delivers the completions that arrived before this call, in
// order, and reports whether anything changed.
func (a *Actor) deliverPending() bool {
	changed := false
	for {
		a.mu.Lock()
		if len(a.pending) == 0 {
			a.mu.Unlock()
			return changed
		}
		event := a.pending[0]
		a.pending = a.pending[1:]
		a.mu.Unlock()
		if a.commit(a.machine.run(a.snapshot, event)) {
			changed = true
		}
		a.startEffects()
	}
}

// commit stores the next snapshot and notifies subscribers when it changed.
func (a *Actor) commit(next *Snapshot) bool {
	if next == a.snapshot {
		return false
	}
	a.snapshot = next
	for _, fn := range a.subs {
		fn(next)
	}
	return true
}

func (a *Actor) signal() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// Settle delivers the pending completions and waits until no effect is running.
// It is the call a test or a host makes when it wants the JavaScript behavior:
// send, then settle, then read the snapshot.
func (a *Actor) Settle(ctx context.Context) error {
	for {
		a.deliverPending()
		a.mu.Lock()
		outstanding := a.outstanding
		pending := len(a.pending)
		a.mu.Unlock()
		if outstanding == 0 && pending == 0 {
			return nil
		}
		select {
		case <-a.wake:
		case <-ctx.Done():
			return fmt.Errorf("%w: %v", ErrSettled, context.Cause(ctx))
		}
	}
}

// WaitFor settles until predicate holds for the snapshot, and returns that
// snapshot. It is the read a host makes when it waits for an effect's result.
func (a *Actor) WaitFor(ctx context.Context, predicate func(*Snapshot) bool) (*Snapshot, error) {
	for {
		if predicate(a.snapshot) {
			return a.snapshot, nil
		}
		a.deliverPending()
		if predicate(a.snapshot) {
			return a.snapshot, nil
		}
		a.mu.Lock()
		idle := a.outstanding == 0 && len(a.pending) == 0
		a.mu.Unlock()
		if idle {
			return a.snapshot, fmt.Errorf("%w: the predicate never held and no effect is running", ErrSettled)
		}
		select {
		case <-a.wake:
		case <-ctx.Done():
			return a.snapshot, fmt.Errorf("%w: %v", ErrSettled, context.Cause(ctx))
		}
	}
}
