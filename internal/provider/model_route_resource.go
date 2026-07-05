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

// bifrost_model_route maps a public model alias to a concrete target
// provider/model with routing params — netbox-ai's GatewayRoute + its ordered
// GatewayRouteTargets. Imports to 0-diff from an existing route. Its id is
// `<provider>/<alias>`, so one alias can fan out to several providers as distinct
// resources.
var (
	_ resource.Resource                = (*modelRouteResource)(nil)
	_ resource.ResourceWithConfigure   = (*modelRouteResource)(nil)
	_ resource.ResourceWithImportState = (*modelRouteResource)(nil)
)

// NewModelRouteResource constructs the bifrost_model_route resource.
func NewModelRouteResource() resource.Resource { return &modelRouteResource{} }

type modelRouteResource struct {
	client *providerClient
}

type modelRouteModel struct {
	ID             types.String `tfsdk:"id"`
	ModelAlias     types.String `tfsdk:"model_alias"`
	TargetProvider types.String `tfsdk:"target_provider"`
	TargetModel    types.String `tfsdk:"target_model"`
	Weight         types.Int64  `tfsdk:"weight"`
	Order          types.Int64  `tfsdk:"order"`
	Params         types.Map    `tfsdk:"params"`
}

func (r *modelRouteResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_model_route"
}

func (r *modelRouteResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Bifrost model route: a public model alias resolved to a target backend provider and " +
			"model, plus routing params. Realizes a netbox-ai GatewayRoute/GatewayRouteTarget.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Resource id — `<target_provider>/<model_alias>`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"model_alias": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Public model name clients request. Forces replacement when changed.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"target_provider": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Backend provider name the alias resolves to (a `bifrost_provider.name`). Forces replacement.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"target_model": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Model name the target provider serves.",
			},
			"weight": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Relative weight among equal-order targets (omit for the default).",
			},
			"order": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Selection order; lower is preferred (omit for the default).",
			},
			"params": schema.MapAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Extra routing params (e.g. `max_model_len`, parallelism) as name→value strings.",
			},
		},
	}
}

func (r *modelRouteResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req, resp)
}

// routeSpec projects the model to the pure RouteSpec builder input.
func routeSpec(ctx context.Context, m modelRouteModel, diags *diag.Diagnostics) bifrost.RouteSpec {
	params := map[string]any{}
	for k, v := range mapStringValues(ctx, m.Params, diags) {
		params[k] = v
	}
	return bifrost.RouteSpec{
		ModelAlias:     m.ModelAlias.ValueString(),
		TargetProvider: m.TargetProvider.ValueString(),
		TargetModel:    m.TargetModel.ValueString(),
		Weight:         int(m.Weight.ValueInt64()),
		Order:          int(m.Order.ValueInt64()),
		Params:         params,
	}
}

func (r *modelRouteResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.write(ctx, &req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *modelRouteResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.write(ctx, &req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *modelRouteResource) write(ctx context.Context, plan planGetter, state stateSetter, diags *diag.Diagnostics) {
	var m modelRouteModel
	diags.Append(plan.Get(ctx, &m)...)
	if diags.HasError() {
		return
	}
	spec := routeSpec(ctx, m, diags)
	if diags.HasError() {
		return
	}
	if r.client != nil && r.client.HTTP != nil {
		if err := putModelRoute(r.client.HTTP, spec); err != nil {
			diags.AddError("Bifrost route apply failed", err.Error())
			return
		}
	}
	m.ID = types.StringValue(bifrost.RouteID(spec.TargetProvider, spec.ModelAlias))
	diags.Append(state.Set(ctx, &m)...)
}

func (r *modelRouteResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m modelRouteModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.client == nil || r.client.HTTP == nil {
		return
	}
	spec, found, err := readModelRoute(r.client.HTTP, m.ModelAlias.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Bifrost route read failed", err.Error())
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	m.TargetProvider = types.StringValue(spec.TargetProvider)
	m.TargetModel = types.StringValue(spec.TargetModel)
	if !m.Weight.IsNull() || spec.Weight > 0 {
		m.Weight = optionalInt64(spec.Weight)
	}
	if !m.Order.IsNull() || spec.Order > 0 {
		m.Order = optionalInt64(spec.Order)
	}
	m.ID = types.StringValue(bifrost.RouteID(spec.TargetProvider, spec.ModelAlias))
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *modelRouteResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m modelRouteModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.client == nil || r.client.HTTP == nil {
		return
	}
	if err := deleteModelRoute(r.client.HTTP, m.ModelAlias.ValueString()); err != nil {
		resp.Diagnostics.AddError("Bifrost route delete failed", err.Error())
	}
}

func (r *modelRouteResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import id is `<target_provider>/<model_alias>`.
	provider, alias, err := bifrost.ParseRouteID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import id", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("target_provider"), provider)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("model_alias"), alias)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// ---------------------------------------------------------------------------
// HTTP orchestration — pure over an injected *bifrost.Client.
// ---------------------------------------------------------------------------

// putModelRoute upserts a route by its public alias.
func putModelRoute(c *bifrost.Client, spec bifrost.RouteSpec) error {
	body, err := bifrost.BuildRouteBody(spec)
	if err != nil {
		return fmt.Errorf("build route body: %w", err)
	}
	if _, err := c.Put(bifrost.RoutePath(spec.ModelAlias), body); err != nil {
		return fmt.Errorf("apply route: %w", err)
	}
	return nil
}

// readModelRoute fetches a route by alias and parses it to a RouteSpec.
func readModelRoute(c *bifrost.Client, alias string) (bifrost.RouteSpec, bool, error) {
	raw, err := c.Get(bifrost.RoutePath(alias))
	if err != nil {
		if bifrost.NotFound(err) {
			return bifrost.RouteSpec{}, false, nil
		}
		return bifrost.RouteSpec{}, false, fmt.Errorf("read route: %w", err)
	}
	spec, err := parseRouteBody(raw)
	if err != nil {
		return bifrost.RouteSpec{}, false, err
	}
	return spec, true, nil
}

// deleteModelRoute removes a route, tolerating an already-absent one.
func deleteModelRoute(c *bifrost.Client, alias string) error {
	if _, err := c.Delete(bifrost.RoutePath(alias)); err != nil {
		if bifrost.NotFound(err) {
			return nil
		}
		return fmt.Errorf("delete route: %w", err)
	}
	return nil
}

// parseRouteBody parses a device route object (bare or single-key enveloped)
// into a RouteSpec. Pure — unit-tested.
func parseRouteBody(raw []byte) (bifrost.RouteSpec, error) {
	obj := unwrapObject(raw)
	var rb struct {
		Model       string `json:"model"`
		Provider    string `json:"provider"`
		TargetModel string `json:"target_model"`
		Weight      int    `json:"weight"`
		Order       int    `json:"order"`
	}
	if err := json.Unmarshal(obj, &rb); err != nil {
		return bifrost.RouteSpec{}, fmt.Errorf("parse route body: %w", err)
	}
	return bifrost.RouteSpec{
		ModelAlias:     rb.Model,
		TargetProvider: rb.Provider,
		TargetModel:    rb.TargetModel,
		Weight:         rb.Weight,
		Order:          rb.Order,
	}, nil
}
