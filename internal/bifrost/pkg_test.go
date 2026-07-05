// SPDX-License-Identifier: AGPL-3.0-or-later

package bifrost

import (
	"strings"
	"testing"
)

func TestExecStartUsesPortFlagNotEnv(t *testing.T) {
	got := ExecStart("/usr/bin/bifrost-http", 8080, nil)
	if !strings.Contains(got, "-port 8080") {
		t.Fatalf("ExecStart must pass the port via the -port flag: %q", got)
	}
	if strings.Contains(got, "BIFROST_PORT") {
		t.Errorf("ExecStart must NOT reference BIFROST_PORT (binary ignores it): %q", got)
	}
}

func TestExecStartExtraArgs(t *testing.T) {
	got := ExecStart("", 9000, []string{"-config", "/etc/bifrost/config.json"})
	if !strings.HasPrefix(got, DefaultBinaryPath) {
		t.Errorf("empty binary should default to %q, got %q", DefaultBinaryPath, got)
	}
	if !strings.Contains(got, "-port 9000") || !strings.Contains(got, "-config /etc/bifrost/config.json") {
		t.Errorf("ExecStart missing flags: %q", got)
	}
}

func TestRenderUnit(t *testing.T) {
	unit := RenderUnit(ServiceSpec{ServiceName: "bifrost", Port: 8080, BindHost: "0.0.0.0", User: "bifrost"})
	for _, want := range []string{
		"Environment=BIFROST_HOST=0.0.0.0",
		"ExecStart=" + DefaultBinaryPath + " -port 8080",
		"User=bifrost",
		"WantedBy=multi-user.target",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("RenderUnit missing %q in:\n%s", want, unit)
		}
	}
	// The port must NEVER be expressed as a BIFROST_PORT env var.
	if strings.Contains(unit, "BIFROST_PORT") {
		t.Errorf("RenderUnit must not set BIFROST_PORT env:\n%s", unit)
	}
}

func TestRenderUnitDefaults(t *testing.T) {
	unit := RenderUnit(ServiceSpec{Port: 8080})
	if !strings.Contains(unit, "Environment=BIFROST_HOST="+DefaultBindHost) {
		t.Errorf("RenderUnit should default bind host to %q:\n%s", DefaultBindHost, unit)
	}
	if !strings.Contains(unit, "User=root") {
		t.Errorf("RenderUnit should default user to root:\n%s", unit)
	}
}

func TestAptInstallCmd(t *testing.T) {
	pinned := AptInstallCmd("bifrost", "1.2.3")
	if !strings.Contains(pinned, "'bifrost=1.2.3'") {
		t.Errorf("pinned install should target pkg=version: %q", pinned)
	}
	if !strings.Contains(pinned, "DEBIAN_FRONTEND=noninteractive") {
		t.Errorf("apt install should be non-interactive: %q", pinned)
	}
	latest := AptInstallCmd("bifrost", "")
	// The assertion's intent is "no version pin" (`pkg=version`), NOT "no `=`
	// anywhere": the non-interactive `DEBIAN_FRONTEND=noninteractive` env prefix
	// (required, asserted above for the pinned case) legitimately contains an `=`.
	// Match the pin form specifically so the env prefix is not a false positive.
	if strings.Contains(latest, "'bifrost=") || !strings.Contains(latest, "'bifrost'") {
		t.Errorf("unpinned install should target the bare package: %q", latest)
	}
}

func TestServiceHelpers(t *testing.T) {
	if UnitPath("bifrost") != "/etc/systemd/system/bifrost.service" {
		t.Errorf("UnitPath wrong: %q", UnitPath("bifrost"))
	}
	if !strings.Contains(EnableNowCmd("bifrost"), "enable --now 'bifrost'") {
		t.Errorf("EnableNowCmd wrong: %q", EnableNowCmd("bifrost"))
	}
	if !strings.Contains(RestartCmd("bifrost"), "restart 'bifrost'") {
		t.Errorf("RestartCmd wrong: %q", RestartCmd("bifrost"))
	}
	if !ServiceIsActive("active\n") || ServiceIsActive("inactive") {
		t.Errorf("ServiceIsActive misclassified")
	}
}
