// SPDX-License-Identifier: AGPL-3.0-or-later

package provider

import (
	"strings"
	"testing"
)

func TestInstallNeeded(t *testing.T) {
	cases := []struct {
		current, desired string
		want             bool
	}{
		{"", "", true},            // absent + unpinned → install latest
		{"1.2.3", "", false},      // present + unpinned → leave it (never chase latest)
		{"", "1.2.3", true},       // absent + pinned → install
		{"1.2.0", "1.2.3", true},  // pinned upgrade
		{"1.2.3", "1.2.3", false}, // already at target
	}
	for _, c := range cases {
		if got := installNeeded(c.current, c.desired); got != c.want {
			t.Errorf("installNeeded(%q,%q) = %v, want %v", c.current, c.desired, got, c.want)
		}
	}
}

func TestApplyPackageFreshHostSequence(t *testing.T) {
	// dpkg-query returns "" (absent) → install; then unit write, reload, enable, restart.
	f := &fakeExec{responses: []fakeExecResp{
		{out: ""}, // dpkg-query (current version)
		{out: ""}, // apt install
		{out: ""}, // write unit (stdin = unit body)
		{out: ""}, // daemon-reload
		{out: ""}, // enable --now
		{out: ""}, // restart
	}}
	p := packageParams{
		PackageName: "bifrost", Version: "1.2.3", ServiceName: "bifrost",
		Binary: "/usr/bin/bifrost-http", BindHost: "0.0.0.0", Port: 8080, User: "bifrost",
	}
	if err := applyPackage(f, p); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 6 {
		t.Fatalf("expected 6 commands, got %d: %v", len(f.calls), f.calls)
	}
	if !strings.Contains(f.calls[1], "'bifrost=1.2.3'") {
		t.Errorf("pinned install expected: %q", f.calls[1])
	}
	// The unit is fed via stdin, and must render the port as `-port` (NOT BIFROST_PORT).
	unit := f.stdins[2]
	if !strings.Contains(unit, "-port 8080") {
		t.Errorf("unit must carry -port flag: %q", unit)
	}
	if strings.Contains(unit, "BIFROST_PORT") {
		t.Errorf("unit must NEVER set BIFROST_PORT (binary ignores it): %q", unit)
	}
	if !strings.Contains(unit, "BIFROST_HOST=0.0.0.0") {
		t.Errorf("unit must set BIFROST_HOST bind env: %q", unit)
	}
	if !strings.Contains(f.calls[5], "restart") {
		t.Errorf("a full restart is required to load a new binary/port: %q", f.calls[5])
	}
}

func TestApplyPackageSkipsInstallWhenSatisfied(t *testing.T) {
	// dpkg-query reports the pinned version already installed → no apt install.
	f := &fakeExec{responses: []fakeExecResp{
		{out: "1.2.3"}, // dpkg-query
		{out: ""},      // write unit
		{out: ""},      // daemon-reload
		{out: ""},      // enable --now
		{out: ""},      // restart
	}}
	p := packageParams{PackageName: "bifrost", Version: "1.2.3", ServiceName: "bifrost", Port: 8080}
	if err := applyPackage(f, p); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "apt-get install") {
			t.Errorf("install should be skipped when the target version is present: %v", f.calls)
		}
	}
}

func TestReadPackage(t *testing.T) {
	f := &fakeExec{responses: []fakeExecResp{
		{out: "1:1.2.3-1"}, // dpkg-query with epoch+revision
		{out: "active\n"},  // is-active
	}}
	v, active, err := readPackage(f, "bifrost", "bifrost")
	if err != nil {
		t.Fatal(err)
	}
	if v != "1.2.3" {
		t.Errorf("version should be normalized (no epoch/revision): %q", v)
	}
	if !active {
		t.Errorf("service should read as active")
	}
}
