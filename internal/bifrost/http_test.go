// SPDX-License-Identifier: AGPL-3.0-or-later

package bifrost

import (
	"net/http"
	"strings"
	"testing"
)

func TestClientBaseURLDefaultsToPortFlagDefault(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{"ok":true}`}}}
	c := NewClient(Config{Host: "10.0.0.5", Doer: f})
	if _, err := c.Get(providersPath); err != nil {
		t.Fatal(err)
	}
	got := f.reqs[0].URL.String()
	if !strings.Contains(got, ":8080/api/providers") {
		t.Errorf("default port should be the -port default 8080: %q", got)
	}
}

func TestClientHostPortAndScheme(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{}`}}}
	c := NewClient(Config{Host: "gw:9000", Scheme: "https", Doer: f})
	if _, err := c.Get(configPath); err != nil {
		t.Fatal(err)
	}
	got := f.reqs[0].URL.String()
	if got != "https://gw:9000/api/config" {
		t.Errorf("URL = %q, want https://gw:9000/api/config", got)
	}
}

func TestClientSendsBearerAndBody(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 201, body: `{"result":"ok"}`}}}
	c := NewClient(Config{Host: "gw", Token: "tok", Doer: f})
	if _, err := c.Post(providersPath, []byte(`{"name":"p"}`)); err != nil {
		t.Fatal(err)
	}
	if f.reqs[0].Header.Get("Authorization") != "Bearer tok" {
		t.Errorf("missing bearer token: %v", f.reqs[0].Header)
	}
	if f.bodies[0] != `{"name":"p"}` {
		t.Errorf("body not sent: %q", f.bodies[0])
	}
	if f.reqs[0].Header.Get("Content-Type") != "application/json" {
		t.Errorf("missing content-type on a body request")
	}
}

func TestClientAPIErrorAndNotFound(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 404, body: "gone"}}}
	c := NewClient(Config{Host: "gw", Doer: f})
	_, err := c.Get(providerPath("missing"))
	if err == nil {
		t.Fatal("expected an error for 404")
	}
	if !NotFound(err) {
		t.Errorf("NotFound should classify a 404: %v", err)
	}
	var ae *APIError
	if e, ok := err.(*APIError); ok {
		ae = e
	}
	if ae == nil || ae.Status != http.StatusNotFound {
		t.Errorf("expected APIError 404, got %v", err)
	}
}

func TestClientPutDelete(t *testing.T) {
	f := &fakeDoer{responses: []fakeResp{{status: 200, body: `{}`}, {status: 200, body: `{}`}}}
	c := NewClient(Config{Host: "gw", Doer: f})
	if _, err := c.Put(providerPath("p"), []byte(`{"weight":2}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Delete(providerPath("p")); err != nil {
		t.Fatal(err)
	}
	if f.reqs[0].Method != http.MethodPut || f.reqs[1].Method != http.MethodDelete {
		t.Errorf("methods wrong: %s, %s", f.reqs[0].Method, f.reqs[1].Method)
	}
}
