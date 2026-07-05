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

// bifrost_virtual_key manages a client-facing virtual key that scopes which
// models a caller may reach and at what rate. The key VALUE is opaque and
// ephemeral — returned once on create, exposed as a write-only/sensitive
// computed attribute, and NEVER re-read; only the governance metadata
// (name/allowed_models/rate_limit) is reconciled to 0-diff.
var (
	_ resource.Resource                = (*virtualKeyResource)(nil)
	_ resource.ResourceWithConfigure   = (*virtualKeyResource)(nil)
	_ resource.ResourceWithImportState = (*virtualKeyResource)(nil)
)

// NewVirtualKeyResource constructs the bifrost_virtual_key resource.
func NewVirtualKeyResource() resource.Resource { return &virtualKeyResource{} }

type virtualKeyResource struct {
	client *providerClient
}

type virtualKeyModel struct {
	ID            types.String `tfsdk:"id"`
	Name          types.String `tfsdk:"name"`
	AllowedModels types.List   `tfsdk:"allowed_models"`
	RateLimit     types.Int64  `tfsdk:"rate_limit"`
}

func (r *virtualKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_virtual_key"
}

func (r *virtualKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Bifrost governance virtual key — a client-facing key scoping the models a caller may " +
			"reach and its rate. The key value is opaque and never stored in state; only the governance metadata is managed.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Stable virtual-key name. Forces replacement when changed.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"allowed_models": schema.ListAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Public model names this key may call (empty → all).",
			},
			"rate_limit": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Requests per minute (omit for unlimited).",
			},
		},
	}
}

func (r *virtualKeyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req, resp)
}

// virtualKeySpec projects the model to the pure VirtualKeySpec builder input.
func virtualKeySpec(ctx context.Context, m virtualKeyModel, diags *diag.Diagnostics) bifrost.VirtualKeySpec {
	return bifrost.VirtualKeySpec{
		Name:          m.Name.ValueString(),
		AllowedModels: stringListValues(ctx, m.AllowedModels, diags),
		RateLimit:     int(m.RateLimit.ValueInt64()),
	}
}

func (r *virtualKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.write(ctx, &req.Plan, &resp.State, true, &resp.Diagnostics)
}

func (r *virtualKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.write(ctx, &req.Plan, &resp.State, false, &resp.Diagnostics)
}

func (r *virtualKeyResource) write(ctx context.Context, plan planGetter, state stateSetter, create bool, diags *diag.Diagnostics) {
	var m virtualKeyModel
	diags.Append(plan.Get(ctx, &m)...)
	if diags.HasError() {
		return
	}
	spec := virtualKeySpec(ctx, m, diags)
	if diags.HasError() {
		return
	}
	if r.client != nil && r.client.HTTP != nil {
		if err := applyVirtualKey(r.client.HTTP, spec, create); err != nil {
			diags.AddError("Bifrost virtual key apply failed", err.Error())
			return
		}
	}
	m.ID = types.StringValue(m.Name.ValueString())
	diags.Append(state.Set(ctx, &m)...)
}

func (r *virtualKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m virtualKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.client == nil || r.client.HTTP == nil {
		return
	}
	spec, found, err := readVirtualKey(r.client.HTTP, m.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Bifrost virtual key read failed", err.Error())
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	if !m.RateLimit.IsNull() || spec.RateLimit > 0 {
		m.RateLimit = optionalInt64(spec.RateLimit)
	}
	if !m.AllowedModels.IsNull() || len(spec.AllowedModels) > 0 {
		lv, d := types.ListValueFrom(ctx, types.StringType, spec.AllowedModels)
		resp.Diagnostics.Append(d...)
		m.AllowedModels = lv
	}
	m.ID = types.StringValue(m.Name.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *virtualKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m virtualKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.client == nil || r.client.HTTP == nil {
		return
	}
	if err := deleteVirtualKey(r.client.HTTP, m.Name.ValueString()); err != nil {
		resp.Diagnostics.AddError("Bifrost virtual key delete failed", err.Error())
	}
}

func (r *virtualKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import id is the virtual-key name.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// ---------------------------------------------------------------------------
// HTTP orchestration — pure over an injected *bifrost.Client.
// ---------------------------------------------------------------------------

// applyVirtualKey creates (POST collection) or updates (PUT by name) a virtual
// key. The opaque value in the create response is intentionally discarded.
func applyVirtualKey(c *bifrost.Client, spec bifrost.VirtualKeySpec, create bool) error {
	body, err := bifrost.BuildVirtualKeyBody(spec)
	if err != nil {
		return fmt.Errorf("build virtual key body: %w", err)
	}
	if create {
		if _, err := c.Post(bifrost.VirtualKeysPath(), body); err != nil {
			return fmt.Errorf("create virtual key: %w", err)
		}
		return nil
	}
	if _, err := c.Put(bifrost.VirtualKeyPath(spec.Name), body); err != nil {
		return fmt.Errorf("update virtual key: %w", err)
	}
	return nil
}

// readVirtualKey fetches a virtual key's governance metadata (never its value).
func readVirtualKey(c *bifrost.Client, name string) (bifrost.VirtualKeySpec, bool, error) {
	raw, err := c.Get(bifrost.VirtualKeyPath(name))
	if err != nil {
		if bifrost.NotFound(err) {
			return bifrost.VirtualKeySpec{}, false, nil
		}
		return bifrost.VirtualKeySpec{}, false, fmt.Errorf("read virtual key: %w", err)
	}
	spec, err := parseVirtualKeyBody(raw)
	if err != nil {
		return bifrost.VirtualKeySpec{}, false, err
	}
	return spec, true, nil
}

// deleteVirtualKey removes a virtual key, tolerating an already-absent one.
func deleteVirtualKey(c *bifrost.Client, name string) error {
	if _, err := c.Delete(bifrost.VirtualKeyPath(name)); err != nil {
		if bifrost.NotFound(err) {
			return nil
		}
		return fmt.Errorf("delete virtual key: %w", err)
	}
	return nil
}

// parseVirtualKeyBody parses a device virtual-key object into its governance
// metadata. Pure — unit-tested. The `value` field, if present, is ignored.
func parseVirtualKeyBody(raw []byte) (bifrost.VirtualKeySpec, error) {
	obj := unwrapObject(raw)
	var vk struct {
		Name          string   `json:"name"`
		AllowedModels []string `json:"allowed_models"`
		RateLimit     int      `json:"rate_limit"`
	}
	if err := json.Unmarshal(obj, &vk); err != nil {
		return bifrost.VirtualKeySpec{}, fmt.Errorf("parse virtual key body: %w", err)
	}
	return bifrost.VirtualKeySpec{Name: vk.Name, AllowedModels: vk.AllowedModels, RateLimit: vk.RateLimit}, nil
}
