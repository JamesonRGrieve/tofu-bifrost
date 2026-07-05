// SPDX-License-Identifier: AGPL-3.0-or-later

package bifrost

import (
	"reflect"
	"sort"
	"testing"
)

func TestBuildConfigBody(t *testing.T) {
	raw, err := BuildConfigBody(ConfigSpec{
		BindHost: "0.0.0.0",
		Port:     8080,
		LogLevel: "info",
		Settings: map[string]any{"drop_excess_requests": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := decode(t, raw)
	if m["bind_host"] != "0.0.0.0" || m["log_level"] != "info" {
		t.Errorf("config body wrong: %s", raw)
	}
	if m["port"].(float64) != 8080 {
		t.Errorf("port not carried: %s", raw)
	}
	if m["drop_excess_requests"] != true {
		t.Errorf("settings not merged: %s", raw)
	}
}

func TestBuildConfigBodyOmitsEmpty(t *testing.T) {
	raw, _ := BuildConfigBody(ConfigSpec{LogLevel: "warn"})
	m := decode(t, raw)
	if len(m) != 1 || m["log_level"] != "warn" {
		t.Errorf("only declared keys should appear: %s", raw)
	}
}

func TestDeclaredKeys(t *testing.T) {
	got := ConfigSpec{BindHost: "h", Port: 8080, LogLevel: "info", Settings: map[string]any{"x": 1}}.DeclaredKeys()
	sort.Strings(got)
	want := []string{"bind_host", "log_level", "port", "x"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DeclaredKeys = %v, want %v", got, want)
	}
}
