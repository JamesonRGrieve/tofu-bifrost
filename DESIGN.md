<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->
# tofu-bifrost — Design

Native OpenTofu/Terraform provider for the Bifrost LLM gateway: install/version +
systemd service over SSH, and gateway configuration (backend providers, model
routes, virtual keys, gateway-wide settings) over Bifrost's HTTP config API. This
document is the architectural summary; it describes the target end state.

## Architecture

Two layers, mirroring `tofu-wordpress` / `tofu-opnsense`:

- **`internal/bifrost/`** — the transports and pure logic, **free of any
  terraform-plugin-framework import**, unit-tested through injected seams (an
  HTTP `Doer` and an SSH `Executor`) so **no unit test ever contacts a device**:
  - `http.go` — a minimal HTTP client for the `/api` config surface over an
    injected `Doer` (`*http.Client` in prod, a fake in tests). `APIError` +
    `NotFound` classify a 404 so a read can drop a resource from state.
  - `ssh.go` — an `os/exec`-based SSH client (no in-process SSH library, so
    `go.mod` stays identical to the siblings) implementing `Executor`. Key/cert
    auth only; a `key_pem` is materialized to a temp `0600` file per call and
    removed after. Transient connection resets are retried.
  - `endpoints.go` — the `/api` route table in one place (config/providers/keys/
    routes/virtual-keys), with exported helpers for the provider layer.
  - `pkg.go` / `version.go` — apt/dpkg + systemd-unit command builders and
    version parse/compare (the install decision).
  - `config.go` / `provider.go` / `route.go` / `virtualkey.go` — the pure
    request-body builders and id parsing for each config-tier resource.
  - `json.go` — shared JSON helpers (compact, subset-match, key projection).
- **`internal/provider/`** — the framework glue: `provider.go` (HTTP host/port +
  token, SSH host/user/key, bind host default) and one `*_resource.go` per
  resource. Each resource keeps its **HTTP/SSH orchestration in pure functions**
  over `*bifrost.Client` / `bifrost.Executor` (e.g. `applyBackendProvider`,
  `putModelRoute`, `applyPackage`, `projectGatewayConfig`), so create/read/
  update/delete are exercised in `*_resource_test.go` against injected fakes —
  the framework methods are thin marshalling shims on top.

`main.go` serves the provider at `registry.terraform.io/jamesonrgrieve/bifrost`.

## Two transports (why)

Bifrost is two things with two management surfaces:

1. **Its installation + service** have **no HTTP surface** — you install the apt
   package and run `bifrost-http` under systemd. `bifrost_package` drives this
   over SSH (apt/dpkg + a rendered unit + `daemon-reload`/`enable`/`restart`). A
   new binary needs a full **restart**, never a reload.
2. **Its gateway configuration** — backend providers (and their keys), model
   routes, virtual keys, gateway-wide settings — is a REST surface under `/api`.
   `bifrost_config` / `bifrost_provider` / `bifrost_model_route` /
   `bifrost_virtual_key` drive it over HTTP.

## The `-port` gotcha (load-bearing)

`bifrost-http` reads its listen port from the **`-port` CLI flag ONLY** (default
`8080`); **`BIFROST_PORT` env is silently ignored**. Consequences, enforced here:

- `RenderUnit`/`ExecStart` put the port in `ExecStart` as `-port <n>` and the
  bind host in a `BIFROST_HOST=` `Environment=` line — **never** a `BIFROST_PORT`
  env var (a `RenderUnit` test asserts `BIFROST_PORT` never appears).
- The HTTP client's base URL must point at the port the service was **actually
  launched with**. The provider `port` attribute is that value, and
  `bifrost_package` inherits it as its `-port`, so config-tier requests and the
  serving port cannot drift.

## netbox-ai mapping (consumer layer)

`netbox-ai` is the NetBox-native SoT for AI/LLM deployment intent; a Semaphore-
driven consumer module maps its objects onto this provider:

- A `netbox_services.ServiceInstance` backing an `InferenceDeployment` (a
  vLLM/SGLang/Ollama endpoint) → a `bifrost_provider` backend (`base_url` +
  `type`); its upstream key (an `InstanceOpenBaoPath` reference) → the ephemeral
  `api_key`.
- A `GatewayRoute` (`public_name`) + its ordered `GatewayRouteTarget`s (each a
  deployment's `served_model_name` on a provider) → `bifrost_model_route`s
  (`model_alias` → `target_provider`/`target_model`, with `order`/`weight`).
- The gateway's own `ServiceInstance` → `bifrost_package` (install/service) +
  `bifrost_config` (settings).

The provider takes attributes; the NetBox→resource mapping lives in the consumer.

## Schema conventions

- Every stateful resource implements `ImportState` to **0-diff**. Optional fields
  are reconciled on read only when managed (declared), so an omitted field never
  churns to a device default.
- **Manage-declared-only** on `bifrost_config`: only declared keys (typed fields
  + the `settings` map) are PUT and projected back from the live document
  (`projectGatewayConfig`); unmanaged gateway config is never clobbered.
- `bifrost_config` and `bifrost_package` use a no-op `Delete` — the underlying
  gateway config / install persists; the resource just stops managing it.

## Secrets

`provider.token` (gateway admin), `bifrost_provider.api_key` (upstream) are
**write-only**: read from config at apply via `req.Config.GetAttribute`, never
written to plan or state; the upstream key is delivered via the separate
`POST /providers/<name>/keys` sub-resource. A backend needing no auth uses the
`no-auth-required` placeholder only when a scoped key is requested. A
`bifrost_virtual_key`'s opaque **value** is returned once on create and
discarded — only its governance metadata is reconciled. SSH auth is key/cert
only. State stores no plaintext credential.

## Verification owed

The `/api` route shapes are anchored to the ansible bifrost integration for the
providers collection and the per-provider `keys` sub-resource
(`POST /api/providers/<name>/keys`, confirmed). The `config`, `routes`, and
`governance/virtual-keys` paths and their request/response bodies are modeled
from the same `/api` convention and are **pending confirmation against a live
`bifrost-http` build** — `endpoints.go` centralizes them so a correction is a
one-line change per path, and `unwrapObject` tolerates either a bare or a
single-key-enveloped response. Onboarding validation (import → 0-diff plan) must
run against a lab gateway before any production use, and only ever through the
sanctioned pipeline (prod-netbox → prod-semaphore); the provider never applies to
a device directly (unit tests exercise the device paths exclusively through
injected fakes). Tracked in `todo.json`.
