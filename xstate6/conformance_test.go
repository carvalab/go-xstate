package xstate6_test

import (
	"strings"
	"testing"

	xs6 "github.com/nguyenvanduocit/go-xstate/xstate6"
)

// A SUT that models the toggle machine correctly.
type toggleSUT struct{ on bool }

func (s *toggleSUT) Send(e xs6.Event) {
	if e.EventType() == "TOGGLE" {
		s.on = !s.on
	}
}

func (s *toggleSUT) Value() any {
	if s.on {
		return "active"
	}
	return "inactive"
}

// A SUT that ignores the first event, so it disagrees from the first TOGGLE.
type brokenSUT struct {
	on   bool
	seen int
}

func (s *brokenSUT) Send(e xs6.Event) {
	if e.EventType() != "TOGGLE" {
		return
	}
	s.seen++
	if s.seen > 1 {
		s.on = !s.on
	}
}

func (b *brokenSUT) Value() any {
	if b.on {
		return "active"
	}
	return "inactive"
}

func toggleMachine(t *testing.T) *xs6.Machine {
	t.Helper()
	machine, err := xs6.MachineFromJSON(map[string]any{
		"id":      "toggle",
		"initial": "inactive",
		"states": map[string]any{
			"inactive": map[string]any{"on": map[string]any{"TOGGLE": map[string]any{"target": "active"}}},
			"active":   map[string]any{"on": map[string]any{"TOGGLE": map[string]any{"target": "inactive"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return machine
}

// JS: (Go-only) testPaths: exploration reaches every state value, oldest first
func TestExplore_ReachesEveryValue(t *testing.T) {
	machine := toggleMachine(t)
	cov := machine.Explore(xs6.ExploreOptions{Events: []string{"TOGGLE"}, MaxDepth: 3})
	values := cov.Values()
	if len(values) != 2 {
		t.Fatalf("values = %v, want two", values)
	}
	if values[0] != "inactive" || values[1] != "active" {
		t.Fatalf("values = %v, want [inactive active]", values)
	}
	if len(cov.Paths[1].Events) != 1 {
		t.Fatalf("shortest path to active = %v, want one event", cov.Paths[1].Events)
	}
}

// JS: (Go-only) testPaths: the model and a correct SUT agree on every path
func TestCheckPaths_AgreesWithCorrectSUT(t *testing.T) {
	machine := toggleMachine(t)
	cov := machine.Explore(xs6.ExploreOptions{Events: []string{"TOGGLE"}, MaxDepth: 4})
	err := xs6.CheckPaths(machine, cov, func() xs6.SUT { return &toggleSUT{} })
	if err != nil {
		t.Fatalf("correct SUT must agree: %v", err)
	}
}

// JS: (Go-only) testPaths: a disagreement names the sequence that found it
func TestCheckPaths_ReportsDisagreement(t *testing.T) {
	machine := toggleMachine(t)
	cov := machine.Explore(xs6.ExploreOptions{Events: []string{"TOGGLE"}, MaxDepth: 2})
	err := xs6.CheckPaths(machine, cov, func() xs6.SUT { return &brokenSUT{} })
	if err == nil {
		t.Fatal("a broken SUT must be reported")
	}
	if !strings.Contains(err.Error(), "TOGGLE") {
		t.Fatalf("error must name the sequence: %v", err)
	}
}

// JS: (Go-only) propertyTest: a random failure shrinks to a minimal sequence
func TestProperty_ShrinksToMinimalSequence(t *testing.T) {
	machine, err := xs6.MachineFromJSON(map[string]any{
		"id":      "p",
		"initial": "idle",
		"context": map[string]any{"count": 0},
		"states": map[string]any{
			"idle": map[string]any{"on": map[string]any{
				"INC": map[string]any{"target": "busy", "actions": []any{
					map[string]any{"type": "@xstate.assign", "context": map[string]any{"count": 1}},
				}},
				"RESET": map[string]any{"target": "idle"},
			}},
			"busy": map[string]any{"on": map[string]any{
				"NEXT": map[string]any{"target": "done"},
			}},
			"done": map[string]any{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	result := machine.Property(xs6.PropertyOptions{
		Events: []string{"INC", "RESET", "NEXT"},
		Steps:  8,
		Runs:   50,
		Seed:   7,
		Invariant: func(s *xs6.Snapshot) error {
			// The invariant: the machine never reaches "done" from a reset state.
			if s.Matches("done") && s.Context.(map[string]any)["count"] == nil {
				return nil
			}
			if s.Matches("done") {
				return errReachedDone
			}
			return nil
		},
	})
	if result.Passed {
		t.Fatal("the invariant must fail: done needs INC then NEXT")
	}
	if len(result.Events) != 2 {
		t.Fatalf("shrunk to %v, want two events", xs6.DescribeEvents(result.Events))
	}
	// The shrunk sequence must still be a real path to the failure.
	if got := xs6.DescribeEvents(result.Events); got != "INC NEXT" {
		t.Fatalf("shrunk to %q, want \"INC NEXT\"", got)
	}
}

type doneError struct{}

func (doneError) Error() string { return "reached done" }

var errReachedDone = doneError{}
