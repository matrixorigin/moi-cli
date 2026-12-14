package commands

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

// #21987: `workspace get` must read the remote workspace instead of printing
// the never-filled name of a local handle.
func TestWorkspaceGetReadsRemoteName21987(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodGet || r.URL.EscapedPath() != "/newmoi/workspaces" || r.URL.RawQuery != "" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.RequestURI())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"OK","msg":"OK","data":{"workspaces":[` +
			`{"id":"ws-other","name":"other","status":"ACTIVE","owner_id":"u1","created_at":"","access_status":"accepted"},` +
			`{"id":"d175f639-2846-3433-6e24-43b4a53bee6b","name":"测试","status":"ACTIVE","owner_id":"u1","created_at":"","access_status":"accepted"}` +
			`],"total":2}}`))
	}))
	defer server.Close()
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"))
	if err != nil {
		t.Fatal(err)
	}

	var callErr error
	output := captureStdout(t, func() {
		callErr = ExecuteWorkspaceCommand(NewContext(client, "workspace-1", false, true, true),
			[]string{"get", "--workspace-id", "d175f639-2846-3433-6e24-43b4a53bee6b"})
	})
	if callErr != nil {
		t.Fatal(callErr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatalf("output=%q err=%v", output, err)
	}
	if got["id"] != "d175f639-2846-3433-6e24-43b4a53bee6b" || got["name"] != "测试" || got["status"] != "ACTIVE" {
		t.Fatalf("output=%v", got)
	}
	if requests != 1 {
		t.Fatalf("requests=%d", requests)
	}

	output = captureStdout(t, func() {
		callErr = ExecuteWorkspaceCommand(NewContext(client, "workspace-1", false, true, true),
			[]string{"get", "--workspace-id", "ws-missing"})
	})
	if callErr == nil || !strings.Contains(callErr.Error(), "ws-missing") || output != "" {
		t.Fatalf("missing workspace err=%v output=%q", callErr, output)
	}
}
