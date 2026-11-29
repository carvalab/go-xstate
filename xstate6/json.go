package xstate6

import (
	"fmt"
	"sort"
)

// Sources holds the host code a JSON machine refers to by name: guards in a
// `guard: { type: 'name' }` filter, and custom actions by `type`.
//
// A machine revived without a name it needs is an error, not a silent drop:
// v6 resolves sources at load, and a machine that quietly loses a guard would
// take transitions it must not take.
type Sources struct {
	Guards  map[string]Guard
	Actions map[string][]Action
}

// MachineFromJSON builds a machine from the authoring JSON that XState 6 emits
// and accepts: `on` entries are objects or arrays of objects, `target` is a
// string or an array, `always` is eventless, history states carry `history` and
// `target`, and built-in actions carry an `@xstate.` prefix.
func MachineFromJSON(config map[string]any) (*Machine, error) {
	return machineFromJSON(config, Sources{})
}

// MachineFromJSONWith builds a machine and resolves the named sources it uses.
func MachineFromJSONWith(config map[string]any, sources Sources) (*Machine, error) {
	return machineFromJSON(config, sources)
}

type parser struct {
	sources Sources
}

func machineFromJSON(config map[string]any, sources Sources) (*Machine, error) {
	p := parser{sources: sources}
	c, err := p.parseConfig(config, "")
	if err != nil {
		return nil, err
	}
	return CreateMachine(c), nil
}

func (p parser) parseConfig(m map[string]any, path string) (Config, error) {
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
	if c.Type != "" && c.Type != "parallel" && c.Type != "final" && c.Type != "history" {
		return c, fmt.Errorf("xstate6: %s: state type %q is not supported yet", at(path), c.Type)
	}
	c.Context = m["context"]
	if c.Context == nil {
		// v6 reports context {} for a machine with no context; keep that shape.
		c.Context = map[string]any{}
	}
	c.Output = m["output"]

	if c.Type == "history" {
		c.History, _ = m["history"].(string)
		c.Target, _ = m["target"].(string)
	}

	on, err := p.parseOn(m["on"], path)
	if err != nil {
		return c, err
	}
	c.On = on

	always, err := p.parseAlways(m["always"], path)
	if err != nil {
		return c, err
	}
	c.Always = always

	states, err := p.parseStates(m["states"], path)
	if err != nil {
		return c, err
	}
	c.States = states
	return c, nil
}

func (p parser) parseStates(raw any, path string) ([]StateConfig, error) {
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
		child, err := p.parseConfig(node, join(path, key))
		if err != nil {
			return nil, err
		}
		out = append(out, StateConfig{
			Key:     key,
			ID:      child.ID,
			Type:    child.Type,
			Initial: child.Initial,
			States:  child.States,
			On:      child.On,
			Always:  child.Always,
			History: child.History,
			Target:  child.Target,
			Output:  child.Output,
		})
	}
	return out, nil
}

// parseAlways reads the eventless transition list of a state.
func (p parser) parseAlways(raw any, path string) (Transitions, error) {
	if raw == nil {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		items = []any{raw}
	}
	var out Transitions
	for i, item := range items {
		t, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("xstate6: %s/always/%d must be an object", at(path), i)
		}
		tr, err := p.parseTransition("", t, join(path, "always"))
		if err != nil {
			return nil, err
		}
		out = append(out, tr)
	}
	return out, nil
}

func (p parser) parseOn(raw any, path string) (Transitions, error) {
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
			tr, err := p.parseTransition(event, t, join(path, "on."+event))
			if err != nil {
				return nil, err
			}
			out = append(out, tr)
		}
	}
	return out, nil
}

func (p parser) parseTransition(event string, m map[string]any, path string) (Transition, error) {
	t := Transition{Event: event}
	switch target := m["target"].(type) {
	case nil:
	case string:
		t.Target = target
	case []any:
		for _, item := range target {
			s, ok := item.(string)
			if !ok {
				return t, fmt.Errorf("xstate6: %s: target must be a string", at(path))
			}
			t.Targets = append(t.Targets, s)
		}
	default:
		return t, fmt.Errorf("xstate6: %s: target must be a string or an array", at(path))
	}
	if matches, ok := m["matches"].(map[string]any); ok {
		t.Matches = matches
	}
	guard, err := p.parseGuard(m["guard"], path)
	if err != nil {
		return t, err
	}
	t.Guard = guard
	actions, err := p.parseActions(m["actions"], path)
	if err != nil {
		return t, err
	}
	t.Actions = actions
	return t, nil
}

// parseGuard resolves a guard reference against the sources.
func (p parser) parseGuard(raw any, path string) (Guard, error) {
	switch g := raw.(type) {
	case nil:
		return nil, nil
	case string:
		fn := p.sources.Guards[g]
		if fn == nil {
			return nil, fmt.Errorf("xstate6: %s: guard %q is not in Sources.Guards", at(path), g)
		}
		return fn, nil
	case map[string]any:
		name, _ := g["type"].(string)
		fn := p.sources.Guards[name]
		if fn == nil {
			return nil, fmt.Errorf("xstate6: %s: guard %q is not in Sources.Guards", at(path), name)
		}
		params, _ := g["params"].(map[string]any)
		return func(s *Snapshot, event Event) bool {
			return fn(s, withParams(event, params))
		}, nil
	}
	return nil, fmt.Errorf("xstate6: %s: guard must be a string or an object", at(path))
}

// withParams adds a guard's params to the event a guard sees, so a named guard
// can read them as event["params"] the way the JSON reference carries them.
func withParams(event Event, params map[string]any) Event {
	if len(params) == 0 {
		return event
	}
	out := make(Event, len(event)+1)
	for k, v := range event {
		out[k] = v
	}
	out["params"] = params
	return out
}

func (p parser) parseActions(raw any, path string) ([]Action, error) {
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
		switch a := item.(type) {
		case string:
			fn, ok := p.sources.Actions[a]
			if !ok {
				return nil, fmt.Errorf("xstate6: %s: action %q is not in Sources.Actions", where, a)
			}
			out = append(out, fn...)
			continue
		case map[string]any:
			typ, _ := a["type"].(string)
			switch typ {
			case "@xstate.assign":
				patch, ok := a["context"].(map[string]any)
				if !ok {
					return nil, fmt.Errorf("xstate6: %s: @xstate.assign needs a context object", where)
				}
				out = append(out, Patch(patch))
			case "@xstate.raise":
				event, ok := a["event"].(map[string]any)
				if !ok {
					return nil, fmt.Errorf("xstate6: %s: @xstate.raise needs an event object", where)
				}
				out = append(out, Raise(Event(event)))
			case "@xstate.emit":
				event, ok := a["event"].(map[string]any)
				if !ok {
					return nil, fmt.Errorf("xstate6: %s: @xstate.emit needs an event object", where)
				}
				out = append(out, Emit(Event(event)))
			case "@xstate.log":
				// The value is an expression in v6; only a literal string is data.
				message, _ := a["expr"].(string)
				if message == "" {
					message, _ = a["value"].(string)
				}
				out = append(out, Log(func(*Snapshot, Event) string { return message }))
			default:
				fn, ok := p.sources.Actions[typ]
				if !ok {
					return nil, fmt.Errorf("xstate6: %s: action %q is not supported yet", where, typ)
				}
				out = append(out, fn...)
			}
		default:
			return nil, fmt.Errorf("xstate6: %s: action must be a string or an object", where)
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
