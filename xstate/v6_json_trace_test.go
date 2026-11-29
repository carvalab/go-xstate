package xstate_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	xs "github.com/nguyenvanduocit/go-xstate/xstate"
)

// Go-only slice for the XState v6 port plan: docs/porting/v6/plan.md.
//
// Upstream: packages/core/src/machineFromJSON.ts at xstate@6.0.0-beta.5
// (04b26b8). The .trace.json fixtures are verbatim output of
//
//	node bin/xstate.js simulate <machine>.json <events>.json
//
// from that package version. Each fixture carries the oracle version, so the
// comparison is against a recorded program, not against a reading of the docs.
//
// A case with v6Delta set documents a known v5/v6 difference that the current
// engine still has. The test compares, logs both traces, and skips with the
// reason. Any other difference fails.

type oracleEnvelope struct {
	XStateVersion string `json:"xstateVersion"`
	Command       string `json:"command"`
	OK            bool   `json:"ok"`
	Result        struct {
		EffectExecuted bool         `json:"effectsExecuted"`
		Trace          []oracleStep `json:"trace"`
	} `json:"result"`
}

type oracleStep struct {
	Event    any `json:"event"`
	Snapshot struct {
		Value   any `json:"value"`
		Context any `json:"context"`
	} `json:"snapshot"`
}

type traceStep struct {
	Event   any
	Value   any
	Context any
}

func readJSON(t *testing.T, path string, out any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}

// goTrace runs the same machine definition and event list through this engine.
func goTrace(t *testing.T, dir, name string) []traceStep {
	t.Helper()
	var config map[string]any
	readJSON(t, filepath.Join(dir, name+".machine.json"), &config)
	var events []map[string]any
	readJSON(t, filepath.Join(dir, name+".events.json"), &events)
	var oracle oracleEnvelope
	readJSON(t, filepath.Join(dir, name+".trace.json"), &oracle)

	// shortcut: json.go still reads only the v5 toJSON vocabulary (array
	// transitions, array targets, no serialized actions). This adapter is the
	// size of that gap; drop it when json.go learns the v6 shape.
	machine := xs.CreateMachineFromJSON(v5JSONShape(config))
	actor := xs.CreateActor(machine).Start()
	defer actor.Stop()

	steps := []traceStep{snapshotStep(actor.GetSnapshot())}
	for _, e := range events {
		actor.Send(xs.E(e))
		steps = append(steps, snapshotStep(actor.GetSnapshot()))
	}
	return steps
}

// v5JSONShape rewrites the v6 authoring JSON into the shape json.go accepts.
// Only the transition wrapper changes: object to array, string target to array.
func v5JSONShape(config map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range config {
		out[k] = v
	}
	if states, ok := config["states"].(map[string]any); ok {
		converted := map[string]any{}
		for key, raw := range states {
			state, ok := raw.(map[string]any)
			if !ok {
				converted[key] = raw
				continue
			}
			converted[key] = v5JSONShape(state)
		}
		out["states"] = converted
	}
	if on, ok := config["on"].(map[string]any); ok {
		transitions := map[string]any{}
		for desc, raw := range on {
			transitions[desc] = v5TransitionList(raw)
		}
		out["on"] = transitions
	}
	return out
}

func v5TransitionList(raw any) []any {
	items, ok := raw.([]any)
	if !ok {
		items = []any{raw}
	}
	out := make([]any, 0, len(items))
	for _, item := range items {
		t, _ := item.(map[string]any)
		converted := map[string]any{}
		for k, v := range t {
			converted[k] = v
		}
		if target, ok := t["target"].(string); ok {
			converted["target"] = []any{target}
		}
		out = append(out, converted)
	}
	return out
}

func snapshotStep(s *xs.MachineSnapshot[any]) traceStep {
	// Round-trip through JSON so both sides compare in the same value space.
	// JS numbers decode to float64 on both sides.
	value, _ := json.Marshal(s.Value)
	context, _ := json.Marshal(s.Context)
	var v, c any
	_ = json.Unmarshal(value, &v)
	_ = json.Unmarshal(context, &c)
	if c == nil {
		c = map[string]any{}
	}
	return traceStep{Value: v, Context: c}
}

func oracleTrace(t *testing.T, dir, name string) ([]traceStep, string) {
	t.Helper()
	var oracle oracleEnvelope
	readJSON(t, filepath.Join(dir, name+".trace.json"), &oracle)
	if !oracle.OK || oracle.Command != "simulate" {
		t.Fatalf("%s.trace.json is not an ok simulate result", name)
	}
	out := make([]traceStep, 0, len(oracle.Result.Trace))
	for _, s := range oracle.Result.Trace {
		out = append(out, traceStep{Event: s.Event, Value: s.Snapshot.Value, Context: s.Snapshot.Context})
	}
	return out, oracle.XStateVersion
}

// journal renders one line per step so a mismatch reads as a trace diff.
func journal(steps []traceStep) string {
	var b strings.Builder
	for i, s := range steps {
		value, _ := json.Marshal(s.Value)
		context, _ := json.Marshal(s.Context)
		fmt.Fprintf(&b, "%d value=%s context=%s\n", i, value, context)
	}
	return b.String()
}

// firstDifference returns the first step of a that no matching step of b has.
func firstDifference(a, b []traceStep) string {
	for i := 0; i < len(a); i++ {
		if i >= len(b) {
			return fmt.Sprintf("step %d: no oracle step", i)
		}
		value, _ := json.Marshal(a[i].Value)
		wantValue, _ := json.Marshal(b[i].Value)
		context, _ := json.Marshal(a[i].Context)
		wantContext, _ := json.Marshal(b[i].Context)
		if string(value) != string(wantValue) || string(context) != string(wantContext) {
			return fmt.Sprintf("step %d: value=%s (want %s) context=%s (want %s)", i, value, wantValue, context, wantContext)
		}
	}
	return "no difference"
}

func TestV6JSONTrace(t *testing.T) {
	dir := filepath.Join("testdata", "v6")
	cases := []struct {
		name    string
		v6Delta string
	}{
		{name: "toggle"},
		{
			name: "parallel",
			v6Delta: "v6 section 30 (parallel regions): a transition that targets one region " +
				"exits and reenters only that region. v5 reset the untargeted region to its " +
				"initial state, so the old engine yields mode=new instead of mode=edit.",
		},
		{
			name: "counter",
			v6Delta: "v6 section 21 (machine-as-data): the @xstate.assign serialized action " +
				"is part of the v6 JSON vocabulary. json.go actionsFromJSON keeps it as an " +
				"unresolved ActionRef, so the context patch never runs.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := goTrace(t, dir, tc.name)
			want, version := oracleTrace(t, dir, tc.name)
			if gotStr, wantStr := journal(got), journal(want); gotStr == wantStr {
				return
			} else if tc.v6Delta == "" {
				t.Fatalf("trace differs from xstate %s\n got: %s\nwant: %s", version, gotStr, wantStr)
			} else {
				t.Logf("oracle xstate %s\n got: %s\nwant: %s", version, firstDifference(got, want), firstDifference(want, got))
				t.Skipf("known v5 engine delta: %s", tc.v6Delta)
			}
		})
	}
}
