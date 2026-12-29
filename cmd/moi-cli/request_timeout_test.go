package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestCLIExplicitRequestDeadline(t *testing.T) {
	for _, mode := range []string{"sandbox", "moi"} {
		t.Run(mode, func(t *testing.T) {
			for _, tc := range []struct {
				budget  string
				want    string
				success bool
			}{
				{"1s", "DEADLINE_EVIDENCE", true},
				{"20ms", "ErrTimeout", false},
				{"0", "CLI_REQUEST_TIMEOUT_INVALID", false},
				{"-1s", "CLI_REQUEST_TIMEOUT_INVALID", false},
			} {
				t.Run(tc.budget, func(t *testing.T) {
					output, err := runCLIProductFixture(t, mode, "semantic", "--request-timeout", tc.budget,
						"-o", "semantic-model", "query", "--knowledge-base-id", "1", "--json", `{"sql":"SELECT 1"}`)
					if (err == nil) != tc.success || !strings.Contains(output, tc.want) {
						t.Fatalf("request budget %s: %v: %s", tc.budget, err, output)
					}
					if sent := strings.Contains(output, productFixtureRequest); sent != (tc.budget == "1s" || tc.budget == "20ms") {
						t.Fatalf("unexpected product transport use: %s", output)
					}
				})
			}
		})
	}
}

func TestCLILoadAgentPackageExplicitDeadlineOverridesDefault(t *testing.T) {
	pkg := filepath.Join(t.TempDir(), "package.moiagent")
	if err := os.WriteFile(pkg, []byte("synthetic package"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-o", "-no-interactive", "agent", "load-agent-package", "--file-path", pkg}
	if output, err := runCLIProductFixture(t, "pat", "agent", args...); err != nil || !strings.Contains(output, "LOADED_AGENT") {
		t.Fatalf("default budget: %v: %s", err, output)
	}
	output, err := runCLIProductFixture(t, "pat", "agent", append([]string{"--request-timeout", "50ms"}, args...)...)
	if err == nil || !strings.Contains(output, "ErrTimeout") || !strings.Contains(output, productFixtureRequest) {
		t.Fatalf("explicit budget: %v: %s", err, output)
	}
}

const (
	productFixtureEndpoint = "https://moi.example.test/newmoi"
	productFixtureRequest  = "product fixture received request"
)

func runCLIProductFixture(t *testing.T, auth, scenario string, args ...string) (string, error) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if auth == "saved-pat" {
		data := []byte(fmt.Sprintf(`{"endpoint":%q,"api_key":"synthetic-key","workspace_id":"ws-a"}`, args[0]))
		if err := os.WriteFile(filepath.Join(root, "config.json"), data, 0o600); err != nil {
			t.Fatal(err)
		}
		args = args[1:]
	}
	command := exec.CommandContext(t.Context(), binary, append([]string{"-test.run=^TestCLIProductFixtureEntry$", "--", scenario, auth}, args...)...)
	command.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, "MOI_") || strings.HasPrefix(entry, "HOME=")
	})
	command.Env = append(command.Env, "HOME="+root, "MOI_CLI_CONFIG_FILE="+filepath.Join(root, "config.json"),
		"MOI_AUTH_DIR="+root, "MOI_ASTRA_BINARY="+binary, "MOI_ROLE_TEST_ENDPOINT="+productFixtureEndpoint)
	if auth == "sandbox" {
		command.Env = append(command.Env, "MOI_API_KEY=synthetic-key", "MOI_ENDPOINT="+productFixtureEndpoint, "MOI_WORKSPACE_ID=ws-a", "MOI_AGENT_CALL=1")
	}
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err = command.Run()
	if err != nil {
		return stderr.String(), err
	}
	return stdout.String() + stderr.String(), nil
}

// The subprocess enters the real CLI with a virtual clock and a controlled HTTP peer.
func TestCLIProductFixtureEntry(t *testing.T) {
	split := slices.Index(os.Args, "--")
	if split < 0 {
		return
	}
	scenario, auth := os.Args[split+1], os.Args[split+2]
	args := os.Args[split+3:]
	switch auth {
	case "pat":
		args = append([]string{"-auth", "pat", "-api-key", "synthetic-key", "-workspace-id", "ws-a", "-endpoint", productFixtureEndpoint}, args...)
	case "saved-pat":
		args = append([]string{"-auth", "pat"}, args...)
	case "moi":
		args = append([]string{"-auth", "moi"}, args...)
	}
	os.Args = append(os.Args[:1], args...)
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	synctest.Test(t, func(t *testing.T) {
		original := http.DefaultTransport
		defer func() { http.DefaultTransport = original }()
		transport := &cliProductFixtureTransport{scenario: scenario, auth: auth}
		http.DefaultTransport = transport
		main()
	})
}

type cliProductFixtureTransport struct {
	scenario  string
	auth      string
	submitted bool
}

func (fixture *cliProductFixtureTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if fixture.submitted {
		fmt.Fprintln(os.Stderr, "product fixture received duplicate request")
		return nil, fmt.Errorf("duplicate request")
	}
	fixture.submitted = true
	fmt.Fprintln(os.Stderr, productFixtureRequest)
	apiKey, bearer := "synthetic-key", ""
	if fixture.auth == "moi" {
		apiKey, bearer = "", "Bearer synthetic-access"
	}
	if request.Method != http.MethodPost || request.Header.Get("X-Workspace-ID") != "ws-a" ||
		request.Header.Get("X-API-Key") != apiKey || request.Header.Get("Authorization") != bearer ||
		request.Header.Get("X-MOI-Runtime-Authorization") != "" {
		return nil, fmt.Errorf("unexpected product identity or method")
	}
	if strings.HasPrefix(fixture.scenario, "workitem-") && request.URL.Path == "/newmoi/workflow/v2/workitems/catalog/moi:extract/api-service/invoke" {
		return workitemFixtureResponse(request, fixture.scenario)
	}
	switch fixture.scenario {
	case "semantic":
		if request.URL.Path != "/newmoi/semantic-models/runtime/query" {
			return nil, fmt.Errorf("unexpected semantic query route")
		}
		return fixtureResponse(request, http.StatusOK, "application/json", "", 100*time.Millisecond,
			`{"code":"OK","data":{"call_id":"deadline-query","output":{"columns":["evidence"],"rows":[["DEADLINE_EVIDENCE"]]}}}`), nil
	case "agent":
		if request.URL.Path != "/newmoi/workspaces/ws-a/agent-packages/load" {
			return nil, fmt.Errorf("unexpected package load route")
		}
		return fixtureResponse(request, http.StatusOK, "application/json", "", 45*time.Second,
			`{"code":"OK","data":{"agent_id":"LOADED_AGENT"}}`), nil
	default:
		return nil, fmt.Errorf("unexpected product request")
	}
}

func fixtureResponse(request *http.Request, status int, mediaType, executionID string, delay time.Duration, payload string) *http.Response {
	header := http.Header{"Content-Type": {mediaType}}
	if executionID != "" {
		header.Set("X-MOI-Execution-ID", executionID)
	}
	body := &fixtureTerminalBody{ctx: request.Context(), payload: strings.NewReader(payload)}
	if delay > 0 {
		ready := make(chan struct{})
		body.ready = ready
		body.stop = time.AfterFunc(delay, func() { close(ready) })
	}
	return &http.Response{StatusCode: status, Header: header, Body: body, Request: request}
}

type fixtureTerminalBody struct {
	ctx     context.Context
	payload *strings.Reader
	ready   <-chan struct{}
	stop    *time.Timer
}

func (body *fixtureTerminalBody) Read(p []byte) (int, error) {
	if body.ready != nil {
		select {
		case <-body.ctx.Done():
			return 0, body.ctx.Err()
		case <-body.ready:
		}
	}
	return body.payload.Read(p)
}

func (body *fixtureTerminalBody) Close() error {
	if body.stop != nil {
		body.stop.Stop()
	}
	return nil
}
