package xstate

import (
	"fmt"
	"sort"
	"strings"
)

// Persisted is the JSON form of a snapshot: what a machine needs to continue
// from where it stopped, without replaying the events.
type Persisted struct {
	Version string `json:"version"`
	Status  string `json:"status"`
	Value   any    `json:"value"`
	Context any    `json:"context"`
	Output  any    `json:"output"`
	// Nodes holds the key path of every active atomic state.
	Nodes []string `json:"nodes"`
	// Children holds the ids of running child actors. Restoring them is refused
	// today, because a restored child has no history of its own.
	Children []string `json:"children,omitempty"`
}

// persistVersion guards a format change. v6 has its own format with its own
// version field; this one is ours until the port reaches that rung.
const persistVersion = "xstate/v6-1"

// Persist returns the durable form of the snapshot.
func (s *Snapshot) Persist() Persisted {
	p := Persisted{
		Version: persistVersion,
		Status:  s.Status,
		Value:   s.Value,
		Context: s.Context,
		Output:  s.Output,
	}
	for _, atom := range s.config {
		p.Nodes = append(p.Nodes, pathOf(atom))
	}
	return p
}

// Persist returns the durable form of the actor's current snapshot, including the
// ids of its running children.
func (a *Actor) Persist() Persisted {
	p := a.snapshot.Persist()
	a.mu.Lock()
	for id := range a.children {
		p.Children = append(p.Children, id)
	}
	a.mu.Unlock()
	sort.Strings(p.Children)
	return p
}

// Restore returns an actor in a persisted snapshot. It does not run entry
// actions: the states were entered in the run that produced the snapshot.
func Restore(m *Machine, p Persisted) (*Actor, error) {
	if p.Version != persistVersion {
		return nil, fmt.Errorf("v6: persisted version %q is not %q", p.Version, persistVersion)
	}
	if len(p.Children) > 0 {
		// Refusing beats restoring a parent whose children silently vanished: a
		// restored child has no history of its own.
		return nil, fmt.Errorf("v6: persisted snapshot has %d running children (%s); restoring children is not implemented, stop them or wait for them to finish",
			len(p.Children), strings.Join(p.Children, ", "))
	}
	config := make([]*StateNode, 0, len(p.Nodes))
	for _, path := range p.Nodes {
		node, err := m.nodeAt(path)
		if err != nil {
			return nil, err
		}
		config = append(config, node)
	}
	if len(config) == 0 {
		return nil, fmt.Errorf("v6: persisted snapshot has no active state")
	}
	s := &Snapshot{
		Status:  p.Status,
		Value:   m.value(config),
		Context: p.Context,
		Output:  p.Output,
		machine: m,
		config:  config,
		history: map[*StateNode][]*StateNode{},
		shallow: map[*StateNode]*StateNode{},
	}
	if s.Status == "" {
		s.Status = StatusActive
	}
	return &Actor{machine: m, snapshot: s}, nil
}

// nodeAt resolves a dotted key path from the root.
func (m *Machine) nodeAt(path string) (*StateNode, error) {
	cur := m.root
	for _, key := range strings.Split(path, ".") {
		if key == "" {
			continue
		}
		next := cur.childMap[key]
		if next == nil {
			return nil, fmt.Errorf("v6: persisted state %q does not exist", path)
		}
		cur = next
	}
	if cur == m.root {
		return nil, fmt.Errorf("v6: persisted state %q is the root", path)
	}
	return cur, nil
}
