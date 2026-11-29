package xstate_test

import (
	"testing"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// JS: (Go-only) deep history restores the whole configuration, not the direct child
func TestHistoryDeepRestoresTheConfiguration(t *testing.T) {
	machine, err := xs6.MachineFromJSON(map[string]any{
		"id":      "h",
		"initial": "on",
		"states": map[string]any{
			"on": map[string]any{
				"initial": "a",
				"states": map[string]any{
					"a": map[string]any{"initial": "a1", "states": map[string]any{
						"a1": map[string]any{"on": map[string]any{"NEXT": map[string]any{"target": "a2"}}},
						"a2": map[string]any{},
					}},
					"hist": map[string]any{"type": "history", "history": "deep", "target": "a"},
				},
				"on": map[string]any{"OFF": map[string]any{"target": "off"}},
			},
			"off": map[string]any{"on": map[string]any{"BACK": map[string]any{"target": "on.hist"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()
	actor.Send(xs6.Event{"type": "NEXT"})
	if !actor.GetSnapshot().Matches(map[string]any{"on": map[string]any{"a": "a2"}}) {
		t.Fatalf("value = %v, want on.a.a2", snapshotValue(t, machine, actor))
	}
	actor.Send(xs6.Event{"type": "OFF"})
	actor.Send(xs6.Event{"type": "BACK"})
	if !actor.GetSnapshot().Matches(map[string]any{"on": map[string]any{"a": "a2"}}) {
		t.Fatalf("after BACK value = %v, want the deep history state on.a.a2 (shallow would give a1)",
			snapshotValue(t, machine, actor))
	}
}

// JS: (Go-only) a choice state leaves at once, through its own transitions
func TestChoiceStateTransitionsOnEntry(t *testing.T) {
	machine, err := xs6.MachineFromJSON(map[string]any{
		"id":      "c",
		"initial": "start",
		"states": map[string]any{
			"start":  map[string]any{"on": map[string]any{"GO": map[string]any{"target": "decide"}}},
			"decide": map[string]any{"type": "choice", "always": []any{map[string]any{"target": "left"}}},
			"left":   map[string]any{},
			"right":  map[string]any{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()
	actor.Send(xs6.Event{"type": "GO"})
	if got := snapshotValue(t, machine, actor); got != "left" {
		t.Fatalf("value = %q, want left: a choice state must not be the resting state", got)
	}
}

func snapshotValue(t *testing.T, machine *xs6.Machine, actor *xs6.Actor) any {
	t.Helper()
	return actor.GetSnapshot().Value
}
