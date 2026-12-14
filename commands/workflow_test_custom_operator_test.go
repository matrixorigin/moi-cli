package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

type testCustomOperatorServerResponse struct {
	body   any
	status int
}

func serveTestCustomOperator(t *testing.T, response testCustomOperatorServerResponse, observed *map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/workflow/v2/custom-operators/7/test-run" ||
			r.Header.Get("X-Workspace-ID") != "workspace-1" {
			t.Errorf("request=%s %s workspace=%q", r.Method, r.URL.RequestURI(), r.Header.Get("X-Workspace-ID"))
		}
		raw, _ := io.ReadAll(r.Body)
		if len(raw) > 0 && observed != nil {
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			if err := decoder.Decode(observed); err != nil {
				t.Errorf("decode request body: %v", err)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		encoded, err := json.Marshal(response.body)
		if err != nil {
			t.Errorf("encode response: %v", err)
			return
		}
		if response.status != 0 {
			w.WriteHeader(response.status)
		}
		_, _ = w.Write(encoded)
	}))
}

func testCustomOperatorCLI(t *testing.T, server *httptest.Server) *Context {
	t.Helper()
	client, err := sdk.New(server.URL, sdk.WithAPIKey("synthetic-key"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close client: %v", err)
		}
	})
	return NewContext(client, "workspace-1", false, true, true)
}

func testCustomOperatorResponseBody(testRun map[string]any) map[string]any {
	return map[string]any{"code": "OK", "msg": "ok", "data": map[string]any{"test_run": testRun}}
}

func TestWorkflowTestCustomOperatorOutputFileWritesIndentedOutput(t *testing.T) {
	output := map[string]any{"text": "full output", "rows": 3, "nested": map[string]any{"ok": true}}
	server := serveTestCustomOperator(t, testCustomOperatorServerResponse{body: testCustomOperatorResponseBody(map[string]any{
		"operator_id": 7, "node_id": "moi:custom.operator:text", "version": "v1", "task_id": "task-1",
		"execution_id": "exec-9", "status": "completed", "runtime_output": output,
	})}, nil)
	defer server.Close()
	target := filepath.Join(t.TempDir(), "runtime-output.json")
	var runErr error
	stdout := captureStdout(t, func() {
		runErr = ExecuteWorkflowCommand(testCustomOperatorCLI(t, server), []string{
			"test-custom-operator", "--operator-id", "7",
			"--json", `{"input":{"text":"hello"}}`, "--output-file", target,
		})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	// Writing the output file must not replace the stdout response JSON: the
	// full test-run envelope, including the execution identity, still prints.
	var printed struct {
		TestRun struct {
			ExecutionID string `json:"execution_id"`
		} `json:"test_run"`
	}
	if err := json.Unmarshal([]byte(stdout), &printed); err != nil {
		t.Fatalf("stdout is not the response JSON: %v (%q)", err, stdout)
	}
	if printed.TestRun.ExecutionID != "exec-9" {
		t.Fatalf("stdout must carry the execution identity: %q", stdout)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	var got any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&got); err != nil {
		t.Fatalf("output file is not JSON: %v", err)
	}
	wantJSON, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	var want any
	decoder = json.NewDecoder(bytes.NewReader(wantJSON))
	decoder.UseNumber()
	if err := decoder.Decode(&want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("output file = %s", raw)
	}
	indented, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != string(indented)+"\n" {
		t.Fatalf("output file must be the indented runtime output plus a newline: %q", raw)
	}
	info, err := os.Stat(target)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("output file must remain private: %v %v", info, err)
	}
}

func TestWorkflowTestCustomOperatorOutputFileRequiresRuntimeOutput(t *testing.T) {
	server := serveTestCustomOperator(t, testCustomOperatorServerResponse{body: testCustomOperatorResponseBody(map[string]any{
		"operator_id": 7, "node_id": "moi:custom.operator:text", "version": "v1", "task_id": "task-1",
		"status": "completed",
	})}, nil)
	defer server.Close()
	target := filepath.Join(t.TempDir(), "runtime-output.json")
	var runErr error
	captureStdout(t, func() {
		runErr = ExecuteWorkflowCommand(testCustomOperatorCLI(t, server), []string{
			"test-custom-operator", "--operator-id", "7",
			"--json", `{"input":{"text":"hello"}}`, "--output-file", target,
		})
	})
	if runErr == nil || !strings.Contains(runErr.Error(), "runtime output") {
		t.Fatalf("missing runtime output must be an explicit failure: %v", runErr)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("failed export must not create the output file: %v", err)
	}
}

func TestWorkflowTestCustomOperatorWaitTimeoutSeconds(t *testing.T) {
	for _, test := range []struct {
		name    string
		json    string
		extra   []string
		wantKey bool
		want    string
	}{
		{name: "flag set", json: `{"input":{"text":"hello"}}`, extra: []string{"--wait-timeout-seconds", "7"}, wantKey: true, want: "7"},
		{name: "flag absent", json: `{"input":{"text":"hello"}}`, extra: nil, wantKey: false},
		{name: "json embedded", json: `{"input":{"text":"hello"},"wait_timeout_seconds":10}`, extra: nil, wantKey: true, want: "10"},
		{name: "flag overrides json embedded", json: `{"input":{"text":"hello"},"wait_timeout_seconds":10}`, extra: []string{"--wait-timeout-seconds", "7"}, wantKey: true, want: "7"},
		{name: "explicit zero overrides json embedded", json: `{"input":{"text":"hello"},"wait_timeout_seconds":10}`, extra: []string{"--wait-timeout-seconds", "0"}, wantKey: true, want: "0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var observed map[string]any
			server := serveTestCustomOperator(t, testCustomOperatorServerResponse{body: testCustomOperatorResponseBody(map[string]any{
				"operator_id": 7, "node_id": "moi:custom.operator:text", "version": "v1", "task_id": "task-1",
				"status": "completed", "runtime_output": map[string]any{"ok": true},
			})}, &observed)
			defer server.Close()
			args := []string{"test-custom-operator", "--operator-id", "7", "--json", test.json}
			args = append(args, test.extra...)
			var runErr error
			captureStdout(t, func() {
				runErr = ExecuteWorkflowCommand(testCustomOperatorCLI(t, server), args)
			})
			if runErr != nil {
				t.Fatal(runErr)
			}
			value, present := observed["wait_timeout_seconds"]
			if present != test.wantKey {
				t.Fatalf("request body = %#v", observed)
			}
			if test.wantKey {
				number, ok := value.(json.Number)
				if !ok || number.String() != test.want {
					t.Fatalf("wait_timeout_seconds = %#v", value)
				}
			}
		})
	}
}

func TestWorkflowTestCustomOperatorRejectsNegativeWaitTimeout(t *testing.T) {
	for _, test := range []struct {
		name  string
		json  string
		extra []string
	}{
		{name: "negative flag", json: `{"input":{"text":"hello"}}`, extra: []string{"--wait-timeout-seconds", "-1"}},
		{name: "negative json embedded", json: `{"input":{"text":"hello"},"wait_timeout_seconds":-1}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(testCustomOperatorResponseBody(map[string]any{"status": "completed"}))
			}))
			defer server.Close()
			args := []string{"test-custom-operator", "--operator-id", "7", "--json", test.json}
			args = append(args, test.extra...)
			var runErr error
			captureStdout(t, func() {
				runErr = ExecuteWorkflowCommand(testCustomOperatorCLI(t, server), args)
			})
			if runErr == nil || !strings.Contains(runErr.Error(), "non-negative") {
				t.Fatalf("negative wait timeout must be a local error: %v", runErr)
			}
			if requests != 0 {
				t.Fatalf("a locally rejected request must never reach the server: %d", requests)
			}
		})
	}
}

func TestWorkflowTestCustomOperatorOutputFileOverwrite(t *testing.T) {
	output := map[string]any{"text": "fresh output"}
	server := serveTestCustomOperator(t, testCustomOperatorServerResponse{body: testCustomOperatorResponseBody(map[string]any{
		"operator_id": 7, "node_id": "moi:custom.operator:text", "version": "v1", "task_id": "task-1",
		"status": "completed", "runtime_output": output,
	})}, nil)
	defer server.Close()
	target := filepath.Join(t.TempDir(), "runtime-output.json")
	if err := os.WriteFile(target, []byte("stale content that must be replaced"), 0600); err != nil {
		t.Fatal(err)
	}
	var runErr error
	captureStdout(t, func() {
		runErr = ExecuteWorkflowCommand(testCustomOperatorCLI(t, server), []string{
			"test-custom-operator", "--operator-id", "7",
			"--json", `{"input":{"text":"hello"}}`, "--output-file", target,
		})
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "stale") {
		t.Fatalf("output file must overwrite the previous content: %q", raw)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil || got["text"] != "fresh output" {
		t.Fatalf("output file = %q (%v)", raw, err)
	}
}

func TestWorkflowTestCustomOperatorOutputFileRejectsDirectoryTarget(t *testing.T) {
	server := serveTestCustomOperator(t, testCustomOperatorServerResponse{body: testCustomOperatorResponseBody(map[string]any{
		"operator_id": 7, "node_id": "moi:custom.operator:text", "version": "v1", "task_id": "task-1",
		"status": "completed", "runtime_output": map[string]any{"ok": true},
	})}, nil)
	defer server.Close()
	var runErr error
	captureStdout(t, func() {
		runErr = ExecuteWorkflowCommand(testCustomOperatorCLI(t, server), []string{
			"test-custom-operator", "--operator-id", "7",
			"--json", `{"input":{"text":"hello"}}`, "--output-file", t.TempDir(),
		})
	})
	if runErr == nil || !strings.Contains(runErr.Error(), "write runtime output") {
		t.Fatalf("a directory output target must fail the write: %v", runErr)
	}
}

func TestWorkflowTestCustomOperatorOutputFileEmptyAndNullOutput(t *testing.T) {
	for _, test := range []struct {
		name   string
		output any
		want   string
	}{
		{name: "empty object", output: map[string]any{}, want: "{}\n"},
		{name: "null output", output: nil, want: "null\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := serveTestCustomOperator(t, testCustomOperatorServerResponse{body: testCustomOperatorResponseBody(map[string]any{
				"operator_id": 7, "node_id": "moi:custom.operator:text", "version": "v1", "task_id": "task-1",
				"status": "completed", "runtime_output": test.output,
			})}, nil)
			defer server.Close()
			target := filepath.Join(t.TempDir(), "runtime-output.json")
			var runErr error
			captureStdout(t, func() {
				runErr = ExecuteWorkflowCommand(testCustomOperatorCLI(t, server), []string{
					"test-custom-operator", "--operator-id", "7",
					"--json", `{"input":{"text":"hello"}}`, "--output-file", target,
				})
			})
			if runErr != nil {
				t.Fatal(runErr)
			}
			raw, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != test.want {
				t.Fatalf("output file = %q, want %q", raw, test.want)
			}
		})
	}
}

func TestWorkflowTestCustomOperatorOutputFileNotWrittenOn504(t *testing.T) {
	server := serveTestCustomOperator(t, testCustomOperatorServerResponse{
		status: http.StatusGatewayTimeout,
		body: map[string]any{
			"code": "ErrUpstreamTimeout", "msg": "The custom operator test run did not finish within the wait timeout",
			"details": map[string]any{
				"reason": "test_run_timed_out", "task_id": "task-1", "case_id": "case-1",
				"execution_id": "exec-timeout-1", "status": "running",
			},
		},
	}, nil)
	defer server.Close()
	target := filepath.Join(t.TempDir(), "runtime-output.json")
	var runErr error
	captureStdout(t, func() {
		runErr = ExecuteWorkflowCommand(testCustomOperatorCLI(t, server), []string{
			"test-custom-operator", "--operator-id", "7",
			"--json", `{"input":{"text":"hello"}}`, "--output-file", target,
		})
	})
	var failure *sdk.Error
	if !errors.As(runErr, &failure) {
		t.Fatalf("504 must surface as the product SDK error: %v", runErr)
	}
	if failure.Code != "ErrUpstreamTimeout" || failure.Status != http.StatusGatewayTimeout {
		t.Fatalf("error = %#v", failure)
	}
	if failure.Details["execution_id"] != "exec-timeout-1" || failure.Details["reason"] != "test_run_timed_out" {
		t.Fatalf("error details = %#v", failure.Details)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("a timed-out test run must never write the output file: %v", err)
	}
}
