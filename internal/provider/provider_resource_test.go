// SPDX-License-Identifier: AGPL-3.0-or-later

package provider

import (
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestBackendSpecFromModel(t *testing.T) {
	m := backendProviderModel{
		Name:    types.StringValue("vllm-coder"),
		Type:    types.StringValue("vllm"),
		BaseURL: types.StringValue("http://10.0.0.5:8000/v1"),
		Weight:  types.Int64Value(3),
	}
	spec := backendSpec(m)
	if spec.Name != "vllm-coder" || spec.Type != "vllm" || spec.BaseURL != "http://10.0.0.5:8000/v1" || spec.Weight != 3 {
		t.Errorf("backendSpec wrong: %+v", spec)
	}
}

func TestApplyBackendProviderCreateWithKey(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{}`}, {status: 200, body: `{}`}}}
	c := newFakeClient(f)
	err := applyBackendProvider(c, backendSpec(backendProviderModel{
		Name: types.StringValue("openai"), Type: types.StringValue("openai"),
	}), "sk-secret", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.reqs) != 2 {
		t.Fatalf("expected 2 requests (provider + key), got %d", len(f.reqs))
	}
	if f.reqs[0].Method != http.MethodPost || !strings.HasSuffix(f.reqs[0].URL.Path, "/api/providers") {
		t.Errorf("create should POST the providers collection: %s %s", f.reqs[0].Method, f.reqs[0].URL.Path)
	}
	if !strings.HasSuffix(f.reqs[1].URL.Path, "/api/providers/openai/keys") {
		t.Errorf("key should POST the per-provider keys sub-resource: %s", f.reqs[1].URL.Path)
	}
	if !strings.Contains(f.bodies[1], "sk-secret") {
		t.Errorf("key body should carry the api key (never state): %s", f.bodies[1])
	}
}

func TestApplyBackendProviderUpdateNoKey(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{}`}}}
	c := newFakeClient(f)
	err := applyBackendProvider(c, backendSpec(backendProviderModel{
		Name: types.StringValue("vllm-coder"), Type: types.StringValue("vllm"),
	}), "", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.reqs) != 1 {
		t.Fatalf("no api_key/models → no key call; want 1 request, got %d", len(f.reqs))
	}
	if f.reqs[0].Method != http.MethodPut || !strings.HasSuffix(f.reqs[0].URL.Path, "/api/providers/vllm-coder") {
		t.Errorf("update should PUT the provider by name: %s %s", f.reqs[0].Method, f.reqs[0].URL.Path)
	}
}

func TestApplyBackendProviderScopedNoAuthKey(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{}`}, {status: 200, body: `{}`}}}
	c := newFakeClient(f)
	// No api_key but scoped models → a scoped no-auth key is written.
	err := applyBackendProvider(c, backendSpec(backendProviderModel{
		Name: types.StringValue("ollama"), Type: types.StringValue("ollama"),
	}), "", []string{"llama3"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.reqs) != 2 {
		t.Fatalf("scoped models → key call expected; want 2 requests, got %d", len(f.reqs))
	}
	if !strings.Contains(f.bodies[1], "no-auth-required") || !strings.Contains(f.bodies[1], "llama3") {
		t.Errorf("scoped no-auth key body wrong: %s", f.bodies[1])
	}
}

func TestReadBackendProviderFound(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{"name":"vllm-coder","type":"vllm","base_url":"http://h:8000","weight":2}`}}}
	spec, found, err := readBackendProvider(newFakeClient(f), "vllm-coder")
	if err != nil || !found {
		t.Fatalf("expected found, err=%v found=%v", err, found)
	}
	if spec.Type != "vllm" || spec.BaseURL != "http://h:8000" || spec.Weight != 2 {
		t.Errorf("parsed spec wrong: %+v", spec)
	}
}

func TestReadBackendProviderNotFound(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 404, body: "gone"}}}
	_, found, err := readBackendProvider(newFakeClient(f), "missing")
	if err != nil {
		t.Fatalf("a 404 is not an error, got %v", err)
	}
	if found {
		t.Errorf("404 should read as not-found")
	}
}

func TestDeleteBackendProviderTolerates404(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 404, body: "gone"}}}
	if err := deleteBackendProvider(newFakeClient(f), "missing"); err != nil {
		t.Errorf("delete should tolerate an already-absent provider: %v", err)
	}
}

func TestParseProviderBodyEnveloped(t *testing.T) {
	spec, err := parseProviderBody([]byte(`{"provider":{"name":"p","type":"openai","base_url":"http://u","weight":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Name != "p" || spec.Type != "openai" || spec.BaseURL != "http://u" || spec.Weight != 1 {
		t.Errorf("enveloped parse wrong: %+v", spec)
	}
}
