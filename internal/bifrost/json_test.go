// SPDX-License-Identifier: AGPL-3.0-or-later

package bifrost

import "testing"

func TestSubsetMatches(t *testing.T) {
	prior := `{"name":"p","type":"vllm","base_url":"u","weight":3,"extra":"keep"}`
	cases := []struct {
		cfg  string
		want bool
	}{
		{`{"name":"p","type":"vllm"}`, true},                // declared subset matches
		{`{"name":"p","weight":3}`, true},                   // numeric equal
		{`{"name":"p","type":"ollama"}`, false},             // value drift
		{`{"name":"p","missing":"x"}`, false},               // key absent in prior
		{`{"name":"p","type":"vllm","base_url":"u"}`, true}, // full subset
		{`not json`, false},                                 // invalid cfg
	}
	for _, c := range cases {
		if got := SubsetMatches(prior, c.cfg); got != c.want {
			t.Errorf("SubsetMatches(prior, %q) = %v, want %v", c.cfg, got, c.want)
		}
	}
}

func TestProjectKeys(t *testing.T) {
	obj := `{"name":"p","type":"vllm","base_url":"u","live_counter":42}`
	got, err := ProjectKeys(obj, []string{"name", "type", "base_url", "absent"})
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	if !SubsetMatches(got, `{"name":"p","type":"vllm","base_url":"u"}`) {
		t.Errorf("ProjectKeys dropped a declared key: %s", got)
	}
	// The unmanaged live_counter must be projected out.
	_ = m
	if SubsetMatches(got, `{"live_counter":42}`) {
		t.Errorf("ProjectKeys should drop unmanaged keys: %s", got)
	}
}

func TestCompactJSON(t *testing.T) {
	got, err := CompactJSON([]byte(`{ "b": 2, "a": 1 }`))
	if err != nil {
		t.Fatal(err)
	}
	if got != `{"a":1,"b":2}` {
		t.Errorf("CompactJSON = %q, want key-sorted compact form", got)
	}
	if _, err := CompactJSON([]byte(`not json`)); err == nil {
		t.Error("CompactJSON should error on invalid JSON")
	}
}

func TestMarshalObjectDropsNil(t *testing.T) {
	raw, err := marshalObject(map[string]any{"a": 1, "b": nil, "c": "x"})
	if err != nil {
		t.Fatal(err)
	}
	if SubsetMatches(string(raw), `{"b":null}`) {
		t.Errorf("marshalObject should drop nil values: %s", raw)
	}
	if !SubsetMatches(string(raw), `{"a":1,"c":"x"}`) {
		t.Errorf("marshalObject dropped a non-nil value: %s", raw)
	}
}
