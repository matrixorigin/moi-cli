package commands

import (
	"path/filepath"
	"strings"
	"testing"
)

// A saved endpoint without an http(s) scheme or host used to be accepted and
// then made every later command fail with an opaque transport error.
func TestConfigSetEndpointRejectsInvalidURLWithoutSaving(t *testing.T) {
	t.Setenv("MOI_CLI_CONFIG_FILE", filepath.Join(t.TempDir(), "config.json"))
	if err := ExecuteConfigCommand(nil, []string{"set-endpoint", "https://moi.example.test/newmoi"}); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{
		"api.moi.example.test/newmoi",
		"not a url",
		"ftp://moi.example.test/newmoi",
		"https:///newmoi",
		"https://:443/newmoi",
		"https://moi.example.test/newmoi?x=1",
		"https://moi.example.test/newmoi?",
		"https://moi.example.test/newmoi#section",
		"https://moi.example.test/newmoi#",
		" https://moi.example.test/newmoi",
		"https://moi.example.test/newmoi ",
	} {
		err := ExecuteConfigCommand(nil, []string{"set-endpoint", endpoint})
		if err == nil || !strings.Contains(err.Error(), "http:// or https://") {
			t.Fatalf("set-endpoint %q error = %v, want invalid endpoint", endpoint, err)
		}
		cfg, err := LoadConfig()
		if err != nil {
			t.Fatal(err)
		}
		if cfg == nil || cfg.Endpoint != "https://moi.example.test/newmoi" {
			t.Fatalf("invalid set-endpoint %q changed saved config to %#v", endpoint, cfg)
		}
	}
	for _, endpoint := range []string{"http://127.0.0.1:8050/newmoi", "https://moi.example.test/newmoi/", "https://[::1]:443/newmoi"} {
		if err := ExecuteConfigCommand(nil, []string{"set-endpoint", endpoint}); err != nil {
			t.Fatalf("set-endpoint %q: %v", endpoint, err)
		}
		cfg, err := LoadConfig()
		if err != nil || cfg == nil || cfg.Endpoint != endpoint {
			t.Fatalf("saved endpoint for %q = %#v, error = %v", endpoint, cfg, err)
		}
	}
}
