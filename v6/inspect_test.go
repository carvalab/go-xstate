package xstate_test

import (
	"path/filepath"
	"testing"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// JS: (Go-only) live inspection reports the actor once, then one event per send,
// in order, with the source and target of the transition that ran
func TestObserve_ReportsActorThenTransitions(t *testing.T) {
	machine := loadMachine(t, filepath.Join("..", "xstate", "testdata", "v6", "toggle.machine.json"))
	actor := xs6.CreateActor(machine)

	var seen []xs6.Inspection
	unsubscribe := actor.Observe(xs6.SinkFunc(func(event xs6.Inspection) { seen = append(seen, event) }))
	defer unsubscribe()
	actor.Start()
	defer actor.Stop()

	actor.Send(xs6.Event{"type": "TOGGLE"})
	actor.Send(xs6.Event{"type": "UNKNOWN"}) // no transition handles it

	if len(seen) != 3 {
		t.Fatalf("events = %d, want 3: one actor and two sends", len(seen))
	}
	if seen[0].Type != "@xstate.actor" || seen[0].ID != "toggle" {
		t.Fatalf("first event = %+v, want the actor announcement", seen[0])
	}
	if seen[1].Type != "@xstate.transition" || seen[1].EventType != "TOGGLE" {
		t.Fatalf("second event = %+v, want the TOGGLE transition", seen[1])
	}
	if seen[1].Source != "toggle.inactive" || len(seen[1].Targets) != 1 || seen[1].Targets[0] != "toggle.active" {
		t.Fatalf("transition source/targets = %q/%v, want toggle.inactive -> toggle.active", seen[1].Source, seen[1].Targets)
	}
	if seen[1].Snapshot.Value != "active" {
		t.Fatalf("snapshot value = %v, want active", seen[1].Snapshot.Value)
	}
	if seen[2].EventType != "UNKNOWN" || len(seen[2].Targets) != 0 {
		t.Fatalf("unhandled event = %+v, want it reported with no targets", seen[2])
	}
}

// JS: (Go-only) a sink that panics does not stop the actor, and unsubscribing works
func TestObserve_SinkPanicIsIsolated(t *testing.T) {
	machine := loadMachine(t, filepath.Join("..", "xstate", "testdata", "v6", "toggle.machine.json"))
	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()

	unsubscribe := actor.Observe(xs6.SinkFunc(func(xs6.Inspection) { panic("boom") }))
	unsubscribe()

	actor.Send(xs6.Event{"type": "TOGGLE"})
	if got := actor.GetSnapshot().Value; got != "active" {
		t.Fatalf("value = %v, want active: a panicking sink must not break the actor", got)
	}
}
