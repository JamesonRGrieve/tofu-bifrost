// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Backend-provider (upstream LLM) request-body builders for bifrost_provider.
// This is where netbox-ai's serving backends map: an InferenceDeployment's
// ServiceInstance (a vLLM/SGLang/Ollama endpoint) becomes a Bifrost backend
// provider with a base_url and a type. Pure — unit-tested; the HTTP client sends
// what is built here.
package bifrost

import "strings"

// ProviderSpec is the declared shape of a Bifrost backend provider. The API key,
// when present, is written via the separate keys sub-resource and is NEVER part
// of the provider body persisted to state.
type ProviderSpec struct {
	Name    string // stable provider key (e.g. "vllm-coder")
	Type    string // openai | ollama | vllm | anthropic-compat | ...
	BaseURL string // upstream base URL
	Weight  int    // relative weight (0 → omitted)
}

// ProviderBodyKeys are the top-level keys bifrost_provider manages on the
// provider object — used to project a read-back device object down to the
// managed subset for 0-diff.
var ProviderBodyKeys = []string{"name", "type", "base_url", "weight"}

// BuildProviderBody renders the JSON create/update body for a backend provider.
// The API key is excluded by design (secret, write-only, separate keys call).
func BuildProviderBody(s ProviderSpec) ([]byte, error) {
	fields := map[string]any{
		"name": s.Name,
		"type": s.Type,
	}
	if s.BaseURL != "" {
		fields["base_url"] = s.BaseURL
	}
	if s.Weight > 0 {
		fields["weight"] = s.Weight
	}
	return marshalObject(fields)
}

// NoAuthPlaceholder is the sentinel key value used when a backend needs no API
// key (ollama/vllm/comfyui/local backends): Bifrost's keys endpoint rejects an
// empty `value` with HTTP 400, so a placeholder is stored and the backend ignores
// the auth header at request time. (Confirmed by the ansible bifrost integration.)
const NoAuthPlaceholder = "no-auth-required"

// BuildProviderKeyBody renders the body for `POST /providers/<name>/keys`. An
// empty apiKey is replaced by NoAuthPlaceholder (the API rejects an empty value).
// models scopes the key to specific served model names (empty → all).
func BuildProviderKeyBody(apiKey string, models []string) ([]byte, error) {
	value := strings.TrimSpace(apiKey)
	if value == "" {
		value = NoAuthPlaceholder
	}
	fields := map[string]any{"value": value}
	if len(models) > 0 {
		fields["models"] = models
	}
	return marshalObject(fields)
}
