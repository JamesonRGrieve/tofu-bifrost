// SPDX-License-Identifier: AGPL-3.0-or-later

package provider

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestRouteSpecFromModel(t *testing.T) {
	ctx := context.Background()
	params, d := types.MapValueFrom(ctx, types.StringType, map[string]string{"max_model_len": "32768"})
	if d.HasError() {
		t.Fatal(d)
	}
	m := modelRouteModel{
		ModelAlias:     types.StringValue("coder"),
		TargetProvider: types.StringValue("vllm-coder"),
		TargetModel:    types.StringValue("qwen3-coder-30b"),
		Weight:         types.Int64Value(2),
		Order:          types.Int64Value(1),
		Params:         params,
	}
	var diags diag.Diagnostics
	spec := routeSpec(ctx, m, &diags)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if spec.ModelAlias != "coder" || spec.TargetProvider != "vllm-coder" || spec.TargetModel != "qwen3-coder-30b" {
		t.Errorf("route spec wrong: %+v", spec)
	}
	if spec.Weight != 2 || spec.Order != 1 || spec.Params["max_model_len"] != "32768" {
		t.Errorf("route spec params/weight/order wrong: %+v", spec)
	}
}

func TestPutModelRouteUpsertsByAlias(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{}`}}}
	var diags diag.Diagnostics
	spec := routeSpec(context.Background(), modelRouteModel{
		ModelAlias: types.StringValue("chat"), TargetProvider: types.StringValue("ollama"), TargetModel: types.StringValue("llama3"),
	}, &diags)
	if err := putModelRoute(newFakeClient(f), spec); err != nil {
		t.Fatal(err)
	}
	if f.reqs[0].Method != http.MethodPut || !strings.HasSuffix(f.reqs[0].URL.Path, "/api/routes/chat") {
		t.Errorf("route apply should PUT /routes/<alias>: %s %s", f.reqs[0].Method, f.reqs[0].URL.Path)
	}
	if !strings.Contains(f.bodies[0], `"provider":"ollama"`) || !strings.Contains(f.bodies[0], `"target_model":"llama3"`) {
		t.Errorf("route body wrong: %s", f.bodies[0])
	}
}

func TestReadModelRouteFound(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{"model":"coder","provider":"vllm-coder","target_model":"qwen","order":1}`}}}
	spec, found, err := readModelRoute(newFakeClient(f), "coder")
	if err != nil || !found {
		t.Fatalf("expected found, err=%v found=%v", err, found)
	}
	if spec.TargetProvider != "vllm-coder" || spec.TargetModel != "qwen" || spec.Order != 1 {
		t.Errorf("parsed route wrong: %+v", spec)
	}
}

func TestReadModelRouteNotFound(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 404, body: "gone"}}}
	_, found, err := readModelRoute(newFakeClient(f), "missing")
	if err != nil || found {
		t.Fatalf("404 → (found=false, nil err); got found=%v err=%v", found, err)
	}
}

func TestParseRouteBodyBare(t *testing.T) {
	spec, err := parseRouteBody([]byte(`{"model":"a","provider":"p","target_model":"m","weight":5}`))
	if err != nil {
		t.Fatal(err)
	}
	if spec.ModelAlias != "a" || spec.TargetProvider != "p" || spec.TargetModel != "m" || spec.Weight != 5 {
		t.Errorf("bare route parse wrong: %+v", spec)
	}
}
