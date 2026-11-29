package xstate

import (
	"context"
	"fmt"
	"sync"
)

// Actor is a running machine. One machine can have many actors, and an actor is
// used once: after Stop it cannot start again, as in v6.
type Actor struct {
	id       string
	parent   *Actor
	children map[string]childRef
	machine  *Machine
	snapshot *Snapshot
	subs     []func(*Snapshot)
	sinks    []Sink
	started  bool
	stopped  bool

	// mu guards the effect bookkeeping: completions that have arrived, and the
	// effects still running.
	mu          sync.Mutex
	pending     []Event
	outstanding int
	wake        chan struct{}
	// effectsStartedFor is the snapshot whose effects already started, so each
	// effect starts once while the snapshot keeps its descriptors for a trace.
	effectsStartedFor *Snapshot
	// cancels holds the cancels of the effects owned by a state, so leaving that
	// state stops them.
	cancels map[string][]context.CancelFunc
	// onceMu guards the hooks that fire when this actor finishes.
	onceMu    sync.Mutex
	doneHooks []func()
}

// CreateActor runs the initial transition and returns the actor in its first
// snapshot: entry actions run here, and eventless transitions settle, so
// GetSnapshot matches what v6 reports before Start. Start marks the actor
// running; Stop makes it single-use.
func CreateActor(m *Machine) *Actor {
	s := m.newSnapshot()
	runActions(m.root.entry, s, nil)
	for _, atom := range s.config {
		for _, n := range chainUnder(atom, m.root) {
			runActions(n.entry, s, nil)
			m.startEntries(s, n, nil)
		}
	}
	s = m.run(s, nil)
	return &Actor{
		id:       m.ID(),
		machine:  m,
		snapshot: s,
		wake:     make(chan struct{}, 1),
		cancels:  map[string][]context.CancelFunc{},
		children: map[string]childRef{},
	}
}

// Start runs the entry actions of the initial configuration and marks the actor
// running. Calling Start on a running actor does nothing. Calling it after Stop
// panics, as in v6.
func (a *Actor) Start() *Actor {
	if a.stopped {
		panic(fmt.Sprintf("v6: actor %q was stopped and cannot be restarted; create a new actor", a.machine.ID()))
	}
	if a.started {
		return a
	}
	a.started = true
	a.startEffects()
	a.refreshChildren()
	return a
}

// Send delivers one event. Sending to a stopped actor does nothing. An event that
// no transition handles leaves the snapshot and the subscribers untouched.
func (a *Actor) Send(event Event) {
	if a.stopped {
		return
	}
	// Actions that talk to a child need a way back to this actor.
	a.snapshot.sendTo = a.SendTo
	a.snapshot.stopChild = a.stopChild
	// Completions from earlier calls are earlier events: deliver them first, then
	// this event. The call itself never waits for an effect.
	a.deliverPending()
	handled := a.commit(a.machine.run(a.snapshot, event))
	a.startEffects()
	if len(a.sinks) > 0 {
		a.report(a.transitionEvent(event, handled))
	}
}

// OnceDone calls fn once when this actor reaches a done or error status. It calls
// fn immediately when that already happened.
func (a *Actor) OnceDone(fn func()) {
	a.onceMu.Lock()
	if a.snapshot.Status == StatusDone || a.snapshot.Status == StatusError {
		a.onceMu.Unlock()
		fn()
		return
	}
	a.doneHooks = append(a.doneHooks, fn)
	a.onceMu.Unlock()
}

// fireDone runs and clears the done hooks.
func (a *Actor) fireDone() {
	a.onceMu.Lock()
	hooks := a.doneHooks
	a.doneHooks = nil
	a.onceMu.Unlock()
	for _, hook := range hooks {
		hook()
	}
}

// GetSnapshot returns the current snapshot.
func (a *Actor) GetSnapshot() *Snapshot { return a.snapshot }

// Subscribe calls fn once with the current snapshot, then on every change. The
// returned function unsubscribes.
func (a *Actor) Subscribe(fn func(*Snapshot)) func() {
	a.subs = append(a.subs, fn)
	fn(a.snapshot)
	index := len(a.subs) - 1
	once := false
	return func() {
		if once {
			return
		}
		once = true
		a.subs = append(a.subs[:index], a.subs[index+1:]...)
	}
}

// Stop marks the actor stopped and runs the exit actions of the active states.
// A stopped actor ignores further events.
func (a *Actor) Stop() {
	a.mu.Lock()
	if a.stopped {
		a.mu.Unlock()
		return
	}
	a.stopped = true
	a.mu.Unlock()
	for _, atom := range a.snapshot.config {
		runActions(atom.exit, a.snapshot, nil)
	}
	runActions(a.machine.root.exit, a.snapshot, nil)
	a.subs = nil
}
