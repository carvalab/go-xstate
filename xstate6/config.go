// Package xstate6 is a port of XState 6 to Go.
//
// It is a separate package from xstate/, so the v5 engine keeps its behavior and
// its import path. The plan is docs/porting/v6/plan.md; this file set is the first
// rung of that ladder: machines made of atomic, compound, parallel, and final
// states, declarative transitions, and context patches.
//
// The engine internals are not generic, as in the v5 port. A typed surface can
// wrap them later without changing this core.
package xstate6

// Event is a dynamic event, mirroring `{ type: 'FOO', ...payload }` in JS.
type Event map[string]any

// EventType returns the "type" member, or "" when it is missing or not a string.
func (e Event) EventType() string {
	t, _ := e["type"].(string)
	return t
}

// Action runs during a transition. event is the event that caused it, or nil
// during the initial transition.
type Action func(s *Snapshot, event Event)

// Guard decides whether a transition with the same event applies.
type Guard func(s *Snapshot, event Event) bool

// Transition is one entry of an `on` map. An empty Target makes it internal: the
// configuration does not change.
type Transition struct {
	Event   string
	Target  string
	Actions []Action
	Guard   Guard
}

// Transitions is an ordered list of transitions for one or more events. Order
// decides which guard wins.
type Transitions []Transition

// For returns the transitions that apply to this event, in declaration order.
func (ts Transitions) For(event Event) []Transition {
	want := event.EventType()
	out := make([]Transition, 0, len(ts))
	for _, t := range ts {
		if t.Event == want {
			out = append(out, t)
		}
	}
	return out
}

// Config describes a machine, or a nested state when used inside States.
type Config struct {
	ID      string
	Initial string
	// Type is "", "parallel", or "final".
	Type    string
	Context any
	States  []StateConfig
	On      Transitions
	Entry   []Action
	Exit    []Action
	Output  any
}

// StateConfig describes one child state.
type StateConfig struct {
	Key     string
	ID      string
	Type    string
	Initial string
	States  []StateConfig
	On      Transitions
	Entry   []Action
	Exit    []Action
	Output  any
}

// TransitionFor adds one event to a transition list, so a config reads as a list
// of cases and stays ordered.
func TransitionFor(event, target string, actions ...Action) Transition {
	return Transition{Event: event, Target: target, Actions: actions}
}

// Assign returns an action that merges the returned values into a map context.
// v6 has no assign action; a transition or entry function returns a patch. This
// is the Go spelling of that patch for contexts held as maps.
func Assign(patch func(ctx any) map[string]any) Action {
	return func(s *Snapshot, _ Event) {
		if s.Context == nil {
			s.Context = map[string]any{}
		}
		merged, ok := s.Context.(map[string]any)
		if !ok {
			panic("xstate6: Assign needs a map context, got a different type")
		}
		next := make(map[string]any, len(merged))
		for k, v := range merged {
			next[k] = v
		}
		for k, v := range patch(merged) {
			next[k] = v
		}
		s.Context = next
	}
}

// Patch merges a fixed set of values into a map context.
func Patch(values map[string]any) Action {
	return Assign(func(any) map[string]any { return values })
}
