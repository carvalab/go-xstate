package xstate_test

import (
	"testing"

	xs6 "github.com/nguyenvanduocit/go-xstate/v6"
)

// JS: (Go-only) a machine without an id has an empty root id, and child ids are the
// path with no leading dot. v6 removed the "(machine)" placeholder.
func TestIDs_NoPlaceholderWithoutAMachineID(t *testing.T) {
	machine, err := xs6.MachineFromJSON(map[string]any{
		"initial": "a",
		"states": map[string]any{
			"a": map[string]any{"on": map[string]any{"GO": map[string]any{"target": "b"}}},
			"b": map[string]any{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := machine.ID(); got != "" {
		t.Fatalf("machine id = %q, want empty", got)
	}
	graph := machine.Inspect()
	if graph.ID != "" {
		t.Fatalf("root graph id = %q, want empty", graph.ID)
	}
	if graph.Children[0].ID != "a" || graph.Children[1].ID != "b" {
		t.Fatalf("child ids = %q, %q; want a, b", graph.Children[0].ID, graph.Children[1].ID)
	}
}

// JS: (Go-only) a machine id prefixes every implicit state id
func TestIDs_MachineIDPrefixesThePath(t *testing.T) {
	machine, err := xs6.MachineFromJSON(map[string]any{
		"id":      "shop",
		"initial": "cart",
		"states": map[string]any{
			"cart": map[string]any{"states": map[string]any{"empty": map[string]any{}}, "initial": "empty"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	graph := machine.Inspect()
	if graph.ID != "shop" || graph.Children[0].ID != "shop.cart" || graph.Children[0].Children[0].ID != "shop.cart.empty" {
		t.Fatalf("ids = %q / %q / %q, want shop / shop.cart / shop.cart.empty",
			graph.ID, graph.Children[0].ID, graph.Children[0].Children[0].ID)
	}
}

// JS: (Go-only) two states with the same explicit id are refused at creation, as v6
// does, instead of one silently winning
func TestIDs_DuplicateIDIsRefused(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("a duplicate state id must be refused")
		}
	}()
	xs6.CreateMachine(xs6.Config{
		ID:      "m",
		Initial: "a",
		States: []xs6.StateConfig{
			{Key: "a", ID: "same", On: xs6.Transitions{{Event: "GO", Target: "b"}}},
			{Key: "b", ID: "same"},
		},
	})
}

// JS: (Go-only) an invoke without an id derives <stateId>:<index>, the v6 rule
func TestIDs_InvokeIDIsDerived(t *testing.T) {
	child := xs6.CreateMachine(xs6.Config{ID: "job", Initial: "x", States: []xs6.StateConfig{{Key: "x"}}})
	machine := xs6.CreateMachine(xs6.Config{
		ID:      "m",
		Initial: "working",
		Sources: xs6.Sources{Machines: map[string]*xs6.Machine{"job": child}},
		States: []xs6.StateConfig{
			{Key: "working", Invoke: []xs6.InvokeConfig{{Src: "job"}}},
		},
	})
	snapshot := xs6.CreateActor(machine).Start().GetSnapshot()
	if _, ok := snapshot.Children["m.working:0"]; !ok {
		t.Fatalf("children = %v, want an implicit id m.working:0", snapshot.Children)
	}
}

// JS: (Go-only) `#` cannot name a root that has no id
func TestIDs_HashNeedsAnID(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("a # target on a machine without an id must be refused")
		}
	}()
	machine, err := xs6.MachineFromJSON(map[string]any{
		"initial": "a",
		"states": map[string]any{
			"a": map[string]any{"on": map[string]any{"GO": map[string]any{"target": "#"}}},
		},
	})
	if err == nil {
		xs6.CreateActor(machine).Send(xs6.Event{"type": "GO"})
	}
}
