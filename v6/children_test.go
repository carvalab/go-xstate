package xstate_test

import (
	"context"
	"testing"
	"time"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// childMachine finishes on its own, so the parent can react without sending it
// anything: the eventless transition runs the moment the child is created.
func childMachine() *xs6.Machine {
	return xs6.CreateMachine(xs6.Config{
		ID:      "job",
		Initial: "running",
		States: []xs6.StateConfig{
			{Key: "running", Always: xs6.Transitions{{Target: "done"}}},
			{Key: "done", Type: "final", Output: "42"},
		},
	})
}

func parentMachine(t *testing.T, onDone xs6.Transitions, child *xs6.Machine) (*xs6.Machine, *xs6.Machine) {
	t.Helper()
	parent := xs6.CreateMachine(xs6.Config{
		ID:      "parent",
		Initial: "working",
		States: []xs6.StateConfig{
			{
				Key:    "working",
				Invoke: []xs6.InvokeConfig{{ID: "job", Src: "job", OnDone: onDone}},
				On:     xs6.Transitions{{Event: "STOP", Target: "idle"}},
			},
			{Key: "idle"},
			{Key: "finished"},
		},
	})
	parent.SpawnSource("job", child)
	return parent, child
}

// JS: (Go-only) a child actor runs, and its final output reaches the parent
func TestChild_OutputReachesTheParent(t *testing.T) {
	parent, _ := parentMachine(t, xs6.Transitions{{Target: "finished"}}, childMachine())
	actor := xs6.CreateActor(parent).Start()
	defer actor.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	snapshot, err := actor.WaitFor(ctx, func(s *xs6.Snapshot) bool { return s.Matches("finished") })
	if err != nil {
		t.Fatalf("the parent never finished: %v", err)
	}
	if snapshot.Value != "finished" {
		t.Fatalf("value = %v, want finished", snapshot.Value)
	}
}

// JS: (Go-only) a child is reachable by id, and stopping its state stops it
func TestChild_SendToAndStop(t *testing.T) {
	waiting := xs6.CreateMachine(xs6.Config{
		ID:      "job",
		Initial: "running",
		States: []xs6.StateConfig{
			{Key: "running", On: xs6.Transitions{{Event: "FINISH", Target: "done"}}},
			{Key: "done", Type: "final", Output: "42"},
		},
	})
	parent, _ := parentMachine(t, xs6.Transitions{{Target: "finished"}}, waiting)
	actor := xs6.CreateActor(parent).Start()
	defer actor.Stop()

	children := actor.Children()
	if len(children) != 1 || children["job"] == nil {
		t.Fatalf("children = %v, want one child named job", children)
	}
	if got := children["job"].GetSnapshot().Value; got != "running" {
		t.Fatalf("child value = %v, want running", got)
	}
	if !actor.SendTo("job", xs6.Event{"type": "FINISH"}) {
		t.Fatal("SendTo did not reach the child")
	}
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := actor.GetSnapshot().Value; got != "finished" {
		t.Fatalf("parent value = %v after the child finished, want finished", got)
	}
}

// JS: (Go-only) leaving the invoking state stops its child, so a late result
// cannot move the machine
func TestChild_StoppedWhenTheStateIsLeft(t *testing.T) {
	slowChild := xs6.CreateMachine(xs6.Config{
		ID:      "slow",
		Initial: "running",
		States: []xs6.StateConfig{
			{Key: "running", On: xs6.Transitions{{Event: "FINISH", Target: "done"}}},
			{Key: "done", Type: "final", Output: "late"},
		},
	})
	parent := xs6.CreateMachine(xs6.Config{
		ID:      "parent",
		Initial: "working",
		States: []xs6.StateConfig{
			{
				Key:    "working",
				Invoke: []xs6.InvokeConfig{{ID: "slow", Src: "slow", OnDone: xs6.Transitions{{Target: "finished"}}}},
				On:     xs6.Transitions{{Event: "STOP", Target: "idle"}},
			},
			{Key: "idle"},
			{Key: "finished"},
		},
	})
	parent.SpawnSource("slow", slowChild)

	actor := xs6.CreateActor(parent).Start()
	defer actor.Stop()
	child := actor.Children()["slow"]
	if child == nil {
		t.Fatal("no child to stop")
	}
	actor.Send(xs6.Event{"type": "STOP"})
	child.Send(xs6.Event{"type": "FINISH"}) // the child is stopped; this must not reach the parent
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := actor.GetSnapshot().Value; got != "idle" {
		t.Fatalf("value = %v, want idle: a stopped child must not move its parent", got)
	}
}

// JS: (Go-only) persisting a parent with a running child is refused, not silently
// truncated: a restored child has no history of its own
func TestPersist_RefusesRunningChildren(t *testing.T) {
	waiting := xs6.CreateMachine(xs6.Config{
		ID:      "job",
		Initial: "running",
		States:  []xs6.StateConfig{{Key: "running"}},
	})
	parent, _ := parentMachine(t, xs6.Transitions{{Target: "finished"}}, waiting)
	actor := xs6.CreateActor(parent).Start()
	defer actor.Stop()
	if err := actor.Settle(context.Background()); err != nil {
		t.FailNow()
	}
	persisted := actor.Persist()
	if len(persisted.Children) != 1 {
		t.Fatalf("persisted children = %v, want one", persisted.Children)
	}
	if _, err := xs6.Restore(parent, persisted); err == nil {
		t.Fatal("restoring a snapshot with running children must be refused")
	}
}

// JS: (Go-only) snapshot.Children lists a running child and drops it when it
// finishes, which is v6's rule from section 30
func TestChild_AppearsInSnapshotChildren(t *testing.T) {
	waiting := xs6.CreateMachine(xs6.Config{
		ID:      "job",
		Initial: "running",
		States:  []xs6.StateConfig{{Key: "running", On: xs6.Transitions{{Event: "FINISH", Target: "done"}}}, {Key: "done", Type: "final"}},
	})
	parent, _ := parentMachine(t, xs6.Transitions{{Target: "finished"}}, waiting)
	actor := xs6.CreateActor(parent).Start()
	defer actor.Stop()

	if got := actor.GetSnapshot().Children["job"]; got == nil {
		t.Fatalf("snapshot children = %v, want the running child", actor.GetSnapshot().Children)
	}
	actor.SendTo("job", xs6.Event{"type": "FINISH"})
	if err := actor.Settle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := actor.GetSnapshot().Children["job"]; got != nil {
		t.Fatal("a finished child must leave snapshot.children")
	}
}

// JS: (Go-only) two children with one id are refused, as v6 errors the parent
func TestChild_DuplicateIDIsRefused(t *testing.T) {
	childA := xs6.CreateMachine(xs6.Config{ID: "a", Initial: "x", States: []xs6.StateConfig{{Key: "x"}}})
	childB := xs6.CreateMachine(xs6.Config{ID: "b", Initial: "x", States: []xs6.StateConfig{{Key: "x"}}})
	parent := xs6.CreateMachine(xs6.Config{
		ID:      "p",
		Initial: "working",
		Sources: xs6.Sources{Machines: map[string]*xs6.Machine{"a": childA, "b": childB}},
		States: []xs6.StateConfig{{
			Key: "working",
			Invoke: []xs6.InvokeConfig{
				{ID: "job", Src: "a"},
				{ID: "job", Src: "b"},
			},
		}},
	})
	defer func() {
		if recover() == nil {
			t.Fatal("two children with one id must be refused")
		}
	}()
	xs6.CreateActor(parent).Start()
}
