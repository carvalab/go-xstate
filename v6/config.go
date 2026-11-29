// Package xstate is a port of XState 6 to Go, in the v6 directory of this module.
//
// It is a separate package from xstate/ (the v5 port), so the v5 engine keeps its
// behavior and its import path. Import this one as xs6 "…/go-xstate/v6". The plan is docs/porting/v6/plan.md; this file set is the first
// rung of that ladder: machines made of atomic, compound, parallel, and final
// states, declarative transitions, and context patches.
//
// The engine internals are not generic, as in the v5 port. A typed surface can
// wrap them later without changing this core.
//
// Async work follows one rule, written down in effect.go: a transition never waits
// for an effect, and an effect's completion is an event delivered by Settle or
// WaitFor, never inside the call that started it. A host that only calls Send sees
// a completion one call later, which is the shape a JavaScript host sees too,
// because its microtask runs after the current call returns.
package xstate

import "time"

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

// Transition is one entry of an `on` map or of an `always` list. No target makes
// it internal: the configuration does not change.
type Transition struct {
	Event   string
	Target  string
	Targets []string
	// Matches filters an event by member values, as v6's lifecycle events do:
	// on "xstate.done.state" with Matches{"stateId": "cart"}.
	Matches map[string]any
	Actions []Action
	Guard   Guard
}

// targets returns every target of the transition.
func (t Transition) targets() []string {
	if len(t.Targets) > 0 {
		return t.Targets
	}
	if t.Target == "" {
		return nil
	}
	return []string{t.Target}
}

// accepts reports whether the transition applies to the event.
func (t Transition) accepts(event Event) bool {
	if t.Event != event.EventType() {
		return false
	}
	for k, want := range t.Matches {
		got, ok := event[k]
		if !ok || !sameValue(got, want) {
			return false
		}
	}
	return true
}

// Transitions is an ordered list of transitions for one or more events. Order
// decides which guard wins.
type Transitions []Transition

// Config describes a machine, or a nested state when used inside States.
type Config struct {
	ID      string
	Initial string
	// Type is "", "parallel", or "final".
	Type    string
	Context any
	States  []StateConfig
	On      Transitions
	// Always runs while the state is active, without an event.
	Always Transitions
	// History is "shallow" or "deep" for a history state, and Target is the state
	// it enters when no history was recorded.
	History string
	Target  string
	// After lists delayed transitions; Invoke lists logic started on entry.
	After  []AfterConfig
	Invoke []InvokeConfig
	// Choice is the function a state with Type "choice" uses to pick a target. It
	// returns a state id, or "" to stay.
	Choice func(s *Snapshot) string
	Entry  []Action
	Exit   []Action
	Output any
	// Clock decides when delayed transitions fire. Nil means the wall clock.
	Clock Clock
	// Sources holds the host code a JSON machine refers to by name.
	Sources Sources
}

// StateConfig describes one child state.
type StateConfig struct {
	Key     string
	ID      string
	Type    string
	Initial string
	States  []StateConfig
	On      Transitions
	Always  Transitions
	// History is "shallow" or "deep" for a history state. Target is the state
	// entered when no history was recorded, as v6 requires.
	History string
	Target  string
	// After lists delayed transitions; Invoke lists logic started on entry.
	After  []AfterConfig
	Invoke []InvokeConfig
	// Choice is the function a state with Type "choice" uses to pick a target. It
	// returns a state id, or "" to stay.
	Choice func(s *Snapshot) string
	Entry  []Action
	Exit   []Action
	Output any
	// Clock decides when delayed transitions fire. Nil means the wall clock.
	Clock Clock
	// Sources holds the host code a JSON machine refers to by name.
	Sources Sources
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
			panic("v6: Assign needs a map context, got a different type")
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

// Raise queues an event for the machine to process before the current macrostep
// finishes. It is v6's enq.raise.
func Raise(event Event) Action {
	return func(s *Snapshot, _ Event) {
		s.raised = append(s.raised, event)
	}
}

// Emit records an emitted event as a descriptor, the way v6's enq.emit does.
func Emit(event Event) Action {
	return func(s *Snapshot, _ Event) {
		s.effects = append(s.effects, EmitEffect(event))
	}
}

// Log writes one line. v6's enq.log.
func Log(message func(s *Snapshot, event Event) string) Action {
	return func(s *Snapshot, event Event) {
		if s.Logger != nil {
			s.Logger(message(s, event))
		}
	}
}

// Custom runs a host function registered on Sources.
func Custom(fn func(s *Snapshot, event Event)) Action { return fn }

// After adds a delayed transition to a state config.
func After(delay time.Duration, target string, actions ...Action) AfterConfig {
	return AfterConfig{Delay: delay, Target: target, Actions: actions}
}

// InvokeOn starts logic named in Sources.Actors when the state is entered.
func InvokeOn(id, src string, onDone ...Transition) InvokeConfig {
	return InvokeConfig{ID: id, Src: src, OnDone: onDone}
}

// Patch merges a fixed set of values into a map context.
func Patch(values map[string]any) Action {
	return Assign(func(any) map[string]any { return values })
}
