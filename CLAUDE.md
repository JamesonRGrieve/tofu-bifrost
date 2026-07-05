# tofu-bifrost — Agent Operating Guide

> **⛔ NO DIRECT APPLIES TO ANY DEVICE — EVER.**
>
> Direct changes to **any** device — router, firewall, switch, access point, hypervisor, mail gateway, or any other appliance — are **NEVER** permitted, by anyone, for any reason. This bans hand-run `tofu apply`, hand-run `ansible-playbook`, SSH/serial/CLI config writes, REST/API mutations, and web-GUI/console edits.
>
> **Every change MUST flow through the sanctioned pipeline:** declare intent in **prod-netbox** (the single source of truth), then realize it **only** through **prod-semaphore** (the sanctioned runner). A change that did not go **prod-netbox → prod-semaphore** must never reach a device.
>
> **Sole exception:** a specific direct action is permitted *only* when the operator authorizes that exact action in advance by answering an explicit, **alarm-flavored `AskUserQuestion`** — one that names the device, the precise action, and the risk — **in the affirmative**. No standing grants, no inferred permission, no carrying one approval to another action or device. Absent that in-the-moment "yes," the answer is no.
>
> **Never offload the work onto the operator.** When you are blocked, ask for the break-glass authorization that lets *you* do the job — never ask the operator to run a command, SSH in, or make the change on your behalf. The operator grants permission; they do not perform your labour.

Native OpenTofu/Terraform provider for the **Bifrost LLM gateway** — install +
version and its systemd service over SSH, and gateway configuration (backend
providers, model routes, virtual keys, gateway-wide settings) over Bifrost's HTTP
config API. Sibling of `../tofu-wordpress` / `../tofu-opnsense` / `../tofu-proxmox`
(same generic-typed-resource philosophy, same toolchain). The workspace-root
`../CLAUDE.md` applies; this adds specifics.

## What this is / isn't

- **Is:** a provider that drives Bifrost through **two transports** — the
  install/service tier over **SSH** (apt/dpkg + a systemd unit), and the gateway
  config tier over Bifrost's **HTTP `/api`** surface.
- **Isn't:** an inference-server manager (vLLM/SGLang/Ollama are `netbox-ai`
  `ServiceInstance`s realized by their own tooling), and not the source of truth.
  It **realizes** the netbox-ai model catalog + gateway routing at the consumer
  layer; NetBox is the SoT.

## Design tenets

- **Transport/logic layer is framework-free.** `internal/bifrost/` imports no
  terraform-plugin-framework — the HTTP client, SSH client, and the pure builders
  (bodies, unit rendering, version parse, id parse) live here and are unit-tested
  through an injected `Doer`/`Executor`. The provider glue in `internal/provider/`
  wires it to the framework and keeps its own HTTP/SSH orchestration in pure
  functions over `*bifrost.Client` / `bifrost.Executor` so CRUD is testable.
- **The `-port` gotcha is load-bearing.** `bifrost-http` takes its port from the
  `-port` CLI flag ONLY (default 8080); `BIFROST_PORT` env is ignored. The unit
  renders `-port <n>` (never a `BIFROST_PORT` env), and the HTTP client points at
  that same port. Never "fix" a reachability problem by setting `BIFROST_PORT`.
- **Manage-declared-only diff** on `bifrost_config`: only declared keys are PUT
  and projected back; unmanaged gateway config is never clobbered. Fix a spurious
  diff in the projection logic, never by widening stored state.
- **Import to 0-diff is the bar** for every stateful resource.

## Toolchain

- Go 1.26.4 (`/home/jameson/.local/go`), `terraform-plugin-framework` v1.19.0.
  Do **not** add or bump deps — `go.mod`/`go.sum` mirror `../tofu-wordpress`.
- Provider address: `registry.terraform.io/jamesonrgrieve/bifrost`; TypeName
  `bifrost` (resources `bifrost_*`).
- General Go / Terraform-provider standards are canonical at
  `/home/jameson/source/ai-prompts/go.md` and `.../tofu.md` — read them first;
  this file holds only repo-specific facts.
- `make check` (tidy + fmt + vet + test + build) is the gate; `.githooks/pre-commit`
  re-runs it. Enable with `git config core.hooksPath .githooks`. Never `--no-verify`.

## Hard rules

- **No secrets in the repo or state.** The gateway admin `token` and a backend's
  upstream `api_key` are **write-only** attributes injected from OpenBao at apply;
  a virtual key's opaque value is never re-read into state. SSH auth is
  **key/cert only** — never a password, never `sshpass`.
- **Never apply against a production gateway by hand.** A bad route or a botched
  service restart takes live inference offline. Validate only against a lab
  gateway, and drive live changes via Semaphore.
- **NetBox is the source of truth** at the consumer layer (`netbox-ai`
  `ModelCatalog`/`ModelVariant`, an `InferenceDeployment`'s backing
  `ServiceInstance`, `GatewayRoute`/`GatewayRouteTarget`; upstream keys via
  `InstanceOpenBaoPath`). Never hand-maintain competing tfvars.
- **The `/api` route shapes for config/routes/virtual-keys are confirmation-owed**
  against a live `bifrost-http` build (see `DESIGN.md`/`todo.json`). Correct them
  in `endpoints.go`, in one place, when confirmed.
