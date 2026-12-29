package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

type webappPublicContract struct {
	Name, Operation, Method, Path string
	Input                         struct {
		WorkspaceID string `json:"workspace_id"`
		LinkID      string `json:"link_id"`
	} `json:"input"`
	Response        json.RawMessage   `json:"response"`
	ResponseHeaders map[string]string `json:"response_headers"`
	Status          int               `json:"status"`
}

type webappPublicObservation struct {
	method, path, query string
	headers             http.Header
	body                []byte
}

func TestWebappPublicSharedHTTPContracts(t *testing.T) {
	data, err := os.ReadFile("../testdata/product-contracts/webapp_public_http_contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []webappPublicContract
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range cases {
		t.Run(scenario.Name, func(t *testing.T) {
			observations := make(chan webappPublicObservation, 2)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				observations <- webappPublicObservation{method: r.Method, path: r.URL.EscapedPath(), query: r.URL.RawQuery, headers: r.Header.Clone(), body: raw}
				w.Header().Set("Content-Type", "application/json")
				for key, value := range scenario.ResponseHeaders {
					w.Header().Set(key, value)
				}
				w.WriteHeader(scenario.Status)
				_, _ = w.Write(scenario.Response)
			}))
			defer server.Close()
			client, err := sdk.New(server.URL+"/newmoi",
				sdk.WithAPIKey("private-key"), sdk.WithToken("private-token"), sdk.WithSessionCookie("private-cookie"),
				sdk.WithRuntimeAuthorization("private-runtime-grant"), sdk.WithWorkspaceCurrentRoleID("workspace-1", "7"),
				sdk.WithCustomHeader("X-Webapp-Probe", "preserved"),
				sdk.WithCustomHeader("X-Webapp-Link", "old-link"), sdk.WithCustomHeader("X-Webapp-Session", "old-session"),
				sdk.WithCustomHeader("X-MOI-Publication", "spoofed"),
				sdk.WithRequestModifier(func(r *http.Request) {
					r.Header.Set("X-Workspace-ID", "other-workspace")
					r.Header.Set("X-MOI-Role-ID", "8")
					r.Header.Set("Authorization", "Bearer private-token")
					r.Header.Set("Cookie", "private-cookie")
					r.Header.Set("X-API-Key", "private-key")
				}),
			)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			result, goErr := client.Webapp().Current(t.Context(), scenario.Input.WorkspaceID, scenario.Input.LinkID)
			args := []string{scenario.Operation, "--workspace-id", scenario.Input.WorkspaceID, "--link-id", scenario.Input.LinkID}
			assertWebappPublicObservation(t, scenario, observations)
			assertWebappPublicError(t, goErr, scenario)
			var cliErr error
			output := captureStdout(t, func() {
				cliErr = ExecuteWebappCommand(NewContext(client, "default-workspace", false, true, true), args)
			})
			assertWebappPublicObservation(t, scenario, observations)
			assertWebappPublicError(t, cliErr, scenario)
			if webappPublicExpectsError(scenario) {
				if output != "" {
					t.Fatalf("CLI error output=%q", output)
				}
				return
			}
			var envelope struct {
				Data json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal(scenario.Response, &envelope); err != nil {
				t.Fatal(err)
			}
			expected := agentResourceJSON(envelope.Data)
			if result == nil || !reflect.DeepEqual(result.Value, expected) {
				t.Fatalf("Go result=%#v want=%#v", result, expected)
			}
			if got := agentResourceJSON([]byte(output)); !reflect.DeepEqual(got, expected) {
				t.Fatalf("CLI result=%#v want=%#v", got, expected)
			}
		})
	}
}

func webappPublicExpectsError(scenario webappPublicContract) bool {
	return scenario.Status >= 400 || scenario.Name == "malformed-envelope"
}

func assertWebappPublicError(t *testing.T, err error, scenario webappPublicContract) {
	t.Helper()
	if !webappPublicExpectsError(scenario) {
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	var failure *sdk.Error
	if !errors.As(err, &failure) {
		t.Fatalf("error=%T %v", err, err)
	}
	if scenario.Name == "malformed-envelope" {
		if failure.Code != "ErrResponseInvalid" || failure.Status != scenario.Status || failure.RequestID != scenario.ResponseHeaders["X-Request-ID"] {
			t.Fatalf("error=%+v", failure)
		}
		return
	}
	var envelope struct {
		Code    any    `json:"code"`
		Message string `json:"msg"`
	}
	decoder := json.NewDecoder(bytes.NewReader(scenario.Response))
	decoder.UseNumber()
	if err := decoder.Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	if failure.Code != fmt.Sprint(envelope.Code) || failure.Message != envelope.Message || failure.Status != scenario.Status || failure.RequestID != scenario.ResponseHeaders["X-Request-ID"] {
		t.Fatalf("error=%+v", failure)
	}
}

func assertWebappPublicObservation(t *testing.T, scenario webappPublicContract, observations <-chan webappPublicObservation) {
	t.Helper()
	var got webappPublicObservation
	select {
	case got = <-observations:
	default:
		t.Fatal("expected publication request")
	}
	if got.method != scenario.Method || got.path != scenario.Path || got.query != "" || len(got.body) != 0 {
		t.Fatalf("unexpected publication request %s %s", got.method, got.path)
	}
	if !reflect.DeepEqual(got.headers.Values("X-MOI-Publication"), []string{scenario.Input.LinkID}) {
		t.Fatal("expected only the requested publication link")
	}
	if !reflect.DeepEqual(got.headers.Values("X-Workspace-ID"), []string{scenario.Input.WorkspaceID}) {
		t.Fatal("expected only the publication workspace")
	}
	for _, key := range []string{"Content-Type", "X-MOI-Role-ID", "X-API-Key", "Authorization", "Cookie", "X-MOI-Runtime-Authorization", "X-Webapp-Link", "X-Webapp-Session"} {
		if got.headers.Values(key) != nil {
			t.Errorf("unexpected header %s", key)
		}
	}
	if got.headers.Get("X-Webapp-Probe") != "preserved" || got.headers.Get("Accept") != "application/json" {
		t.Fatal("missing custom header or JSON accept header")
	}
}

func TestRetiredWebappCommandsDoNotSendCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("retired command sent %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("private-key"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx := NewContext(client, "default-workspace", false, true, true)
	for _, op := range []string{"resolve", "create-session", "refresh-session"} {
		if err := ExecuteWebappCommand(ctx, []string{op, "--json", `{"link":"old","session":"expired"}`}); err == nil {
			t.Errorf("retired command %s must be rejected", op)
		}
	}
}
