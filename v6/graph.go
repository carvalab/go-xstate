package xstate

import "sort"

// The graph shape is the one `xstate inspect` reports, so a diagram can be
// checked against the beta CLI instead of eyeballed. Field names and nesting
// match the CLI output; docs/porting/v6/plan.md records the two places where Go
// cannot reproduce it exactly.

// Graph is the inspected machine: a node tree with edges.
type Graph struct {
	ID       string      `json:"id"`
	Children []Graph     `json:"children"`
	Edges    []GraphEdge `json:"edges"`
	Analysis Analysis    `json:"analysis"`
}

// GraphEdge is one resolved transition target.
type GraphEdge struct {
	Source string     `json:"source"`
	Target string     `json:"target"`
	Label  GraphLabel `json:"label"`
}

// GraphLabel names the event that takes the edge. An eventless transition has "".
type GraphLabel struct {
	Text string `json:"text"`
}

// Analysis reports whether the static graph is complete. Diagnostics is never
// null, because the CLI always writes an array.
type Analysis struct {
	TransitionTargetsComplete bool         `json:"transitionTargetsComplete"`
	Diagnostics               []Diagnostic `json:"diagnostics"`
}

// Diagnostic is one reason the graph cannot be complete.
type Diagnostic struct {
	Code         string `json:"code"`
	StateID      string `json:"stateId"`
	EventType    string `json:"eventType"`
	TransitionID string `json:"transitionId"`
	Message      string `json:"message"`
}

// DynamicTargetMessage is the text the CLI uses for a transition it cannot
// resolve statically, which is any transition that carries actions: v6 compiles
// those to functions, so the destination is only known when they run.
const DynamicTargetMessage = "Transition function destinations require execution or source analysis."

// Inspect returns the static graph: one node per state, one edge per resolved
// target, and the analysis the CLI reports, bubbled up from children.
func (m *Machine) Inspect() Graph {
	return m.inspectNode(m.root)
}

func (m *Machine) inspectNode(n *StateNode) Graph {
	edges, diagnostics := m.inspectOwn(n)
	out := Graph{
		ID:       n.id,
		Children: make([]Graph, 0, len(n.children)),
		Edges:    edges,
		Analysis: Analysis{TransitionTargetsComplete: len(diagnostics) == 0, Diagnostics: diagnostics},
	}
	for _, child := range n.children {
		g := m.inspectNode(child)
		out.Children = append(out.Children, g)
		out.Analysis.Diagnostics = append(out.Analysis.Diagnostics, g.Analysis.Diagnostics...)
		if !g.Analysis.TransitionTargetsComplete {
			out.Analysis.TransitionTargetsComplete = false
		}
	}
	return out
}

// inspectOwn returns this node's edges and its own diagnostics. A transition with
// actions has no edge and one diagnostic, as the CLI does.
func (m *Machine) inspectOwn(n *StateNode) ([]GraphEdge, []Diagnostic) {
	edges := make([]GraphEdge, 0, len(n.on)+len(n.always))
	diagnostics := make([]Diagnostic, 0, 1)
	index := 0

	events := make([]string, 0, len(n.on))
	for event := range n.on {
		events = append(events, event)
	}
	sort.Strings(events)
	for _, event := range events {
		for _, t := range n.on[event] {
			if len(t.Actions) > 0 {
				diagnostics = append(diagnostics, Diagnostic{
					Code:         "dynamic-target",
					StateID:      n.id,
					EventType:    event,
					TransitionID: transitionID(n.id, index),
					Message:      DynamicTargetMessage,
				})
				index++
				continue
			}
			for _, target := range m.resolveAll(n, t) {
				edges = append(edges, GraphEdge{Source: n.id, Target: target.id, Label: GraphLabel{Text: event}})
			}
			index++
		}
	}
	for _, t := range n.always {
		if len(t.Actions) > 0 {
			diagnostics = append(diagnostics, Diagnostic{
				Code:         "dynamic-target",
				StateID:      n.id,
				EventType:    "",
				TransitionID: transitionID(n.id, index),
				Message:      DynamicTargetMessage,
			})
			index++
			continue
		}
		for _, target := range m.resolveAll(n, t) {
			edges = append(edges, GraphEdge{Source: n.id, Target: target.id, Label: GraphLabel{Text: ""}})
		}
		index++
	}
	return edges, diagnostics
}

func transitionID(stateID string, index int) string {
	digits := ""
	if index == 0 {
		digits = "0"
	}
	for n := index; n > 0; n /= 10 {
		digits = string(rune('0'+n%10)) + digits
	}
	return stateID + ":" + digits
}
