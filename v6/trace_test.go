package xstate_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// The trace fixtures are verbatim output of the XState 6 CLI:
//
//	node bin/xstate.js simulate <machine>.json <events>.json
//
// from the pinned beta. They live in ../xstate/testdata/v6 so the v5 engine and
// this one are compared against the same oracle, not against copies.
type oracle struct {
	XStateVersion string `json:"xstateVersion"`
	OK            bool   `json:"ok"`
	Result        struct {
		Trace []struct {
			Event    any `json:"event"`
			Snapshot struct {
				Value   any    `json:"value"`
				Context any    `json:"context"`
				Status  string `json:"status"`
			} `json:"snapshot"`
			Effects []map[string]any `json:"effects"`
		} `json:"trace"`
	} `json:"result"`
}

type step struct {
	Value   any
	Context any
	Status  string
	// Effects is the v6 descriptor of every effect the step produced.
	Effects []map[string]any
}

// TestFixtureVersion keeps the recorded oracle and the ported pin in step. A
// moved pin without re-recorded traces fails here first.
func TestFixtureVersion(t *testing.T) {
	dir := filepath.Join("..", "xstate", "testdata", "v6")
	for _, name := range []string{"toggle", "parallel", "counter", "raise", "always", "done-event", "history", "multi-target", "terminate", "emit"} {
		_, version := readOracle(t, dir, name)
		if version != xs6.XStateVersion {
			t.Fatalf("%s.trace.json is from xstate %s, but this package ports %s", name, version, xs6.XStateVersion)
		}
	}
}

func TestOracleTraces(t *testing.T) {
	dir := filepath.Join("..", "xstate", "testdata", "v6")
	for _, name := range []string{
		"toggle", "parallel", "counter",
		"raise", "always", "done-event", "history", "multi-target",
		"terminate", "emit",
	} {
		t.Run(name, func(t *testing.T) {
			want, version := readOracle(t, dir, name)
			got := runTrace(t, dir, name)
			if a, b := journal(got), journal(want); a != b {
				t.Fatalf("differs from xstate %s\n got:\n%s\nwant:\n%s", version, a, b)
			}
		})
	}
}

func runTrace(t *testing.T, dir, name string) []step {
	t.Helper()
	var raw map[string]any
	read(t, filepath.Join(dir, name+".machine.json"), &raw)
	machine, err := xs6.MachineFromJSON(raw)
	if err != nil {
		t.Fatalf("build %s: %v", name, err)
	}
	var events []map[string]any
	read(t, filepath.Join(dir, name+".events.json"), &events)

	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()
	out := []step{snapshotStep(actor.GetSnapshot())}
	for _, e := range events {
		before := actor.GetSnapshot()
		actor.Send(xs6.Event(e))
		out = append(out, stepAfter(before, actor.GetSnapshot()))
	}
	return out
}

// stepAfter reports the effects of this step only. The CLI reports the effects a
// transition produced, so a send that changed nothing reports none, even though the
// snapshot still carries the effects of the step that produced it.
func stepAfter(before, now *xs6.Snapshot) step {
	out := snapshotStep(now)
	if now == before {
		out.Effects = nil
	}
	return out
}

func snapshotStep(s *xs6.Snapshot) step {
	effects := make([]map[string]any, 0, len(s.Effects()))
	for _, effect := range s.DescribedEffects() {
		if v, ok := normalize(effect).(map[string]any); ok {
			effects = append(effects, v)
		}
	}
	return step{Value: normalize(s.Value), Context: normalize(s.Context), Status: s.Status, Effects: effects}
}

// normalize moves both sides into one value space: JSON numbers decode to float64.
func normalize(v any) any {
	if v == nil {
		return map[string]any{}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return v
	}
	return out
}

func readOracle(t *testing.T, dir, name string) ([]step, string) {
	t.Helper()
	var o oracle
	read(t, filepath.Join(dir, name+".trace.json"), &o)
	if !o.OK {
		t.Fatalf("%s trace is not an ok simulate result", name)
	}
	out := make([]step, 0, len(o.Result.Trace))
	for _, s := range o.Result.Trace {
		effects := make([]map[string]any, 0, len(s.Effects))
		for _, effect := range s.Effects {
			if v, ok := normalize(effect).(map[string]any); ok {
				effects = append(effects, v)
			}
		}
		out = append(out, step{Value: normalize(s.Snapshot.Value), Context: normalize(s.Snapshot.Context), Status: s.Snapshot.Status, Effects: effects})
	}
	return out, o.XStateVersion
}

func read(t *testing.T, path string, out any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}

func journal(steps []step) string {
	s := ""
	for i, st := range steps {
		s += fmt.Sprintf("%d %v %v %s %v\n", i, st.Value, st.Context, st.Status, st.Effects)
	}
	return s
}
