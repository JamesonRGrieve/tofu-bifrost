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

func TestConfigSpecInheritsBindDefault(t *testing.T) {
	var diags diag.Diagnostics
	// bind_host omitted → inherits the provider default.
	spec := configSpec(context.Background(), configModel{
		Port: types.Int64Value(8080), LogLevel: types.StringValue("info"),
	}, "0.0.0.0", &diags)
	if spec.BindHost != "0.0.0.0" || spec.Port != 8080 || spec.LogLevel != "info" {
		t.Errorf("config spec wrong: %+v", spec)
	}
}

func TestPutGatewayConfigSendsOnlyDeclared(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{}`}}}
	var diags diag.Diagnostics
	spec := configSpec(context.Background(), configModel{LogLevel: types.StringValue("warn")}, "", &diags)
	if err := putGatewayConfig(newFakeClient(f), spec); err != nil {
		t.Fatal(err)
	}
	if f.reqs[0].Method != http.MethodPut || !strings.HasSuffix(f.reqs[0].URL.Path, "/api/config") {
		t.Errorf("config apply should PUT /config: %s %s", f.reqs[0].Method, f.reqs[0].URL.Path)
	}
	// Manage-declared-only: only log_level appears (no bind_host/port).
	if f.bodies[0] != `{"log_level":"warn"}` {
		t.Errorf("only declared keys should be sent: %s", f.bodies[0])
	}
}

func TestProjectGatewayConfigDeclaredSubset(t *testing.T) {
	// A large live document; only the declared keys are projected.
	raw := []byte(`{"bind_host":"0.0.0.0","port":8080,"log_level":"info","drop_excess_requests":true,"unmanaged":42}`)
	live, err := projectGatewayConfig(raw, []string{"drop_excess_requests"})
	if err != nil {
		t.Fatal(err)
	}
	if live.bindHost != "0.0.0.0" || live.port != 8080 || live.logLevel != "info" {
		t.Errorf("typed fields not projected: %+v", live)
	}
	if live.settings["drop_excess_requests"] != "true" {
		t.Errorf("declared setting should be projected as a scalar string: %+v", live.settings)
	}
	if _, ok := live.settings["unmanaged"]; ok {
		t.Errorf("an unmanaged key must never be projected: %+v", live.settings)
	}
}
