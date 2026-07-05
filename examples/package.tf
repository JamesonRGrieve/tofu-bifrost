# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Install/upgrade bifrost (apt) and render + (re)start its systemd service over
# SSH. `port` defaults to the provider `port`, rendered into ExecStart as the
# `-port` flag; the bind host becomes a BIFROST_HOST env line. A new binary is
# picked up by a full restart, never a reload.

resource "bifrost_package" "gw" {
  package_name = "bifrost"
  version      = "1.2.3" # omit to install/track the latest candidate
  service_name = "bifrost"
  binary       = "/usr/bin/bifrost-http"
  user         = "bifrost"
  # port inherited from the provider (8080); override here to change the -port flag.
}
