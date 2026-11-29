package xstate6

import (
	"fmt"
	"sort"
)

// MachineFromJSON builds a machine from the authoring JSON that XState 6 emits and
// accepts: `on` entries are objects or arrays of objects, `target` is a string or
// an array, and built-in actions carry an `@xstate.` prefix.
//
// Only the serialized actions this port implements are accepted. An unknown action
// is an error, never a silent drop: v6 revives a machine before it runs it, and a
// machine that quietly loses an action is worse than one that refuses to load.
func MachineFromJSON(config map[string]any) (*Machine, error) {
	return machineFromJSON(config, "")
}

func machineFromJSON(config map[string]any, path string) (*Machine, error) {
	c, err := parseConfig(config, path)
	if err != nil {
		return nil, err
	}
	return CreateMachine(c), nil
}

func parseConfig(m map[string]any, path string) (Config, error) {
	c := Config{}
	c.ID, _ = m["id"].(string)
	switch initial := m["initial"].(type) {
	case string:
		c.Initial = initial
	case map[string]any:
		// v6 also accepts { target: 'a' } with actions on the initial transition.
		target, ok := initial["target"].(string)
		if !ok {
			return c, fmt.Errorf("xstate6: %s: initial.target must be a string", at(path))
		}
		c.Initial = target
	}
	c.Type, _ = m["type"].(string)
	if c.Type != "" && c.Type != "parallel" && c.Type != "final" {
		return c, fmt.Errorf("xstate6: %s: state type %q is not supported yet", at(path), c.Type)
	}
	c.Context = m["context"]
	c.Output = m["output"]

	on, err := parseOn(m["on"], path)
	if err != nil {
		return c, err
	}
	c.On = on

	states, err := parseStates(m["states"], path)
	if err != nil {
		return c, err
	}
	c.States = states
	return c, nil
}

func parseStates(raw any, path string) ([]StateConfig, error) {
	if raw == nil {
		return nil, nil
	}
	states, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("xstate6: %s: states must be an object", at(path))
	}
	keys := make([]string, 0, len(states))
	for k := range states {
		keys = append(keys, k)
	}
	sort.Strings(keys) // Go maps have no order; sorted keys keep runs identical
	out := make([]StateConfig, 0, len(keys))
	for _, key := range keys {
		node, ok := states[key].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("xstate6: %s: state %q must be an object", at(path), key)
		}
		child, err := parseConfig(node, join(path, key))
		if err != nil {
			return nil, err
		}
		sc := StateConfig{
			Key:     key,
			ID:      child.ID,
			Type:    child.Type,
			Initial: child.Initial,
			States:  child.States,
			On:      child.On,
			Output:  child.Output,
		}
		out = append(out, sc)
	}
	return out, nil
}

func parseOn(raw any, path string) (Transitions, error) {
	if raw == nil {
		return nil, nil
	}
	on, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("xstate6: %s: on must be an object", at(path))
	}
	events := make([]string, 0, len(on))
	for k := range on {
		events = append(events, k)
	}
	sort.Strings(events)
	var out Transitions
	for _, event := range events {
		items, ok := on[event].([]any)
		if !ok {
			items = []any{on[event]} // a single transition object
		}
		for _, item := range items {
			t, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("xstate6: %s: transition on %q must be an object", at(path), event)
			}
			tr, err := parseTransition(event, t, join(path, "on."+event))
			if err != nil {
				return nil, err
			}
			out = append(out, tr)
		}
	}
	return out, nil
}

func parseTransition(event string, m map[string]any, path string) (Transition, error) {
	t := Transition{Event: event}
	switch target := m["target"].(type) {
	case nil:
	case string:
		t.Target = target
	case []any:
		switch len(target) {
		case 0:
		case 1:
			s, ok := target[0].(string)
			if !ok {
				return t, fmt.Errorf("xstate6: %s: target must be a string", at(path))
			}
			t.Target = s
		default:
			return t, fmt.Errorf("xstate6: %s: multiple targets are not supported yet", at(path))
		}
	default:
		return t, fmt.Errorf("xstate6: %s: target must be a string or an array", at(path))
	}
	actions, err := parseActions(m["actions"], path)
	if err != nil {
		return t, err
	}
	t.Actions = actions
	return t, nil
}

func parseActions(raw any, path string) ([]Action, error) {
	if raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("xstate6: %s: actions must be an array", at(path))
	}
	var out []Action
	for i, item := range items {
		where := fmt.Sprintf("%s/actions/%d", at(path), i)
		a, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("xstate6: %s: action must be an object", where)
		}
		typ, _ := a["type"].(string)
		switch typ {
		case "@xstate.assign":
			patch, ok := a["context"].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("xstate6: %s: @xstate.assign needs a context object", where)
			}
			out = append(out, Patch(patch))
		default:
			return nil, fmt.Errorf("xstate6: %s: action %q is not supported yet", where, typ)
		}
	}
	return out, nil
}

func at(path string) string {
	if path == "" {
		return "(root)"
	}
	return path
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}
