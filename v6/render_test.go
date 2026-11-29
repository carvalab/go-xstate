package xstate_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// JS: (Go-only) the Mermaid output is a fixed function of the graph, so a diagram
// in the docs cannot drift from the engine.
func TestMermaidMatchesCommittedDiagram(t *testing.T) {
	dir := filepath.Join("..", "xstate", "testdata", "v6")
	for _, name := range []string{"toggle", "parallel"} {
		t.Run(name, func(t *testing.T) {
			machine := loadMachine(t, filepath.Join(dir, name+".machine.json"))
			want, err := os.ReadFile(filepath.Join("..", "docs", "porting", "v6", "diagrams", name+".mmd"))
			if err != nil {
				t.Fatalf("read committed diagram: %v", err)
			}
			if got := xs6.Mermaid(machine); got != string(want) {
				t.Fatalf("mermaid differs from the committed diagram\n got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// JS: (Go-only) DOT carries every edge of the graph, and nothing else
func TestDOTCarriesEveryEdge(t *testing.T) {
	dir := filepath.Join("..", "xstate", "testdata", "v6")
	for _, name := range []string{"toggle", "parallel", "history"} {
		t.Run(name, func(t *testing.T) {
			machine := loadMachine(t, filepath.Join(dir, name+".machine.json"))
			graph := machine.Inspect()
			edges := countGraphEdges(graph)
			dot := xs6.DOT(machine)
			// One arrow per edge plus the initial arrows.
			arrows := strings.Count(dot, " -> ")
			initial := 1
			if strings.Contains(dot, "start -> ") {
				initial = strings.Count(dot, "start -> ")
			}
			if arrows != edges+initial {
				t.Fatalf("dot has %d arrows, want %d edges plus %d initial", arrows, edges, initial)
			}
			if strings.Count(dot, "digraph") != 1 {
				t.Fatalf("dot must be one digraph:\n%s", dot)
			}
		})
	}
}

// JS: (Go-only) a transition that carries actions is drawn, marked dynamic, the way
// the official inspector shows it
func TestMermaidDrawsDynamicTransitions(t *testing.T) {
	dir := filepath.Join("..", "xstate", "testdata", "v6")
	cases := map[string]string{
		"counter": "s_counter_on --> s_counter_on : INC (dynamic)",
		"emit":    "s_e_idle --> s_e_idle : GO (dynamic)",
		"raise":   "s_r_idle --> s_r_idle : SEND (dynamic)",
	}
	for name, want := range cases {
		machine := loadMachine(t, filepath.Join(dir, name+".machine.json"))
		if got := xs6.Mermaid(machine); !strings.Contains(got, want) {
			t.Fatalf("%s: mermaid has no dynamic edge\nwant %q\ngot:\n%s", name, want, got)
		}
		if dot := xs6.DOT(machine); !strings.Contains(dot, "style=dotted") {
			t.Fatalf("%s: dot has no dotted edge:\n%s", name, dot)
		}
	}
}

func countGraphEdges(g xs6.Graph) int {
	total := len(g.Edges)
	for _, child := range g.Children {
		total += countGraphEdges(child)
	}
	return total
}

func loadMachine(t *testing.T, path string) *xs6.Machine {
	t.Helper()
	var definition map[string]any
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &definition); err != nil {
		t.Fatal(err)
	}
	machine, err := xs6.MachineFromJSON(definition)
	if err != nil {
		t.Fatal(err)
	}
	return machine
}
