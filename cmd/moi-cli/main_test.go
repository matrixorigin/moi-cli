package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/matrixorigin/matrixflow/sdk/cli/commands"
	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

func TestCheckCommandHelpSkipsGlobalOptionValues(t *testing.T) {
	originalArgs := os.Args
	t.Cleanup(func() {
		os.Args = originalArgs
	})
	os.Args = []string{
		"moi-cli",
		"-endpoint", "http://127.0.0.1:8050/newmoi",
		"-api-key", "opaque-pat",
		"-workspace-id", "ws-a",
		"workflow",
		"--help",
	}

	command, args, showHelp := checkCommandHelp()
	if command != "workflow" || len(args) != 0 || !showHelp {
		t.Fatalf("checkCommandHelp() = %q, %#v, %t", command, args, showHelp)
	}
}

func TestJSONCommandErrorsPreserveProductContract(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US"} {
		message := "Refresh and try again."
		if locale == "zh-CN" {
			message = "请刷新后再试。"
		}
		for _, code := range []string{"4", "ErrResponseInvalid", "ErrTransportUnavailable"} {
			t.Run(locale+"/"+code, func(t *testing.T) {
				original := &sdk.Error{Code: code, Message: message, Status: 409, RequestID: "request-1", Details: map[string]any{"reason": "PLUGIN_STATE_CONFLICT", "domain": "moi-core.agent-plugin"}}
				var output bytes.Buffer
				writeCommandError(&output, fmt.Errorf("command: %w", original), true)
				var parsed sdk.Error
				if err := json.Unmarshal(output.Bytes(), &parsed); err != nil {
					t.Fatal(err)
				}
				if parsed.Code != original.Code || parsed.Message != message || parsed.Status != 409 || parsed.RequestID != original.RequestID || parsed.Details["reason"] != original.Details["reason"] {
					t.Fatalf("command discarded owner contract: %+v", parsed)
				}
			})
		}
	}
}

func TestMissingJSONCommandErrorStderr(t *testing.T) {
	ctx := commands.NewContext(nil, "workspace-1", false, true, true)
	for _, args := range [][]string{{"dashboard", "create"}, {"resource-tag", "groups"}} {
		command := strings.Join(args, " ")
		t.Run(command, func(t *testing.T) {
			err := executeCommand(ctx, args[0], args[1:])
			var output bytes.Buffer
			writeCommandError(&output, err, true)
			var failure struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			if decodeErr := json.Unmarshal(output.Bytes(), &failure); decodeErr != nil {
				t.Errorf("JSON stderr = %q: %v", output.String(), decodeErr)
			} else if failure.Code != "CLI_JSON_INPUT_REQUIRED" {
				t.Errorf("JSON stderr code = %q, want CLI_JSON_INPUT_REQUIRED", failure.Code)
			}
			output.Reset()
			writeCommandError(&output, err, false)
			for mode, message := range map[string]string{"JSON": failure.Message, "text": output.String()} {
				action, _, found := strings.Cut(message, "moi-cli schema "+command)
				if !found || !strings.Contains(action, command+" ") || !strings.Contains(action, "--json") || !strings.Contains(action, "--json-file") {
					t.Errorf("%s stderr missing command, flags or schema hint: %q", mode, message)
				}
			}
		})
	}
}

func TestCommandErrorFromSuccessDecodeOmitsOAuthData(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-ID", "request-oauth-cli")
		_, _ = w.Write([]byte(`{"code":"OK","msg":"OK","details":{"reason":"CONTROLLED_DECODE_REASON"},"data":{"attempt_id":"oauth-attempt","authorization_url":"https://login.example/device?verification_uri=OAUTH-VERIFICATION-SECRET","user_code":"OAUTH-USER-CODE-SECRET","poll_after":"later"}}`))
	}))
	t.Cleanup(server.Close)
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("test-key"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	_, callErr := client.Agents("workspace-1").BeginPluginOAuth(t.Context(), "connection-1", 1)
	if callErr == nil {
		t.Fatal("strict OAuth DTO decode unexpectedly succeeded")
	}
	for _, outputJSON := range []bool{true, false} {
		var output bytes.Buffer
		writeCommandError(&output, callErr, outputJSON)
		for _, sensitive := range []string{"OAUTH-USER-CODE-SECRET", "OAUTH-VERIFICATION-SECRET"} {
			if bytes.Contains(output.Bytes(), []byte(sensitive)) {
				t.Fatalf("CLI stderr (json=%v) contains successful OAuth response marker %q: %s", outputJSON, sensitive, output.Bytes())
			}
		}
		if !bytes.Contains(output.Bytes(), []byte("request-oauth-cli")) {
			t.Fatalf("CLI stderr (json=%v) lost the request ID: %s", outputJSON, output.Bytes())
		}
	}
}

func TestCommandErrorFromMalformedResponseOmitsUnverifiedData(t *testing.T) {
	const (
		userCodeMarker        = "OAUTH-USER-CODE-SECRET"
		verificationURLMarker = "OAUTH-VERIFICATION-SECRET"
	)
	for _, scenario := range []struct {
		name string
		body string
	}{
		{
			name: "client reserved business code",
			body: `{"code":"ErrResponseInvalid","msg":"service response","details":{"reason":"owner","verification_url":"` + verificationURLMarker + `"},"data":{"user_code":"` + userCodeMarker + `"}}`,
		},
		{
			name: "missing business message",
			body: `{"code":"ErrConflict","details":{"reason":"owner","verification_url":"` + verificationURLMarker + `"},"data":{"user_code":"` + userCodeMarker + `"}}`,
		},
		{
			name: "invalid JSON-RPC envelope",
			body: `{"jsonrpc":"1.0","id":"request","error":{"code":-32005,"message":"denied","data":{"user_code":"` + userCodeMarker + `","verification_url":"` + verificationURLMarker + `"}}}`,
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Request-ID", "request-malformed-cli")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(scenario.body))
			}))
			t.Cleanup(server.Close)
			client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("test-key"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = client.Close() })
			_, callErr := client.Workspaces().List(t.Context())
			var failure *sdk.Error
			if !errors.As(callErr, &failure) || failure.Code != sdk.CodeErrResponseInvalid {
				t.Fatalf("error = %#v, want ErrResponseInvalid", callErr)
			}
			if len(failure.Details) != 0 || len(failure.Data) != 0 {
				t.Fatalf("malformed response retained unverified owner details/data: %#v", failure)
			}
			for _, outputJSON := range []bool{false, true} {
				var output bytes.Buffer
				writeCommandError(&output, callErr, outputJSON)
				for _, sensitive := range []string{userCodeMarker, verificationURLMarker} {
					if bytes.Contains(output.Bytes(), []byte(sensitive)) {
						t.Fatalf("CLI stderr (json=%v) contains unverified response marker %q: %s", outputJSON, sensitive, output.Bytes())
					}
				}
				if !bytes.Contains(output.Bytes(), []byte("request-malformed-cli")) {
					t.Fatalf("CLI stderr (json=%v) lost the request ID: %s", outputJSON, output.Bytes())
				}
			}
		})
	}
}

func TestGlobalOptionTakesValueDoesNotIncludeRemovedRoleOverride(t *testing.T) {
	if globalOptionTakesValue("-role-id") {
		t.Fatal("removed -role-id must not be a global option")
	}
}

func TestSandboxPATCommandRejectsIncompleteConnection(t *testing.T) {
	err := executeSandboxPATCommand(commands.SandboxConnection{APIKey: "test-pat"}, defaultEndpoint, false, "", "auto", "workspace-1", false, false, "workspace", []string{"list"}, time.Second)
	if !sdk.IsCode(err, "CLI_SANDBOX_PAT_INVALID") {
		t.Fatalf("sandbox command error = %v", err)
	}
}

func TestTextCommandErrorsPreserveOwnerDetails(t *testing.T) {
	original := &sdk.Error{Code: "ErrParamInvalid", Message: "Invalid parameter", Status: 400, RequestID: "request-1", Details: map[string]any{"path": "structured_load_config.mapping[0].allow_duplicate_source"}}
	var output bytes.Buffer
	writeCommandError(&output, fmt.Errorf("command: %w", original), false)
	lines := bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n"))
	if !bytes.Contains(lines[0], []byte(original.Message)) || !bytes.Contains(lines[0], []byte(original.Code)) {
		t.Fatalf("missing owner error: %s", output.Bytes())
	}
	if len(lines) < 2 {
		t.Fatalf("missing owner details: %s", output.Bytes())
	}
	var details map[string]string
	if err := json.Unmarshal(lines[1], &details); err != nil {
		t.Fatal(err)
	}
	if details["path"] != original.Details["path"] {
		t.Fatalf("owner field path was lost: %v", details)
	}
}
