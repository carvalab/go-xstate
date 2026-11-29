package xstate

import (
	"context"
	"fmt"
)

// A child actor runs a machine under a parent. It is created by an invoked source
// that names a machine, started when its state is entered, stopped when that state
// is left, and it reports its final output to the parent as an ordinary event.

// ChildSpec is a machine registered as an invoked source.
type ChildSpec struct {
	Machine *Machine
	// Input is passed to the child as its context when the child is created.
	Input any
}

// newChild creates and starts a child actor for an invoked effect. The caller holds
// no lock, so the child can run its own initial transition immediately.
func (a *Actor) newChild(id string, spec ChildSpec) *Actor {
	machine := spec.Machine
	if spec.Input != nil {
		machine = machine.WithContext(spec.Input)
	}
	child := CreateActor(machine)
	child.parent = a
	child.id = id
	child.Start()
	return child
}

// WithContext returns a copy of the machine with a different root context, so one
// definition can run with different data, as a child does with its input.
func (m *Machine) WithContext(context any) *Machine {
	copy := *m
	copy.context = context
	return &copy
}

// watchChild reports the child's completion to the parent once. The completion
// arrives on the parent's pending queue, which is the same path an effect result
// takes, so ordering stays the settlement rule's business.
func (a *Actor) watchChild(id string, child *Actor) {
	child.OnceDone(func() {
		snapshot := child.GetSnapshot()
		event := Event{"type": doneEvent(id)}
		if snapshot.Output != nil {
			event["output"] = snapshot.Output
		}
		if snapshot.Error != nil {
			event = Event{"type": errorEvent(id), "error": snapshot.Error}
		}
		a.mu.Lock()
		// The child is gone once its completion is delivered, so it leaves the
		// snapshot's children with it.
		delete(a.children, id)
		if !a.stopped {
			a.pending = append(a.pending, event)
		}
		a.mu.Unlock()
		a.signal()
	})
}

// childRef is a running child and the state that owns it.
type childRef struct {
	actor *Actor
	owner string
}

// refreshChildren mirrors the running children onto the current snapshot, as v6
// keeps snapshot.children in step with the actors it started.
func (a *Actor) refreshChildren() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.children) == 0 {
		a.snapshot.Children = nil
		return
	}
	out := make(map[string]*Actor, len(a.children))
	for id, ref := range a.children {
		out[id] = ref.actor
	}
	a.snapshot.Children = out
}

// children returns a copy of the running children, for a host that inspects them.
func (a *Actor) Children() map[string]*Actor {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make(map[string]*Actor, len(a.children))
	for id, ref := range a.children {
		out[id] = ref.actor
	}
	return out
}

// SendTo delivers an event to a running child by id. It reports whether the child
// existed.
func (a *Actor) SendTo(id string, event Event) bool {
	a.mu.Lock()
	ref := a.children[id]
	a.mu.Unlock()
	if ref.actor == nil {
		return false
	}
	ref.actor.Send(event)
	return true
}

// stopChild stops one child and forgets it.
func (a *Actor) stopChild(id string) {
	a.mu.Lock()
	ref := a.children[id]
	delete(a.children, id)
	a.mu.Unlock()
	if ref.actor != nil {
		ref.actor.Stop()
	}
}

// Spawn registers a machine as an invoked source under this name.
func (m *Machine) SpawnSource(name string, machine *Machine) *Machine {
	if m.sources.Machines == nil {
		m.sources.Machines = map[string]*Machine{}
	}
	m.sources.Machines[name] = machine
	return m
}

// SendToAction sends an event to a child of the running actor.
func SendToAction(id string, event Event) Action {
	return func(s *Snapshot, _ Event) {
		if s.sendTo == nil {
			return
		}
		s.sendTo(id, event)
	}
}

// StopChild stops a child of the running actor.
func StopChild(id string) Action {
	return func(s *Snapshot, _ Event) {
		if s.stopChild == nil {
			return
		}
		s.stopChild(id)
	}
}

// startChildEffect builds the effect that creates one child on entry.
func (m *Machine) startChildEffect(n *StateNode, invoke InvokeConfig, spec ChildSpec) Effect {
	return Effect{
		Type:   "@xstate.spawn",
		Kind:   "builtin",
		Params: map[string]any{"id": invoke.ID, "src": invoke.Src},
		Owner:  n.id,
		Spawn: func(a *Actor) {
			child := a.newChild(invoke.ID, spec)
			a.mu.Lock()
			if _, taken := a.children[invoke.ID]; taken {
				a.mu.Unlock()
				child.Stop()
				// v6 errors the parent rather than running two children under one id.
				panic("v6: cannot spawn child actor with id '" + invoke.ID + "': the id is already in use by another child")
			}
			a.children[invoke.ID] = childRef{actor: child, owner: n.id}
			a.mu.Unlock()
			a.watchChild(invoke.ID, child)
		},
	}
}

// childError is the error a child reports when it is stopped before finishing.
func childError(id string) error {
	return fmt.Errorf("xstate: child %q stopped before it finished", id)
}

// runChild waits for the child to finish and returns its output, for a host that
// wants a blocking call instead of an event.
func runChild(ctx context.Context, child *Actor) (any, error) {
	done := make(chan struct{})
	child.OnceDone(func() { close(done) })
	select {
	case <-done:
		snapshot := child.GetSnapshot()
		if err, ok := snapshot.Error.(error); ok {
			return snapshot.Output, err
		}
		return snapshot.Output, nil
	case <-ctx.Done():
		child.Stop()
		return nil, childError(child.id)
	}
}
