package fsm_test

import (
	"testing"

	xs "github.com/nguyenvanduocit/go-xstate/v6"
	"github.com/nguyenvanduocit/go-xstate/v6/fsm"
)

func toggle() *fsm.Machine {
	return fsm.CreateFSM(fsm.Config{
		Initial: "inactive",
		States: []fsm.StateConfig{
			{Key: "inactive", On: map[string][]fsm.Transition{"toggle": fsm.On("active")}},
			{Key: "active", On: map[string][]fsm.Transition{"toggle": fsm.On("inactive")}},
		},
	})
}

// JS test: https://github.com/statelyai/xstate/blob/fd16fbccdfed9d8a6ff944522e1ba0eb28e21638/packages/core/docs/fsm.md#L14
func TestFSM_TransitionTable(t *testing.T) {
	machine := toggle()
	state := machine.InitialState()
	if state.Value != "inactive" || state.Status != fsm.StatusActive {
		t.Fatalf("initial = %+v, want inactive active", state)
	}
	next, effects := machine.Transition(state, xs.Event{"type": "toggle"})
	if next.Value != "active" {
		t.Fatalf("value = %q, want active", next.Value)
	}
	if len(effects) != 0 {
		t.Fatalf("effects = %v, want none: an FSM has no effects", effects)
	}
}

// JS: (Go-only) a missing transition keeps the same snapshot
func TestFSM_MissingTransitionIsIdentity(t *testing.T) {
	machine := toggle()
	state := machine.InitialState()
	next, _ := machine.Transition(state, xs.Event{"type": "unknown"})
	if next != state {
		t.Fatal("a missing transition must return the same snapshot")
	}
}

// JS: (Go-only) always transitions settle at the initial state
func TestFSM_AlwaysSettlesAtInitial(t *testing.T) {
	machine := fsm.CreateFSM(fsm.Config{
		Initial: "checking",
		States: []fsm.StateConfig{
			{Key: "checking", Always: fsm.On("ready")},
			{Key: "ready"},
		},
	})
	if got := machine.InitialState().Value; got != "ready" {
		t.Fatalf("value = %q, want ready", got)
	}
}

// JS: (Go-only) a context patch applies shallowly, and an equal patch keeps the
// snapshot
func TestFSM_ContextPatch(t *testing.T) {
	machine := fsm.CreateFSM(fsm.Config{
		Initial: "idle",
		Context: map[string]any{"count": 0},
		States: []fsm.StateConfig{
			{Key: "idle", On: map[string][]fsm.Transition{
				"inc": fsm.Patch("idle", map[string]any{"count": 1}),
			}},
		},
	})
	state := machine.InitialState()
	next, _ := machine.Transition(state, xs.Event{"type": "inc"})
	if got := next.Context.(map[string]any)["count"]; got != 1 {
		t.Fatalf("count = %v, want 1", got)
	}
	again, _ := machine.Transition(next, xs.Event{"type": "inc"})
	if again != next {
		t.Fatal("a patch that changes nothing must keep the snapshot")
	}
}

// JS: (Go-only) a function transition can decline, and can patch
func TestFSM_FunctionTransition(t *testing.T) {
	machine := fsm.CreateFSM(fsm.Config{
		Initial: "idle",
		Context: map[string]any{"count": 0},
		States: []fsm.StateConfig{
			{Key: "idle", On: map[string][]fsm.Transition{
				"add": {{Func: func(args fsm.Args) (fsm.Result, bool) {
					by, _ := args.Event["by"].(int)
					if by <= 0 {
						return fsm.Result{}, false
					}
					count := args.Context.(map[string]any)["count"].(int)
					return fsm.Result{Target: "idle", Context: map[string]any{"count": count + by}}, true
				}}},
			}},
		},
	})
	state := machine.InitialState()
	declined, _ := machine.Transition(state, xs.Event{"type": "add", "by": 0})
	if declined != state {
		t.Fatal("a declined function transition must keep the snapshot")
	}
	next, _ := machine.Transition(state, xs.Event{"type": "add", "by": 2})
	if got := next.Context.(map[string]any)["count"]; got != 2 {
		t.Fatalf("count = %v, want 2", got)
	}
}
