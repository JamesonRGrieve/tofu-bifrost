# SPDX-License-Identifier: AGPL-3.0-or-later
#
# A client-facing virtual key scoping which public models a caller may reach and
# at what rate. The key's opaque VALUE is returned once on create and NEVER
# stored in state — consume it out of band (e.g. read it from the gateway once
# and store it in OpenBao). Only the governance metadata is managed to 0-diff.

resource "bifrost_virtual_key" "team_a" {
  name           = "team-a"
  allowed_models = ["coder", "chat"]
  rate_limit     = 60 # requests per minute; omit for unlimited
}
