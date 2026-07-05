# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Gateway-wide settings, manage-declared-only: only the keys declared here are
# PUT and reconciled, so unmanaged gateway config is never clobbered.

resource "bifrost_config" "gw" {
  log_level = "info"

  settings = {
    drop_excess_requests = "true"
  }
}
