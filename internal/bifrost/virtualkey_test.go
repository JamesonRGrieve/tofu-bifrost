// SPDX-License-Identifier: AGPL-3.0-or-later

package bifrost

import "testing"

func TestBuildVirtualKeyBody(t *testing.T) {
	raw, err := BuildVirtualKeyBody(VirtualKeySpec{
		Name:          "team-a",
		AllowedModels: []string{"coder", "chat"},
		RateLimit:     600,
	})
	if err != nil {
		t.Fatal(err)
	}
	m := decode(t, raw)
	if m["name"] != "team-a" {
		t.Errorf("name wrong: %s", raw)
	}
	if len(m["allowed_models"].([]any)) != 2 {
		t.Errorf("allowed_models not carried: %s", raw)
	}
	if m["rate_limit"].(float64) != 600 {
		t.Errorf("rate_limit not carried: %s", raw)
	}
	// The opaque key value is never part of the managed body.
	if _, ok := m["value"]; ok {
		t.Errorf("value must not be in the managed body: %s", raw)
	}
}

func TestBuildVirtualKeyBodyOmitsDefaults(t *testing.T) {
	raw, _ := BuildVirtualKeyBody(VirtualKeySpec{Name: "open"})
	m := decode(t, raw)
	for _, k := range []string{"allowed_models", "rate_limit"} {
		if _, ok := m[k]; ok {
			t.Errorf("default %q should be omitted: %s", k, raw)
		}
	}
}
