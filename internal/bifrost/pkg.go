// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Install/service command builders for the bifrost_package resource. Bifrost has
// no HTTP surface for its own installation or service lifecycle, so the resource
// drives apt/dpkg and systemd over SSH. Every command string and the systemd unit
// body are built by the PURE helpers here and unit-tested; the SSH transport only
// runs them. Nothing here ever contacts a host.
//
// The load-bearing detail (see DESIGN.md): bifrost-http takes its listen port via
// the `-port` CLI flag ONLY (default 8080); the BIFROST_PORT env var is silently
// ignored. So the port is rendered into the unit's ExecStart as `-port <n>`, and
// the bind host into a `BIFROST_HOST=` Environment= line — never as a BIFROST_PORT
// env var that the binary would drop on the floor.
package bifrost

import (
	"fmt"
	"strings"
)

// Default install/service conventions. Overridable per resource.
const (
	DefaultPackageName = "bifrost"
	DefaultServiceName = "bifrost"
	DefaultBinaryPath  = "/usr/bin/bifrost-http"
	DefaultBindHost    = "0.0.0.0"
)

// ServiceSpec describes the bifrost-http systemd service to render. Port is the
// `-port` flag value; BindHost is the BIFROST_HOST env value.
type ServiceSpec struct {
	ServiceName string
	Binary      string
	BindHost    string
	Port        int
	User        string
	ExtraArgs   []string
}

// unitPath is the systemd unit file path for a service name.
func unitPath(service string) string {
	return "/etc/systemd/system/" + service + ".service"
}

// ExecStart renders the bifrost-http ExecStart command line: the binary, the
// listen port as the `-port` flag (NOT an env var), and any extra flags. Pure.
func ExecStart(binary string, port int, extraArgs []string) string {
	if binary == "" {
		binary = DefaultBinaryPath
	}
	parts := []string{binary, "-port", fmt.Sprintf("%d", port)}
	parts = append(parts, extraArgs...)
	return strings.Join(parts, " ")
}

// RenderUnit renders a full systemd unit for bifrost-http. The bind host is set
// via the BIFROST_HOST environment variable (which the binary DOES honor); the
// port is a `-port` flag in ExecStart (the binary ignores BIFROST_PORT). Pure —
// unit-tested.
func RenderUnit(s ServiceSpec) string {
	bindHost := s.BindHost
	if bindHost == "" {
		bindHost = DefaultBindHost
	}
	binary := s.Binary
	if binary == "" {
		binary = DefaultBinaryPath
	}
	user := s.User
	if user == "" {
		user = "root"
	}
	var b strings.Builder
	b.WriteString("[Unit]\n")
	b.WriteString("Description=Bifrost LLM gateway\n")
	b.WriteString("After=network-online.target\n")
	b.WriteString("Wants=network-online.target\n\n")
	b.WriteString("[Service]\n")
	b.WriteString("Type=simple\n")
	b.WriteString("User=" + user + "\n")
	// BIFROST_HOST is honored by the binary; BIFROST_PORT is NOT — port is a flag.
	b.WriteString("Environment=BIFROST_HOST=" + bindHost + "\n")
	b.WriteString("ExecStart=" + ExecStart(binary, s.Port, s.ExtraArgs) + "\n")
	b.WriteString("Restart=on-failure\n")
	b.WriteString("RestartSec=2\n\n")
	b.WriteString("[Install]\n")
	b.WriteString("WantedBy=multi-user.target\n")
	return b.String()
}

// AptInstallCmd renders a non-interactive apt install/upgrade. A pinned version
// installs `pkg=version`; an empty version installs the latest candidate.
func AptInstallCmd(pkg, version string) string {
	target := pkg
	if version != "" {
		target = pkg + "=" + version
	}
	return "DEBIAN_FRONTEND=noninteractive apt-get install -y --allow-downgrades " + shQuote(target)
}

// WriteFileCmd renders a command that writes stdin to a file (fed via the SSH
// transport's stdin, so the content is never shell-interpolated).
func WriteFileCmd(path string) string {
	return "cat > " + shQuote(path)
}

// UnitPath is the exported systemd unit file path for a service.
func UnitPath(service string) string { return unitPath(service) }

// DaemonReloadCmd reloads systemd after a unit file changes.
func DaemonReloadCmd() string { return "systemctl daemon-reload" }

// EnableNowCmd enables and (re)starts a service. A new binary needs a full
// restart to load — never a reload.
func EnableNowCmd(service string) string {
	return "systemctl enable --now " + shQuote(service)
}

// RestartCmd restarts a service (a full restart, required to pick up a new
// binary or a changed -port flag).
func RestartCmd(service string) string {
	return "systemctl restart " + shQuote(service)
}

// IsActiveCmd probes whether a service is active, printing "active"/"inactive".
func IsActiveCmd(service string) string {
	return "systemctl is-active " + shQuote(service) + " 2>/dev/null || true"
}

// ServiceIsActive reports whether IsActiveCmd output means the service is up.
func ServiceIsActive(out string) bool {
	return strings.TrimSpace(out) == "active"
}
