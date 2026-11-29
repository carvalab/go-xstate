package xstate6

import "sort"

// selection is one transition chosen for an event, and the state it was declared on.
type selection struct {
	source *StateNode
	t      Transition
}

// next applies one event and returns the following snapshot. It is the whole
// engine: select transitions, leave the exited states, change context, enter the
// targets, then recompute the value.
func (m *Machine) next(s *Snapshot, event Event) *Snapshot {
	selected := m.selectTransitions(s, event)
	if len(selected) == 0 {
		return s
	}
	sort.SliceStable(selected, func(i, j int) bool { return pathOf(selected[i].source) < pathOf(selected[j].source) })

	next := &Snapshot{
		Status:  StatusActive,
		Context: s.Context,
		Output:  s.Output,
		machine: m,
		config:  append([]*StateNode(nil), s.config...),
	}
	for _, sel := range selected {
		m.apply(next, sel, event)
	}
	next.Value = m.value(next.config)
	if done, output := next.done(); done {
		next.Status = StatusDone
		if output != nil {
			next.Output = output
		}
	}
	return next
}

// select finds, for each active atomic state, the nearest transition that applies.
// Walking up from the leaf gives the deepest declaration precedence, and dedupes
// transitions declared on a shared ancestor, as in a parallel state.
func (m *Machine) selectTransitions(s *Snapshot, event Event) []selection {
	var out []selection
	seen := map[*StateNode]bool{}
	for _, atom := range s.config {
		for node := atom; node != nil; node = node.parent {
			for _, t := range node.on[event.EventType()] {
				if t.Guard != nil && !t.Guard(s, event) {
					continue
				}
				if !seen[node] {
					seen[node] = true
					out = append(out, selection{source: node, t: t})
				}
				break
			}
			if seen[node] {
				break
			}
		}
	}
	return out
}

// apply runs one transition on the working snapshot.
func (m *Machine) apply(next *Snapshot, sel selection, event Event) {
	target := m.resolve(sel.source, sel.t.Target)
	if target == nil {
		// Internal transition: no configuration change.
		runActions(sel.t.Actions, next, event)
		return
	}
	domain := m.domain(sel.source, target)

	// Leave every active state strictly under the domain.
	var kept []*StateNode
	for _, atom := range next.config {
		if atom != domain && isDescendant(atom, domain) {
			runActions(atom.exit, next, event)
			continue
		}
		kept = append(kept, atom)
	}
	next.config = kept

	runActions(sel.t.Actions, next, event)

	// Enter the target and its initial descendants.
	entered := m.enterLeaf(target)
	sort.SliceStable(entered, func(i, j int) bool { return pathOf(entered[i]) < pathOf(entered[j]) })
	for _, atom := range entered {
		if !containsNode(next.config, atom) {
			next.config = append(next.config, atom)
		}
		for cur := atom; cur != nil && cur != domain; cur = cur.parent {
			if cur != atom {
				runActions(cur.entry, next, event)
			}
		}
		if atom != domain {
			runActions(atom.entry, next, event)
		}
	}
	sort.SliceStable(next.config, func(i, j int) bool { return pathOf(next.config[i]) < pathOf(next.config[j]) })
}

// domain is the state that is left and reentered by this transition.
//
// v6 section 30: a transition declared on a parallel state whose targets all sit
// in one region leaves only that region. v5 also reset the sibling regions.
func (m *Machine) domain(source, target *StateNode) *StateNode {
	if source.typ == "parallel" {
		if region := oneRegionContaining(source, target); region != nil {
			return region
		}
	}
	if source == target {
		return source.parent
	}
	// Lowest common ancestor of source and target, source included.
	for cur := source; cur != nil; cur = cur.parent {
		if isDescendant(target, cur) {
			return cur
		}
	}
	return m.root
}

func oneRegionContaining(parallel, target *StateNode) *StateNode {
	for _, region := range parallel.children {
		if isDescendant(target, region) {
			return region
		}
	}
	return nil
}

func containsNode(nodes []*StateNode, want *StateNode) bool {
	for _, n := range nodes {
		if n == want {
			return true
		}
	}
	return false
}

func runActions(actions []Action, s *Snapshot, event Event) {
	for _, a := range actions {
		if a != nil {
			a(s, event)
		}
	}
}
