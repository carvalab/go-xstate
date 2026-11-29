package xstate

import "sort"

// maxMicrosteps bounds one macrostep, as v6's default does not but its
// maxIterations option can. A machine that does not settle is a bug in the
// machine, and a hang is the worst way to report it.
const maxMicrosteps = 1000

// selection is one transition chosen for an event, and the state it was declared on.
type selection struct {
	source *StateNode
	t      Transition
}

// newSnapshot builds the initial snapshot without running anything.
func (m *Machine) newSnapshot() *Snapshot {
	config := m.initialConfig()
	return &Snapshot{
		Status:  StatusActive,
		Context: m.context,
		Value:   m.value(config),
		machine: m,
		config:  config,
		history: map[*StateNode][]*StateNode{},
		shallow: map[*StateNode]*StateNode{},
	}
}

// run advances the snapshot by one event, then processes raised events and
// eventless transitions until nothing changes. It returns the same snapshot when
// nothing changed, so a subscriber is not called for a no-op.
func (m *Machine) run(s *Snapshot, event Event) *Snapshot {
	next := s.clone()
	// A snapshot carries only the effects of the step that produced it.
	next.effects = nil
	changed := false
	if event != nil {
		changed = m.microstep(next, event)
	}
	for steps := 0; steps < maxMicrosteps; steps++ {
		progressed := false
		for len(next.raised) > 0 {
			e := next.raised[0]
			next.raised = next.raised[1:]
			if m.microstep(next, e) {
				progressed = true
			}
		}
		if m.eventless(next) {
			progressed = true
		}
		if !progressed {
			break
		}
		changed = true
		if steps == maxMicrosteps-1 {
			panic("v6: machine did not settle in 1000 microsteps")
		}
	}
	next.Value = m.value(next.config)
	if done, output := next.done(); done {
		next.Status = StatusDone
		if output != nil {
			next.Output = output
		}
		if next.Status != s.Status || s.Status != StatusDone {
			next.effects = append(next.effects, TerminateEffect())
		}
	}
	if !changed {
		return s
	}
	return next
}

// microstep applies every transition the event selects, then recomputes the value.
func (m *Machine) microstep(s *Snapshot, event Event) bool {
	selected := m.selectTransitions(s, event)
	if len(selected) == 0 {
		return false
	}
	sort.SliceStable(selected, func(i, j int) bool { return pathOf(selected[i].source) < pathOf(selected[j].source) })
	s.lastSource = selected[0].source.id
	s.lastTargets = nil
	for _, sel := range selected {
		for _, target := range m.resolveAll(sel.source, sel.t) {
			s.lastTargets = append(s.lastTargets, target.id)
		}
		m.applyOne(s, sel, event)
	}
	s.Value = m.value(s.config)
	return true
}

// eventless applies one `always` transition that applies, and reports whether it
// did. The caller loops until none applies.
func (m *Machine) eventless(s *Snapshot) bool {
	for _, atom := range s.config {
		if atom.typ == "choice" && atom.choice != nil {
			if target := atom.choice(s); target != "" {
				m.applyOne(s, selection{source: atom, t: Transition{Target: target}}, Event(nil))
				s.Value = m.value(s.config)
				return true
			}
		}
		for node := atom; node != nil; node = node.parent {
			for _, t := range node.always {
				if t.Guard != nil && !t.Guard(s, nil) {
					continue
				}
				m.applyOne(s, selection{source: node, t: t}, Event(nil))
				s.Value = m.value(s.config)
				return true
			}
		}
	}
	return false
}

// selectTransitions finds, for each active atomic state, the nearest transition
// that applies. Walking up from the leaf gives the deepest declaration
// precedence, and dedupes transitions declared on a shared ancestor, as in a
// parallel state.
func (m *Machine) selectTransitions(s *Snapshot, event Event) []selection {
	var out []selection
	seen := map[*StateNode]bool{}
	for _, atom := range s.config {
		for node := atom; node != nil; node = node.parent {
			matched := false
			for _, t := range node.on[event.EventType()] {
				if !t.accepts(event) {
					continue
				}
				if t.Guard != nil && !t.Guard(s, event) {
					continue
				}
				if !seen[node] {
					seen[node] = true
					out = append(out, selection{source: node, t: t})
				}
				matched = true
				break
			}
			if matched || seen[node] {
				break
			}
		}
	}
	return out
}

// applyOne runs one transition on the working snapshot.
func (m *Machine) applyOne(s *Snapshot, sel selection, event Event) {
	targets := m.resolveAll(sel.source, sel.t)
	if len(targets) == 0 {
		// Internal transition: no configuration change.
		runActions(sel.t.Actions, s, event)
		return
	}
	domain := m.domainFor(sel.source, targets)
	m.recordHistory(s, domain)

	// Leave every active state strictly under the domain.
	var kept []*StateNode
	for _, atom := range s.config {
		if atom != domain && isDescendant(atom, domain) {
			runActions(atom.exit, s, event)
			continue
		}
		kept = append(kept, atom)
	}
	s.config = kept

	runActions(sel.t.Actions, s, event)

	for _, target := range targets {
		var entered []*StateNode
		if target.typ == "history" {
			entered = m.enterHistory(s, target)
		} else {
			entered = m.enterLeaf(target)
		}
		sort.SliceStable(entered, func(i, j int) bool { return pathOf(entered[i]) < pathOf(entered[j]) })
		for _, atom := range entered {
			if !containsNode(s.config, atom) {
				s.config = append(s.config, atom)
			}
			for _, n := range chainUnder(atom, domain) {
				runActions(n.entry, s, event)
				m.startEntries(s, n, event)
				m.raiseDone(s, n)
			}
		}
	}
	sort.SliceStable(s.config, func(i, j int) bool { return pathOf(s.config[i]) < pathOf(s.config[j]) })
}

// raiseDone queues the v6 done event for a compound state whose final child was
// just entered. A top-level final state ends the machine instead.
func (m *Machine) raiseDone(s *Snapshot, entered *StateNode) {
	if entered.typ != "final" || entered.parent == nil || entered.parent == m.root {
		return
	}
	event := Event{"type": "xstate.done.state", "stateId": entered.parent.id}
	if entered.output != nil {
		event["output"] = entered.output
	}
	s.raised = append(s.raised, event)
}

// recordHistory keeps the configuration of every compound state with a history
// child that this transition leaves.
func (m *Machine) recordHistory(s *Snapshot, domain *StateNode) {
	seen := map[*StateNode]bool{}
	for _, atom := range s.config {
		if !isDescendant(atom, domain) {
			continue
		}
		for a := atom; a != nil; a = a.parent {
			h := a.historyChild
			if h == nil || seen[h] {
				continue
			}
			seen[h] = true
			s.history[h] = nodesUnder(a, s.config)
			s.shallow[h] = atom.childOf(a)
		}
	}
}

// domainFor is the state that is left and reentered by this transition.
//
// v6 section 30: a transition declared on a parallel state whose targets all sit
// in one region leaves only that region. v5 also reset the sibling regions.
func (m *Machine) domainFor(source *StateNode, targets []*StateNode) *StateNode {
	if source.typ == "parallel" && len(targets) > 0 {
		if region := oneRegionContaining(source, targets[0]); region != nil {
			all := true
			for _, t := range targets {
				if !isDescendant(t, region) {
					all = false
					break
				}
			}
			if all {
				return region
			}
		}
	}
	for cur := source; cur != nil; cur = cur.parent {
		all := true
		for _, t := range targets {
			if !isDescendant(t, cur) {
				all = false
				break
			}
		}
		if all {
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

// chainUnder returns the nodes from just under domain down to leaf, in entry order.
func chainUnder(leaf, domain *StateNode) []*StateNode {
	var chain []*StateNode
	for cur := leaf; cur != nil && cur != domain; cur = cur.parent {
		chain = append([]*StateNode{cur}, chain...)
	}
	return chain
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
