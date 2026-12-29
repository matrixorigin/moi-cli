package main

import (
	"strings"
	"testing"
)

func TestPATCommandRejectsMalformedEndpointBeforeRequest(t *testing.T) {
	for _, endpoint := range []string{
		"api.moi.example.test/newmoi",
		"https://:443/newmoi",
		"ftp://moi.example.test/newmoi",
		"https://moi.example.test/newmoi?x=1",
		"https://moi.example.test/newmoi?",
		"https://moi.example.test/newmoi#section",
		"https://moi.example.test/newmoi#",
		" https://moi.example.test/newmoi",
		"https://moi.example.test/newmoi ",
	} {
		t.Run(endpoint, func(t *testing.T) {
			for _, auth := range []string{"pat", "saved-pat"} {
				args := []string{"-endpoint", endpoint, "workspace", "list"}
				if auth == "saved-pat" {
					args = []string{endpoint, "workspace", "list"}
				}
				output, err := runCLIProductFixture(t, auth, "invalid-endpoint", args...)
				if err == nil || !strings.Contains(output, "http:// or https://") || strings.Contains(output, productFixtureRequest) {
					t.Errorf("%s: err=%v output=%s", auth, err, output)
				}
			}
		})
	}
}
