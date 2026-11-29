package xstate6_test

import (
	"reflect"
	"testing"

	xs6 "github.com/nguyenvanduocit/go-xstate/xstate6"
)

// Translated from packages/core/test/initial.test.ts at the v6 pin. One Go test
// per JS test, same assertions, same input shape.

// JS: Initial states > should support object syntax for initial
// JS test: https://github.com/statelyai/xstate/blob/fd16fbccdfed9d8a6ff944522e1ba0eb28e21638/packages/core/test/initial.test.ts#L4
func TestInitial_ShouldSupportObjectSyntaxForInitial(t *testing.T) {
	machine, err := xs6.MachineFromJSON(map[string]any{
		"initial": map[string]any{"target": "a"},
		"states": map[string]any{
			"a": map[string]any{},
			"b": map[string]any{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, xs6.CreateActor(machine).GetSnapshot().Value, "a")
}

// JS: Initial states > should support nested object syntax for initial
// JS test: https://github.com/statelyai/xstate/blob/fd16fbccdfed9d8a6ff944522e1ba0eb28e21638/packages/core/test/initial.test.ts#L15
func TestInitial_ShouldSupportNestedObjectSyntaxForInitial(t *testing.T) {
	machine, err := xs6.MachineFromJSON(map[string]any{
		"initial": map[string]any{"target": "a"},
		"states": map[string]any{
			"a": map[string]any{
				"initial": map[string]any{"target": "a1"},
				"states": map[string]any{
					"a1": map[string]any{},
					"a2": map[string]any{},
				},
			},
			"b": map[string]any{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertValue(t, xs6.CreateActor(machine).GetSnapshot().Value, map[string]any{"a": "a1"})
}

// JS: Initial states > should return the correct initial state
// JS test: https://github.com/statelyai/xstate/blob/fd16fbccdfed9d8a6ff944522e1ba0eb28e21638/packages/core/test/initial.test.ts#L32
func TestInitial_ShouldReturnTheCorrectInitialState(t *testing.T) {
	machine := xs6.CreateMachine(xs6.Config{
		Initial: "a",
		States: []xs6.StateConfig{
			{
				Key:     "a",
				Initial: "b",
				States: []xs6.StateConfig{
					{
						Key:     "b",
						Initial: "c",
						States:  []xs6.StateConfig{{Key: "c"}},
					},
				},
			},
			{Key: "leaf"},
		},
	})
	assertValue(t, xs6.CreateActor(machine).GetSnapshot().Value, map[string]any{
		"a": map[string]any{"b": "c"},
	})
}

// JS: Initial states > should return the correct initial state (parallel)
// JS test: https://github.com/statelyai/xstate/blob/fd16fbccdfed9d8a6ff944522e1ba0eb28e21638/packages/core/test/initial.test.ts#L55
func TestInitial_ShouldReturnTheCorrectInitialStateParallel(t *testing.T) {
	deep := func() xs6.StateConfig {
		return xs6.StateConfig{
			Key:     "a",
			Initial: "b",
			States: []xs6.StateConfig{{
				Key:     "b",
				Initial: "c",
				States:  []xs6.StateConfig{{Key: "c"}},
			}},
		}
	}
	region := func(key string) xs6.StateConfig {
		return xs6.StateConfig{
			Key:     key,
			Initial: "a",
			States:  []xs6.StateConfig{deep(), {Key: "leaf"}},
		}
	}
	machine := xs6.CreateMachine(xs6.Config{
		Type: "parallel",
		States: []xs6.StateConfig{
			region("foo"),
			region("bar"),
		},
	})
	assertValue(t, xs6.CreateActor(machine).GetSnapshot().Value, map[string]any{
		"foo": map[string]any{"a": map[string]any{"b": "c"}},
		"bar": map[string]any{"a": map[string]any{"b": "c"}},
	})
}

// JS: Initial states > should return the correct initial state (deep parallel)
// JS test: https://github.com/statelyai/xstate/blob/fd16fbccdfed9d8a6ff944522e1ba0eb28e21638/packages/core/test/initial.test.ts#L101
func TestInitial_ShouldReturnTheCorrectInitialStateDeepParallel(t *testing.T) {
	parallel := func(key string) xs6.StateConfig {
		region := func(k string) xs6.StateConfig {
			return xs6.StateConfig{
				Key:     k,
				Initial: "a",
				States: []xs6.StateConfig{
					{
						Key:     "a",
						Initial: "b",
						States: []xs6.StateConfig{{
							Key:     "b",
							Initial: "c",
							States:  []xs6.StateConfig{{Key: "c"}},
						}},
					},
					{Key: "leaf"},
				},
			}
		}
		return xs6.StateConfig{
			Key:    key,
			Type:   "parallel",
			States: []xs6.StateConfig{region("foo"), region("bar")},
		}
	}
	machine := xs6.CreateMachine(xs6.Config{
		Initial: "one",
		States:  []xs6.StateConfig{parallel("one"), parallel("two")},
	})
	assertValue(t, xs6.CreateActor(machine).GetSnapshot().Value, map[string]any{
		"one": map[string]any{
			"foo": map[string]any{"a": map[string]any{"b": "c"}},
			"bar": map[string]any{"a": map[string]any{"b": "c"}},
		},
	})
}

func assertValue(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("value = %#v, want %#v", got, want)
	}
}
