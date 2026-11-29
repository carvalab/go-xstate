package xstate

import (
	"encoding/json"
	"fmt"
	"reflect"
)

// Status values, matching v6's snapshot.status.
const (
	StatusActive = "active"
	StatusDone   = "done"
	StatusError  = "error"
)

// Snapshot is the state of one machine actor at one moment.
type Snapshot struct {
	Status  string
	Value   any
	Context any
	Output  any
	// Error carries why an actor stopped with StatusError.
	Error any
	// Children holds the running children, as v6 exposes snapshot.children. A
	// child is removed once its done or error event is delivered, which is the v6
	// rule from section 30.
	Children map[string]*Actor
	// Logger receives Log actions. It may be nil.
	Logger func(string)

	machine *Machine
	config  []*StateNode
	// raised holds events queued during the current macrostep.
	raised []Event
	// history keeps the last active configuration of each history state.
	history map[*StateNode][]*StateNode
	// shallow keeps the last active direct child per history state.
	shallow map[*StateNode]*StateNode
	// effects are the effects this snapshot started, cleared by the actor when
	// it starts them.
	effects []Effect
	// sendTo and stopChild let an action reach the running actor's children.
	sendTo    func(id string, event Event) bool
	stopChild func(id string)
	// lastSource and lastTargets describe the transition that produced this
	// snapshot, for live inspection.
	lastSource  string
	lastTargets []string
}

// Matches reports whether the value matches this snapshot, partially: "a"
// matches a nested value under key "a", and a map matches each of its keys.
func (s *Snapshot) Matches(value any) bool {
	return matchesValue(s.Value, value)
}

func matchesValue(have, want any) bool {
	switch w := want.(type) {
	case string:
		switch h := have.(type) {
		case string:
			return h == w
		case map[string]any:
			_, ok := h[w]
			return ok
		}
		return false
	case map[string]any:
		h, ok := have.(map[string]any)
		if !ok {
			return false
		}
		for k, wv := range w {
			hv, present := h[k]
			if !present || !matchesValue(hv, wv) {
				return false
			}
		}
		return true
	}
	return false
}

// Has reports whether the snapshot is a descendant of the state with this key
// path, for example "phase.archive".
func (s *Snapshot) Has(statePath string) bool { return s.Matches(statePath) }

// String renders the value and context, for logs and test failures.
func (s *Snapshot) String() string {
	return fmt.Sprintf("value=%v context=%v status=%s", s.Value, s.Context, s.Status)
}

// clone copies the parts a transition may change, so a snapshot can be held by
// subscribers while the actor moves on. The context is shared until an action
// replaces it, which is why Assign copies the map it merges.
func (s *Snapshot) clone() *Snapshot {
	next := *s
	next.config = append([]*StateNode(nil), s.config...)
	next.raised = nil
	next.history = make(map[*StateNode][]*StateNode, len(s.history))
	for k, v := range s.history {
		next.history[k] = append([]*StateNode(nil), v...)
	}
	next.shallow = make(map[*StateNode]*StateNode, len(s.shallow))
	for k, v := range s.shallow {
		next.shallow[k] = v
	}
	return &next
}

// done reports whether a top-level final state is active, and returns its output.
func (s *Snapshot) done() (bool, any) {
	for _, atom := range s.config {
		if atom.typ == "final" && atom.parent == s.machine.root {
			return true, atom.output
		}
	}
	return false, nil
}

// sameValue compares two event or params values, including nested maps.
func sameValue(a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	// JSON numbers decode as float64 on one side and int on the other.
	af, aok := asFloat(a)
	bf, bok := asFloat(b)
	return aok && bok && af == bf
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}
