package commands

// Regression tests for https://github.com/matrixorigin/matrixflow/issues/21651
// Behavior domain: moi-cli --dsl-yaml input resolution (inline YAML vs file input).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

func writeDSLYAMLFixture(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workflow.yaml")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newDSLRecordingServer(t *testing.T) (*httptest.Server, *int, *string) {
	t.Helper()
	requests := 0
	var receivedDSL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if dsl, ok := body["dsl_yaml"].(string); ok {
			receivedDSL = dsl
		}
		if strings.Contains(r.URL.Path, "workflow-templates") {
			_, _ = w.Write([]byte(`{"code":"OK","data":{"id":101,"workspace_id":"workspace","name":"tpl","definition_format":"dsl","dsl_yaml":""}}`))
			return
		}
		_, _ = w.Write([]byte(`{"code":"OK","data":{"workflow":{"id":"saved"}}}`))
	}))
	t.Cleanup(server.Close)
	return server, &requests, &receivedDSL
}

func newDSLTestContext(t *testing.T, server *httptest.Server) *Context {
	t.Helper()
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("key"))
	if err != nil {
		t.Fatal(err)
	}
	return NewContext(client, "workspace", false, true, true)
}

func TestDSLYAMLFileInputDeploy(t *testing.T) {
	fileContent := "workflow:\n  root: main\n  nets:\n    main:\n      nodes: {}\n"
	server, requests, receivedDSL := newDSLRecordingServer(t)
	ctx := newDSLTestContext(t, server)

	t.Run("at-prefixed file path is read from disk", func(t *testing.T) {
		*requests, *receivedDSL = 0, ""
		path := writeDSLYAMLFixture(t, fileContent)
		if err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "file-input", "--dsl-yaml", "@" + path}); err != nil {
			t.Fatalf("deploy with @file rejected: %v", err)
		}
		if *receivedDSL != fileContent {
			t.Errorf("server received dsl_yaml %q, want file content %q", *receivedDSL, fileContent)
		}
		if *requests != 1 {
			t.Errorf("server requests = %d, want exactly 1", *requests)
		}
	})

	t.Run("bare file path is detected and read", func(t *testing.T) {
		*requests, *receivedDSL = 0, ""
		path := writeDSLYAMLFixture(t, fileContent)
		if err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "file-input", "--dsl-yaml", path}); err != nil {
			t.Fatalf("deploy with bare path rejected: %v", err)
		}
		if *receivedDSL != fileContent {
			t.Errorf("server received dsl_yaml %q, want file content %q", *receivedDSL, fileContent)
		}
		if *requests != 1 {
			t.Errorf("server requests = %d, want exactly 1", *requests)
		}
	})

	t.Run("inline YAML still passes through unchanged", func(t *testing.T) {
		*requests, *receivedDSL = 0, ""
		if err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "inline", "--dsl-yaml", "workflow: {}"}); err != nil {
			t.Fatalf("deploy with inline YAML rejected: %v", err)
		}
		if *receivedDSL != "workflow: {}" {
			t.Errorf("server received dsl_yaml %q, want inline %q", *receivedDSL, "workflow: {}")
		}
	})

	t.Run("inline YAML wins when it also names an existing file", func(t *testing.T) {
		*requests, *receivedDSL = 0, ""
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "workflow: {}"), []byte("decoy content that must not be sent"), 0600); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		if err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "collision", "--dsl-yaml", "workflow: {}"}); err != nil {
			t.Fatalf("deploy with colliding inline YAML rejected: %v", err)
		}
		if *receivedDSL != "workflow: {}" {
			t.Errorf("server received dsl_yaml %q, want the inline YAML itself", *receivedDSL)
		}
	})

	t.Run("at-dash reads YAML from stdin", func(t *testing.T) {
		*requests, *receivedDSL = 0, ""
		path := writeDSLYAMLFixture(t, fileContent)
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		previous := os.Stdin
		os.Stdin = file
		t.Cleanup(func() { os.Stdin = previous; _ = file.Close() })
		if err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "stdin-input", "--dsl-yaml", "@-"}); err != nil {
			t.Fatalf("deploy with @- stdin rejected: %v", err)
		}
		if *receivedDSL != fileContent {
			t.Errorf("server received dsl_yaml %q, want stdin content %q", *receivedDSL, fileContent)
		}
	})

	t.Run("bare path naming a directory fails locally", func(t *testing.T) {
		*requests = 0
		dir := t.TempDir()
		err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "dir-input", "--dsl-yaml", dir})
		if err == nil {
			t.Fatal("bare directory path accepted as YAML content")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
		if !strings.Contains(err.Error(), dir) {
			t.Errorf("error %q does not name the mistaken directory %q", err, dir)
		}
	})

	t.Run("sequence YAML is not treated as inline workflow YAML", func(t *testing.T) {
		*requests = 0
		err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "seq-input", "--dsl-yaml", "- a\n- b"})
		if err == nil {
			t.Fatal("sequence YAML accepted as inline workflow YAML")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
		if !strings.Contains(err.Error(), "- a") {
			t.Errorf("error %q does not echo the mistaken input", err)
		}
		if !strings.Contains(err.Error(), "inline YAML") {
			t.Errorf("error %q does not state the accepted forms", err)
		}
	})

	t.Run("at alone is treated as a file input and fails locally", func(t *testing.T) {
		*requests = 0
		err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "at-alone", "--dsl-yaml", "@"})
		if err == nil {
			t.Fatal("bare @ accepted")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
		if !strings.Contains(err.Error(), "cannot be read") {
			t.Errorf("error %q does not report the read failure of the empty target", err)
		}
	})

	t.Run("bare value that is neither YAML nor an existing file fails locally", func(t *testing.T) {
		*requests = 0
		missing := filepath.Join(t.TempDir(), "does-not-exist.yaml")
		err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "mistyped", "--dsl-yaml", missing})
		if err == nil {
			t.Fatal("nonexistent bare path accepted as YAML content")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
		if !strings.Contains(err.Error(), missing) {
			t.Errorf("error %q does not name the mistaken path %q", err, missing)
		}
	})

	t.Run("at-prefixed missing file fails locally", func(t *testing.T) {
		*requests = 0
		missing := filepath.Join(t.TempDir(), "missing.yaml")
		err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "mistyped", "--dsl-yaml", "@" + missing})
		if err == nil {
			t.Fatal("@missing file accepted")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
		if !strings.Contains(err.Error(), missing) {
			t.Errorf("error %q does not name the missing file %q", err, missing)
		}
	})
}

func TestDSLYAMLFileInputUpdateAndTemplates(t *testing.T) {
	fileContent := "workflow:\n  root: main\n  nets:\n    main:\n      nodes: {}\n"
	server, _, receivedDSL := newDSLRecordingServer(t)
	ctx := newDSLTestContext(t, server)

	t.Run("update reads at-prefixed file", func(t *testing.T) {
		*receivedDSL = ""
		path := writeDSLYAMLFixture(t, fileContent)
		if err := ExecuteWorkflowCommand(ctx, []string{"update", "--workflow-id", "saved", "--dsl-yaml", "@" + path}); err != nil {
			t.Fatalf("update with @file rejected: %v", err)
		}
		if *receivedDSL != fileContent {
			t.Errorf("server received dsl_yaml %q, want file content %q", *receivedDSL, fileContent)
		}
	})

	t.Run("update reads bare file path", func(t *testing.T) {
		*receivedDSL = ""
		path := writeDSLYAMLFixture(t, fileContent)
		if err := ExecuteWorkflowCommand(ctx, []string{"update", "--workflow-id", "saved", "--dsl-yaml", path}); err != nil {
			t.Fatalf("update with bare path rejected: %v", err)
		}
		if *receivedDSL != fileContent {
			t.Errorf("server received dsl_yaml %q, want file content %q", *receivedDSL, fileContent)
		}
	})

	t.Run("update still clears with explicit empty value", func(t *testing.T) {
		*receivedDSL = "sentinel"
		if err := ExecuteWorkflowCommand(ctx, []string{"update", "--workflow-id", "saved", "--dsl-yaml", ""}); err != nil {
			t.Fatalf("update with empty dsl-yaml rejected: %v", err)
		}
		if *receivedDSL != "" {
			t.Errorf("server received dsl_yaml %q, want empty clear value", *receivedDSL)
		}
	})

	t.Run("create-workflow-template reads at-prefixed file", func(t *testing.T) {
		*receivedDSL = ""
		path := writeDSLYAMLFixture(t, fileContent)
		if err := ExecuteWorkflowCommand(ctx, []string{"create-workflow-template", "--name", "tpl", "--dsl-yaml", "@" + path}); err != nil {
			t.Fatalf("create-workflow-template with @file rejected: %v", err)
		}
		if *receivedDSL != fileContent {
			t.Errorf("server received dsl_yaml %q, want file content %q", *receivedDSL, fileContent)
		}
	})

	t.Run("update-workflow-template reads at-prefixed file", func(t *testing.T) {
		*receivedDSL = ""
		path := writeDSLYAMLFixture(t, fileContent)
		if err := ExecuteWorkflowCommand(ctx, []string{"update-workflow-template", "--template-id", "tpl-1", "--name", "tpl", "--dsl-yaml", "@" + path}); err != nil {
			t.Fatalf("update-workflow-template with @file rejected: %v", err)
		}
		if *receivedDSL != fileContent {
			t.Errorf("server received dsl_yaml %q, want file content %q", *receivedDSL, fileContent)
		}
	})
}

// Every command sharing the resolution contract must reject invalid input
// locally before the request leaves the CLI; a positive test alone cannot pin
// the error propagation of each command's wiring.
func TestDSLYAMLFileInputRejectsLocallyAcrossCommands(t *testing.T) {
	server, requests, _ := newDSLRecordingServer(t)
	ctx := newDSLTestContext(t, server)

	for _, command := range []struct {
		name string
		args func(missing string) []string
	}{
		{"deploy", func(missing string) []string {
			return []string{"deploy", "--name", "negative", "--dsl-yaml", missing}
		}},
		{"update", func(missing string) []string {
			return []string{"update", "--workflow-id", "saved", "--dsl-yaml", missing}
		}},
		{"create-workflow-template", func(missing string) []string {
			return []string{"create-workflow-template", "--name", "tpl", "--dsl-yaml", missing}
		}},
		{"update-workflow-template", func(missing string) []string {
			return []string{"update-workflow-template", "--template-id", "tpl-1", "--name", "tpl", "--dsl-yaml", missing}
		}},
	} {
		t.Run(command.name, func(t *testing.T) {
			before := *requests
			missing := filepath.Join(t.TempDir(), "does-not-exist.yaml")
			err := ExecuteWorkflowCommand(ctx, command.args(missing))
			if err == nil {
				t.Fatalf("%s accepted a nonexistent bare path as YAML content", command.name)
			}
			if *requests != before {
				t.Errorf("%s let invalid local input reach the server", command.name)
			}
			if !strings.Contains(err.Error(), missing) {
				t.Errorf("%s error %q does not name the mistaken path %q", command.name, err, missing)
			}
		})
	}
}

// Boundary shapes of the input-resolution contract: read failures, invalid
// inline syntax, escape hatches, and passthrough of file content. Most of
// these never reach the server; every rejection must name the mistaken input.
func TestDSLYAMLInputBoundaryShapes(t *testing.T) {
	fileContent := "workflow:\n  root: main\n  nets:\n    main:\n      nodes: {}\n"
	server, requests, receivedDSL := newDSLRecordingServer(t)
	ctx := newDSLTestContext(t, server)

	t.Run("bare existing but unreadable file fails locally", func(t *testing.T) {
		*requests = 0
		path := writeDSLYAMLFixture(t, fileContent)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "unreadable", "--dsl-yaml", path})
		if err == nil {
			t.Fatal("unreadable bare file accepted as YAML content")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
		if !strings.Contains(err.Error(), "cannot be read") || !strings.Contains(err.Error(), path) {
			t.Errorf("error %q does not report the unreadable file %q", err, path)
		}
	})

	t.Run("at-prefixed directory fails locally", func(t *testing.T) {
		*requests = 0
		dir := t.TempDir()
		err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "at-dir", "--dsl-yaml", "@" + dir})
		if err == nil {
			t.Fatal("@directory accepted")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
		if !strings.Contains(err.Error(), "cannot be read") || !strings.Contains(err.Error(), dir) {
			t.Errorf("error %q does not report the directory %q", err, dir)
		}
	})

	t.Run("at-prefixed unreadable file fails locally", func(t *testing.T) {
		*requests = 0
		path := writeDSLYAMLFixture(t, fileContent)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "at-unreadable", "--dsl-yaml", "@" + path})
		if err == nil {
			t.Fatal("@unreadable file accepted")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
		if !strings.Contains(err.Error(), "cannot be read") {
			t.Errorf("error %q does not report a read failure", err)
		}
	})

	t.Run("at-dash stdin read failure fails locally", func(t *testing.T) {
		*requests = 0
		path := writeDSLYAMLFixture(t, fileContent)
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		previous := os.Stdin
		os.Stdin = file
		t.Cleanup(func() { os.Stdin = previous })
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		err = ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "stdin-closed", "--dsl-yaml", "@-"})
		if err == nil {
			t.Fatal("@- with an unreadable stdin accepted")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
		if !strings.Contains(err.Error(), "cannot be read") {
			t.Errorf("error %q does not report a read failure", err)
		}
	})

	t.Run("invalid inline YAML fails locally with the parse error", func(t *testing.T) {
		*requests = 0
		invalid := "workflow: [unclosed"
		err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "invalid-inline", "--dsl-yaml", invalid})
		if err == nil {
			t.Fatal("syntactically invalid inline YAML accepted")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
		if !strings.Contains(err.Error(), "parse error") {
			t.Errorf("error %q does not surface the YAML parse error", err)
		}
		if !strings.Contains(err.Error(), "workflow: [unclosed") {
			t.Errorf("error %q does not echo the mistaken input", err)
		}
	})

	t.Run("whitespace-only value fails locally instead of clearing", func(t *testing.T) {
		*requests = 0
		err := ExecuteWorkflowCommand(ctx, []string{"update", "--workflow-id", "saved", "--dsl-yaml", "   \n"})
		if err == nil {
			t.Fatal("whitespace-only dsl-yaml accepted — update must not silently clear on whitespace")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
	})

	t.Run("comment-only value fails locally", func(t *testing.T) {
		*requests = 0
		err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "comment-only", "--dsl-yaml", "# comment"})
		if err == nil {
			t.Fatal("comment-only YAML accepted as inline workflow YAML")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
	})

	t.Run("null scalar fails locally", func(t *testing.T) {
		*requests = 0
		err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "null-input", "--dsl-yaml", "null"})
		if err == nil {
			t.Fatal("null scalar accepted as inline workflow YAML")
		}
		if *requests != 0 {
			t.Error("invalid local input reached the server")
		}
	})

	t.Run("multiline inline YAML with document markers passes through unchanged", func(t *testing.T) {
		*requests, *receivedDSL = 0, ""
		block := "---\nworkflow:\n  root: main\n  nets:\n    main:\n      nodes: {}\n"
		if err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "multiline", "--dsl-yaml", block}); err != nil {
			t.Fatalf("deploy with multiline inline YAML rejected: %v", err)
		}
		if *receivedDSL != block {
			t.Errorf("server received dsl_yaml %q, want the inline document unchanged", *receivedDSL)
		}
	})

	t.Run("at-prefixed colliding path escapes the inline-wins rule", func(t *testing.T) {
		*requests, *receivedDSL = 0, ""
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "workflow: {}"), []byte(fileContent), 0600); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		if err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "escape", "--dsl-yaml", "@workflow: {}"}); err != nil {
			t.Fatalf("deploy with @colliding-path rejected: %v", err)
		}
		if *receivedDSL != fileContent {
			t.Errorf("server received dsl_yaml %q, want the file content — @ must escape inline detection", *receivedDSL)
		}
	})

	t.Run("file containing sequence YAML passes through to the server", func(t *testing.T) {
		*requests, *receivedDSL = 0, ""
		sequence := "- a\n- b\n"
		path := writeDSLYAMLFixture(t, sequence)
		if err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "seqfile", "--dsl-yaml", path}); err != nil {
			t.Fatalf("deploy with a sequence-YAML file rejected: %v", err)
		}
		if *receivedDSL != sequence {
			t.Errorf("server received dsl_yaml %q, want file content unchanged — validity is the server's call", *receivedDSL)
		}
	})

	t.Run("file containing invalid YAML passes through to the server", func(t *testing.T) {
		*requests, *receivedDSL = 0, ""
		invalid := "workflow: [unclosed\n"
		path := writeDSLYAMLFixture(t, invalid)
		if err := ExecuteWorkflowCommand(ctx, []string{"deploy", "--name", "badfile", "--dsl-yaml", path}); err != nil {
			t.Fatalf("deploy with an invalid-YAML file rejected: %v", err)
		}
		if *receivedDSL != invalid {
			t.Errorf("server received dsl_yaml %q, want file content unchanged — validity is the server's call", *receivedDSL)
		}
	})

	// Deploy rejects empty content server-side (ErrDSLYAMLRequired), so the
	// empty-input boundary is pinned through update, where empty content is the
	// documented clear: file input must behave exactly like the inline "".
	t.Run("empty file passes through to the server", func(t *testing.T) {
		*requests = 0
		path := writeDSLYAMLFixture(t, "")
		if err := ExecuteWorkflowCommand(ctx, []string{"update", "--workflow-id", "saved", "--dsl-yaml", path}); err != nil {
			t.Fatalf("update with an empty file rejected: %v", err)
		}
		if *requests != 1 {
			t.Errorf("server requests = %d, want 1 — empty file content must reach the server", *requests)
		}
		if *receivedDSL != "" {
			t.Errorf("server received dsl_yaml %q, want empty file content", *receivedDSL)
		}
	})

	t.Run("empty stdin passes through to the server", func(t *testing.T) {
		*requests = 0
		path := writeDSLYAMLFixture(t, "")
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		previous := os.Stdin
		os.Stdin = file
		t.Cleanup(func() { os.Stdin = previous; _ = file.Close() })
		if err := ExecuteWorkflowCommand(ctx, []string{"update", "--workflow-id", "saved", "--dsl-yaml", "@-"}); err != nil {
			t.Fatalf("update with empty stdin rejected: %v", err)
		}
		if *requests != 1 {
			t.Errorf("server requests = %d, want 1 — empty stdin content must reach the server", *requests)
		}
		if *receivedDSL != "" {
			t.Errorf("server received dsl_yaml %q, want empty stdin content", *receivedDSL)
		}
	})
}
