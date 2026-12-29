package commands

import (
	"strings"
	"testing"
	"time"
)

func TestRequestTimeout(t *testing.T) {
	for _, test := range []struct {
		command string
		args    []string
		want    time.Duration
	}{
		{"file", []string{"analyze-image", "--file", "image.jpg"}, runtimeImageAnalysisCLITimeout},
		{"catalog", []string{"analyze-runtime-image"}, runtimeImageAnalysisCLITimeout},
		{"file", []string{"download"}, 30 * time.Second},
		{"file", []string{"upload"}, 30 * time.Second},
		{"catalog", []string{"list"}, 30 * time.Second},
		{"workflow", []string{"invoke-workitem-api-service"}, 10 * time.Minute},
		{"workflow", []string{"run"}, 30 * time.Second},
		{"file", nil, 30 * time.Second},
		{"sql", []string{"run"}, 10 * time.Minute},
		{"sql", []string{"execute-query"}, 10 * time.Minute},
		{"sql", []string{"execute"}, 10 * time.Minute},
		{"sql", []string{"list"}, 30 * time.Second},
		{"sql", nil, 30 * time.Second},
		{"agent", []string{"load-agent-package", "--file", "agent.moiagent"}, 5 * time.Minute},
		{"agent", []string{"export-agent-package"}, 30 * time.Second},
		{"agent", nil, 30 * time.Second},
		{"semantic-model", []string{"create-with-sources", "--name", "kb"}, 5 * time.Minute},
		{"semantic-model", []string{"append-sources", "--model-id", "1"}, 5 * time.Minute},
		{"semantic-model", []string{"create-empty"}, 30 * time.Second},
		{"semantic-model", []string{"list"}, 30 * time.Second},
	} {
		t.Run(test.command+"/"+strings.Join(test.args, " "), func(t *testing.T) {
			if got := RequestTimeout(test.command, test.args); got != test.want {
				t.Fatalf("request timeout = %s, want %s", got, test.want)
			}
		})
	}
}
