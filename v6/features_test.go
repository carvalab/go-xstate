package xstate_test

import (
	"encoding/json"
	"testing"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// Go-only regression tests for behavior that the data-only CLI cannot check:
// named sources, effects, selection, persistence, and actor lifecycle.

// JS: (Go-only) guards: a named guard in JSON blocks a transition
func TestJSON_NamedGuardBlocksTransition(t *testing.T) {
	machine, err := xs6.MachineFromJSONWith(map[string]any{
		"id":      "g",
		"initial": "locked",
		"context": map[string]any{"coins": 0},
		"states": map[string]any{
			"locked": map[string]any{
				"on": map[string]any{
					"PAY": map[string]any{"target": "open", "guard": map[string]any{"type": "enough"}},
				},
			},
			"open": map[string]any{},
		},
	}, xs6.Sources{
		Guards: map[string]xs6.Guard{
			"enough": func(s *xs6.Snapshot, _ xs6.Event) bool {
				ctx := s.Context.(map[string]any)
				coins, _ := ctx["coins"].(float64)
				return coins >= 2
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	actor := xs6.CreateActor(machine).Start()
	actor.Send(xs6.Event{"type": "PAY"})
	if got := actor.GetSnapshot().Value; got != "locked" {
		t.Fatalf("value = %v, want locked (guard must block)", got)
	}
	if _, err := xs6.MachineFromJSON(map[string]any{
		"id": "g", "initial": "a",
		"states": map[string]any{"a": map[string]any{"on": map[string]any{
			"GO": map[string]any{"target": "b", "guard": map[string]any{"type": "missing"}},
		}}, "b": map[string]any{}},
	}); err == nil {
		t.Fatal("a guard with no source must be an error, not a silent drop")
	}
}

// JS: (Go-only) effects: @xstate.emit and @xstate.log reach the host
func TestJSON_EffectsReachTheHost(t *testing.T) {
	machine, err := xs6.MachineFromJSON(map[string]any{
		"id":      "e",
		"initial": "idle",
		"states": map[string]any{"idle": map[string]any{"on": map[string]any{
			"GO": map[string]any{"target": "idle", "actions": []any{
				map[string]any{"type": "@xstate.emit", "event": map[string]any{"type": "PING"}},
				map[string]any{"type": "@xstate.log", "expr": "went"},
			}},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var logs []string
	actor := xs6.CreateActor(machine)
	actor.GetSnapshot().Logger = func(s string) { logs = append(logs, s) }
	actor.Start()
	actor.Send(xs6.Event{"type": "GO"})
	effects := actor.GetSnapshot().DescribedEffects()
	if len(effects) != 1 || effects[0]["type"] != "PING" || effects[0]["kind"] != "emit" {
		t.Fatalf("effects = %v, want one emit of PING", effects)
	}
	if len(logs) != 1 || logs[0] != "went" {
		t.Fatalf("logs = %v", logs)
	}
}

// JS: (Go-only) persistence: a snapshot survives a JSON round trip and the actor
// continues from it
func TestPersist_RoundTripContinues(t *testing.T) {
	machine, err := xs6.MachineFromJSON(map[string]any{
		"id":      "p",
		"initial": "a",
		"context": map[string]any{"count": 0},
		"states": map[string]any{
			"a": map[string]any{"on": map[string]any{"NEXT": map[string]any{"target": "b"}}},
			"b": map[string]any{"on": map[string]any{
				"NEXT": map[string]any{"target": "a", "actions": []any{
					map[string]any{"type": "@xstate.assign", "context": map[string]any{"count": 1}},
				}},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	actor := xs6.CreateActor(machine).Start()
	actor.Send(xs6.Event{"type": "NEXT"})
	raw, err := json.Marshal(actor.Persist())
	if err != nil {
		t.Fatal(err)
	}
	var persisted xs6.Persisted
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatal(err)
	}
	restored, err := xs6.Restore(machine, persisted)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := restored.GetSnapshot().Value, actor.GetSnapshot().Value; got != want {
		t.Fatalf("restored value = %v, want %v", got, want)
	}
	restored.Start()
	restored.Send(xs6.Event{"type": "NEXT"})
	snap := restored.GetSnapshot()
	if snap.Value != "a" {
		t.Fatalf("after restore, value = %v, want a", snap.Value)
	}
	if count := snap.Context.(map[string]any)["count"]; count != 1.0 && count != 1 {
		t.Fatalf("count = %v, want 1", count)
	}
}

// JS: (Go-only) select: the readable notifies once per change, not per event
func TestSelect_NotifiesOncePerChange(t *testing.T) {
	machine := xs6.CreateMachine(xs6.Config{
		Initial: "off",
		States: []xs6.StateConfig{
			{Key: "off", On: xs6.Transitions{{Event: "GO", Target: "on"}}},
			{Key: "on", On: xs6.Transitions{{Event: "GO", Target: "on"}, {Event: "STAY", Target: "on"}}},
		},
	})
	actor := xs6.CreateActor(machine).Start()
	readable := actor.Select(func(s *xs6.Snapshot) string { return s.Value.(string) })
	var seen []string
	readable.Subscribe(func(v string) { seen = append(seen, v) })
	actor.Send(xs6.Event{"type": "GO"})
	actor.Send(xs6.Event{"type": "STAY"}) // same value, must not notify
	actor.Send(xs6.Event{"type": "UNKNOWN"})
	if len(seen) != 2 || seen[0] != "off" || seen[1] != "on" {
		t.Fatalf("seen = %v, want [off on]", seen)
	}
	if readable.Get() != "on" {
		t.Fatalf("Get = %v, want on", readable.Get())
	}
}

// JS: (Go-only) lifecycle: an actor is single use, as v6 section 30 requires
func TestActor_IsSingleUse(t *testing.T) {
	machine := xs6.CreateMachine(xs6.Config{Initial: "a", States: []xs6.StateConfig{{Key: "a"}}})
	actor := xs6.CreateActor(machine).Start()
	actor.Stop()
	defer func() {
		if recover() == nil {
			t.Fatal("Start after Stop must panic")
		}
	}()
	actor.Start()
}

// JS: (Go-only) always: a Go config settles eventless transitions at creation
func TestAlways_SettlesAtCreation(t *testing.T) {
	machine := xs6.CreateMachine(xs6.Config{
		Initial: "checking",
		States: []xs6.StateConfig{
			{Key: "checking", Always: xs6.Transitions{{Target: "ready"}}},
			{Key: "ready"},
		},
	})
	if got := xs6.CreateActor(machine).GetSnapshot().Value; got != "ready" {
		t.Fatalf("value = %v, want ready", got)
	}
}
