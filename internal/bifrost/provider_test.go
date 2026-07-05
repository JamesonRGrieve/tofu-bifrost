// SPDX-License-Identifier: AGPL-3.0-or-later

package bifrost

import (
	"encoding/json"
	"testing"
)

func decode(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal %s: %v", raw, err)
	}
	return m
}

func TestBuildProviderBody(t *testing.T) {
	raw, err := BuildProviderBody(ProviderSpec{Name: "vllm-coder", Type: "vllm", BaseURL: "http://10.0.0.5:8000/v1", Weight: 3})
	if err != nil {
		t.Fatal(err)
	}
	m := decode(t, raw)
	if m["name"] != "vllm-coder" || m["type"] != "vllm" || m["base_url"] != "http://10.0.0.5:8000/v1" {
		t.Errorf("provider body wrong: %s", raw)
	}
	if m["weight"].(float64) != 3 {
		t.Errorf("weight not carried: %s", raw)
	}
	// The API key must NEVER appear in the provider body.
	if _, ok := m["api_key"]; ok {
		t.Errorf("api_key must not be in the provider body: %s", raw)
	}
}

func TestBuildProviderBodyOmitsZeroWeight(t *testing.T) {
	raw, _ := BuildProviderBody(ProviderSpec{Name: "ollama", Type: "ollama", BaseURL: "http://localhost:11434"})
	m := decode(t, raw)
	if _, ok := m["weight"]; ok {
		t.Errorf("zero weight should be omitted: %s", raw)
	}
}

func TestBuildProviderKeyBody(t *testing.T) {
	raw, _ := BuildProviderKeyBody("sk-secret", []string{"gpt-4o"})
	m := decode(t, raw)
	if m["value"] != "sk-secret" {
		t.Errorf("key value wrong: %s", raw)
	}
	if len(m["models"].([]any)) != 1 {
		t.Errorf("models scope not carried: %s", raw)
	}
}

func TestBuildProviderKeyBodyEmptyUsesPlaceholder(t *testing.T) {
	// Bifrost's keys endpoint rejects an empty value with HTTP 400; a no-auth
	// backend must get the placeholder instead.
	raw, _ := BuildProviderKeyBody("   ", nil)
	m := decode(t, raw)
	if m["value"] != NoAuthPlaceholder {
		t.Errorf("empty key should map to %q, got %v", NoAuthPlaceholder, m["value"])
	}
	if _, ok := m["models"]; ok {
		t.Errorf("no models should be omitted: %s", raw)
	}
}
