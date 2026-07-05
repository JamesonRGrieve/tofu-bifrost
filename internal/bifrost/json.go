// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Shared JSON helpers for building request bodies and reconciling read-back
// objects to a declared subset (manage-declared-only diff). Pure — unit-tested.
package bifrost

import (
	"encoding/json"
	"reflect"
	"sort"
)

// CompactJSON re-serializes raw JSON in compact, key-sorted form (Go's encoder
// sorts map keys), so equal objects render identically for stable state/diff.
func CompactJSON(raw []byte) (string, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", err
	}
	out, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// SubsetMatches reports whether every top-level key in cfg is present in prior
// with a structurally-equal value (cfg is a value-subset of prior). Invalid JSON
// on either side returns false so the caller falls back to a normal diff. This is
// the manage-declared-only rule: a declared subset that matches the live object
// is treated as equal, so unmanaged keys never churn.
func SubsetMatches(prior, cfg string) bool {
	var p, c map[string]json.RawMessage
	if json.Unmarshal([]byte(prior), &p) != nil {
		return false
	}
	if json.Unmarshal([]byte(cfg), &c) != nil {
		return false
	}
	for k, cv := range c {
		pv, ok := p[k]
		if !ok || !jsonEqual(cv, pv) {
			return false
		}
	}
	return true
}

// ProjectKeys returns a JSON object containing only the given keys from objJSON
// (those that are present). This is how a read stores back just the managed keys
// of a larger device object, so a declared subset imports to 0-diff. Keys absent
// from the object are omitted.
func ProjectKeys(objJSON string, keys []string) (string, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(objJSON), &obj); err != nil {
		return "", err
	}
	out := map[string]json.RawMessage{}
	for _, k := range keys {
		if v, ok := obj[k]; ok {
			out[k] = v
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// jsonEqual compares two raw JSON values structurally (order-insensitive).
func jsonEqual(a, b json.RawMessage) bool {
	var av, bv any
	if json.Unmarshal(a, &av) != nil || json.Unmarshal(b, &bv) != nil {
		return false
	}
	return reflect.DeepEqual(av, bv)
}

// marshalObject marshals a string-keyed object with its keys in sorted order
// (deterministic bodies for stable applies/tests). Nil values are dropped.
func marshalObject(fields map[string]any) ([]byte, error) {
	keys := make([]string, 0, len(fields))
	for k, v := range fields {
		if v == nil {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ordered := make(map[string]json.RawMessage, len(keys))
	for _, k := range keys {
		raw, err := json.Marshal(fields[k])
		if err != nil {
			return nil, err
		}
		ordered[k] = raw
	}
	return json.Marshal(ordered)
}
