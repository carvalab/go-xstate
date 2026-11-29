package xstate6

import (
	"fmt"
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

	machine *Machine
	config  []*StateNode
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
			// A nested value matches its parent state by key.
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

// done reports whether a top-level final state is active, and returns its output.
func (s *Snapshot) done() (bool, any) {
	for _, atom := range s.config {
		if atom.typ == "final" && atom.parent == s.machine.root {
			return true, atom.output
		}
	}
	return false, nil
}
