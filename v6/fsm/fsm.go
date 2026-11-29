// Package fsm is the compact finite state machine surface of XState 6, the port of
// `xstate/fsm`: a flat transition table, no actors, no effects, no children.
//
// A plain switch statement would do the same job; the table is worth it when the
// machine must be read, visualized, or upgraded to a full machine later.
//
// Faithful to the beta's behaviour, as docs/fsm.md states it:
//
//   - initialState is the settled snapshot after `always` transitions, always with
//     status "active" and no output or error;
//   - Transition returns the same snapshot when no transition applies, and when a
//     patch would not change a value;
//   - a transition is a target, a shallow context patch, or a function;
//   - only declared states and events define transitions.
package fsm

import (
	xs "github.com/nguyenvanduocit/go-xstate/v6"
)

// Status is the only status an FSM snapshot has.
const StatusActive = "active"

// Args is what a transition function receives.
type Args struct {
	Context any
	Event   xs.Event
}

// Result is what a transition function returns. A false second value means this
// transition does not apply, which is the Go form of returning undefined.
type Result struct {
	Target  string
	Context map[string]any
}

// TransitionFunc decides a transition at run time.
type TransitionFunc func(args Args) (Result, bool)

// Transition is one entry in a state's event table.
type Transition struct {
	Target string
	// Context is a shallow patch applied to the snapshot context.
	Context map[string]any
	// Func, when set, decides the transition instead of Target and Context.
	Func TransitionFunc
}

// StateConfig is one flat state.
type StateConfig struct {
	Key    string
	On     map[string][]Transition
	Always []Transition
}

// Config describes an FSM. State keys are the values a snapshot carries.
type Config struct {
	ID      string
	Initial string
	Context any
	States  []StateConfig
}

// Machine is a compiled FSM. It is pure: it does not create actors.
type Machine struct {
	id      string
	initial string
	context any
	states  map[string]StateConfig
}

// Snapshot is the state of an FSM: a value and a context.
type Snapshot struct {
	Status  string
	Value   string
	Context any
}

// CreateFSM compiles a table. It panics on a table that cannot run, with the state
// name in the message.
func CreateFSM(c Config) *Machine {
	m := &Machine{id: c.ID, initial: c.Initial, context: c.Context, states: map[string]StateConfig{}}
	for _, state := range c.States {
		if state.Key == "" {
			panic("fsm: a state has no key")
		}
		if _, duplicate := m.states[state.Key]; duplicate {
			panic("fsm: duplicate state " + state.Key)
		}
		m.states[state.Key] = state
	}
	if _, ok := m.states[c.Initial]; !ok {
		panic("fsm: initial state " + c.Initial + " is not declared")
	}
	return m
}

// ID returns the machine id.
func (m *Machine) ID() string { return m.id }

// InitialState is the settled snapshot: `always` transitions run until none applies.
func (m *Machine) InitialState() *Snapshot {
	snapshot := &Snapshot{Status: StatusActive, Value: m.initial, Context: m.context}
	return m.settle(snapshot)
}

// GetInitialSnapshot is the same snapshot under the name actor logic uses.
func (m *Machine) GetInitialSnapshot() *Snapshot { return m.InitialState() }

// Transition applies one event and returns the next snapshot with an empty effect
// list, which is the protocol actor logic shares with the full engine.
func (m *Machine) Transition(snapshot *Snapshot, event xs.Event) (*Snapshot, []any) {
	next, changed := m.apply(snapshot, event.EventType(), event)
	if !changed {
		return snapshot, nil
	}
	return m.settle(next), nil
}

// settle runs `always` transitions until none applies, as the beta does at startup
// and after every transition.
func (m *Machine) settle(snapshot *Snapshot) *Snapshot {
	for range 1000 {
		next, changed := m.apply(snapshot, "", xs.Event{})
		if !changed {
			return snapshot
		}
		snapshot = next
	}
	panic("fsm: the machine did not settle in 1000 always transitions")
}

// apply looks for the transition that the event selects, then an eventless one when
// the event name is empty.
func (m *Machine) apply(snapshot *Snapshot, eventName string, event xs.Event) (*Snapshot, bool) {
	state, ok := m.states[snapshot.Value]
	if !ok {
		return snapshot, false // an undeclared state has no transitions
	}
	candidates := state.Always
	if eventName != "" {
		candidates = state.On[eventName]
	}
	for _, transition := range candidates {
		result := Result{Target: transition.Target, Context: transition.Context}
		if transition.Func != nil {
			result, ok = transition.Func(Args{Context: snapshot.Context, Event: event})
			if !ok {
				continue
			}
		}
		target := result.Target
		if target == "" {
			target = snapshot.Value
		}
		context := patchContext(snapshot.Context, result.Context)
		if target == snapshot.Value && sameContext(snapshot.Context, context) {
			return snapshot, false
		}
		return &Snapshot{Status: StatusActive, Value: target, Context: context}, true
	}
	return snapshot, false
}

// patchContext applies a shallow patch, and reports the same value when there is
// nothing to change, so a caller can compare by identity.
func patchContext(current any, patch map[string]any) any {
	if len(patch) == 0 {
		return current
	}
	base, _ := current.(map[string]any)
	out := make(map[string]any, len(base)+len(patch))
	for key, value := range base {
		out[key] = value
	}
	for key, value := range patch {
		out[key] = value
	}
	return out
}

// sameContext reports whether two contexts hold equal values, which is the Go form
// of the beta's Object.is comparison per key.
func sameContext(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	left, leftOK := a.(map[string]any)
	right, rightOK := b.(map[string]any)
	if !leftOK || !rightOK {
		return a == b
	}
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		other, ok := right[key]
		if !ok || other != value {
			return false
		}
	}
	return true
}

// On is the short way to write one target transition.
func On(target string) []Transition { return []Transition{{Target: target}} }

// Patch is the short way to write one transition with a context patch.
func Patch(target string, context map[string]any) []Transition {
	return []Transition{{Target: target, Context: context}}
}
