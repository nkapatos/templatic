package runtime

import "encoding/json/v2"

// HookArgs encodes the arguments of generated named hooks for an HTML attribute.
func HookArgs(args any) (string, error) {
	data, err := json.Marshal(args, json.Deterministic(true))
	return string(data), err
}
