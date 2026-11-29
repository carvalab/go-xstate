package xstate6_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/nguyenvanduocit/go-xstate/internal/v5json"
	xs "github.com/nguyenvanduocit/go-xstate/xstate"
	xs6 "github.com/nguyenvanduocit/go-xstate/xstate6"
)

// TestDifferentialVerify is the Go form of `xstate-codemod baseline | verify`:
// it runs one machine definition on both engines and classifies every
// difference. The baseline is the v5 engine in xstate/; the candidate is
// xstate6/. A difference with no entry in knownDeltas fails, so a silent
// behavior change cannot land.
//
// The fixtures are the same ones the recorded CLI traces use, so a difference
// here is a real engine difference, not a fixture difference.

var knownDeltas = map[string]string{
	"parallel":   "v6 section 30: a transition into one region leaves the sibling regions alone",
	"counter":    "json.go has no serialized-action vocabulary, so @xstate.assign never runs",
	"raise":      "json.go has no serialized-action vocabulary, so @xstate.raise never runs",
	"always":     "the v5 json layer does not read always",
	"done-event": "v5 has no xstate.done.state category event with a stateId filter",
	"history":    "the v5 json layer does not read a history state's target",
}

func TestDifferentialVerify(t *testing.T) {
	dir := filepath.Join("..", "xstate", "testdata", "v6")
	names := []string{
		"toggle", "parallel", "counter",
		"raise", "always", "done-event", "history", "multi-target",
	}
	var matched, classified int
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			var machine map[string]any
			read(t, filepath.Join(dir, name+".machine.json"), &machine)
			var events []map[string]any
			read(t, filepath.Join(dir, name+".events.json"), &events)

			candidate := v6Trace(t, machine, events)
			baseline, panicMsg := v5Trace(machine, events)
			if panicMsg != "" {
				reason, known := knownDeltas[name]
				if !known {
					t.Fatalf("the v5 engine panics and no delta is recorded: %s", panicMsg)
				}
				t.Logf("v5 cannot load this machine (%s), recorded delta: %s", panicMsg, reason)
				classified++
				return
			}
			if journal(baseline) == journal(candidate) {
				matched++
				return
			}
			reason, known := knownDeltas[name]
			if !known {
				t.Fatalf("unexplained difference:\n v5:\n%s\n v6:\n%s", journal(baseline), journal(candidate))
			}
			t.Logf("difference, recorded delta: %s", reason)
			classified++
		})
	}
	t.Logf("summary: %d matched, %d explained by a recorded delta, %d fixtures", matched, classified, len(names))
}

// v6Trace runs the candidate engine.
func v6Trace(t *testing.T, machine map[string]any, events []map[string]any) []step {
	t.Helper()
	m, err := xs6.MachineFromJSON(machine)
	if err != nil {
		t.Fatalf("xstate6: %v", err)
	}
	actor := xs6.CreateActor(m).Start()
	defer actor.Stop()
	out := []step{snapshotStep(actor.GetSnapshot())}
	for _, e := range events {
		actor.Send(xs6.Event(e))
		out = append(out, snapshotStep(actor.GetSnapshot()))
	}
	return out
}

// v5Trace runs the baseline engine, which panics on configs it cannot express.
func v5Trace(machine map[string]any, events []map[string]any) (out []step, panicMsg string) {
	defer func() {
		if r := recover(); r != nil {
			out, panicMsg = nil, fmt.Sprint(r)
		}
	}()
	m := xs.CreateMachineFromJSON(v5json.Shape(machine))
	actor := xs.CreateActor(m).Start()
	defer actor.Stop()
	out = append(out, v5Step(actor.GetSnapshot()))
	for _, e := range events {
		actor.Send(xs.E(e))
		out = append(out, v5Step(actor.GetSnapshot()))
	}
	return out, ""
}

func v5Step(s *xs.MachineSnapshot[any]) step {
	return step{Value: normalize(s.Value), Context: normalize(s.Context), Status: string(s.Status)}
}
