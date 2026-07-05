# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Provider configuration. `port` is the value bifrost-http was launched with via
# its `-port` flag (BIFROST_PORT env is IGNORED) — bifrost_package renders that
# same port into the systemd unit, so the config API and the serving port cannot
# drift. Secrets (the gateway admin token, SSH key) come from OpenBao via
# TF_VAR_* / ephemeral vault resources — never hardcoded.

terraform {
  required_providers {
    bifrost = {
      source = "jamesonrgrieve/bifrost"
    }
  }
}

variable "bifrost_admin_token" {
  type      = string
  sensitive = true
}

variable "bifrost_ssh_key_pem" {
  type      = string
  sensitive = true
}

provider "bifrost" {
  host      = "10.0.0.10" # HTTP config API + SSH target
  port      = 8080        # the `-port` bifrost-http runs with (NOT BIFROST_PORT)
  scheme    = "http"
  token     = var.bifrost_admin_token
  bind_host = "0.0.0.0"

  ssh_user    = "root"
  ssh_key_pem = var.bifrost_ssh_key_pem # OpenBao-signed key; key/cert auth only
}
