package commands

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

func TestRuntimeGatewayCLIComputeEventAuthorizationAndExecutorHealth(t *testing.T) {
	type observedRequest struct {
		path, authorization, apiKey, workspace, runtimeAuthorization string
		body                                                         map[string]any
	}
	var requests []observedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if len(raw) > 0 {
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			_ = decoder.Decode(&body)
		}
		requests = append(requests, observedRequest{r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("X-API-Key"), r.Header.Get("X-Workspace-ID"), r.Header.Get("X-MOI-Runtime-Authorization"), body})
		switch r.URL.Path {
		case "/api/v1/internal/compute-bindings/events":
			_, _ = w.Write([]byte(`{"binding":{"compute_binding_id":"binding-1"},"duplicate":false}`))
		case "/api/v1/runtime-executors/authorize":
			if r.Header.Get("X-MOI-Executor-Operation") != "check-product-executor-access" {
				t.Error("expected Product executor access check")
			}
			w.WriteHeader(http.StatusNoContent)
		case "/newmoi/agent-executors/health":
			_, _ = w.Write([]byte(`{"code":"OK","data":{"executors":[{"id":"runner-1","connected":true,"connected_secs":9007199254740993,"ready":true}],"astra_reachable":true}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewContext(client, "workspace-1", false, true, true)
	ctx.Endpoint = server.URL + "/newmoi"
	systemClient, err := sdk.New(ctx.Endpoint, sdk.WithAPIKey("system-key"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	defer systemClient.Close()
	systemContext := NewContext(systemClient, "", false, true, true)
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = write
	event := `{"compute_binding_id":"binding-1","event_type":"activation_requested","workspace_id":"workspace-1","subject_type":"agent","subject_id":"agent-1","edge_agent_id":"edge-1","compute_resource_id":"compute-1","spec_id":"spec-1","placement_profile":"default","units":2,"lifecycle_instance_id":"lifecycle-1","fencing_token":9007199254740993,"kind":"sandbox","idempotency_key":"event-1","occurred_at":"2026-11-10T01:02:03Z"}`
	applyErr := ExecuteRuntimeGatewayCommand(systemContext, []string{"apply-compute-binding-event", "--json", event})
	authorizeErr := ExecuteRuntimeGatewayCommand(ctx, []string{"authorize-executor", "--json", `{"task_id":"task-1","executor_id":"executor-1","run_id":"run-1","turn_chain_id":"turn-1","tool_call_id":"tool-1"}`})
	healthErr := ExecuteAgentCommand(ctx, []string{"executor-health"})
	os.Stdout = original
	_ = write.Close()
	output, _ := io.ReadAll(read)
	_ = read.Close()
	if applyErr != nil || authorizeErr != nil || healthErr != nil {
		t.Fatalf("apply=%v authorize=%v health=%v", applyErr, authorizeErr, healthErr)
	}
	wantEvent := map[string]any{"compute_binding_id": "binding-1", "event_type": "activation_requested", "workspace_id": "workspace-1", "subject_type": "agent", "subject_id": "agent-1", "edge_agent_id": "edge-1", "compute_resource_id": "compute-1", "spec_id": "spec-1", "placement_profile": "default", "units": json.Number("2"), "lifecycle_instance_id": "lifecycle-1", "fencing_token": json.Number("9007199254740993"), "kind": "sandbox", "idempotency_key": "event-1", "occurred_at": "2026-11-10T01:02:03Z"}
	if !reflect.DeepEqual(requests[0].body, wantEvent) {
		t.Fatalf("event body=%#v", requests[0].body)
	}
	if got, ok := requests[0].body["fencing_token"].(json.Number); !ok || got.String() != "9007199254740993" {
		t.Fatalf("fencing_token=%#v", requests[0].body["fencing_token"])
	}
	for index, want := range []observedRequest{
		{path: "/api/v1/internal/compute-bindings/events", apiKey: "system-key"},
		{path: "/api/v1/runtime-executors/authorize", apiKey: "user-key", workspace: "workspace-1"},
		{path: "/newmoi/agent-executors/health", apiKey: "user-key", workspace: "workspace-1"},
	} {
		got := requests[index]
		got.body = nil
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("request[%d]=%#v want=%#v", index, got, want)
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(output))
	decoder.UseNumber()
	var applied, health map[string]any
	if err := decoder.Decode(&applied); err != nil {
		t.Fatal(err)
	}
	if err := decoder.Decode(&health); err != nil {
		t.Fatal(err)
	}
	if applied["duplicate"] != false || health["astra_reachable"] != true {
		t.Fatalf("output=%s", output)
	}
}

func TestAutomationSandboxHealthCLI(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /newmoi/agent-executors/health", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("purpose") != "automation" || r.Header.Get("X-Workspace-ID") != "workspace-override" {
			t.Errorf("unexpected purpose or workspace: %s, %s", r.URL.RawQuery, r.Header.Get("X-Workspace-ID"))
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"code":"OK","data":{"executors":[{"id":"sandbox-1","ready":true}],"astra_reachable":true}}`)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	ctx := NewContext(client, "workspace-default", false, true, true)
	output := captureStdout(t, func() {
		err = ExecuteAgentCommand(ctx, []string{"automation-sandbox-health", "--workspace-id", "workspace-override"})
	})
	if err != nil {
		t.Fatal(err)
	}
	var health sdk.ExecutorHealthResponse
	if err := json.Unmarshal([]byte(output), &health); err != nil {
		t.Fatal(err)
	}
	if !health.GetAstraReachable() || !slices.ContainsFunc(health.GetExecutors(), func(executor *sdk.ExecutorHealth) bool {
		return executor.GetId() == "sandbox-1" && executor.GetReady()
	}) {
		t.Fatalf("expected a reachable provider and ready sandbox-1, got %s", output)
	}
}

func TestRuntimeGatewayCLIEdgeModelRPCAndStream(t *testing.T) {
	type observed struct {
		path, authorization, apiKey, workspace, runtimeAuthorization string
		body                                                         map[string]any
	}
	var requests []observed
	stream := []byte("data: {\"choices\":[]}\n\ndata: [DONE]\n\n")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		_ = decoder.Decode(&body)
		requests = append(requests, observed{r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("X-API-Key"), r.Header.Get("X-Workspace-ID"), r.Header.Get("X-MOI-Runtime-Authorization"), body})
		switch r.URL.Path {
		case "/api/v1/astra/edge-tokens/check":
			_, _ = w.Write([]byte(`{"code":0,"data":{"ok":true,"subject":"subject-1","workspace_id":"workspace-1","edge_agent_id":"edge-1","expires_at":"2026-11-10T02:00:00Z"}}`))
		case "/newmoi/edge-tokens/renew":
			_, _ = w.Write([]byte(`{"code":0,"data":{"token":"fresh-edge","expires_at":"2026-11-10T03:00:00Z"}}`))
		case "/newmoi/models":
			if r.URL.Query().Get("type") != "chat" {
				t.Error("expected the Product chat model selector")
			}
			_, _ = w.Write([]byte(`{"code":"OK","data":{"models":[{"model":"model-1"}]}}`))
		case "/newmoi/workspaces/workspace-1/published-mcp":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"rpc-1","result":{"tools":[]}}`))
		case "/newmoi/workspaces/workspace-1/llm/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write(stream)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewContext(client, "workspace-1", false, true, true)
	ctx.Endpoint = server.URL + "/newmoi"
	defer client.Close()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = write
	calls := [][]string{
		{"check-edge-token", "--token", "edge-registration"},
		{"renew-edge-token", "--token", "edge-registration"},
		{"resolve-model", "--json", `{"model":"model-1"}`},
		{"mcp", "--json", `{"jsonrpc":"2.0","id":"rpc-1","method":"tools/list","params":{"cursor":"next"}}`},
	}
	for _, args := range calls {
		if err := ExecuteRuntimeGatewayCommand(ctx, args); err != nil {
			os.Stdout = original
			t.Fatalf("%s: %v", args[0], err)
		}
	}
	outputPath := filepath.Join(t.TempDir(), "model.sse")
	invokeErr := ExecuteRuntimeGatewayCommand(ctx, []string{"invoke-model", "--output", outputPath, "--json", `{"model":"model-1","messages":[{"role":"user","content":"hello"}],"stream":true}`})
	os.Stdout = original
	_ = write.Close()
	output, _ := io.ReadAll(read)
	_ = read.Close()
	if invokeErr != nil {
		t.Fatal(invokeErr)
	}
	content, err := os.ReadFile(outputPath)
	if err != nil || !bytes.Equal(content, stream) {
		t.Fatalf("stream=%q error=%v", content, err)
	}
	for index, want := range []observed{
		{path: "/api/v1/astra/edge-tokens/check", apiKey: "user-key"},
		{path: "/newmoi/edge-tokens/renew", apiKey: "user-key"},
		{path: "/newmoi/models", apiKey: "user-key", workspace: "workspace-1"},
		{path: "/newmoi/workspaces/workspace-1/published-mcp", apiKey: "user-key", workspace: "workspace-1"},
		{path: "/newmoi/workspaces/workspace-1/llm/chat/completions", apiKey: "user-key", workspace: "workspace-1"},
	} {
		got := requests[index]
		got.body = nil
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("request[%d]=%#v", index, requests[index])
		}
	}
	wantBodies := []map[string]any{
		{"token": "edge-registration"}, {"token": "edge-registration"}, nil,
		{"jsonrpc": "2.0", "id": "rpc-1", "method": "tools/list", "params": map[string]any{"cursor": "next"}},
		{"model": "model-1", "messages": []any{map[string]any{"role": "user", "content": "hello"}}, "stream": true},
	}
	for index, want := range wantBodies {
		if !reflect.DeepEqual(requests[index].body, want) {
			t.Fatalf("body[%d]=%#v want=%#v", index, requests[index].body, want)
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(output))
	decoder.UseNumber()
	for index := range calls {
		var result map[string]any
		if err := decoder.Decode(&result); err != nil {
			t.Fatalf("output[%d]=%s error=%v", index, output, err)
		}
	}
	var extra map[string]any
	if err := decoder.Decode(&extra); err != io.EOF {
		t.Fatalf("unexpected extra output=%s error=%v", output, err)
	}
}
