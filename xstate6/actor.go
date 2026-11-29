package xstate6

import "fmt"

// Actor is a running machine. One machine can have many actors, and an actor is
// used once: after Stop it cannot start again, as in v6.
type Actor struct {
	machine  *Machine
	snapshot *Snapshot
	subs     []func(*Snapshot)
	started  bool
	stopped  bool
}

// CreateActor returns an actor in its initial snapshot. Nothing runs until Start.
func CreateActor(m *Machine) *Actor {
	config := m.initialConfig()
	return &Actor{
		machine: m,
		snapshot: &Snapshot{
			Status:  StatusActive,
			Context: m.context,
			Value:   m.value(config),
			machine: m,
			config:  config,
		},
	}
}

// Start runs the entry actions of the initial configuration and marks the actor
// running. Calling Start on a running actor does nothing. Calling it after Stop
// panics, as in v6.
func (a *Actor) Start() *Actor {
	if a.stopped {
		panic(fmt.Sprintf("xstate6: actor %q was stopped and cannot be restarted; create a new actor", a.machine.ID()))
	}
	if a.started {
		return a
	}
	a.started = true
	runActions(a.machine.root.entry, a.snapshot, nil)
	for _, atom := range a.snapshot.config {
		runActions(atom.entry, a.snapshot, nil)
	}
	return a
}

// Send delivers one event. Sending to a stopped actor does nothing. An event that
// no transition handles leaves the snapshot and the subscribers untouched.
func (a *Actor) Send(event Event) {
	if a.stopped {
		return
	}
	next := a.machine.next(a.snapshot, event)
	if next == a.snapshot {
		return
	}
	a.snapshot = next
	for _, fn := range a.subs {
		fn(next)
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
	if a.stopped {
		return
	}
	a.stopped = true
	for _, atom := range a.snapshot.config {
		runActions(atom.exit, a.snapshot, nil)
	}
	runActions(a.machine.root.exit, a.snapshot, nil)
	a.subs = nil
}
