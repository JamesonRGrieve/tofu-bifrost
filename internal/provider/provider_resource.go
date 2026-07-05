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

// bifrost_provider manages a Bifrost backend upstream (a served LLM endpoint —
// vLLM/SGLang/Ollama/OpenAI-compatible): name/type/base_url/weight over the HTTP
// config API. The upstream `api_key` is WRITE-ONLY (injected from OpenBao at
// apply, written via the separate keys sub-resource, never stored in state).
// Imports to 0-diff from an existing provider.
var (
	_ resource.Resource                = (*backendProviderResource)(nil)
	_ resource.ResourceWithConfigure   = (*backendProviderResource)(nil)
	_ resource.ResourceWithImportState = (*backendProviderResource)(nil)
)

// NewBackendProviderResource constructs the bifrost_provider resource.
func NewBackendProviderResource() resource.Resource { return &backendProviderResource{} }

type backendProviderResource struct {
	client *providerClient
}

type backendProviderModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	Type      types.String `tfsdk:"type"`
	BaseURL   types.String `tfsdk:"base_url"`
	Weight    types.Int64  `tfsdk:"weight"`
	APIKey    types.String `tfsdk:"api_key"`
	KeyModels types.List   `tfsdk:"key_models"`
}

func (r *backendProviderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_provider"
}

func (r *backendProviderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A Bifrost backend upstream (served LLM endpoint). Maps a netbox-ai InferenceDeployment's " +
			"backing ServiceInstance (a vLLM/SGLang/Ollama endpoint) to a Bifrost backend with a base_url and type.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Stable provider key (e.g. `vllm-coder`). Forces replacement when changed.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"type": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Backend type: `openai`, `ollama`, `vllm`, `anthropic`, … (Bifrost provider type).",
			},
			"base_url": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Upstream base URL of the served endpoint.",
			},
			"weight": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Relative weight for load balancing among providers (omit for the backend default).",
			},
			"api_key": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
				MarkdownDescription: "Upstream API key. WRITE-ONLY: injected from OpenBao at apply and written via the " +
					"per-provider keys sub-resource; NEVER stored in state. Omit for a no-auth backend (vLLM/Ollama/local).",
			},
			"key_models": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				MarkdownDescription: "Served model names the key is scoped to (empty → all). Setting this (even without " +
					"an `api_key`) writes a scoped no-auth key.",
			},
		},
	}
}

func (r *backendProviderResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req, resp)
}

// backendSpec projects the model to the pure ProviderSpec builder input.
func backendSpec(m backendProviderModel) bifrost.ProviderSpec {
	return bifrost.ProviderSpec{
		Name:    m.Name.ValueString(),
		Type:    m.Type.ValueString(),
		BaseURL: m.BaseURL.ValueString(),
		Weight:  int(m.Weight.ValueInt64()),
	}
}

func (r *backendProviderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.write(ctx, &req.Plan, &req.Config, &resp.State, true, &resp.Diagnostics)
}

func (r *backendProviderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.write(ctx, &req.Plan, &req.Config, &resp.State, false, &resp.Diagnostics)
}

func (r *backendProviderResource) write(ctx context.Context, plan planGetter, config attrGetter, state stateSetter, create bool, diags *diag.Diagnostics) {
	var m backendProviderModel
	diags.Append(plan.Get(ctx, &m)...)
	if diags.HasError() {
		return
	}
	apiKey := writeOnlyString(ctx, config, "api_key", diags)
	models := stringListValues(ctx, m.KeyModels, diags)
	if r.client != nil && r.client.HTTP != nil {
		if err := applyBackendProvider(r.client.HTTP, backendSpec(m), apiKey, models, create); err != nil {
			diags.AddError("Bifrost provider apply failed", err.Error())
			return
		}
	}
	m.ID = types.StringValue(m.Name.ValueString())
	diags.Append(state.Set(ctx, &m)...)
}

func (r *backendProviderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m backendProviderModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.client == nil || r.client.HTTP == nil {
		return
	}
	spec, found, err := readBackendProvider(r.client.HTTP, m.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Bifrost provider read failed", err.Error())
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	m.Type = types.StringValue(spec.Type)
	// Only reconcile optional fields that are managed (declared), so an omitted
	// field imports to 0-diff instead of churning to a device default.
	if !m.BaseURL.IsNull() || spec.BaseURL != "" {
		m.BaseURL = optionalString(spec.BaseURL)
	}
	if !m.Weight.IsNull() || spec.Weight > 0 {
		m.Weight = optionalInt64(spec.Weight)
	}
	m.ID = types.StringValue(m.Name.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *backendProviderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var m backendProviderModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if r.client == nil || r.client.HTTP == nil {
		return
	}
	if err := deleteBackendProvider(r.client.HTTP, m.Name.ValueString()); err != nil {
		resp.Diagnostics.AddError("Bifrost provider delete failed", err.Error())
	}
}

func (r *backendProviderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Import id is the provider name.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// ---------------------------------------------------------------------------
// HTTP orchestration — pure over an injected *bifrost.Client (its Doer is the
// test seam), so create/read/update/delete are exercised without a live gateway.
// ---------------------------------------------------------------------------

// applyBackendProvider creates (POST collection) or updates (PUT by name) a
// backend provider, then writes the upstream key when one is supplied or scoped.
func applyBackendProvider(c *bifrost.Client, spec bifrost.ProviderSpec, apiKey string, models []string, create bool) error {
	body, err := bifrost.BuildProviderBody(spec)
	if err != nil {
		return fmt.Errorf("build provider body: %w", err)
	}
	if create {
		if _, err := c.Post(bifrost.ProvidersPath(), body); err != nil {
			return fmt.Errorf("create provider: %w", err)
		}
	} else {
		if _, err := c.Put(bifrost.ProviderPath(spec.Name), body); err != nil {
			return fmt.Errorf("update provider: %w", err)
		}
	}
	if apiKey != "" || len(models) > 0 {
		keyBody, err := bifrost.BuildProviderKeyBody(apiKey, models)
		if err != nil {
			return fmt.Errorf("build provider key body: %w", err)
		}
		if _, err := c.Post(bifrost.ProviderKeysPath(spec.Name), keyBody); err != nil {
			return fmt.Errorf("set provider key: %w", err)
		}
	}
	return nil
}

// readBackendProvider fetches a backend provider and parses it to a ProviderSpec.
// A 404 yields found=false so the caller removes it from state.
func readBackendProvider(c *bifrost.Client, name string) (bifrost.ProviderSpec, bool, error) {
	raw, err := c.Get(bifrost.ProviderPath(name))
	if err != nil {
		if bifrost.NotFound(err) {
			return bifrost.ProviderSpec{}, false, nil
		}
		return bifrost.ProviderSpec{}, false, fmt.Errorf("read provider: %w", err)
	}
	spec, err := parseProviderBody(raw)
	if err != nil {
		return bifrost.ProviderSpec{}, false, err
	}
	return spec, true, nil
}

// deleteBackendProvider removes a backend provider, tolerating an already-absent
// one.
func deleteBackendProvider(c *bifrost.Client, name string) error {
	if _, err := c.Delete(bifrost.ProviderPath(name)); err != nil {
		if bifrost.NotFound(err) {
			return nil
		}
		return fmt.Errorf("delete provider: %w", err)
	}
	return nil
}

// parseProviderBody parses a device provider object (bare or single-key
// enveloped) into a ProviderSpec. Pure — unit-tested.
func parseProviderBody(raw []byte) (bifrost.ProviderSpec, error) {
	obj := unwrapObject(raw)
	var p struct {
		Name    string `json:"name"`
		Type    string `json:"type"`
		BaseURL string `json:"base_url"`
		Weight  int    `json:"weight"`
	}
	if err := json.Unmarshal(obj, &p); err != nil {
		return bifrost.ProviderSpec{}, fmt.Errorf("parse provider body: %w", err)
	}
	return bifrost.ProviderSpec{Name: p.Name, Type: p.Type, BaseURL: p.BaseURL, Weight: p.Weight}, nil
}
