// SPDX-License-Identifier: AGPL-3.0-or-later

package provider

import (
	"context"
	"fmt"

	"github.com/JamesonRGrieve/tofu-bifrost/internal/bifrost"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// bifrost_package installs/upgrades the bifrost package (apt) and renders +
// (re)starts its systemd service over SSH — the tier with no HTTP surface. The
// listen port is rendered into the unit's ExecStart as the `-port` flag (the
// binary IGNORES BIFROST_PORT); the bind host is a BIFROST_HOST Environment line.
// The port defaults to the provider `port` (the value the HTTP config client
// targets), so the gateway is launched on the port the config tier talks to.
// Imports to 0-diff: Read reflects the installed version + service state.
var (
	_ resource.Resource                = (*packageResource)(nil)
	_ resource.ResourceWithConfigure   = (*packageResource)(nil)
	_ resource.ResourceWithImportState = (*packageResource)(nil)
)

// NewPackageResource constructs the bifrost_package resource.
func NewPackageResource() resource.Resource { return &packageResource{} }

type packageResource struct {
	client *providerClient
}

type packageModel struct {
	ID               types.String `tfsdk:"id"`
	PackageName      types.String `tfsdk:"package_name"`
	Version          types.String `tfsdk:"version"`
	ServiceName      types.String `tfsdk:"service_name"`
	Binary           types.String `tfsdk:"binary"`
	BindHost         types.String `tfsdk:"bind_host"`
	Port             types.Int64  `tfsdk:"port"`
	User             types.String `tfsdk:"user"`
	ExtraArgs        types.List   `tfsdk:"extra_args"`
	InstalledVersion types.String `tfsdk:"installed_version"`
	ServiceActive    types.Bool   `tfsdk:"service_active"`
}

func (r *packageResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_package"
}

func (r *packageResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Bifrost install (apt) + systemd service over SSH. The port is rendered as the `-port` " +
			"flag (BIFROST_PORT env is ignored by bifrost-http); the bind host as BIFROST_HOST.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"package_name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "APT package name (default `" + bifrost.DefaultPackageName + "`).",
			},
			"version": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Target package version (`pkg=version`). Omit to install/track the latest candidate.",
			},
			"service_name": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "systemd service name (default `" + bifrost.DefaultServiceName + "`).",
			},
			"binary": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "bifrost-http binary path (default `" + bifrost.DefaultBinaryPath + "`).",
			},
			"bind_host": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Bind host (BIFROST_HOST). Defaults to the provider `bind_host`, else `" + bifrost.DefaultBindHost + "`.",
			},
			"port": schema.Int64Attribute{
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
				MarkdownDescription: "Listen port rendered as the `-port` flag. Defaults to the provider `port` so the " +
					"gateway serves on the port the HTTP config client targets. BIFROST_PORT env is never used.",
			},
			"user": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "systemd unit `User=` (default `root`).",
			},
			"extra_args": schema.ListAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Extra bifrost-http flags appended to ExecStart after `-port`.",
			},
			"installed_version": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The version reported by `dpkg-query` after apply/refresh.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"service_active": schema.BoolAttribute{
				Computed:            true,
				MarkdownDescription: "Whether `systemctl is-active` reports the service as active.",
			},
		},
	}
}

func (r *packageResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req, resp)
}

// pkgSpec resolves the model (with provider + package defaults applied) to the
// plain install/service parameters the SSH orchestration consumes. Pure.
func (r *packageResource) pkgSpec(ctx context.Context, m packageModel, diags *diag.Diagnostics) packageParams {
	bindDefault := bifrost.DefaultBindHost
	port := bifrost.DefaultPort
	if r.client != nil {
		if r.client.BindHost != "" {
			bindDefault = r.client.BindHost
		}
		if r.client.Port != 0 {
			port = r.client.Port
		}
	}
	if !m.Port.IsNull() && !m.Port.IsUnknown() && m.Port.ValueInt64() > 0 {
		port = int(m.Port.ValueInt64())
	}
	return packageParams{
		PackageName: stringOr(m.PackageName, bifrost.DefaultPackageName),
		Version:     m.Version.ValueString(),
		ServiceName: stringOr(m.ServiceName, bifrost.DefaultServiceName),
		Binary:      stringOr(m.Binary, bifrost.DefaultBinaryPath),
		BindHost:    stringOr(m.BindHost, bindDefault),
		Port:        port,
		User:        m.User.ValueString(),
		ExtraArgs:   stringListValues(ctx, m.ExtraArgs, diags),
	}
}

func (r *packageResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.write(ctx, &req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *packageResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.write(ctx, &req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *packageResource) write(ctx context.Context, plan planGetter, state stateSetter, diags *diag.Diagnostics) {
	var m packageModel
	diags.Append(plan.Get(ctx, &m)...)
	if diags.HasError() {
		return
	}
	params := r.pkgSpec(ctx, m, diags)
	installed := ""
	active := false
	if r.client != nil && r.client.Exec != nil {
		if err := applyPackage(r.client.Exec, params); err != nil {
			diags.AddError("Bifrost package apply failed", err.Error())
			return
		}
		v, a, err := readPackage(r.client.Exec, params.PackageName, params.ServiceName)
		if err != nil {
			diags.AddError("Bifrost package refresh failed", err.Error())
			return
		}
		installed, active = v, a
	}
	m.Port = types.Int64Value(int64(params.Port))
	m.InstalledVersion = types.StringValue(installed)
	m.ServiceActive = types.BoolValue(active)
	m.ID = types.StringValue(params.ServiceName)
	diags.Append(state.Set(ctx, &m)...)
}

func (r *packageResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m packageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.client == nil || r.client.Exec == nil {
		return
	}
	params := r.pkgSpec(ctx, m, &resp.Diagnostics)
	v, active, err := readPackage(r.client.Exec, params.PackageName, params.ServiceName)
	if err != nil {
		resp.Diagnostics.AddError("Bifrost package read failed", err.Error())
		return
	}
	m.Port = types.Int64Value(int64(params.Port))
	m.InstalledVersion = types.StringValue(v)
	m.ServiceActive = types.BoolValue(active)
	m.ID = types.StringValue(params.ServiceName)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Delete is a no-op: uninstalling the gateway package/service is destructive and
// out of scope; the resource simply stops managing it.
func (r *packageResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}

func (r *packageResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import id is the systemd service name.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("service_name"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// ---------------------------------------------------------------------------
// SSH orchestration — pure over an injected Executor (the test seam), so the
// install/service logic is exercised without ever contacting a host.
// ---------------------------------------------------------------------------

// packageParams is the resolved install/service intent for the SSH tier.
type packageParams struct {
	PackageName string
	Version     string
	ServiceName string
	Binary      string
	BindHost    string
	Port        int
	User        string
	ExtraArgs   []string
}

// installNeeded decides whether an apt install/upgrade runs: a pinned version
// installs when it differs from the current; an unpinned target installs only
// when the package is absent (never chases the latest on every apply). Pure.
func installNeeded(current, desired string) bool {
	if desired != "" {
		return desired != current
	}
	return current == ""
}

// applyPackage installs/upgrades the package if needed, writes the systemd unit,
// reloads systemd, and enables + restarts the service (a full restart, required
// to pick up a new binary or a changed `-port`).
func applyPackage(exec bifrost.Executor, p packageParams) error {
	current, err := currentVersion(exec, p.PackageName)
	if err != nil {
		return err
	}
	if installNeeded(current, p.Version) {
		if _, err := exec.Run(bifrost.AptInstallCmd(p.PackageName, p.Version), nil); err != nil {
			return fmt.Errorf("apt install %s: %w", p.PackageName, err)
		}
	}
	unit := bifrost.RenderUnit(bifrost.ServiceSpec{
		ServiceName: p.ServiceName,
		Binary:      p.Binary,
		BindHost:    p.BindHost,
		Port:        p.Port,
		User:        p.User,
		ExtraArgs:   p.ExtraArgs,
	})
	if _, err := exec.Run(bifrost.WriteFileCmd(bifrost.UnitPath(p.ServiceName)), []byte(unit)); err != nil {
		return fmt.Errorf("write unit %s: %w", p.ServiceName, err)
	}
	if _, err := exec.Run(bifrost.DaemonReloadCmd(), nil); err != nil {
		return fmt.Errorf("daemon-reload: %w", err)
	}
	if _, err := exec.Run(bifrost.EnableNowCmd(p.ServiceName), nil); err != nil {
		return fmt.Errorf("enable %s: %w", p.ServiceName, err)
	}
	if _, err := exec.Run(bifrost.RestartCmd(p.ServiceName), nil); err != nil {
		return fmt.Errorf("restart %s: %w", p.ServiceName, err)
	}
	return nil
}

// readPackage reports the installed package version and whether the service is
// active.
func readPackage(exec bifrost.Executor, pkg, service string) (version string, active bool, err error) {
	version, err = currentVersion(exec, pkg)
	if err != nil {
		return "", false, err
	}
	out, err := exec.Run(bifrost.IsActiveCmd(service), nil)
	if err != nil {
		return "", false, fmt.Errorf("is-active %s: %w", service, err)
	}
	return version, bifrost.ServiceIsActive(string(out)), nil
}

// currentVersion runs dpkg-query and normalizes the installed version ("" absent).
func currentVersion(exec bifrost.Executor, pkg string) (string, error) {
	out, err := exec.Run(bifrost.DpkgQueryCmd(pkg), nil)
	if err != nil {
		return "", fmt.Errorf("dpkg-query %s: %w", pkg, err)
	}
	return bifrost.ParseDpkgVersion(string(out)), nil
}
