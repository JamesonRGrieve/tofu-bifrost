// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Virtual-key request-body builders for bifrost_virtual_key — a client-facing
// key that scopes which models a caller may reach and at what rate. The key
// VALUE is opaque and ephemeral (returned once on create, injected/consumed out
// of band), NEVER persisted to state. Pure — unit-tested.
package bifrost

import "strings"

// VirtualKeySpec is the declared shape of a client-facing virtual key.
type VirtualKeySpec struct {
	Name          string   // stable key name
	AllowedModels []string // public model names this key may call (empty → all)
	RateLimit     int      // requests per minute (0 → unlimited)
}

// VirtualKeyBodyKeys are the top-level keys bifrost_virtual_key manages (the
// opaque `value` is excluded — it is write-once/read-once, never in the managed
// body).
var VirtualKeyBodyKeys = []string{"name", "allowed_models", "rate_limit"}

// BuildVirtualKeyBody renders the JSON create/update body for a virtual key.
func BuildVirtualKeyBody(s VirtualKeySpec) ([]byte, error) {
	fields := map[string]any{
		"name": strings.TrimSpace(s.Name),
	}
	if len(s.AllowedModels) > 0 {
		fields["allowed_models"] = s.AllowedModels
	}
	if s.RateLimit > 0 {
		fields["rate_limit"] = s.RateLimit
	}
	return marshalObject(fields)
}
