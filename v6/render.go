package xstate

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// The renderers are pure functions of the inspected graph, so a renderer can be
// replaced without touching the engine. Neither adds information: what a diagram
// shows is what Inspect reports.

// Mermaid renders the machine as a stateDiagram-v2. Mermaid has no parallel
// composition, so a parallel machine appears with one initial arrow per region and
// flat node names; DOT keeps the regions as clusters.
func Mermaid(m *Machine) string {
	graph := m.Inspect()
	var b strings.Builder
	b.WriteString("stateDiagram-v2\n")
	for _, initial := range m.initialConfig() {
		fmt.Fprintf(&b, "    [*] --> %s\n", mermaidID(initial.id))
	}
	writeMermaidNode(&b, graph)
	for _, edge := range collectEdges(graph) {
		label := edge.Label.Text
		if label == "" {
			label = "always"
		}
		fmt.Fprintf(&b, "    %s --> %s : %s\n", mermaidID(edge.Source), mermaidID(edge.Target), label)
	}
	return b.String()
}

// writeMermaidNode declares the states a reader needs: the leaves, and any state
// that is the source of an edge. A compound state with no edge of its own would
// otherwise appear as a loose box with no meaning in a flat diagram.
func writeMermaidNode(b *strings.Builder, g Graph) {
	if len(g.Children) == 0 || len(g.Edges) > 0 {
		fmt.Fprintf(b, "    state %q as %s\n", shortID(g.ID), mermaidID(g.ID))
	}
	for _, child := range g.Children {
		writeMermaidNode(b, child)
	}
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
