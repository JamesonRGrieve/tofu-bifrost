// SPDX-License-Identifier: AGPL-3.0-or-later

package provider

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/JamesonRGrieve/tofu-bifrost/internal/bifrost"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestVirtualKeySpecFromModel(t *testing.T) {
	ctx := context.Background()
	models, d := types.ListValueFrom(ctx, types.StringType, []string{"coder", "chat"})
	if d.HasError() {
		t.Fatal(d)
	}
	var diags diag.Diagnostics
	spec := virtualKeySpec(ctx, virtualKeyModel{
		Name: types.StringValue("team-a"), AllowedModels: models, RateLimit: types.Int64Value(60),
	}, &diags)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if spec.Name != "team-a" || spec.RateLimit != 60 || len(spec.AllowedModels) != 2 {
		t.Errorf("virtual key spec wrong: %+v", spec)
	}
}

func TestApplyVirtualKeyCreate(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{"value":"vk-opaque-secret"}`}}}
	err := applyVirtualKey(newFakeClient(f), virtualKeySpecPlain("team-a", 60), true)
	if err != nil {
		t.Fatal(err)
	}
	if f.reqs[0].Method != http.MethodPost || !strings.HasSuffix(f.reqs[0].URL.Path, "/api/governance/virtual-keys") {
		t.Errorf("create should POST the virtual-keys collection: %s %s", f.reqs[0].Method, f.reqs[0].URL.Path)
	}
}

func TestApplyVirtualKeyUpdate(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{}`}}}
	if err := applyVirtualKey(newFakeClient(f), virtualKeySpecPlain("team-a", 0), false); err != nil {
		t.Fatal(err)
	}
	if f.reqs[0].Method != http.MethodPut || !strings.HasSuffix(f.reqs[0].URL.Path, "/api/governance/virtual-keys/team-a") {
		t.Errorf("update should PUT the key by name: %s %s", f.reqs[0].Method, f.reqs[0].URL.Path)
	}
}

func TestParseVirtualKeyBodyIgnoresValue(t *testing.T) {
	spec, err := parseVirtualKeyBody([]byte(`{"name":"team-a","allowed_models":["coder"],"rate_limit":30,"value":"vk-secret"}`))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Name != "team-a" || spec.RateLimit != 30 || len(spec.AllowedModels) != 1 {
		t.Errorf("parsed virtual key wrong: %+v", spec)
	}
}

// virtualKeySpecPlain builds a spec without the tfsdk plumbing for orchestration
// tests.
func virtualKeySpecPlain(name string, rate int) bifrost.VirtualKeySpec {
	return bifrost.VirtualKeySpec{Name: name, RateLimit: rate}
}
