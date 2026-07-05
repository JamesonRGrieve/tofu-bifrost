// SPDX-License-Identifier: AGPL-3.0-or-later

package bifrost

import "testing"

func TestBuildRouteBody(t *testing.T) {
	raw, err := BuildRouteBody(RouteSpec{
		ModelAlias:     "coder",
		TargetProvider: "vllm-coder",
		TargetModel:    "qwen3-coder-30b",
		Weight:         2,
		Order:          1,
		Params:         map[string]any{"max_model_len": 32768},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := decode(t, raw)
	if m["model"] != "coder" || m["provider"] != "vllm-coder" || m["target_model"] != "qwen3-coder-30b" {
		t.Errorf("route body wrong: %s", raw)
	}
	if m["order"].(float64) != 1 || m["weight"].(float64) != 2 {
		t.Errorf("order/weight not carried: %s", raw)
	}
	params := m["params"].(map[string]any)
	if params["max_model_len"].(float64) != 32768 {
		t.Errorf("params not carried: %s", raw)
	}
}

func TestBuildRouteBodyOmitsDefaults(t *testing.T) {
	raw, _ := BuildRouteBody(RouteSpec{ModelAlias: "chat", TargetProvider: "ollama", TargetModel: "llama3"})
	m := decode(t, raw)
	for _, k := range []string{"weight", "order", "params"} {
		if _, ok := m[k]; ok {
			t.Errorf("default %q should be omitted: %s", k, raw)
		}
	}
}

func TestRouteIDRoundTrip(t *testing.T) {
	cases := []struct{ provider, alias string }{
		{"vllm-coder", "coder"},
		{"ollama", "namespaced/model"},
	}
	for _, c := range cases {
		id := RouteID(c.provider, c.alias)
		p, a, err := ParseRouteID(id)
		if err != nil {
			t.Fatalf("ParseRouteID(%q) error: %v", id, err)
		}
		if p != c.provider || a != c.alias {
			t.Errorf("round trip %q → (%q,%q), want (%q,%q)", id, p, a, c.provider, c.alias)
		}
	}
}

func TestParseRouteIDInvalid(t *testing.T) {
	for _, id := range []string{"noslash", "/leading", "trailing/", ""} {
		if _, _, err := ParseRouteID(id); err == nil {
			t.Errorf("ParseRouteID(%q) should error", id)
		}
	}
}
