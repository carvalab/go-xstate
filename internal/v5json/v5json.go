// Package v5json rewrites v6 authoring JSON into the shape the v5 engine's
// json.go reads: array transitions, array targets, no serialized actions.
//
// It exists so one adapter serves both the v5 conformance test and the v6
// differential check. Delete it when json.go learns the v6 shape.
package v5json

// Shape rewrites the v6 authoring JSON into the shape json.go accepts.
// Only the transition wrapper changes: object to array, string target to array.
func Shape(config map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range config {
		out[k] = v
	}
	if states, ok := config["states"].(map[string]any); ok {
		converted := map[string]any{}
		for key, raw := range states {
			state, ok := raw.(map[string]any)
			if !ok {
				converted[key] = raw
				continue
			}
			converted[key] = Shape(state)
		}
		out["states"] = converted
	}
	if on, ok := config["on"].(map[string]any); ok {
		transitions := map[string]any{}
		for desc, raw := range on {
			transitions[desc] = transitionList(raw)
		}
		out["on"] = transitions
	}
	return out
}

func transitionList(raw any) []any {
	items, ok := raw.([]any)
	if !ok {
		items = []any{raw}
	}
	out := make([]any, 0, len(items))
	for _, item := range items {
		t, _ := item.(map[string]any)
		converted := map[string]any{}
		for k, v := range t {
			converted[k] = v
		}
		if target, ok := t["target"].(string); ok {
			converted["target"] = []any{target}
		}
		out = append(out, converted)
	}
	return out
}
