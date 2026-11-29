package client

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// decodeArrayOrObjectKey reads a JSON list that Coolify has returned in
// either shape. v4.7 wraps the list in an object. v4.8.0-rc.1 returns the
// list itself. A missing or null wrapper key is an empty list.
func decodeArrayOrObjectKey[T any](raw []byte, key string) ([]T, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []T{}, nil
	}
	if trimmed[0] == '[' {
		var out []T
		if err := json.Unmarshal(trimmed, &out); err != nil {
			return nil, err
		}
		if out == nil {
			return []T{}, nil
		}
		return out, nil
	}
	var wrap map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &wrap); err != nil {
		return nil, fmt.Errorf("decoding %s: %w", key, err)
	}
	payload, ok := wrap[key]
	if !ok || bytes.Equal(bytes.TrimSpace(payload), []byte("null")) {
		return []T{}, nil
	}
	var out []T
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, fmt.Errorf("decoding %s: %w", key, err)
	}
	if out == nil {
		return []T{}, nil
	}
	return out, nil
}
