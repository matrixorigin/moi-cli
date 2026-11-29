package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/matrixorigin/matrixflow/sdk/go-worker-sdk/agentpackage"
)

func TestCollectAgentPackageSourceFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "prompts"), 0o755); err != nil {
		t.Fatalf("mkdir prompts: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agent.yaml"), []byte("manifest"), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "prompts", "main.md"), []byte("prompt"), 0o644); err != nil {
		t.Fatalf("write prompt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assistant.moiagent"), []byte("previous package"), 0o644); err != nil {
		t.Fatalf("write package output: %v", err)
	}

	files, err := collectAgentPackageSourceFiles(dir)
	if err != nil {
		t.Fatalf("collectAgentPackageSourceFiles() error = %v", err)
	}
	if string(files["agent.yaml"]) != "manifest" {
		t.Fatalf("agent.yaml = %q", string(files["agent.yaml"]))
	}
	if string(files["prompts/main.md"]) != "prompt" {
		t.Fatalf("prompts/main.md = %q", string(files["prompts/main.md"]))
	}
	if _, ok := files["assistant.moiagent"]; ok {
		t.Fatalf("collected package output file: %+v", files)
	}
}

func TestBuildAgentInitTemplateFilesDescriptionPresence(t *testing.T) {
	withoutDescription, err := buildAgentInitTemplateFiles(agentInitTemplateInput{
		AgentID:     "com.example.agent",
		Name:        "Example Agent",
		Version:     "1.0.0",
		Model:       "qwen",
		Instruction: "Answer briefly.",
	})
	if err != nil {
		t.Fatalf("buildAgentInitTemplateFiles() without description error = %v", err)
	}
	if strings.Contains(string(withoutDescription["agent.yaml"]), "\ndescription:") {
		t.Fatalf("agent.yaml unexpectedly contains description:\n%s", string(withoutDescription["agent.yaml"]))
	}

	description := "CLI generated description"
	withDescription, err := buildAgentInitTemplateFiles(agentInitTemplateInput{
		AgentID:     "com.example.agent",
		Name:        "Example Agent",
		Description: &description,
		Version:     "1.0.0",
		Model:       "qwen",
		Instruction: "Answer briefly.",
	})
	if err != nil {
		t.Fatalf("buildAgentInitTemplateFiles() with description error = %v", err)
	}
	if !strings.Contains(string(withDescription["agent.yaml"]), "description: \"CLI generated description\"\n") {
		t.Fatalf("agent.yaml missing description:\n%s", string(withDescription["agent.yaml"]))
	}
}

func TestWriteAgentPackageOutputRejectsExistingWithoutOverwrite(t *testing.T) {
	output := filepath.Join(t.TempDir(), "assistant.moiagent")
	if err := os.WriteFile(output, []byte("existing"), 0o644); err != nil {
		t.Fatalf("write existing output: %v", err)
	}
	err := writeAgentPackageOutput(output, []byte("new"), false)
	if err == nil {
		t.Fatal("writeAgentPackageOutput() error = nil, want existing file error")
	}
	data, readErr := os.ReadFile(output)
	if readErr != nil {
		t.Fatalf("read output: %v", readErr)
	}
	if string(data) != "existing" {
		t.Fatalf("output changed to %q, want existing", string(data))
	}
}

func TestRunAgentVerifySource(t *testing.T) {
	dir := writeAgentPackageSourceForTest(t)
	if err := runAgentVerify(&Context{RunningMOIVersion: "3.0.4"}, []string{"--source", dir}); err != nil {
		t.Fatalf("runAgentVerify(--source) error = %v", err)
	}
}

func TestAgentPackageSourceDoesNotBuildTools(t *testing.T) {
	dir := writeAgentPackageSourceForTest(t)
	input := filepath.Join(dir, "custom", "tools", "example", "tool.py")
	if err := os.MkdirAll(filepath.Dir(input), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, []byte("print('example')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "assistant.moiagent")
	ctx := &Context{RunningMOIVersion: "3.0.4"}
	if err := runAgentBuild(ctx, []string{"--source", dir, "--output", output}); err == nil {
		t.Fatal("agent build produced a package from tool source")
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("failed build left an output package: %v", err)
	}
	if err := runAgentVerify(ctx, []string{"--source", dir}); err == nil {
		t.Fatal("agent verify accepted unbuilt tool source")
	}
}

func TestRunAgentVerifyRequiresExactlyOneInput(t *testing.T) {
	dir := writeAgentPackageSourceForTest(t)
	output := filepath.Join(t.TempDir(), "assistant.moiagent")
	data, _, err := buildAgentPackageFromSource(dir, "3.0.4")
	if err != nil {
		t.Fatalf("buildAgentPackageFromSource() error = %v", err)
	}
	if err := os.WriteFile(output, data, 0o644); err != nil {
		t.Fatalf("write package: %v", err)
	}

	err = runAgentVerify(&Context{RunningMOIVersion: "3.0.4"}, []string{"--source", dir, "--file", output})
	if err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("runAgentVerify(--source --file) error = %v, want exactly one", err)
	}
}

func TestRunAgentUnpackWritesEditableSource(t *testing.T) {
	dir := writeAgentPackageSourceForTest(t)
	data, _, err := buildAgentPackageFromSource(dir, "3.0.4")
	if err != nil {
		t.Fatalf("buildAgentPackageFromSource() error = %v", err)
	}
	packagePath := filepath.Join(t.TempDir(), "assistant.moiagent")
	if err := os.WriteFile(packagePath, data, 0o644); err != nil {
		t.Fatalf("write package: %v", err)
	}
	output := filepath.Join(t.TempDir(), "source")
	if err := runAgentUnpack(&Context{RunningMOIVersion: "3.0.4"}, []string{"--file", packagePath, "--output", output}); err != nil {
		t.Fatalf("runAgentUnpack() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(output, agentpackage.ChecksumPath)); !os.IsNotExist(err) {
		t.Fatalf("checksums.txt stat error = %v, want not exist", err)
	}
	rebuilt, _, err := buildAgentPackageFromSource(output, "3.0.4")
	if err != nil {
		t.Fatalf("buildAgentPackageFromSource(unpacked) error = %v", err)
	}
	if !bytes.Equal(rebuilt, data) {
		t.Fatal("unpacked configuration changed when rebuilt")
	}
}

func writeAgentPackageSourceForTest(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "prompts"), 0o755); err != nil {
		t.Fatalf("mkdir prompts: %v", err)
	}
	manifest := []byte(`schemaVersion: 1
id: com.example.agent
version: 1.0.0
name: Example Agent
model: qwen3.6-plus
minMOIVersion: 3.0.0
instruction:
  path: prompts/role.md
moiResourceRefs:
  tools: []
  skills: []
  knowledgeBases: []
`)
	if err := os.WriteFile(filepath.Join(dir, "agent.yaml"), manifest, 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "prompts", "role.md"), []byte("You are concise."), 0o644); err != nil {
		t.Fatalf("write prompt: %v", err)
	}
	return dir
}
