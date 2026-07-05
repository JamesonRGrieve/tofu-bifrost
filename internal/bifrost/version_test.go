// SPDX-License-Identifier: AGPL-3.0-or-later

package bifrost

import (
	"strings"
	"testing"
)

func TestParseDpkgVersion(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"1.2.3\n", "1.2.3"},
		{"  1.2.3  ", "1.2.3"},
		{"1:2.3.4", "2.3.4"},
		{"1.2.3-1ubuntu2", "1.2.3"},
		{"1:1.2.3-2", "1.2.3"},
		{"", ""},
		{"\n", ""},
	}
	for _, c := range cases {
		if got := ParseDpkgVersion(c.in); got != c.want {
			t.Errorf("ParseDpkgVersion(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDpkgQueryCmd(t *testing.T) {
	got := DpkgQueryCmd("bifrost")
	if !strings.Contains(got, "dpkg-query -W") || !strings.Contains(got, "'bifrost'") {
		t.Fatalf("DpkgQueryCmd = %q, missing dpkg-query/pkg", got)
	}
	if !strings.Contains(got, "|| true") {
		t.Errorf("DpkgQueryCmd must not hard-fail on an absent package: %q", got)
	}
}

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in            string
		maj, min, pat int
		wantErr       bool
	}{
		{"1.2.3", 1, 2, 3, false},
		{"1.2", 1, 2, 0, false},
		{"1", 1, 0, 0, false},
		{"v1.4.3", 1, 4, 3, false},
		{" 1.2.3 ", 1, 2, 3, false},
		{"", 0, 0, 0, true},
		{"1.x", 0, 0, 0, true},
	}
	for _, c := range cases {
		maj, min, pat, err := ParseVersion(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("ParseVersion(%q) expected error", c.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseVersion(%q) unexpected error: %v", c.in, err)
			continue
		}
		if maj != c.maj || min != c.min || pat != c.pat {
			t.Errorf("ParseVersion(%q) = %d.%d.%d, want %d.%d.%d", c.in, maj, min, pat, c.maj, c.min, c.pat)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0},
		{"1.2.1", "1.2.2", -1},
		{"1.3.0", "1.2.9", 1},
		{"1.2", "1.2.0", 0},
		{"2.0", "1.9.9", 1},
	}
	for _, c := range cases {
		got, err := CompareVersions(c.a, c.b)
		if err != nil {
			t.Errorf("CompareVersions(%q,%q) error: %v", c.a, c.b, err)
			continue
		}
		if got != c.want {
			t.Errorf("CompareVersions(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	if _, err := CompareVersions("bad", "1.2"); err == nil {
		t.Error("CompareVersions with unparseable input should error")
	}
}
