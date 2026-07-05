<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
# tofu-bifrost

A native OpenTofu/Terraform provider for the **Bifrost LLM gateway** — install +
version and its systemd **service over SSH**, and gateway **configuration**
(backend providers, model routes, virtual keys, gateway-wide settings) over
Bifrost's **HTTP config API**.

Sibling of `tofu-wordpress` / `tofu-opnsense` / `tofu-proxmox`: same toolchain
(Go 1.26.4, `terraform-plugin-framework` v1.19.0), same house standards. General
Go / Terraform-provider rules are canonical at
`/home/jameson/source/ai-prompts/go.md` and `.../tofu.md`.

Address: `registry.terraform.io/jamesonrgrieve/bifrost` · TypeName `bifrost`.

## What it realizes

This provider is the **consumer-side realizer of the netbox-ai model catalog +
gateway routing**. [`netbox-ai`](../netbox-ai) is the NetBox-native **source of
truth** for AI/LLM deployment intent (which model, at which quant, on which GPUs,
behind which gateway route). At the `tofu/` consumer layer a module maps its
objects onto these resources — the provider itself is source-of-truth-agnostic
(it takes attributes):

| netbox-ai object | maps to |
|---|---|
| an `InferenceDeployment`'s backing `ServiceInstance` (a vLLM/SGLang/Ollama endpoint) | `bifrost_provider` (backend upstream: base_url + type) |
| a `GatewayRoute` + its ordered `GatewayRouteTarget`s | `bifrost_model_route` (alias → target provider/model) |
| the gateway `ServiceInstance` itself | `bifrost_package` (install/service) + `bifrost_config` (settings) |

## Resources

| Resource | Manages | Transport |
|---|---|---|
| `bifrost_package` | apt install/version + the systemd service | SSH (apt/dpkg + systemd) |
| `bifrost_config` | gateway-wide settings (manage-declared-only) | HTTP `PUT /config` |
| `bifrost_provider` | a backend upstream (name/type/base_url/weight + ephemeral api_key) | HTTP `/providers` |
| `bifrost_model_route` | a public alias → target provider/model + params | HTTP `/routes` |
| `bifrost_virtual_key` | a client-facing key (opaque value never in state) | HTTP `/governance/virtual-keys` |

## The `-port` gotcha (load-bearing)

`bifrost-http` takes its listen port from the **`-port` CLI flag ONLY** (default
`8080`); the **`BIFROST_PORT` env var is silently ignored**. So:

- `bifrost_package` renders the port into the systemd unit's `ExecStart` as
  `-port <n>` (never as a `BIFROST_PORT` env line); the bind host is a
  `BIFROST_HOST=` `Environment=` line (which the binary **does** honor).
- The provider `port` attribute (which the HTTP config client targets) is
  inherited by `bifrost_package` as its `-port`, so the gateway is launched on the
  exact port the config tier talks to. Point the provider at the port the service
  actually runs with — not at whatever a `BIFROST_PORT` env might imply.

## Import IDs

| Resource | Import ID | Example |
|---|---|---|
| `bifrost_package` | `<service_name>` | `tofu import bifrost_package.gw bifrost` |
| `bifrost_config` | any (singleton) | `tofu import bifrost_config.gw config` |
| `bifrost_provider` | `<name>` | `tofu import bifrost_provider.coder vllm-coder` |
| `bifrost_model_route` | `<target_provider>/<model_alias>` | `tofu import bifrost_model_route.coder vllm-coder/coder` |
| `bifrost_virtual_key` | `<name>` | `tofu import bifrost_virtual_key.team_a team-a` |

Every stateful resource imports to **0-diff** — onboard a live gateway by
importing, then planning to confirm no changes.

## Secrets

Zero secrets in state, ever. The gateway **admin token** (`provider.token`) and a
backend's **upstream `api_key`** are `WriteOnly`/sensitive — read from config at
apply and never persisted. A `bifrost_virtual_key`'s opaque **value** is returned
once on create and never re-read into state. Supply secrets from OpenBao via
`TF_VAR_*` (or an ephemeral `vault_kv_secret_v2`). SSH auth is **key/cert only**
(an OpenBao-signed key via `ssh_key_pem`, or an on-disk `ssh_key_file`) — never a
password, never `sshpass`.

## Usage

See [`examples/`](examples/): `provider.tf`, `package.tf`, `config.tf`,
`backend_provider.tf`, `model_route.tf`, and `virtual_key.tf`.

## Development

```
export PATH=$PATH:/home/jameson/.local/go/bin
make check    # go mod tidy + gofmt + vet + test + build
```

`make check` is mirrored by `.githooks/pre-commit` (enable with
`git config core.hooksPath .githooks`). `--no-verify` is forbidden without
explicit authorization. Architecture, the two-transport split, and the netbox-ai
mapping: see [`DESIGN.md`](DESIGN.md).

## ⛔ No direct applies

This provider drives a production LLM gateway. **Never** apply by hand — declare
intent in prod-netbox and realize it only through prod-semaphore. See
[`CLAUDE.md`](CLAUDE.md).

## License

AGPL-3.0-or-later. Every source file carries an SPDX header.
