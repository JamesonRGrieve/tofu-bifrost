// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Gateway-wide config body builders for bifrost_config. Bind host and port are
// declared here as intent, but the RUNNING bind is owned by the service launch:
// the bind host is the BIFROST_HOST env and the port is the `-port` flag, both
// set by bifrost_package's systemd unit (BIFROST_PORT env is ignored — see
// DESIGN.md). The remaining settings (log level, defaults) are the config
// document PUT to the gateway. Manage-declared-only: only declared keys are sent,
// and a read projects the device object down to the declared keys for 0-diff.
// Pure — unit-tested.
package bifrost

// ConfigSpec is the declared gateway-wide settings. Typed common fields plus a
// generic settings map for the long tail; nil/empty fields are omitted.
type ConfigSpec struct {
	BindHost string         // declared bind host (enforced via BIFROST_HOST at launch)
	Port     int            // declared port (enforced via the -port flag at launch)
	LogLevel string         // gateway log level
	Settings map[string]any // additional declared settings (defaults, toggles)
}

// DeclaredKeys returns the top-level config keys this spec declares, in the shape
// stored/compared, so a read can project the device object to just these.
func (s ConfigSpec) DeclaredKeys() []string {
	keys := []string{}
	if s.BindHost != "" {
		keys = append(keys, "bind_host")
	}
	if s.Port > 0 {
		keys = append(keys, "port")
	}
	if s.LogLevel != "" {
		keys = append(keys, "log_level")
	}
	for k := range s.Settings {
		keys = append(keys, k)
	}
	return keys
}

// BuildConfigBody renders the JSON body PUT to the config endpoint: the declared
// typed fields plus any generic settings. Only declared keys appear (manage-
// declared-only), so unmanaged gateway config is never clobbered.
func BuildConfigBody(s ConfigSpec) ([]byte, error) {
	fields := map[string]any{}
	if s.BindHost != "" {
		fields["bind_host"] = s.BindHost
	}
	if s.Port > 0 {
		fields["port"] = s.Port
	}
	if s.LogLevel != "" {
		fields["log_level"] = s.LogLevel
	}
	for k, v := range s.Settings {
		if v != nil {
			fields[k] = v
		}
	}
	return marshalObject(fields)
}
