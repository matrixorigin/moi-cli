package commands

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

func newJSONRegressionContext(t *testing.T, handler http.HandlerFunc) *Context {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("synthetic-key"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return NewContext(client, "workspace-1", false, true, true)
}

func useJSONStdin(t *testing.T, input string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdin.json")
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdin
	os.Stdin = file
	t.Cleanup(func() { os.Stdin = original; _ = file.Close() })
}

func TestDashboardEmptyJSONSendsEmptyRequest(t *testing.T) {
	const (
		listPath  = "/newmoi/data-dashboards/list"
		drillPath = "/newmoi/data-dashboards/dash-1/charts/chart-1/drill-through"
		listData  = `{"total":42}`
		drillData = `{"rows":[[42]]}`
		csvData   = "value\n42\n"
	)
	for _, tc := range []struct {
		name, path, data string
		args             []string
	}{
		{"list omitted", listPath, listData, []string{"list"}},
		{"list JSON whitespace", listPath, listData, []string{"list", "--json", " \t\n\r"}},
		{"list empty stdin", listPath, listData, []string{"list", "--json-file", "-"}},
		{"drill omitted", drillPath, drillData, []string{"drill-through", "--dashboard-id", "dash-1", "--chart-id", "chart-1"}},
		{"download omitted", drillPath + "/download", csvData, []string{"download-drill-through", "--dashboard-id", "dash-1", "--chart-id", "chart-1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "list empty stdin" {
				useJSONStdin(t, "")
			}
			ctx := newJSONRegressionContext(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != tc.path {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				body, err := io.ReadAll(r.Body)
				if err != nil || string(body) != "{}" {
					t.Errorf("request body = %q, read error = %v", body, err)
				}
				if tc.args[0] == "download-drill-through" {
					w.Header().Set("Content-Type", "text/csv")
					_, _ = io.WriteString(w, tc.data)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"code":"OK","data":`+tc.data+`}`)
			})
			var err error
			output := captureStdout(t, func() { err = ExecuteDashboardCommand(ctx, tc.args) })
			if err != nil {
				t.Fatalf("dashboard %s: %v", tc.args[0], err)
			}
			if tc.args[0] == "download-drill-through" {
				if output != tc.data {
					t.Fatalf("CSV = %q, want %q", output, tc.data)
				}
				return
			}
			var payload struct {
				Total int     `json:"total"`
				Rows  [][]int `json:"rows"`
			}
			if err := json.Unmarshal([]byte(output), &payload); err != nil {
				t.Fatal(err)
			}
			if tc.args[0] == "list" && payload.Total != 42 {
				t.Errorf("dashboard list total missing from output: %s", output)
			}
			if tc.args[0] == "drill-through" && (len(payload.Rows) == 0 || len(payload.Rows[0]) == 0 || payload.Rows[0][0] != 42) {
				t.Errorf("drill-through row missing from output: %s", output)
			}
		})
	}
}

func TestDashboardInvalidJSONFailsBeforeRequest(t *testing.T) {
	for _, operation := range []string{"create", "list"} {
		for _, tc := range []struct {
			name, input string
			stdin       bool
		}{
			{name: "NBSP", input: "\u00a0"},
			{name: "VT", input: "\v", stdin: true},
			{name: "malformed", input: "{invalid"},
		} {
			t.Run(operation+"/"+tc.name, func(t *testing.T) {
				ctx := newJSONRegressionContext(t, func(w http.ResponseWriter, r *http.Request) {
					t.Errorf("invalid JSON sent HTTP request: %s %s", r.Method, r.URL.Path)
					http.Error(w, "unexpected request", http.StatusBadRequest)
				})
				args := []string{operation, "--json", tc.input}
				if tc.stdin {
					useJSONStdin(t, tc.input)
					args = []string{operation, "--json-file", "-"}
				}
				var syntax *json.SyntaxError
				if err := ExecuteDashboardCommand(ctx, args); !errors.As(err, &syntax) {
					t.Errorf("error = %v, want JSON syntax error", err)
				}
			})
		}
	}
}

func TestDashboardAndResourceTagRequireJSONCode(t *testing.T) {
	ctx := newJSONRegressionContext(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("missing JSON sent HTTP request: %s %s", r.Method, r.URL.Path)
		http.Error(w, "unexpected request", http.StatusBadRequest)
	})
	whitespaceFile := filepath.Join(t.TempDir(), "blank.json")
	if err := os.WriteFile(whitespaceFile, []byte(" \t\n\r"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		run  func(*Context, []string) error
		args []string
	}{
		{"dashboard create", ExecuteDashboardCommand, []string{"create"}},
		{"dashboard create blank file", ExecuteDashboardCommand, []string{"create", "--json-file", whitespaceFile}},
		{"dashboard create empty stdin", ExecuteDashboardCommand, []string{"create", "--json-file", "-"}},
		{"dashboard update", ExecuteDashboardCommand, []string{"update", "--dashboard-id", "dash-1"}},
		{"dashboard publish", ExecuteDashboardCommand, []string{"publish-data-dashboard", "--dashboard-id", "dash-1"}},
		{"dashboard create chart", ExecuteDashboardCommand, []string{"create-chart", "--dashboard-id", "dash-1"}},
		{"dashboard update chart", ExecuteDashboardCommand, []string{"update-chart", "--dashboard-id", "dash-1", "--chart-id", "chart-1"}},
		{"dashboard update chart order", ExecuteDashboardCommand, []string{"update-chart-order", "--dashboard-id", "dash-1"}},
		{"resource-tag groups", ExecuteResourceTagCommand, []string{"groups"}},
		{"resource-tag create", ExecuteResourceTagCommand, []string{"create"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "dashboard create empty stdin" {
				useJSONStdin(t, "")
			}
			var inputErr *LocalInputError
			if err := tc.run(ctx, tc.args); !errors.As(err, &inputErr) || inputErr.Code != "CLI_JSON_INPUT_REQUIRED" {
				t.Errorf("error = %v, want CLI_JSON_INPUT_REQUIRED", err)
			}
		})
	}
}

func TestMissingRequiredJSONFailsBeforeRequest(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(*Context, []string) error
		args []string
	}{
		{"account complete-browser-login", ExecuteAccountCommand, []string{"complete-browser-login"}},
		{"account logout-browser-session", ExecuteAccountCommand, []string{"logout-browser-session"}},
		{"account update-preferences", ExecuteAccountCommand, []string{"update-preferences"}},
		{"agent create-feedback-ticket", ExecuteAgentCommand, []string{"create-feedback-ticket"}},
		{"agent update-admin-feedback-ticket", ExecuteAgentCommand, []string{"update-admin-feedback-ticket"}},
		{"agent workspace-mcp", ExecuteAgentCommand, []string{"workspace-mcp"}},
		{"agent delete-artifacts", ExecuteAgentCommand, []string{"delete-artifacts"}},
		{"agent resolve-artifacts", ExecuteAgentCommand, []string{"resolve-artifacts"}},
		{"agent backfill-artifacts", ExecuteAgentCommand, []string{"backfill-artifacts"}},
		{"agent approve-feedback-reward", ExecuteAgentCommand, []string{"approve-feedback-reward"}},
		{"agent confirm-skill-candidate", ExecuteAgentCommand, []string{"confirm-skill-candidate", "--task-id", "probe-task"}},
		{"agent create-team", ExecuteAgentCommand, []string{"create-team"}},
		{"agent update-team", ExecuteAgentCommand, []string{"update-team"}},
		{"agent create-ingress-connection", ExecuteAgentCommand, []string{"create-ingress-connection"}},
		{"agent update-ingress-connection", ExecuteAgentCommand, []string{"update-ingress-connection"}},
		{"agent verify-ingress-connection", ExecuteAgentCommand, []string{"verify-ingress-connection"}},
		{"agent create-team-session", ExecuteAgentCommand, []string{"create-team-session"}},
		{"agent rename-team-session", ExecuteAgentCommand, []string{"rename-team-session"}},
		{"agent submit-team-message", ExecuteAgentCommand, []string{"submit-team-message"}},
		{"ai-studio put-service-slot", ExecuteAIStudioCommand, []string{"put-service-slot", "--slot-id", "probe-slot"}},
		{"catalog garbage-collection", ExecuteCatalogCommand, []string{"garbage-collection"}},
		{"catalog workspace-table-columns", ExecuteCatalogCommand, []string{"workspace-table-columns"}},
		{"conversation create-ui-session", ExecuteConversationCommand, []string{"create-ui-session"}},
		{"conversation update-ui-session", ExecuteConversationCommand, []string{"update-ui-session"}},
		{"conversation list-ui-messages", ExecuteConversationCommand, []string{"list-ui-messages"}},
		{"conversation create-session", ExecuteConversationCommand, []string{"create-session"}},
		{"conversation update-session", ExecuteConversationCommand, []string{"update-session"}},
		{"conversation create-message", ExecuteConversationCommand, []string{"create-message"}},
		{"conversation create-tag", ExecuteConversationCommand, []string{"create-tag"}},
		{"conversation add-session-tag", ExecuteConversationCommand, []string{"add-session-tag"}},
		{"conversation add-message-tag", ExecuteConversationCommand, []string{"add-message-tag"}},
		{"dashboard connect-web-socket --action create-chart", ExecuteDashboardCommand, []string{"connect-web-socket", "--action", "create-chart"}},
		{"dashboard connect-web-socket --action update-chart", ExecuteDashboardCommand, []string{"connect-web-socket", "--action", "update-chart"}},
		{"iam set-default-role", ExecuteIAMCommand, []string{"set-default-role"}},
		{"model create-workspace-llm-backend", ExecuteModelCommand, []string{"create-workspace-llm-backend"}},
		{"model update-workspace-llm-backend", ExecuteModelCommand, []string{"update-workspace-llm-backend"}},
		{"model update-workspace-llm-router", ExecuteModelCommand, []string{"update-workspace-llm-router"}},
		{"model workspace-chat-completion", ExecuteModelCommand, []string{"workspace-chat-completion"}},
		{"model workspace-chat-completion-stream", ExecuteModelCommand, []string{"workspace-chat-completion-stream"}},
		{"model create-workspace-embedding-backend", ExecuteModelCommand, []string{"create-workspace-embedding-backend"}},
		{"model update-workspace-embedding-backend", ExecuteModelCommand, []string{"update-workspace-embedding-backend"}},
		{"model update-workspace-embedding-router", ExecuteModelCommand, []string{"update-workspace-embedding-router"}},
		{"runtime-gateway mcp", ExecuteRuntimeGatewayCommand, []string{"mcp"}},
		{"runtime-gateway resolve-model", ExecuteRuntimeGatewayCommand, []string{"resolve-model"}},
		{"runtime-gateway authorize-executor", ExecuteRuntimeGatewayCommand, []string{"authorize-executor"}},
		{"runtime-gateway apply-compute-binding-event", ExecuteRuntimeGatewayCommand, []string{"apply-compute-binding-event"}},
		{"runtime-gateway invoke-model", ExecuteRuntimeGatewayCommand, []string{"invoke-model"}},
		{"sandbox create", ExecuteSandboxCommand, []string{"create"}},
		{"sandbox update-network", ExecuteSandboxCommand, []string{"update-network"}},
		{"sandbox admin-update-network", ExecuteSandboxCommand, []string{"admin-update-network"}},
		{"sandbox update-quota", ExecuteSandboxCommand, []string{"update-quota"}},
		{"sandbox admin-update-quota", ExecuteSandboxCommand, []string{"admin-update-quota"}},
		{"semantic-model submit-embedding-update", ExecuteSemanticModelCommand, []string{"submit-embedding-update"}},
		{"semantic-model import-model", ExecuteSemanticModelCommand, []string{"import-model"}},
		{"semantic-model import-models", ExecuteSemanticModelCommand, []string{"import-models"}},
		{"system resume-data-share-ddl", ExecuteSystemCommand, []string{"resume-data-share-ddl"}},
		{"system terminate-data-share-saga", ExecuteSystemCommand, []string{"terminate-data-share-saga"}},
		{"workflow submit-candidate", ExecuteWorkflowCommand, []string{"submit-candidate"}},
		{"workflow test-candidate", ExecuteWorkflowCommand, []string{"test-candidate"}},
		{"workflow ensure-test-scratch", ExecuteWorkflowCommand, []string{"ensure-test-scratch"}},
		{"workflow observe-test-scratch", ExecuteWorkflowCommand, []string{"observe-test-scratch"}},
		{"workflow create-version", ExecuteWorkflowCommand, []string{"create-version"}},
		{"ai-studio create-sandbox-specification", ExecuteAIStudioCommand, []string{"create-sandbox-specification"}},
		{"ai-studio update-sandbox-specification", ExecuteAIStudioCommand, []string{"update-sandbox-specification", "--spec-id", "probe-spec"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newJSONRegressionContext(t, func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("missing JSON sent HTTP request: %s %s", r.Method, r.URL.Path)
				http.Error(w, "unexpected request", http.StatusBadRequest)
			})
			var inputErr *LocalInputError
			if err := tc.run(ctx, tc.args); !errors.As(err, &inputErr) || inputErr.Code != CodeJSONInputRequired {
				t.Errorf("error = %v, want %s", err, CodeJSONInputRequired)
			}
		})
	}
}

func TestConversationSessionListsUseEmptyJSON(t *testing.T) {
	for _, tc := range []struct {
		name, operation, path, input, request string
	}{
		{"all sessions", "list-ui-sessions", "/newmoi/sessions/list", "", `{}`},
		{"pinned sessions", "list-pinned-ui-sessions", "/newmoi/sessions/pinned/list", "", `{}`},
		{"unpinned sessions", "list-unpinned-ui-sessions", "/newmoi/sessions/unpinned/list", "", `{}`},
		{"search with JSON", "list-ui-sessions", "/newmoi/sessions/list", `{"keyword":"fixture"}`, `{"keyword":"fixture"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newJSONRegressionContext(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != tc.path {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				body, err := io.ReadAll(r.Body)
				if err != nil || string(body) != tc.request {
					t.Errorf("request body = %q, want %s, read error = %v", body, tc.request, err)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"code":"OK","data":{"sessions":[{"title":"Session fixture"}]}}`)
			})
			args := []string{tc.operation}
			if tc.input != "" {
				args = append(args, "--json", tc.input)
			}
			var err error
			output := captureStdout(t, func() { err = ExecuteConversationCommand(ctx, args) })
			if err != nil {
				t.Fatal(err)
			}
			var result struct {
				Sessions []struct {
					Title string `json:"title"`
				} `json:"sessions"`
			}
			if err := json.Unmarshal([]byte(output), &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Sessions) == 0 || result.Sessions[0].Title != "Session fixture" {
				t.Errorf("session fixture missing from CLI output: %s", output)
			}
		})
	}
}

func TestMissingJSONHintsMatchSupportedInputs(t *testing.T) {
	ctx := newJSONRegressionContext(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("missing JSON sent HTTP request: %s %s", r.Method, r.URL.Path)
		http.Error(w, "unexpected request", http.StatusBadRequest)
	})
	for _, operation := range []string{"submit-candidate", "test-candidate"} {
		t.Run(operation, func(t *testing.T) {
			useJSONStdin(t, "")
			err := ExecuteWorkflowCommand(ctx, []string{operation, "--json-file", "-"})
			var inputErr *LocalInputError
			if !errors.As(err, &inputErr) || inputErr.Code != CodeJSONInputRequired {
				t.Fatalf("error = %v, want %s", err, CodeJSONInputRequired)
			}
			if msg := inputErr.Message(); !strings.Contains(msg, "--project-dir") || !strings.Contains(msg, "--json or --json-file") {
				t.Errorf("missing input alternatives in %q", msg)
			}
		})
	}
	t.Run("file-only AI Studio command", func(t *testing.T) {
		useJSONStdin(t, " \t\r\n")
		operation := "create-sandbox-specification"
		err := ExecuteAIStudioCommand(ctx, []string{operation, "--json-file", "-"})
		var inputErr *LocalInputError
		if !errors.As(err, &inputErr) || inputErr.Code != CodeJSONInputRequired {
			t.Fatalf("error = %v, want %s", err, CodeJSONInputRequired)
		}
		msg := inputErr.Message()
		if !strings.Contains(msg, "--json-file") || strings.Contains(msg, "--json ") {
			t.Errorf("invalid input flags in %q", msg)
		}
		var schemaErr error
		output := captureStdout(t, func() {
			schemaErr = ExecuteSchemaCommand([]string{"ai-studio", operation, "--argument", "json-file"})
		})
		if schemaErr != nil || !json.Valid([]byte(output)) || !strings.Contains(msg, "--argument json-file") {
			t.Errorf("schema hint is unusable: message=%q output=%s error=%v", msg, output, schemaErr)
		}
	})
}
