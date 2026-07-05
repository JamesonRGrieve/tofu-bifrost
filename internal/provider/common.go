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
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// providerClient is the shared per-provider state handed to every resource: the
// HTTP config-API client (config/providers/routes/virtual-keys), the SSH executor
// (install/service), and the declared bind host + `-port` value so the
// install/service tier launches bifrost-http on the port the HTTP client targets.
type providerClient struct {
	HTTP     *bifrost.Client
	Exec     bifrost.Executor
	Port     int
	BindHost string
}

// planGetter, attrGetter, and stateSetter abstract the request/response plumbing
// so a resource's Create and Update can share one apply routine. tfsdk.Plan,
// tfsdk.Config, and *tfsdk.State satisfy them respectively.
type planGetter interface {
	Get(ctx context.Context, target interface{}) diag.Diagnostics
}

type attrGetter interface {
	GetAttribute(ctx context.Context, p path.Path, target interface{}) diag.Diagnostics
}

type stateSetter interface {
	Set(ctx context.Context, val interface{}) diag.Diagnostics
}

// configureClient extracts the shared *providerClient from a resource Configure
// request, adding a diagnostic on a type mismatch. Returns nil before the
// provider is configured (ProviderData nil), which callers treat as "skip".
func configureClient(req resource.ConfigureRequest, resp *resource.ConfigureResponse) *providerClient {
	if req.ProviderData == nil {
		return nil
	}
	client, ok := req.ProviderData.(*providerClient)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data",
			fmt.Sprintf("expected *providerClient, got %T", req.ProviderData))
		return nil
	}
	return client
}

// stringOr returns the attribute value, or def when it is null/unknown/empty.
func stringOr(v types.String, def string) string {
	if v.IsNull() || v.IsUnknown() || v.ValueString() == "" {
		return def
	}
	return v.ValueString()
}

// writeOnlyString reads a write-only/sensitive attribute from Config (not plan or
// state), returning "" when absent. Used for the gateway token and upstream API
// keys, which are injected at apply from OpenBao and never persisted.
func writeOnlyString(ctx context.Context, config attrGetter, attr string, diags *diag.Diagnostics) string {
	var v types.String
	diags.Append(config.GetAttribute(ctx, path.Root(attr), &v)...)
	if v.IsNull() || v.IsUnknown() {
		return ""
	}
	return v.ValueString()
}

// stringListValues extracts a []string from a types.List (null/unknown → nil).
func stringListValues(ctx context.Context, l types.List, diags *diag.Diagnostics) []string {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	var out []string
	diags.Append(l.ElementsAs(ctx, &out, false)...)
	return out
}

// mapStringValues extracts a map[string]string from a types.Map (null/unknown →
// empty).
func mapStringValues(ctx context.Context, m types.Map, diags *diag.Diagnostics) map[string]string {
	out := map[string]string{}
	if m.IsNull() || m.IsUnknown() {
		return out
	}
	diags.Append(m.ElementsAs(ctx, &out, false)...)
	return out
}

// mapKeys returns the declared keys of a types.Map (null/unknown → nil).
func mapKeys(ctx context.Context, m types.Map, diags *diag.Diagnostics) []string {
	vals := mapStringValues(ctx, m, diags)
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	return keys
}

// optionalString maps a device value back to an Optional attribute: an empty
// value becomes Null so an unmanaged/omitted field stays 0-diff.
func optionalString(v string) types.String {
	if v == "" {
		return types.StringNull()
	}
	return types.StringValue(v)
}

// optionalInt64 maps a device value back to an Optional Int64: a zero value
// becomes Null so an omitted field stays 0-diff.
func optionalInt64(v int) types.Int64 {
	if v == 0 {
		return types.Int64Null()
	}
	return types.Int64Value(int64(v))
}

// unwrapObject returns the inner object of a single-key JSON envelope
// (`{"provider":{…}}` → `{…}`), or raw unchanged when it is already a bare object
// or not a single-key wrapper. Bifrost's read shape is confirmation-pending
// (DESIGN.md), so parsers tolerate either form. Pure.
func unwrapObject(raw []byte) []byte {
	var env map[string]json.RawMessage
	if json.Unmarshal(raw, &env) != nil || len(env) != 1 {
		return raw
	}
	for _, inner := range env {
		var probe map[string]json.RawMessage
		if json.Unmarshal(inner, &probe) == nil {
			return inner
		}
	}
	return raw
}
