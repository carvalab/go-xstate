package xstate6

import (
	"encoding/json"
	"fmt"
)

// Path is one event sequence and the state value it reaches.
type Path struct {
	Events []Event
	Value  any
}

// Coverage is what an exploration reached.
type Coverage struct {
	// Paths holds the shortest sequence that reaches each distinct state value.
	Paths []Path
	// MaxDepth is the bound that was used.
	MaxDepth int
}

// ExploreOptions bounds an exploration.
type ExploreOptions struct {
	// Events are the event types to try, in order.
	Events []string
	// MaxDepth is the longest sequence to try. Zero means 4.
	MaxDepth int
	// MaxPaths bounds the work. Zero means 2000.
	MaxPaths int
}

// SUT is a system under test: it takes events and reports its state value.
type SUT interface {
	Send(event Event)
	Value() any
}

// Explore finds the shortest event sequence that reaches each state value,
// breadth first. It replays events through the engine instead of enumerating
// transitions, so parallel states, history, and eventless transitions come out
// right without special cases.
func (m *Machine) Explore(opts ExploreOptions) Coverage {
	maxDepth := opts.MaxDepth
	if maxDepth <= 0 {
		maxDepth = 4
	}
	maxPaths := opts.MaxPaths
	if maxPaths <= 0 {
		maxPaths = 2000
	}
	initial := m.replay(nil)
	cov := Coverage{MaxDepth: maxDepth, Paths: []Path{{Value: initial.Value}}}
	seen := map[string]bool{valueKey(initial.Value): true}

	type item struct {
		events []Event
		value  any
	}
	queue := []item{{nil, initial.Value}}
	for len(queue) > 0 && len(cov.Paths) < maxPaths {
		current := queue[0]
		queue = queue[1:]
		if len(current.events) >= maxDepth {
			continue
		}
		for _, name := range opts.Events {
			next := append(append([]Event(nil), current.events...), Event{"type": name})
			value := m.replay(next).Value
			key := valueKey(value)
			if seen[key] {
				continue
			}
			seen[key] = true
			cov.Paths = append(cov.Paths, Path{Events: next, Value: value})
			queue = append(queue, item{next, value})
			if len(cov.Paths) >= maxPaths {
				break
			}
		}
	}
	return cov
}

// Values returns the distinct state values a coverage reached, in the order they
// were found.
func (c Coverage) Values() []any {
	out := make([]any, 0, len(c.Paths))
	for _, p := range c.Paths {
		out = append(out, p.Value)
	}
	return out
}

// CheckPaths replays every path through the machine and through the SUT and
// returns the first step where they disagree, naming the event sequence. The
// machine is the model; the SUT is the implementation.
func CheckPaths(m *Machine, cov Coverage, sut func() SUT) error {
	for _, path := range cov.Paths {
		impl := sut()
		actor := CreateActor(m).Start()
		for i, event := range path.Events {
			actor.Send(event)
			impl.Send(event)
			if !sameValue(normalizeValue(actor.GetSnapshot().Value), normalizeValue(impl.Value())) {
				return fmt.Errorf("path %v: after event %d (%s) the machine has %v and the implementation has %v",
					typesOf(path.Events), i, event.EventType(), actor.GetSnapshot().Value, impl.Value())
			}
		}
		actor.Stop()
	}
	return nil
}

// replay builds a fresh actor and sends the events.
func (m *Machine) replay(events []Event) *Snapshot {
	actor := CreateActor(m).Start()
	for _, e := range events {
		actor.Send(e)
	}
	return actor.GetSnapshot()
}

func valueKey(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%#v", v)
	}
	return string(raw)
}

// normalizeValue moves a value into a comparable space, as the trace tests do.
func normalizeValue(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return v
	}
	return out
}

func typesOf(events []Event) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.EventType())
	}
	return out
}
