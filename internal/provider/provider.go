// SPDX-License-Identifier: AGPL-3.0-or-later

// Package provider implements the bifrost OpenTofu/Terraform provider — a native
// manager for the Bifrost LLM gateway. It drives two transports: the install +
// service tier (apt/dpkg + a systemd unit) over SSH, and the gateway config tier
// (backend providers, model routes, virtual keys, gateway-wide settings) over
// Bifrost's HTTP config API. It is the consumer-side realizer of the netbox-ai
// model catalog + gateway routing: at the tofu/ consumer layer a module maps
// netbox-ai objects (ModelCatalog/ModelVariant, InferenceDeployment's backing
// ServiceInstance, GatewayRoute/GatewayRouteTarget) onto these resources.
//
// Secrets — the gateway admin/API token and per-provider upstream API keys — are
// ephemeral/write-only, injected at apply from OpenBao and NEVER stored in state.
// SSH auth is key/cert only.
package provider

import (
	"context"
	"time"

	"github.com/JamesonRGrieve/tofu-bifrost/internal/bifrost"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = (*bifrostProvider)(nil)

// New returns the provider factory for a given version.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &bifrostProvider{version: version} }
}

type bifrostProvider struct {
	version string
}

type providerModel struct {
	Host        types.String `tfsdk:"host"`
	Port        types.Int64  `tfsdk:"port"`
	Scheme      types.String `tfsdk:"scheme"`
	Token       types.String `tfsdk:"token"`
	BindHost    types.String `tfsdk:"bind_host"`
	SSHHost     types.String `tfsdk:"ssh_host"`
	SSHPort     types.Int64  `tfsdk:"ssh_port"`
	SSHUser     types.String `tfsdk:"ssh_user"`
	SSHKeyFile  types.String `tfsdk:"ssh_key_file"`
	SSHKeyPEM   types.String `tfsdk:"ssh_key_pem"`
	HTTPTimeout types.Int64  `tfsdk:"http_timeout"`
	SSHTimeout  types.Int64  `tfsdk:"ssh_timeout"`
}

func (p *bifrostProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	// Single-token type name → resources are `bifrost_*` (source address
	// jamesonrgrieve/bifrost).
	resp.TypeName = "bifrost"
	resp.Version = p.version
}

func (p *bifrostProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Native provider for the Bifrost LLM gateway: install/version + systemd service over " +
			"SSH, and gateway configuration (backend providers, model routes, virtual keys, gateway-wide settings) " +
			"over Bifrost's HTTP config API. At the consumer layer it realizes the netbox-ai model catalog + gateway " +
			"routing; the gateway token and upstream API keys are injected from OpenBao at apply and never stored in state.",
		Attributes: map[string]schema.Attribute{
			"host": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "Bifrost host address (host or host:port), no scheme. Used for the HTTP config " +
					"API and (unless `ssh_host` overrides) as the SSH target for the install/service tier.",
			},
			"port": schema.Int64Attribute{
				Optional: true,
				MarkdownDescription: "Bifrost HTTP config-API port — the value the running `bifrost-http` was launched " +
					"with via its `-port` flag (default 8080). NOTE: bifrost-http ignores the BIFROST_PORT env var, so " +
					"this MUST match the `-port` the service actually runs with (owned by `bifrost_package`).",
			},
			"scheme": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "HTTP scheme for the config API, `http` (default) or `https`.",
			},
			"token": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				MarkdownDescription: "Bearer token for the gateway config API (gateway admin key). Injected from OpenBao " +
					"at apply; never stored in state.",
			},
			"bind_host": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Declared gateway bind host (BIFROST_HOST) inherited by `bifrost_package` and " +
					"`bifrost_config` when they omit it. Default `0.0.0.0`.",
			},
			"ssh_host": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "SSH target for the install/service tier when it differs from `host` (default: `host`).",
			},
			"ssh_port": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "SSH port (default: the port in the SSH host, else 22).",
			},
			"ssh_user": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "SSH user (default `root`).",
			},
			"ssh_key_file": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Path to an SSH identity file (`ssh -i`). When empty, ssh_config/agent is used.",
			},
			"ssh_key_pem": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				MarkdownDescription: "SSH private-key material (e.g. an OpenBao-signed key). Materialized to a temp 0600 " +
					"file per call. Auth is key/cert only — never a password.",
			},
			"http_timeout": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Per-request HTTP timeout in seconds for the config API (default 30).",
			},
			"ssh_timeout": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Per-command SSH timeout in seconds for the install/service tier (default 120).",
			},
		},
	}
}

func (p *bifrostProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	port := int(cfg.Port.ValueInt64())
	if port == 0 {
		port = bifrost.DefaultPort
	}
	bindHost := cfg.BindHost.ValueString()
	if bindHost == "" {
		bindHost = bifrost.DefaultBindHost
	}

	http := bifrost.NewClient(bifrost.Config{
		Host:    cfg.Host.ValueString(),
		Port:    port,
		Scheme:  cfg.Scheme.ValueString(),
		Token:   cfg.Token.ValueString(),
		Timeout: secondsOrZero(cfg.HTTPTimeout),
	})

	sshHost := cfg.SSHHost.ValueString()
	if sshHost == "" {
		sshHost = cfg.Host.ValueString()
	}
	ssh := bifrost.NewSSHClient(bifrost.SSHConfig{
		Host:    sshHost,
		Port:    int(cfg.SSHPort.ValueInt64()),
		User:    cfg.SSHUser.ValueString(),
		KeyFile: cfg.SSHKeyFile.ValueString(),
		KeyPEM:  cfg.SSHKeyPEM.ValueString(),
		Timeout: secondsOrZero(cfg.SSHTimeout),
	})

	client := &providerClient{HTTP: http, Exec: ssh, Port: port, BindHost: bindHost}
	resp.ResourceData = client
	resp.DataSourceData = client
}

func (p *bifrostProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewPackageResource,
		NewConfigResource,
		NewBackendProviderResource,
		NewModelRouteResource,
		NewVirtualKeyResource,
	}
}

func (p *bifrostProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}

// secondsOrZero converts an optional seconds Int64 attribute to a Duration (0
// when null/unknown/non-positive, so the transport applies its own default).
func secondsOrZero(v types.Int64) time.Duration {
	if v.IsNull() || v.IsUnknown() || v.ValueInt64() <= 0 {
		return 0
	}
	return time.Duration(v.ValueInt64()) * time.Second
}
