package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	fixtureWorkitemID        = "execution-receipt"
	fixtureWorkitemMediaType = "application/vnd.moi.workitem-receipt+json"
	fixtureWorkitemSuccess   = `{"code":"OK","data":{"result":{"case_id":"case-a","status":"COMPLETED","result":{"text":"receipt evidence"}}}}`
)

func TestCLIWorkitemExecutionReceipt(t *testing.T) {
	for _, test := range []struct {
		scenario    string
		budget      string
		code        string
		executionID string
		status      int
		want        string
	}{
		{scenario: "workitem-completed", want: "receipt evidence"},
		{scenario: "workitem-short-deadline", budget: "1s", code: "ErrTimeout", executionID: fixtureWorkitemID, status: 202, want: "get-run-result-by-id"},
		{scenario: "workitem-no-receipt", budget: "1s", code: "ErrTimeout"},
		{scenario: "workitem-bad-id", code: "ErrResponseInvalid", status: 202},
		{scenario: "workitem-missing-id", code: "ErrResponseInvalid", status: 202},
		{scenario: "workitem-bad-type", code: "ErrResponseInvalid", status: 202},
		{scenario: "workitem-bad-terminal", code: "ErrResponseInvalid", executionID: fixtureWorkitemID, status: 200},
		{scenario: "workitem-service-timeout", code: "ErrUpstreamTimeout", executionID: fixtureWorkitemID, status: 504, want: "service budget expired"},
		{scenario: "workitem-business-failure", want: "operator rejected input"},
		{scenario: "workitem-forbidden", code: "ErrForbidden", status: 403, want: "invoke denied"},
		{scenario: "workitem-legacy", want: "receipt evidence"},
	} {
		t.Run(test.scenario, func(t *testing.T) {
			args := []string{"-o", "workflow", "invoke-workitem-api-service", "-node-id", "moi:extract",
				"-json", `{"service_name":"extract","version":"v1","type":"operator","payload":{"text":"receipt evidence"}}`}
			if test.budget != "" {
				args = append([]string{"--request-timeout", test.budget}, args...)
			}
			output, err := runCLIProductFixture(t, "pat", test.scenario, args...)
			diagnostic, ok := strings.CutPrefix(output, productFixtureRequest+"\n")
			if !ok && (test.code != "" || !strings.Contains(output, productFixtureRequest)) || strings.Contains(output, "duplicate request") {
				t.Fatalf("expected one WorkItem POST, got %v: %s", err, output)
			}
			if test.code == "" {
				if err != nil || !strings.Contains(output, test.want) {
					t.Fatalf("WorkItem result: %v: %s", err, output)
				}
				return
			}
			var failure struct {
				Code    string
				Status  int
				Message string
				Details map[string]any
			}
			if err == nil || json.Unmarshal([]byte(diagnostic), &failure) != nil ||
				failure.Code != test.code || failure.Status != test.status || !strings.Contains(failure.Message, test.want) {
				t.Fatalf("unexpected WorkItem error: %v: %s", err, output)
			}
			id, carriesID := failure.Details["execution_id"]
			if (test.executionID == "" && carriesID) || (test.executionID != "" && id != test.executionID) {
				t.Fatalf("expected execution ID %q: %s", test.executionID, output)
			}
		})
	}
}

func workitemFixtureResponse(request *http.Request, scenario string) (*http.Response, error) {
	status, mediaType, id, delay, payload := http.StatusAccepted, fixtureWorkitemMediaType, fixtureWorkitemID, time.Duration(0),
		`{"status":200,"response":`+fixtureWorkitemSuccess+`}`
	// A legacy server on the same URL sends headers only after execution ends.
	if scenario == "workitem-legacy" || request.Header.Get("Accept") != fixtureWorkitemMediaType {
		if scenario != "workitem-legacy" {
			if err := waitWorkitemFixtureEvent(request, 45*time.Second); err != nil {
				return nil, err
			}
		}
		return fixtureResponse(request, http.StatusOK, "application/json", "", 0, fixtureWorkitemSuccess), nil
	}
	switch scenario {
	case "workitem-completed":
		delay = 45 * time.Second
	case "workitem-short-deadline":
		if err := waitWorkitemFixtureEvent(request, 750*time.Millisecond); err != nil {
			return nil, err
		}
		delay = 45 * time.Second
	case "workitem-no-receipt":
		if err := waitWorkitemFixtureEvent(request, 45*time.Second); err != nil {
			return nil, err
		}
	case "workitem-bad-id":
		id = "bad id"
	case "workitem-missing-id":
		id = ""
	case "workitem-bad-type":
		mediaType = "application/json"
	case "workitem-bad-terminal":
		payload = `{"status":200,"response":{"code":"OK","data":{}}}`
	case "workitem-service-timeout":
		delay = 60 * time.Second
		payload = `{"status":504,"response":{"code":"ErrUpstreamTimeout","msg":"service budget expired"}}`
	case "workitem-business-failure":
		payload = `{"status":200,"response":{"code":"OK","data":{"result":{"case_id":"case-a","status":"FAILED","error":"operator rejected input"}}}}`
	case "workitem-forbidden":
		return fixtureResponse(request, http.StatusForbidden, "application/json", "", 0, `{"code":"ErrForbidden","msg":"invoke denied"}`), nil
	}
	return fixtureResponse(request, status, mediaType, id, delay, payload), nil
}

func waitWorkitemFixtureEvent(request *http.Request, delay time.Duration) error {
	ready := make(chan struct{})
	timer := time.AfterFunc(delay, func() { close(ready) })
	defer timer.Stop()
	select {
	case <-ready:
		return nil
	case <-request.Context().Done():
		return request.Context().Err()
	}
}
