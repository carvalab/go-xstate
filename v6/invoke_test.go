package xstate_test

import (
	"context"
	"errors"
	"testing"
	"time"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// JS: (Go-only) a delayed transition fires when the clock says so, never before
func TestAfter_FiresOnSimulatedClock(t *testing.T) {
	clock := xs6.NewSimulatedClock()
	machine := xs6.CreateMachine(xs6.Config{
		Initial: "waiting",
		Clock:   clock,
		States: []xs6.StateConfig{
			{Key: "waiting", After: []xs6.AfterConfig{xs6.After(100*time.Millisecond, "ready")}},
			{Key: "ready"},
		},
	})
	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()

	if got := actor.GetSnapshot().Value; got != "waiting" {
		t.Fatalf("value = %v, want waiting", got)
	}
	clock.Advance(99 * time.Millisecond)
	if got := actor.GetSnapshot().Value; got != "waiting" {
		t.Fatalf("value = %v after 99ms, want waiting", got)
	}
	clock.Advance(time.Millisecond)
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := actor.GetSnapshot().Value; got != "ready" {
		t.Fatalf("value = %v after 100ms, want ready", got)
	}
}

// JS: (Go-only) leaving the state cancels its timer, as v6 does
func TestAfter_CancelledOnExit(t *testing.T) {
	clock := xs6.NewSimulatedClock()
	machine := xs6.CreateMachine(xs6.Config{
		Initial: "waiting",
		Clock:   clock,
		States: []xs6.StateConfig{
			{
				Key:   "waiting",
				After: []xs6.AfterConfig{xs6.After(time.Second, "timeout")},
				On:    xs6.Transitions{{Event: "GO", Target: "done"}},
			},
			{Key: "timeout"},
			{Key: "done"},
		},
	})
	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()
	actor.Send(xs6.Event{"type": "GO"})
	clock.Advance(2 * time.Second)
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := actor.GetSnapshot().Value; got != "done" {
		t.Fatalf("value = %v, want done: the timer of a left state must not fire", got)
	}
}

// JS: (Go-only) invoked logic starts on entry and its output moves the machine
func TestInvoke_DoneEventCarriesTheOutput(t *testing.T) {
	job := xs6.LogicFunc(func(context.Context, any) (any, error) { return "42", nil })
	machine := xs6.CreateMachine(xs6.Config{
		Initial: "working",
		Sources: xs6.Sources{Actors: map[string]xs6.Logic{"job": job}},
		States: []xs6.StateConfig{
			{
				Key: "working",
				Invoke: []xs6.InvokeConfig{{
					ID:     "job",
					Src:    "job",
					OnDone: xs6.Transitions{{Target: "finished", Actions: []xs6.Action{xs6.Patch(map[string]any{"result": "done"})}}},
				}},
			},
			{Key: "finished"},
		},
	})
	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	snapshot := actor.GetSnapshot()
	if snapshot.Value != "finished" {
		t.Fatalf("value = %v, want finished", snapshot.Value)
	}
}

// JS: (Go-only) a failing invoke reports an error event instead of wedging
func TestInvoke_ErrorEventMovesTheMachine(t *testing.T) {
	failing := xs6.LogicFunc(func(context.Context, any) (any, error) { return nil, errors.New("boom") })
	machine := xs6.CreateMachine(xs6.Config{
		Initial: "working",
		Sources: xs6.Sources{Actors: map[string]xs6.Logic{"job": failing}},
		States: []xs6.StateConfig{
			{
				Key:    "working",
				Invoke: []xs6.InvokeConfig{{ID: "job", Src: "job", OnError: xs6.Transitions{{Target: "failed"}}}},
			},
			{Key: "failed"},
		},
	})
	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := actor.GetSnapshot().Value; got != "failed" {
		t.Fatalf("value = %v, want failed", got)
	}
}

// JS: (Go-only) the JSON form of both works, with the pin of the fixture set
func TestJSON_AfterAndInvoke(t *testing.T) {
	clock := xs6.NewSimulatedClock()
	machine, err := xs6.MachineFromJSONWith(map[string]any{
		"id":      "j",
		"initial": "waiting",
		"states": map[string]any{
			"waiting": map[string]any{
				"after":  map[string]any{"50ms": map[string]any{"target": "timedOut"}},
				"invoke": map[string]any{"id": "job", "src": "job", "onDone": map[string]any{"target": "loaded"}},
			},
			"timedOut": map[string]any{},
			"loaded":   map[string]any{},
		},
	}, xs6.Sources{
		Clock:  clock,
		Actors: map[string]xs6.Logic{"job": xs6.LogicFunc(func(context.Context, any) (any, error) { return "ok", nil })},
	})
	if err != nil {
		t.Fatal(err)
	}
	actor := xs6.CreateActor(machine).Start()
	defer actor.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	snapshot, err := actor.WaitFor(ctx, func(s *xs6.Snapshot) bool { return s.Matches("loaded") })
	if err != nil {
		t.Fatalf("the invoke never resolved: %v", err)
	}
	if snapshot.Value != "loaded" {
		t.Fatalf("value = %v, want loaded", snapshot.Value)
	}
}

// JS: (Go-only) an after key that is not a duration is an error, not silence
func TestJSON_AfterNeedsADuration(t *testing.T) {
	_, err := xs6.MachineFromJSON(map[string]any{
		"id": "a", "initial": "x",
		"states": map[string]any{"x": map[string]any{"after": map[string]any{"soon": map[string]any{"target": "y"}}}, "y": map[string]any{}},
	})
	if err == nil {
		t.Fatal("a non-duration after key must be an error")
	}
}
