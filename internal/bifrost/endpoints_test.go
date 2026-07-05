// SPDX-License-Identifier: AGPL-3.0-or-later

package bifrost

import "testing"

func TestEndpointPaths(t *testing.T) {
	cases := []struct{ got, want string }{
		{providerPath("vllm-coder"), "/providers/vllm-coder"},
		{providerKeysPath("vllm-coder"), "/providers/vllm-coder/keys"},
		{routePath("coder"), "/routes/coder"},
		{virtualKeyPath("team-a"), "/governance/virtual-keys/team-a"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("path = %q, want %q", c.got, c.want)
		}
	}
}

func TestPathEscapeSegment(t *testing.T) {
	if got := pathEscapeSegment("a/b"); got != "a%2Fb" {
		t.Errorf("slash should be escaped in a path segment: %q", got)
	}
	if got := pathEscapeSegment("  name  "); got != "name" {
		t.Errorf("segment should be trimmed: %q", got)
	}
}
