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
	// Type is the effect's name in a trace: "@xstate.terminate", "@xstate.raise",
	// or the emitted event's type, as v6 writes it.
	Type string
	// Kind is "builtin", "emit", or "async", matching v6's kind field.
	Kind string
	// Event is the payload when the effect carries one.
	Event Event
	// Params is the emitted event without its type, which is what v6 puts in a
	// descriptor's params.
	Params map[string]any
	// Owner is the state whose lifetime bounds the effect: leaving it cancels.
	Owner string
	// Spawn creates a child actor instead of running Run, when set.
	Spawn func(a *Actor)
	// Run starts the work and returns the event that completes it. It must not
	// touch the actor. Nil means the effect is data only.
	Run func(ctx context.Context) (Event, error)
}

// Describe renders the effect the way v6's ExecutableEffectDescriptor does, so a
// recorded trace and this engine compare the same shape:
//
//	{"type": "PING", "kind": "emit", "params": {"n": 1}, "event": {"type": "PING", "n": 1}}
//	{"type": "@xstate.terminate", "kind": "builtin"}
func (e Effect) Describe() map[string]any {
	out := map[string]any{"type": e.Type, "kind": e.Kind}
	if len(e.Params) > 0 {
		out["params"] = e.Params
	}
	if e.Event != nil {
		out["event"] = map[string]any(e.Event)
	}
	return out
}

// Effects returns the effects this snapshot produced, in order. They stay on the
// snapshot after the actor starts them, so a trace can describe the step.
func (s *Snapshot) Effects() []Effect { return append([]Effect(nil), s.effects...) }

// DescribedEffects renders this snapshot's effects as v6 descriptors.
func (s *Snapshot) DescribedEffects() []map[string]any {
	out := make([]map[string]any, 0, len(s.effects))
	for _, effect := range s.effects {
		out = append(out, effect.Describe())
	}
	return out
}

// EmitEffect describes an emitted event, the shape v6 reports for enq.emit.
func EmitEffect(event Event) Effect {
	params := map[string]any{}
	for k, v := range event {
		if k == "type" {
			continue
		}
		params[k] = v
	}
	return Effect{Type: event.EventType(), Kind: "emit", Event: event, Params: params}
}

// TerminateEffect is what v6 reports when a top-level final state is reached.
func TerminateEffect() Effect {
	return Effect{Type: "@xstate.terminate", Kind: "builtin"}
}

// Async returns an action that starts fn when it runs. The event fn returns is
// delivered at the next call boundary. An error is delivered as an
// "xstate.error" event with the message under "error".
//
// Its descriptor is the one v6 gives a custom effect: kind "action", the name as
// type, and params. A host effect is not a machine effect, so there is no source
// and no event in it.
func Async(name string, fn func(ctx context.Context) (Event, error)) Action {
	if name == "" {
		name = "action"
	}
	return func(s *Snapshot, _ Event) {
		s.effects = append(s.effects, Effect{Type: name, Kind: "action", Run: fn})
	}
}

// AsyncError is the event an effect failure becomes.
func AsyncError(err error) Event {
	return Event{"type": "xstate.error", "error": err.Error()}
}

// ErrSettled is returned by WaitFor when the context ends first.
var ErrSettled = errors.New("xstate: the actor did not settle in time")

// cancelInactiveOwners cancels the effects whose owning state is no longer active,
// which is how leaving a state stops its timers and its invoked work.
func (a *Actor) cancelInactiveOwners() {
	if len(a.cancels) == 0 {
		return
	}
	active := map[string]bool{}
	for _, atom := range a.snapshot.config {
		for n := atom; n != nil; n = n.parent {
			active[n.id] = true
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for owner, cancels := range a.cancels {
		if active[owner] {
			continue
		}
		for _, cancel := range cancels {
			cancel()
		}
		delete(a.cancels, owner)
	}
	var orphans []string
	for id, ref := range a.children {
		if !active[ref.owner] {
			orphans = append(orphans, id)
		}
	}
	a.mu.Unlock()
	for _, id := range orphans {
		a.stopChild(id)
	}
	a.mu.Lock()
}

// startEffects starts every effect the snapshot carries and clears the list, so
// each effect starts once.
func (a *Actor) startEffects() {
	if a.snapshot == a.effectsStartedFor {
		return // this snapshot's effects already started
	}
	a.effectsStartedFor = a.snapshot
	for _, effect := range a.snapshot.effects {
		if effect.Spawn != nil {
			// A child actor runs on its own; the parent does not wait for it, it gets
			// an event when the child finishes.
			effect.Spawn(a)
			a.refreshChildren()
			continue
		}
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
		ctx, cancel := context.WithCancel(context.Background())
		if effect.Owner != "" {
			a.mu.Lock()
			a.cancels[effect.Owner] = append(a.cancels[effect.Owner], cancel)
			a.mu.Unlock()
		}
		go func(e Effect, ctx context.Context, cancel context.CancelFunc) {
			defer cancel()
			event, err := e.Run(ctx)
			a.mu.Lock()
			a.outstanding--
			if ctx.Err() != nil {
				// The owning state was left: drop the result, it belongs to a state
				// the machine is no longer in.
				a.mu.Unlock()
				a.signal()
				return
			}
			if err != nil {
				event = AsyncError(err)
			}
			if !a.stopped && event != nil {
				a.pending = append(a.pending, event)
			}
			a.mu.Unlock()
			a.signal()
		}(effect, ctx, cancel)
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

// commit stores the next snapshot, cancels the effects owned by states that are no
// longer active, and notifies subscribers when the snapshot changed.
func (a *Actor) commit(next *Snapshot) bool {
	if next == a.snapshot {
		return false
	}
	next.sendTo = a.SendTo
	next.stopChild = a.stopChild
	a.mu.Lock()
	next.Children = nil
	if len(a.children) > 0 {
		next.Children = make(map[string]*Actor, len(a.children))
		for id, ref := range a.children {
			next.Children[id] = ref.actor
		}
	}
	a.mu.Unlock()
	a.snapshot = next
	a.cancelInactiveOwners()
	for _, fn := range a.subs {
		fn(next)
	}
	if next.Status == StatusDone || next.Status == StatusError {
		a.fireDone()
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
