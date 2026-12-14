package commands

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

// TestCatalogFileContentRequiresCapability covers matrixflow#22963: the product
// route serves signed model-URL capabilities and answers a uniform 404 for
// anything else, which reads like a missing file. The CLI must reject empty or
// whitespace-only --file-id/--capability locally, guide the user to the
// commands that produce or bypass capabilities, and never send a request.
func TestCatalogFileContentRequiresCapability(t *testing.T) {
	guidance := []string{"workspace-file-model-url", "download-file", "download-workspace-file"}
	// The guidance text itself mentions both flags, so only the exact
	// semicolon-delimited prefix proves which flag the error actually names.
	for _, tc := range []struct {
		name   string
		args   []string
		prefix string
	}{
		{"missing file-id", []string{"catalog-file-content", "--capability", "token"}, "catalog catalog-file-content requires non-empty --file-id;"},
		{"whitespace-only file-id", []string{"catalog-file-content", "--file-id", "   ", "--capability", "token"}, "catalog catalog-file-content requires non-empty --file-id;"},
		{"missing capability", []string{"catalog-file-content", "--file-id", "file-1"}, "catalog catalog-file-content requires non-empty --capability;"},
		{"whitespace-only capability", []string{"catalog-file-content", "--file-id", "file-1", "--capability", "  "}, "catalog catalog-file-content requires non-empty --capability;"},
		{"both missing", []string{"catalog-file-content"}, "catalog catalog-file-content requires non-empty --file-id and --capability;"},
		{"empty-string values", []string{"catalog-file-content", "--file-id", "", "--capability", ""}, "catalog catalog-file-content requires non-empty --file-id and --capability;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.WriteHeader(http.StatusNotFound)
			}))
			defer server.Close()
			client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("synthetic-key"))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()

			output := filepath.Join(t.TempDir(), "content.bin")
			args := append(append([]string{}, tc.args...), "--output", output)
			err = ExecuteCatalogCommand(NewContext(client, "workspace-1", false, false, true), args)
			if err == nil {
				t.Fatalf("expected local rejection for %v", tc.args)
			}
			if !strings.Contains(err.Error(), "catalog-file-content") {
				t.Fatalf("error %q does not name the command", err)
			}
			if !strings.Contains(err.Error(), tc.prefix) {
				t.Fatalf("error %q missing exact prefix %q", err, tc.prefix)
			}
			for _, command := range guidance {
				if !strings.Contains(err.Error(), command) {
					t.Fatalf("error %q does not guide to %s", err, command)
				}
			}
			if got := requests.Load(); got != 0 {
				t.Fatalf("rejected invocation still sent %d requests", got)
			}
			if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
				t.Fatalf("rejected invocation wrote output file: %v", statErr)
			}
		})
	}
}

// TestCatalogFileContentValidInvocationStillServes pins the positive control:
// non-empty --file-id/--capability keep the existing wire behavior unchanged —
// one request carrying the verbatim capability token, streamed to the output.
func TestCatalogFileContentValidInvocationStillServes(t *testing.T) {
	payload := []byte("signed file bytes")
	var capturedURI string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedURI = r.URL.RequestURI()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer server.Close()
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("synthetic-key"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	output := filepath.Join(t.TempDir(), "content.bin")
	args := []string{"catalog-file-content", "--file-id", "file-1", "--capability", "signed-token", "--output", output}
	if err := ExecuteCatalogCommand(NewContext(client, "workspace-1", false, false, true), args); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(capturedURI, "capability=signed-token") {
		t.Fatalf("capability not forwarded verbatim: %s", capturedURI)
	}
	content, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != string(payload) {
		t.Fatalf("output %q, want %q", content, payload)
	}
}

// TestCatalogFileContentWhitespacePaddedValuesAreNotRejected pins the existing
// pass-through contract for padded but non-empty values: they must not be
// rejected by the new validation, and the CLI does not silently trim them —
// the server-side capability verification decides their fate. Counting
// requests alone cannot prove pass-through (a trimmed forward would still
// send exactly one), so the wire values themselves are asserted verbatim.
func TestCatalogFileContentWhitespacePaddedValuesAreNotRejected(t *testing.T) {
	var requests atomic.Int32
	var escapedPath, capability string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		escapedPath = r.URL.EscapedPath()
		capability = r.URL.Query().Get("capability")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": "ErrNotFound", "msg": "not found"})
	}))
	defer server.Close()
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("synthetic-key"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	output := filepath.Join(t.TempDir(), "content.bin")
	args := []string{"catalog-file-content", "--file-id", " file-1 ", "--capability", " padded-token ", "--output", output}
	err = ExecuteCatalogCommand(NewContext(client, "workspace-1", false, false, true), args)
	if err != nil && strings.Contains(err.Error(), "requires") {
		t.Fatalf("padded but non-empty values must not be locally rejected: %v", err)
	}
	var sdkErr *sdk.Error
	if !errors.As(err, &sdkErr) || sdkErr.Code != "ErrNotFound" || sdkErr.Message != "not found" || sdkErr.Status != http.StatusNotFound {
		t.Fatalf("server 404 must surface as ErrNotFound/not found/404, got %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("padded non-empty invocation sent %d requests, want 1", got)
	}
	if !strings.Contains(escapedPath, "%20file-1%20") {
		t.Fatalf("file-id was not forwarded verbatim (padding trimmed or altered): path %s", escapedPath)
	}
	if capability != " padded-token " {
		t.Fatalf("capability was not forwarded verbatim: %q", capability)
	}
	if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
		t.Fatalf("failed download must not write output file: %v", statErr)
	}
}

// TestCatalogFileContentRejectsBeforeWorkspaceResolution pins the guard
// ordering: validation runs before resolveWorkspaceID, so a missing workspace
// must not mask the parameter error — otherwise moving the guard below the
// resolution would silently regress the rejection contract.
func TestCatalogFileContentRejectsBeforeWorkspaceResolution(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("synthetic-key"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	args := []string{"catalog-file-content"}
	err = ExecuteCatalogCommand(NewContext(client, "", false, false, true), args)
	if err == nil || !strings.Contains(err.Error(), "catalog-file-content requires") {
		t.Fatalf("validation must fire before workspace resolution, got %v", err)
	}
	if strings.Contains(err.Error(), "workspace-id is required") {
		t.Fatalf("workspace resolution ran before validation: %v", err)
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("rejected invocation still sent %d requests", got)
	}
}
