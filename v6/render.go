package xstate

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// The renderers are pure functions of the machine's inspected graph, so a
// renderer can be replaced without touching the engine. Neither adds information:
// what a diagram shows is what Inspect reports.

// Mermaid renders the machine as a stateDiagram-v2.
//
// Compound and parallel states become composite blocks, and parallel regions are
// separated by "--", which is Mermaid's own concurrency syntax. Edges are all
// declared at the top level: Mermaid rejects an edge from a composite to its own
// descendant when it sits inside the block, and accepts it outside.
func Mermaid(m *Machine) string {
	var b strings.Builder
	b.WriteString("stateDiagram-v2\n")
	if len(m.root.children) == 0 {
		fmt.Fprintf(&b, "    state %q as %s\n", m.root.id, mermaidID(m.root.id))
	} else {
		// The root is a composite state itself, so its parallel regions can be
		// separated by "--" inside one block, which is where Mermaid allows it.
		fmt.Fprintf(&b, "    [*] --> %s\n", mermaidID(m.root.id))
		writeMermaidBlock(&b, m.root, 1)
	}
	for _, edge := range m.mermaidEdges() {
		label := edge.Label.Text
		if label == "" {
			label = "always"
		}
		fmt.Fprintf(&b, "    %s --> %s : %s\n", mermaidID(edge.Source), mermaidID(edge.Target), label)
	}
	// A transition that carries actions is dropped by the static graph, because v6
	// compiles it to a function. The machine still has it, and the official
	// inspector draws it, so the diagram shows it too, marked as dynamic.
	for _, edge := range m.dynamicEdges() {
		fmt.Fprintf(&b, "    %s --> %s : %s (dynamic)\n", mermaidID(edge.Source), mermaidID(edge.Target), edge.Label.Text)
	}
	return b.String()
}

// writeMermaidBlock writes one state that has children: its own entry arrow, then
// its children, with "--" between the regions of a parallel state.
func writeMermaidBlock(b *strings.Builder, n *StateNode, depth int) {
	pad := strings.Repeat("    ", depth)
	label := n.key
	if label == "" {
		label = n.id // the root, whose key is empty
	}
	fmt.Fprintf(b, "%sstate %q as %s {\n", pad, label, mermaidID(n.id))
	if n.typ != "parallel" && n.initial != "" {
		if start := n.childMap[n.initial]; start != nil {
			fmt.Fprintf(b, "%s    [*] --> %s\n", pad, mermaidID(start.id))
		}
	}
	for i, child := range n.children {
		if i > 0 && n.typ == "parallel" {
			fmt.Fprintf(b, "%s    --\n", pad)
		}
		if len(child.children) == 0 {
			fmt.Fprintf(b, "%s    state %q as %s\n", pad, child.key, mermaidID(child.id))
			continue
		}
		writeMermaidBlock(b, child, depth+1)
	}
	fmt.Fprintf(b, "%s}\n", pad)
}

// dynamicEdges returns the transitions the static graph drops because they carry
// actions: the machine has them, the CLI cannot resolve them, and the official
// inspector draws them. An internal transition becomes a self edge.
func (m *Machine) dynamicEdges() []GraphEdge {
	var out []GraphEdge
	var walk func(n *StateNode)
	walk = func(n *StateNode) {
		events := make([]string, 0, len(n.on))
		for event := range n.on {
			events = append(events, event)
		}
		sort.Strings(events)
		for _, event := range events {
			for _, t := range n.on[event] {
				if len(t.Actions) == 0 {
					continue
				}
				targets := m.resolveAll(n, t)
				if len(targets) == 0 {
					out = append(out, GraphEdge{Source: n.id, Target: n.id, Label: GraphLabel{Text: event}})
					continue
				}
				for _, target := range targets {
					out = append(out, GraphEdge{Source: n.id, Target: target.id, Label: GraphLabel{Text: event}})
				}
			}
		}
		for _, t := range n.always {
			if len(t.Actions) == 0 {
				continue
			}
			targets := m.resolveAll(n, t)
			if len(targets) == 0 {
				out = append(out, GraphEdge{Source: n.id, Target: n.id, Label: GraphLabel{Text: "always"}})
				continue
			}
			for _, target := range targets {
				out = append(out, GraphEdge{Source: n.id, Target: target.id, Label: GraphLabel{Text: "always"}})
			}
		}
		for _, child := range n.children {
			walk(child)
		}
	}
	walk(m.root)
	return out
}

// mermaidEdges collects every edge of the graph in a stable order.
func (m *Machine) mermaidEdges() []GraphEdge {
	return collectEdges(m.Inspect())
}

// mermaidID keeps an identifier Mermaid accepts, and stays readable.
func mermaidID(id string) string {
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "s"
	}
	return "s_" + out
}

// DOT renders the machine as a Graphviz digraph, with a cluster per state that has
// children, so parallel regions stay visible.
func DOT(m *Machine) string {
	graph := m.Inspect()
	var b strings.Builder
	fmt.Fprintf(&b, "digraph %q {\n", graph.ID)
	b.WriteString("  rankdir=LR;\n  node [shape=box, style=rounded];\n")
	b.WriteString("  start [shape=point];\n")
	for _, initial := range m.initialConfig() {
		fmt.Fprintf(&b, "  start -> %q;\n", initial.id)
	}
	writeDOTNode(&b, graph, 1)
	for _, edge := range collectEdges(graph) {
		fmt.Fprintf(&b, "  %q -> %q [label=%q];\n", edge.Source, edge.Target, edge.Label.Text)
	}
	for _, edge := range m.dynamicEdges() {
		fmt.Fprintf(&b, "  %q -> %q [label=%q, style=dotted];\n", edge.Source, edge.Target, edge.Label.Text+" (dynamic)")
	}
	b.WriteString("}\n")
	return b.String()
}

func writeDOTNode(b *strings.Builder, g Graph, depth int) {
	pad := strings.Repeat("  ", depth)
	if len(g.Children) > 0 {
		fmt.Fprintf(b, "%ssubgraph cluster_%s {\n%s  label=%q;\n", pad, mermaidID(g.ID), pad, shortID(g.ID))
		// A state with children can still be the source of an edge, so declare it.
		if len(g.Edges) > 0 {
			fmt.Fprintf(b, "%s  %s [label=%q];\n", pad, strconv.Quote(g.ID), shortID(g.ID))
		}
		for _, child := range g.Children {
			writeDOTNode(b, child, depth+1)
		}
		fmt.Fprintf(b, "%s}\n", pad)
		return
	}
	fmt.Fprintf(b, "%s%q [label=%q];\n", pad, g.ID, shortID(g.ID))
}

// shortID is the last segment of a dotted state id, which is what a reader needs.
func shortID(id string) string {
	if i := strings.LastIndexByte(id, '.'); i >= 0 {
		return id[i+1:]
	}
	return id
}

// collectEdges flattens the tree into one edge list in a stable order.
func collectEdges(g Graph) []GraphEdge {
	out := append([]GraphEdge(nil), g.Edges...)
	for _, child := range g.Children {
		out = append(out, collectEdges(child)...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		if out[i].Target != out[j].Target {
			return out[i].Target < out[j].Target
		}
		return out[i].Label.Text < out[j].Label.Text
	})
	return out
}
