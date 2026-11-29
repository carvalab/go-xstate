package xstate_test

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// TestInspectGraph compares the graph this engine reports with the graph the beta
// CLI records for the same definition:
//
//	node bin/xstate.js inspect <machine>.json > <machine>.inspect.json
//
// Two fields cannot match, both because Go maps do not keep JSON key order, which
// the CLI preserves:
//
//   - sibling order inside `children`, and
//   - `transitionId`, whose index counts a node's transitions in declaration order.
//
// Everything else must be equal: ids, edges, labels, completeness, diagnostics.
func TestInspectGraph(t *testing.T) {
	dir := filepath.Join("..", "xstate", "testdata", "v6")
	for _, name := range []string{
		"toggle", "parallel", "counter", "raise", "always",
		"done-event", "history", "multi-target", "terminate", "emit",
	} {
		t.Run(name, func(t *testing.T) {
			var machine map[string]any
			read(t, filepath.Join(dir, name+".machine.json"), &machine)
			m, err := xs6.MachineFromJSON(machine)
			if err != nil {
				t.Fatal(err)
			}
			var envelope struct {
				Result struct {
					Graph any `json:"graph"`
				} `json:"result"`
			}
			read(t, filepath.Join(dir, name+".inspect.json"), &envelope)

			got := normalizeGraph(t, m.Inspect())
			want := normalizeGraph(t, envelope.Result.Graph)
			if !reflect.DeepEqual(got, want) {
				g, _ := json.MarshalIndent(got, "", " ")
				w, _ := json.MarshalIndent(want, "", " ")
				t.Fatalf("graph differs from the CLI\n got:\n%s\nwant:\n%s", g, w)
			}
		})
	}
}

// normalizeGraph removes the two ordering differences and lists edges and children
// in a fixed order.
func normalizeGraph(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	return normalizeGraphValue(decoded)
}

func normalizeGraphValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = normalizeGraphValue(val)
		}
		if children, ok := out["children"].([]any); ok {
			for i, child := range children {
				children[i] = normalizeGraphValue(child)
			}
			sort.SliceStable(children, func(i, j int) bool {
				return childID(children[i]) < childID(children[j])
			})
			out["children"] = children
		}
		if edges, ok := out["edges"].([]any); ok {
			for i, edge := range edges {
				edges[i] = normalizeGraphValue(edge)
			}
			sort.SliceStable(edges, func(i, j int) bool {
				a, _ := json.Marshal(edges[i])
				b, _ := json.Marshal(edges[j])
				return string(a) < string(b)
			})
			out["edges"] = edges
		}
		if diagnostics, ok := out["diagnostics"].([]any); ok {
			for _, d := range diagnostics {
				if dm, ok := d.(map[string]any); ok {
					delete(dm, "transitionId")
				}
			}
		}
		return out
	case []any:
		out := make([]any, 0, len(t))
		for _, val := range t {
			out = append(out, normalizeGraphValue(val))
		}
		return out
	}
	return v
}

func childID(v any) string {
	if m, ok := v.(map[string]any); ok {
		if id, ok := m["id"].(string); ok {
			return id
		}
	}
	return ""
}
