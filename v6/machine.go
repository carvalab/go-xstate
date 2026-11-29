package xstate

import (
	"fmt"
	"sort"
	"strings"
)

// Machine is a compiled definition. Create it once and create actors from it.
type Machine struct {
	id      string
	typ     string
	initial string
	context any
	root    *StateNode
	byID    map[string]*StateNode
	clock   Clock
	sources Sources
}

// StateNode is one state. The root state has an empty key.
type StateNode struct {
	key      string
	id       string
	typ      string
	initial  string
	parent   *StateNode
	children []*StateNode
	childMap map[string]*StateNode
	on       map[string]Transitions
	always   Transitions
	history  string // "shallow", "deep", or ""
	target   string // default target of a history state
	after    []AfterConfig
	invokes  []InvokeConfig
	choice   func(s *Snapshot) string
	entry    []Action
	exit     []Action
	output   any
	// historyChild is the history state of this compound state, if it has one.
	historyChild *StateNode
}

// CreateMachine builds a machine from a config. It panics on a config that cannot
// run, with the state path in the message. Use MachineFromJSON for a data-only
// definition, which returns an error instead.
func CreateMachine(c Config) *Machine {
	clock := c.Clock
	if clock == nil {
		clock = c.Sources.Clock
	}
	if clock == nil {
		clock = RealClock{}
	}
	m := &Machine{id: c.ID, typ: c.Type, initial: c.Initial, context: c.Context, byID: map[string]*StateNode{}, clock: clock, sources: c.Sources}
	m.root = &StateNode{
		key:      "",
		id:       c.ID,
		typ:      c.Type,
		initial:  c.Initial,
		childMap: map[string]*StateNode{},
		on:       indexOn(c.On),
		entry:    c.Entry,
		exit:     c.Exit,
		output:   c.Output,
	}
	// v6 removed the "(machine)" placeholder: a machine without an id has an empty
	// root id, and `#` cannot reference it.
	m.register(m.root)
	m.build(m.root, c.States)
	m.check(m.root)
	return m
}

// ID returns the machine id.
func (m *Machine) ID() string { return m.root.id }

func (m *Machine) register(n *StateNode) {
	if n.id == "" {
		return // the root of a machine without an id is not addressable, as in v6
	}
	if _, dup := m.byID[n.id]; dup {
		panic(fmt.Sprintf("v6: duplicate state id %q", n.id))
	}
	m.byID[n.id] = n
}

func (m *Machine) build(parent *StateNode, states []StateConfig) {
	for _, sc := range states {
		if sc.Key == "" {
			panic("v6: state without a key under " + pathOf(parent))
		}
		id := sc.ID
		if id == "" {
			id = sc.Key
			if parent.id != "" {
				id = parent.id + "." + sc.Key
			}
		}
		n := &StateNode{
			key:      sc.Key,
			id:       id,
			typ:      sc.Type,
			initial:  sc.Initial,
			parent:   parent,
			childMap: map[string]*StateNode{},
			on:       indexOn(sc.On),
			always:   nonEmptyTransitions(sc.Always),
			history:  sc.History,
			target:   sc.Target,
			after:    sc.After,
			invokes:  sc.Invoke,
			choice:   sc.Choice,
			entry:    sc.Entry,
			exit:     sc.Exit,
			output:   sc.Output,
		}
		parent.children = append(parent.children, n)
		parent.childMap[sc.Key] = n
		m.register(n)
		m.build(n, sc.States)
	}
}

// retag gives every transition the event that triggers it, so a config can list
// transitions without repeating the event name.
func retag(ts Transitions, event string) Transitions {
	out := make(Transitions, 0, len(ts))
	for _, t := range ts {
		t.Event = event
		out = append(out, t)
	}
	return out
}

// nonEmptyTransitions returns ts, or nil when it is empty, so a lookup can test
// for nil instead of a length.
func nonEmptyTransitions(ts Transitions) Transitions {
	if len(ts) == 0 {
		return nil
	}
	return ts
}

func (m *Machine) check(n *StateNode) {
	for _, c := range n.children {
		m.check(c)
	}
	if n.typ == "final" && (len(n.children) > 0 || len(n.on) > 0) {
		panic("v6: final state " + pathOf(n) + " cannot declare children or transitions")
	}
	if n.typ == "choice" {
		if n.choice == nil {
			panic("xstate: choice state " + pathOf(n) + " needs a Choice function")
		}
		if len(n.on) > 0 || len(n.after) > 0 || len(n.invokes) > 0 || len(n.entry) > 0 || len(n.exit) > 0 {
			panic("xstate: choice state " + pathOf(n) + " cannot declare on, after, invoke, entry or exit")
		}
	}
	if n.typ == "history" {
		if len(n.children) > 0 || len(n.on) > 0 {
			panic("v6: history state " + pathOf(n) + " cannot declare children or transitions")
		}
		if n.target == "" {
			panic("v6: history state " + pathOf(n) + " must declare a target")
		}
	}
	if n.typ == "history" && n.history == "" {
		n.history = "shallow"
	}
	if h := n.childMap["hist"]; h != nil && h.typ == "history" {
		n.historyChild = h
	}
	// A delayed transition and an invoked result are ordinary events, registered on
	// the node before the machine runs so selection needs no special case.
	for _, after := range n.after {
		name := afterEvent(n.id, after.Delay)
		if _, clash := n.on[name]; clash {
			panic("xstate: delayed transition on " + pathOf(n) + " collides with an event named " + name)
		}
		t := Transition{Event: name, Target: after.Target, Targets: after.Targets, Actions: after.Actions}
		n.on[name] = Transitions{t}
	}
	for index, invoke := range n.invokes {
		if invoke.ID == "" {
			// v6 derives an implicit invoke id from the state and its position.
			n.invokes[index].ID = fmt.Sprintf("%s:%d", n.id, index)
			invoke = n.invokes[index]
		}
		if len(invoke.OnDone) > 0 {
			n.on[doneEvent(invoke.ID)] = retag(invoke.OnDone, doneEvent(invoke.ID))
		}
		if len(invoke.OnError) > 0 {
			n.on[errorEvent(invoke.ID)] = retag(invoke.OnError, errorEvent(invoke.ID))
		}
	}
	if n.typ == "parallel" && n.initial != "" {
		panic("v6: parallel state " + pathOf(n) + " cannot declare initial")
	}
	if n.typ != "parallel" && n.initial == "" && len(n.children) > 0 {
		panic("v6: state " + pathOf(n) + " has children but no initial")
	}
	if n.initial != "" && n.childMap[n.initial] == nil {
		panic("v6: state " + pathOf(n) + " has initial " + n.initial + ", which is not a child")
	}
}

// indexOn groups transitions by event and keeps their declaration order.
func indexOn(ts Transitions) map[string]Transitions {
	if len(ts) == 0 {
		return map[string]Transitions{}
	}
	out := map[string]Transitions{}
	for _, t := range ts {
		out[t.Event] = append(out[t.Event], t)
	}
	return out
}

// pathOf returns the dotted key path from the root, for messages.
func pathOf(n *StateNode) string {
	var parts []string
	for cur := n; cur != nil && cur.key != ""; cur = cur.parent {
		parts = append([]string{cur.key}, parts...)
	}
	if len(parts) == 0 {
		return "(root)"
	}
	return strings.Join(parts, ".")
}

// initialConfig returns the atomic nodes a machine enters on start.
func (m *Machine) initialConfig() []*StateNode {
	return m.enterLeaf(m.root)
}

// enterLeaf returns the atomic or final nodes reached from n by descending its
// initial children, and for a parallel state, every region.
func (m *Machine) enterLeaf(n *StateNode) []*StateNode {
	switch {
	case n.typ == "history":
		return nil // entry through a history state goes through enterHistory
	case n.typ == "parallel":
		var out []*StateNode
		for _, region := range n.children {
			out = append(out, m.enterLeaf(region)...)
		}
		return out
	case len(n.children) == 0:
		return []*StateNode{n}
	default:
		return m.enterLeaf(n.childMap[n.initial])
	}
}

// enterHistory returns the nodes entered when a history state is the target.
// Deep history restores the recorded configuration; shallow history restores the
// recorded child and lets it start from its initial state, as in SCXML.
func (m *Machine) enterHistory(s *Snapshot, h *StateNode) []*StateNode {
	if h.history == "deep" {
		if recorded := s.history[h]; len(recorded) > 0 {
			return recorded
		}
	}
	if child := s.shallow[h]; child != nil {
		return m.enterLeaf(child)
	}
	if h.target != "" {
		return m.enterLeaf(m.resolve(h, h.target))
	}
	return m.enterLeaf(h.parent)
}

// resolveAll resolves every target of a transition.
func (m *Machine) resolveAll(source *StateNode, t Transition) []*StateNode {
	var out []*StateNode
	for _, target := range t.targets() {
		if n := m.resolve(source, target); n != nil {
			out = append(out, n)
		}
	}
	return out
}

// resolve turns a transition target into a state node.
// "#id" is absolute by id, ".child" starts at the source, anything else is a
// dotted path from the source's parent. A history state resolves to itself.
func (m *Machine) resolve(source *StateNode, target string) *StateNode {
	if target == "" {
		return nil
	}
	if strings.HasPrefix(target, "#") {
		id := target[1:]
		if id == "" {
			panic("v6: # needs a state id")
		}
		if id == m.root.id && m.root.id != "" {
			return m.root
		}
		if n := m.byID[id]; n != nil {
			return n
		}
		panic(fmt.Sprintf("v6: target %q does not match a state id", target))
	}
	// A plain target names a sibling of the state the transition is declared on,
	// as in SCXML and XState. A leading dot starts at the source itself.
	base := source
	if source.parent != nil {
		base = source.parent
	} else {
		base = m.root
	}
	if strings.HasPrefix(target, ".") {
		base = source
		target = target[1:]
	}
	cur := base
	for _, key := range strings.Split(target, ".") {
		if key == "" {
			continue
		}
		next := cur.childMap[key]
		if next == nil {
			panic(fmt.Sprintf("v6: target %q does not exist under %s", target, pathOf(cur)))
		}
		cur = next
	}
	return cur
}

// Value turns a configuration into the state value. A compound state with an
// atomic child yields that child's key; with a compound child it yields a map
// keyed by the child, so nested states nest, as in XState.
func (m *Machine) value(config []*StateNode) any {
	return valueOf(m.root, config)
}

func valueOf(n *StateNode, config []*StateNode) any {
	under := nodesUnder(n, config)
	if len(under) == 0 {
		return nil
	}
	if n.typ == "parallel" {
		out := map[string]any{}
		for _, region := range n.children {
			if v := valueOf(region, under); v != nil {
				out[region.key] = v
			}
		}
		return out
	}
	if len(n.children) == 0 {
		return n.key
	}
	child := under[0].childOf(n)
	if child == nil {
		return nil
	}
	if len(child.children) == 0 {
		return child.key
	}
	return map[string]any{child.key: valueOf(child, under)}
}

// childOf returns the direct child of n on the path to the receiver.
func (n *StateNode) childOf(parent *StateNode) *StateNode {
	for cur := n; cur != nil; cur = cur.parent {
		if cur.parent == parent {
			return cur
		}
	}
	return nil
}

// keysBetween returns the child keys from parent (exclusive) down to leaf.
func keysBetween(parent, leaf *StateNode) []string {
	var parts []string
	for cur := leaf; cur != nil && cur != parent; cur = cur.parent {
		parts = append([]string{cur.key}, parts...)
	}
	return parts
}

func nodesUnder(n *StateNode, config []*StateNode) []*StateNode {
	var out []*StateNode
	for _, atom := range config {
		if isDescendant(atom, n) {
			out = append(out, atom)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return pathOf(out[i]) < pathOf(out[j]) })
	return out
}

func isDescendant(n, ancestor *StateNode) bool {
	for cur := n; cur != nil; cur = cur.parent {
		if cur == ancestor {
			return true
		}
	}
	return false
}
