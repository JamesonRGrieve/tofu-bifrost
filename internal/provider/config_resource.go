// SPDX-License-Identifier: AGPL-3.0-or-later

package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/JamesonRGrieve/tofu-bifrost/internal/bifrost"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// bifrost_config manages gateway-wide settings over the HTTP config API,
// MANAGE-DECLARED-ONLY: only the keys this resource declares (bind_host, port,
// log_level, plus the generic `settings` map) are PUT and reconciled, so
// unmanaged gateway config is never clobbered and a declared subset imports to
// 0-diff. The RUNNING bind host/port are owned by `bifrost_package`'s systemd
// unit (BIFROST_HOST env + `-port` flag; BIFROST_PORT is ignored) — the values
// here are the declared intent PUT to the config document.
var (
	_ resource.Resource                = (*configResource)(nil)
	_ resource.ResourceWithConfigure   = (*configResource)(nil)
	_ resource.ResourceWithImportState = (*configResource)(nil)
)

// NewConfigResource constructs the bifrost_config resource.
func NewConfigResource() resource.Resource { return &configResource{} }

// configResourceID is the fixed id of the gateway-config singleton.
const configResourceID = "config"

type configResource struct {
	client *providerClient
}

type configModel struct {
	ID       types.String `tfsdk:"id"`
	BindHost types.String `tfsdk:"bind_host"`
	Port     types.Int64  `tfsdk:"port"`
	LogLevel types.String `tfsdk:"log_level"`
	Settings types.Map    `tfsdk:"settings"`
}

func (r *configResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_config"
}

func (r *configResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Gateway-wide Bifrost settings, manage-declared-only. Only declared keys are sent and " +
			"reconciled; unmanaged config is never clobbered.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"bind_host": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Declared bind host (enforced at launch via BIFROST_HOST by `bifrost_package`). " +
					"Recorded in the config document.",
			},
			"port": schema.Int64Attribute{
				Optional: true,
				MarkdownDescription: "Declared listen port (enforced at launch via the `-port` flag; BIFROST_PORT is " +
					"IGNORED by bifrost-http). Recorded in the config document.",
			},
			"log_level": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Gateway log level (e.g. `info`, `warn`).",
			},
			"settings": schema.MapAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Additional declared gateway settings as name→value strings (defaults, toggles).",
			},
		},
	}
}

func (r *configResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req, resp)
}

// configSpec projects the model to the pure ConfigSpec builder input, inheriting
// the provider bind host when unset.
func configSpec(ctx context.Context, m configModel, bindDefault string, diags *diag.Diagnostics) bifrost.ConfigSpec {
	settings := map[string]any{}
	for k, v := range mapStringValues(ctx, m.Settings, diags) {
		settings[k] = v
	}
	return bifrost.ConfigSpec{
		BindHost: stringOr(m.BindHost, bindDefault),
		Port:     int(m.Port.ValueInt64()),
		LogLevel: m.LogLevel.ValueString(),
		Settings: settings,
	}
}

func (r *configResource) bindDefault() string {
	if r.client == nil {
		return ""
	}
	return r.client.BindHost
}

func (r *configResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.write(ctx, &req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *configResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.write(ctx, &req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *configResource) write(ctx context.Context, plan planGetter, state stateSetter, diags *diag.Diagnostics) {
	var m configModel
	diags.Append(plan.Get(ctx, &m)...)
	if diags.HasError() {
		return
	}
	spec := configSpec(ctx, m, r.bindDefault(), diags)
	if diags.HasError() {
		return
	}
	if r.client != nil && r.client.HTTP != nil {
		if err := putGatewayConfig(r.client.HTTP, spec); err != nil {
			diags.AddError("Bifrost config apply failed", err.Error())
			return
		}
	}
	m.ID = types.StringValue(configResourceID)
	diags.Append(state.Set(ctx, &m)...)
}

func (r *configResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m configModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.client == nil || r.client.HTTP == nil {
		return
	}
	raw, err := r.client.HTTP.Get(bifrost.ConfigPath())
	if err != nil {
		if bifrost.NotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Bifrost config read failed", err.Error())
		return
	}
	// Subset refresh: only declared keys are reconciled from the live document.
	declaredSettings := mapKeys(ctx, m.Settings, &resp.Diagnostics)
	live, err := projectGatewayConfig(raw, declaredSettings)
	if err != nil {
		resp.Diagnostics.AddError("Bifrost config parse failed", err.Error())
		return
	}
	if !m.BindHost.IsNull() && live.bindHost != "" {
		m.BindHost = types.StringValue(live.bindHost)
	}
	if !m.LogLevel.IsNull() && live.logLevel != "" {
		m.LogLevel = types.StringValue(live.logLevel)
	}
	if !m.Port.IsNull() && live.port > 0 {
		m.Port = types.Int64Value(int64(live.port))
	}
	if !m.Settings.IsNull() {
		mv, d := types.MapValueFrom(ctx, types.StringType, live.settings)
		resp.Diagnostics.Append(d...)
		m.Settings = mv
	}
	m.ID = types.StringValue(configResourceID)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

// Delete is a no-op: gateway settings persist; the resource stops managing them.
func (r *configResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}

func (r *configResource) ImportState(ctx context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// The gateway config is a singleton; the import id is ignored.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), configResourceID)...)
}

// ---------------------------------------------------------------------------
// HTTP orchestration + pure projection.
// ---------------------------------------------------------------------------

// putGatewayConfig PUTs the declared gateway config document.
func putGatewayConfig(c *bifrost.Client, spec bifrost.ConfigSpec) error {
	body, err := bifrost.BuildConfigBody(spec)
	if err != nil {
		return fmt.Errorf("build config body: %w", err)
	}
	if _, err := c.Put(bifrost.ConfigPath(), body); err != nil {
		return fmt.Errorf("apply config: %w", err)
	}
	return nil
}

// liveConfig is the projected subset of the live gateway config document.
type liveConfig struct {
	bindHost string
	logLevel string
	port     int
	settings map[string]string
}

// projectGatewayConfig reads back the live config document and projects it to the
// declared keys: the typed fields plus the given declared setting keys (each as a
// scalar/compact string). Pure — unit-tested; this is the manage-declared-only
// read that keeps a declared subset at 0-diff.
func projectGatewayConfig(raw []byte, declaredSettings []string) (liveConfig, error) {
	obj := unwrapObject(raw)
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(obj, &doc); err != nil {
		return liveConfig{}, fmt.Errorf("parse config document: %w", err)
	}
	out := liveConfig{settings: map[string]string{}}
	_ = json.Unmarshal(doc["bind_host"], &out.bindHost)
	_ = json.Unmarshal(doc["log_level"], &out.logLevel)
	_ = json.Unmarshal(doc["port"], &out.port)
	for _, k := range declaredSettings {
		if v, ok := doc[k]; ok {
			out.settings[k] = rawScalar(v)
		}
	}
	return out, nil
}

// rawScalar reduces a raw JSON value to a comparable string: a JSON string yields
// its contents, anything else its compact literal (so declared `"true"` matches a
// device `true`, and a number matches its digits).
func rawScalar(r json.RawMessage) string {
	var s string
	if json.Unmarshal(r, &s) == nil {
		return s
	}
	return string(r)
}
