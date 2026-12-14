package agentpackage

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestBuildAndParsePackage(t *testing.T) {
	files := validPackageFiles()
	data, err := Build(files, "3.0.4")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	pkg, err := Parse(data, "3.0.4")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if pkg.Manifest.ID != "assistant" || pkg.Manifest.Version != "1.0.0" {
		t.Fatalf("agent identity = %s@%s, want assistant@1.0.0", pkg.Manifest.ID, pkg.Manifest.Version)
	}
	if pkg.Files[ChecksumPath] == nil {
		t.Fatalf("built package missing %s", ChecksumPath)
	}
	if len(pkg.Manifest.MOIResourceRefs.CatalogFiles) != 0 {
		t.Fatalf("legacy package catalogFiles = %+v, want empty", pkg.Manifest.MOIResourceRefs.CatalogFiles)
	}
}

func TestBuildAndParsePackagePreservesCatalogFilesAndDigest(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(string(files[ManifestPath]), "  knowledgeBases: []\n", `  knowledgeBases: []
  catalogFiles:
    - workspaceID: ws_1
      volumeID: 42
      fileID: 2765842e-ec4f-4d15-a659-3f3cf056cfc3
    - workspaceID: ws_1
      volumeID: 42
      fileID: 93867890-9dc8-4367-afde-2a3a8050f0be
`, 1))
	data, err := Build(files, "3.0.4")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	pkg, err := Parse(data, "3.0.4")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	want := []CatalogFileRef{
		{WorkspaceID: "ws_1", VolumeID: 42, FileID: "2765842e-ec4f-4d15-a659-3f3cf056cfc3"},
		{WorkspaceID: "ws_1", VolumeID: 42, FileID: "93867890-9dc8-4367-afde-2a3a8050f0be"},
	}
	if fmt.Sprint(pkg.Manifest.MOIResourceRefs.CatalogFiles) != fmt.Sprint(want) {
		t.Fatalf("catalogFiles = %+v, want %+v", pkg.Manifest.MOIResourceRefs.CatalogFiles, want)
	}

	changed := validPackageFiles()
	changed[ManifestPath] = []byte(strings.Replace(string(files[ManifestPath]), "93867890-9dc8-4367-afde-2a3a8050f0be", "1666bdb9-317e-4684-ae03-fbe8d613b653", 1))
	changedData, err := Build(changed, "3.0.4")
	if err != nil {
		t.Fatalf("Build(changed) error = %v", err)
	}
	changedPkg, err := Parse(changedData, "3.0.4")
	if err != nil {
		t.Fatalf("Parse(changed) error = %v", err)
	}
	if pkg.Digest == changedPkg.Digest {
		t.Fatalf("catalogFiles change did not change package digest: %s", pkg.Digest)
	}
}

func TestBuildRejectsInvalidCatalogFileRefs(t *testing.T) {
	for name, catalogFiles := range map[string]string{
		"empty_workspace": "    - workspaceID: \"\"\n      volumeID: 1\n      fileID: 2765842e-ec4f-4d15-a659-3f3cf056cfc3\n",
		"zero_volume":     "    - workspaceID: ws_1\n      volumeID: 0\n      fileID: 2765842e-ec4f-4d15-a659-3f3cf056cfc3\n",
		"empty_file_id":   "    - workspaceID: ws_1\n      volumeID: 1\n      fileID: \"\"\n",
		"file_id_path":    "    - workspaceID: ws_1\n      volumeID: 1\n      fileID: folder/file-a\n",
		"duplicate": "    - workspaceID: ws_1\n      volumeID: 1\n      fileID: 2765842e-ec4f-4d15-a659-3f3cf056cfc3\n" +
			"    - workspaceID: ws_1\n      volumeID: 1\n      fileID: 2765842e-ec4f-4d15-a659-3f3cf056cfc3\n",
	} {
		t.Run(name, func(t *testing.T) {
			files := validPackageFiles()
			files[ManifestPath] = []byte(strings.Replace(string(files[ManifestPath]), "  knowledgeBases: []\n", "  knowledgeBases: []\n  catalogFiles:\n"+catalogFiles, 1))
			if _, err := Build(files, "3.0.4"); !errors.Is(err, ErrInvalidPackage) {
				t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
			}
		})
	}
}

func TestBuildAcceptsSameFileIDInDistinctCatalogLocations(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(string(files[ManifestPath]), "  knowledgeBases: []\n", `  knowledgeBases: []
  catalogFiles:
    - workspaceID: ws_1
      volumeID: 1
      fileID: 2765842e-ec4f-4d15-a659-3f3cf056cfc3
    - workspaceID: ws_1
      volumeID: 2
      fileID: 2765842e-ec4f-4d15-a659-3f3cf056cfc3
`, 1))
	if _, err := Build(files, "3.0.4"); err != nil {
		t.Fatalf("Build() error = %v", err)
	}
}

func TestValidateCatalogFileRefsAcceptsStableNonUUIDFileID(t *testing.T) {
	if err := ValidateCatalogFileRefs([]CatalogFileRef{{WorkspaceID: "ws_1", VolumeID: 42, FileID: "catalog-file-A"}}); err != nil {
		t.Fatalf("ValidateCatalogFileRefs() error = %v", err)
	}
}

func TestBuildRejectsNullCatalogFiles(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(string(files[ManifestPath]), "  knowledgeBases: []\n", "  knowledgeBases: []\n  catalogFiles: null\n", 1))
	if _, err := Build(files, "3.0.4"); !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
	}
}

func TestBuildAndParsePackagePreservesChannelBindingsAndDigest(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(string(files[ManifestPath]), "  tools: []\n", `  tools:
    - name: IMAP / SMTP Mail
      workspaceID: system
  channelBindings:
    - toolName: IMAP / SMTP Mail
      toolWorkspaceID: system
      workspaceID: ws_1
      instanceID: github_prod
`, 1))
	data, err := Build(files, "3.0.4")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	pkg, err := Parse(data, "3.0.4")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	want := []ChannelBindingRef{{
		ToolName:        "IMAP / SMTP Mail",
		ToolWorkspaceID: "system",
		WorkspaceID:     "ws_1",
		InstanceID:      "github_prod",
	}}
	if fmt.Sprint(pkg.Manifest.MOIResourceRefs.ChannelBindings) != fmt.Sprint(want) {
		t.Fatalf("channelBindings = %+v, want %+v", pkg.Manifest.MOIResourceRefs.ChannelBindings, want)
	}

	changed := validPackageFiles()
	changed[ManifestPath] = []byte(strings.Replace(string(files[ManifestPath]), "github_prod", "github_backup", 1))
	changedData, err := Build(changed, "3.0.4")
	if err != nil {
		t.Fatalf("Build(changed) error = %v", err)
	}
	changedPkg, err := Parse(changedData, "3.0.4")
	if err != nil {
		t.Fatalf("Parse(changed) error = %v", err)
	}
	if pkg.Digest == changedPkg.Digest {
		t.Fatalf("channelBindings change did not change package digest: %s", pkg.Digest)
	}
}

func TestBuildAndParsePackagePreservesSkillProviderChannelBinding(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(string(files[ManifestPath]), "  skills: []\n", `  skills:
    - name: Ops\Inbox
      workspaceID: system
  channelBindings:
    - skillName: Ops\Inbox
      skillWorkspaceID: system
      provider: github
      workspaceID: ws_1
      instanceID: github_prod
`, 1))
	data, err := Build(files, "3.0.4")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	pkg, err := Parse(data, "3.0.4")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	want := []ChannelBindingRef{{
		SkillName:        `Ops\Inbox`,
		SkillWorkspaceID: "system",
		Provider:         "github",
		WorkspaceID:      "ws_1",
		InstanceID:       "github_prod",
	}}
	if !reflect.DeepEqual(pkg.Manifest.MOIResourceRefs.ChannelBindings, want) {
		t.Fatalf("channelBindings = %+v, want %+v", pkg.Manifest.MOIResourceRefs.ChannelBindings, want)
	}
}

func TestValidateResourceChannelBindingRefsRejectsInvalidSkillBindings(t *testing.T) {
	tools := []NamedResourceRef{{Name: "GitHub Issue", WorkspaceID: "system"}}
	skills := []NamedResourceRef{{Name: "GitHub", WorkspaceID: "system"}}
	valid := ChannelBindingRef{
		SkillName:        "GitHub",
		SkillWorkspaceID: "system",
		Provider:         "github",
		WorkspaceID:      "ws_1",
		InstanceID:       "github_prod",
	}
	tests := map[string][]ChannelBindingRef{
		"missing provider": {{SkillName: "GitHub", SkillWorkspaceID: "system", WorkspaceID: "ws_1", InstanceID: "github_prod"}},
		"unknown Skill":    {{SkillName: "GitLab", SkillWorkspaceID: "system", Provider: "github", WorkspaceID: "ws_1", InstanceID: "github_prod"}},
		"tool and Skill":   {{ToolName: "GitHub Issue", SkillName: "GitHub", Provider: "github", WorkspaceID: "ws_1", InstanceID: "github_prod"}},
		"duplicate":        {valid, valid},
	}
	for name, refs := range tests {
		t.Run(name, func(t *testing.T) {
			if err := ValidateResourceChannelBindingRefs(tools, skills, refs); !errors.Is(err, ErrInvalidPackage) {
				t.Fatalf("ValidateResourceChannelBindingRefs() error = %v, want ErrInvalidPackage", err)
			}
		})
	}
}

func TestBuildRejectsInvalidChannelBindings(t *testing.T) {
	const tool = `  tools:
    - name: GitHub Issue
      workspaceID: system
`
	for name, bindings := range map[string]string{
		"unknown_tool": `  channelBindings:
    - toolName: Slack Message
      toolWorkspaceID: system
      workspaceID: ws_1
      instanceID: slack_prod
`,
		"empty_instance": `  channelBindings:
    - toolName: GitHub Issue
      toolWorkspaceID: system
      workspaceID: ws_1
      instanceID: ""
`,
		"legacy_instance_ids": `  channelBindings:
    - toolName: GitHub Issue
      toolWorkspaceID: system
      workspaceID: ws_1
      instanceIDs: [github_prod]
`,
		"duplicate_tool": `  channelBindings:
    - toolName: GitHub Issue
      toolWorkspaceID: system
      workspaceID: ws_1
      instanceID: github_prod
    - toolName: GitHub Issue
      toolWorkspaceID: system
      workspaceID: ws_1
      instanceID: github_staging
`,
		"workspace_path": `  channelBindings:
    - toolName: GitHub Issue
      toolWorkspaceID: system
      workspaceID: ../ws_1
      instanceID: github_prod
`,
	} {
		t.Run(name, func(t *testing.T) {
			files := validPackageFiles()
			manifest := strings.Replace(string(files[ManifestPath]), "  tools: []\n", tool, 1)
			files[ManifestPath] = []byte(strings.Replace(manifest, "  skills: []\n", bindings+"  skills: []\n", 1))
			if _, err := Build(files, "3.0.4"); !errors.Is(err, ErrInvalidPackage) {
				t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
			}
		})
	}
}

func TestBuildRejectsNullChannelBindings(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(string(files[ManifestPath]), "  knowledgeBases: []\n", "  knowledgeBases: []\n  channelBindings: null\n", 1))
	if _, err := Build(files, "3.0.4"); !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
	}
}

func TestBuildAndParsePackagePreservesModelConfigRef(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(
		string(files[ManifestPath]),
		"model: qwen3.6-plus\n",
		"model: qwen3.6-plus\nmodel_config_ref: mcfg_qwen\n",
		1,
	))
	data, err := Build(files, "3.0.4")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	pkg, err := Parse(data, "3.0.4")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if pkg.Manifest.ModelConfigRef != "mcfg_qwen" {
		t.Fatalf("model_config_ref = %q, want mcfg_qwen", pkg.Manifest.ModelConfigRef)
	}
}

func TestBuildAndParsePackagePreservesDescription(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(
		string(files[ManifestPath]),
		"name: Assistant\n",
		"name: Assistant\ndescription: Handles short answers.\n",
		1,
	))
	data, err := Build(files, "3.0.4")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	pkg, err := Parse(data, "3.0.4")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if pkg.Manifest.Description == nil || *pkg.Manifest.Description != "Handles short answers." {
		t.Fatalf("description = %+v, want Handles short answers.", pkg.Manifest.Description)
	}
}

func TestBuildRejectsCallerChecksumFile(t *testing.T) {
	files := validPackageFiles()
	files[ChecksumPath] = []byte("caller checksum")
	_, err := Build(files, "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
	}
}

func TestParseRejectsManifestNotFirst(t *testing.T) {
	files := validPackageFiles()
	files[ChecksumPath] = checksumFile(files)
	data := zipPackage(t, []string{"prompts/main.md", ManifestPath, ChecksumPath}, files)
	_, err := Parse(data, "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Parse() error = %v, want ErrInvalidPackage", err)
	}
}

func TestBuildRejectsUnknownManifestField(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(
		string(files[ManifestPath]),
		"id: assistant\n",
		"id: assistant\nunexpectedField: true\n",
		1,
	))
	_, err := Build(files, "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
	}
	if !strings.Contains(err.Error(), "field unexpectedField not found") {
		t.Fatalf("Build() error = %v, want unknown manifest field rejection", err)
	}
}

func TestParseRejectsUnknownNestedManifestField(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(
		string(files[ManifestPath]),
		"  path: prompts/main.md\n",
		"  path: prompts/main.md\n  undeclaredNestedField: true\n",
		1,
	))
	files[ChecksumPath] = checksumFile(files)
	data := zipPackage(t, sortedPackageOrder(files), files)
	_, err := Parse(data, "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Parse() error = %v, want ErrInvalidPackage", err)
	}
	if !strings.Contains(err.Error(), "field undeclaredNestedField not found") {
		t.Fatalf("Parse() error = %v, want nested unknown manifest field rejection", err)
	}
}

func TestBuildRejectsDeploymentSpecificManifestField(t *testing.T) {
	for _, field := range []string{"api_key", "runtime", "provider_binding", "model_gateway", "selected_model"} {
		t.Run(field, func(t *testing.T) {
			files := validPackageFiles()
			files[ManifestPath] = []byte(strings.Replace(
				string(files[ManifestPath]),
				"model: qwen3.6-plus\n",
				"model: qwen3.6-plus\n"+field+": secret\n",
				1,
			))
			_, err := Build(files, "3.0.4")
			if !errors.Is(err, ErrInvalidPackage) {
				t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
			}
			if !strings.Contains(err.Error(), `agent.yaml must not contain deployment-specific field "`+field+`"`) {
				t.Fatalf("Build() error = %v, want deployment-specific field rejection", err)
			}
		})
	}
}

func TestBuildRejectsInvalidMOIResourceRefName(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(
		string(files[ManifestPath]),
		"  tools: []\n",
		"  tools:\n    - name: \" Search \"\n",
		1,
	))
	_, err := Build(files, "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
	}
	if !strings.Contains(err.Error(), "must not contain leading or trailing whitespace") {
		t.Fatalf("Build() error = %v, want exact name rejection", err)
	}
}

func TestBuildRejectsNonSystemMOIResourceRefWorkspaceID(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(
		string(files[ManifestPath]),
		"  tools: []\n",
		"  tools:\n    - name: Search\n      workspaceID: ws_1\n",
		1,
	))
	_, err := Build(files, "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
	}
	if !strings.Contains(err.Error(), "workspaceID must be system when present") {
		t.Fatalf("Build() error = %v, want system workspaceID rejection", err)
	}
}

func TestBuildRejectsKnowledgeBaseMOIResourceRefWorkspaceID(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(
		string(files[ManifestPath]),
		"  knowledgeBases: []\n",
		"  knowledgeBases:\n    - name: Policies\n      workspaceID: system\n",
		1,
	))
	_, err := Build(files, "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
	}
	if !strings.Contains(err.Error(), "workspaceID is not supported") {
		t.Fatalf("Build() error = %v, want knowledge base workspaceID rejection", err)
	}
}

func TestBuildRejectsNonSystemCustomSkillToolResourceRefWorkspaceID(t *testing.T) {
	files := validPackageFiles()
	files["custom/skills/summarize/skill.yaml"] = []byte(`name: Summarize
description: Summarize evidence.
instruction:
  body: Summarize evidence.
requirements:
  toolResourceRefs:
    - id: search
      workspaceID: ws_1
      kind: tool
`)
	_, err := Build(files, "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
	}
	if !strings.Contains(err.Error(), "workspaceID must be system when present") {
		t.Fatalf("Build() error = %v, want system workspaceID rejection", err)
	}
}

func TestBuildRejectsUnexpectedPackageFilePath(t *testing.T) {
	files := validPackageFiles()
	files["debug-output.json"] = []byte("{}")
	_, err := Build(files, "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
	}
	if !strings.Contains(err.Error(), "not under allowed roots") {
		t.Fatalf("Build() error = %v, want allowed roots rejection", err)
	}
}

func TestBuildRejectsPackageEntryLimit(t *testing.T) {
	files := validPackageFiles()
	for i := 0; i < MaxEntries; i++ {
		files[fmt.Sprintf("prompts/extra-%04d.md", i)] = []byte("extra")
	}
	_, err := Build(files, "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
	}
	if !strings.Contains(err.Error(), "entries") {
		t.Fatalf("Build() error = %v, want entry limit rejection", err)
	}
}

func TestParseRejectsPackageEntryLimit(t *testing.T) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for i := 0; i < MaxEntries+1; i++ {
		name := fmt.Sprintf("prompts/extra-%04d.md", i)
		if i == 0 {
			name = ManifestPath
		}
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := entry.Write([]byte("x")); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	_, err := Parse(buf.Bytes(), "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Parse() error = %v, want ErrInvalidPackage", err)
	}
	if !strings.Contains(err.Error(), "entries") {
		t.Fatalf("Parse() error = %v, want entry limit rejection", err)
	}
}

func TestParseRejectsAdvertisedEntrySizeLimit(t *testing.T) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	header := &zip.FileHeader{
		Name:               ManifestPath,
		Method:             zip.Store,
		UncompressedSize64: uint64(MaxEntryBytes + 1),
		CompressedSize64:   0,
		CRC32:              0,
	}
	if _, err := writer.CreateRaw(header); err != nil {
		t.Fatalf("CreateRaw() error = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	_, err := Parse(buf.Bytes(), "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Parse() error = %v, want ErrInvalidPackage", err)
	}
	if !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("Parse() error = %v, want size limit rejection", err)
	}
}

func TestBuildRejectsInstructionOutsidePrompts(t *testing.T) {
	files := validPackageFiles()
	files[ManifestPath] = []byte(strings.Replace(
		string(files[ManifestPath]),
		"  path: prompts/main.md\n",
		"  path: role.md\n",
		1,
	))
	files["role.md"] = []byte("You are an assistant.")
	delete(files, "prompts/main.md")
	_, err := Build(files, "3.0.4")
	if !errors.Is(err, ErrInvalidPackage) {
		t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
	}
	if !strings.Contains(err.Error(), "instruction.path must be under prompts/") {
		t.Fatalf("Build() error = %v, want prompts path rejection", err)
	}
}

func TestBuildRejectsInvalidInstructionFileContent(t *testing.T) {
	tests := map[string]struct {
		body     []byte
		wantText string
	}{
		"empty": {
			body:     []byte(""),
			wantText: "instruction file prompts/main.md is required",
		},
		"nul byte": {
			body:     []byte("You are\x00 an assistant."),
			wantText: "instruction file prompts/main.md must not contain NUL bytes",
		},
		"invalid utf8": {
			body:     []byte{0xff},
			wantText: "instruction file prompts/main.md must be valid UTF-8",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			files := validPackageFiles()
			files["prompts/main.md"] = tt.body
			_, err := Build(files, "3.0.4")
			if !errors.Is(err, ErrInvalidPackage) {
				t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
			}
			if !strings.Contains(err.Error(), tt.wantText) {
				t.Fatalf("Build() error = %v, want %q", err, tt.wantText)
			}
		})
	}
}

func TestBuildAcceptsInstructionFileWhitespace(t *testing.T) {
	tests := map[string][]byte{
		"trailing newline": []byte("You are an assistant.\n"),
		"leading space":    []byte(" You are an assistant."),
		"trailing space":   []byte("You are an assistant. "),
		"tab":              []byte("You are\tan assistant."),
		"crlf":             []byte("You are an assistant.\r\n"),
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			files := validPackageFiles()
			files["prompts/main.md"] = body
			if _, err := Build(files, "3.0.4"); err != nil {
				t.Fatalf("Build() error = %v, want nil", err)
			}
		})
	}
}

func TestBuildAcceptsCustomToolSource(t *testing.T) {
	tests := []struct {
		name      string
		language  string
		entryFile string
		body      []byte
	}{
		{name: "go", language: "go", entryFile: "main.go", body: []byte("package main\nfunc main() {}\n")},
		{name: "python", language: "python", entryFile: "tool.py", body: []byte("print('hello')\n")},
		{name: "cpp", language: "cpp", entryFile: "main.cpp", body: []byte("#include <iostream>\nint main() { return 0; }\n")},
		{name: "rust", language: "rust", entryFile: "main.rs", body: []byte("fn main() {}\n")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := validPackageFiles()
			dir := "custom/tools/say-hello-" + tt.name
			files[dir+"/"+tt.entryFile] = tt.body
			addBuiltCustomToolArtifact(t, files, dir, tt.language, tt.entryFile)
			data, err := Build(files, "3.0.4")
			if err != nil {
				t.Fatalf("Build() error = %v", err)
			}
			pkg, err := Parse(data, "3.0.4")
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}
			specs, err := CustomToolSpecs(pkg.Files)
			if err != nil {
				t.Fatalf("CustomToolSpecs() error = %v", err)
			}
			if len(specs) != 1 ||
				specs[0].PackageDir != dir ||
				specs[0].PackageName != "say-hello-"+tt.name ||
				specs[0].Language != tt.language ||
				specs[0].EntryFile != tt.entryFile ||
				specs[0].ArtifactPath != dir+"/moi-agent-tool-artifact.tar" {
				t.Fatalf("custom tool specs = %+v", specs)
			}
		})
	}
}

func TestBuildRejectsInvalidCustomToolSource(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string][]byte
		wantText string
	}{
		{
			name: "missing entry",
			files: map[string][]byte{
				"custom/tools/say-hello/README.md": []byte("hello"),
			},
			wantText: "must contain exactly one supported entry file",
		},
		{
			name: "multiple entries",
			files: map[string][]byte{
				"custom/tools/say-hello/main.go": []byte("package main\nfunc main() {}\n"),
				"custom/tools/say-hello/main.rs": []byte("fn main() {}\n"),
			},
			wantText: "found main.go, main.rs",
		},
		{
			name: "reserved wrapper",
			files: map[string][]byte{
				"custom/tools/say-hello/main.go":                []byte("package main\nfunc main() {}\n"),
				"custom/tools/say-hello/moi-agent-tool-wrapper": []byte("reserved"),
			},
			wantText: "reserved file moi-agent-tool-wrapper",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := validPackageFiles()
			for name, body := range tt.files {
				files[name] = body
			}
			_, err := Build(files, "3.0.4")
			if !errors.Is(err, ErrInvalidPackage) {
				t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
			}
			if !strings.Contains(err.Error(), tt.wantText) {
				t.Fatalf("Build() error = %v, want %q", err, tt.wantText)
			}
		})
	}
}

func TestBuildAcceptsCustomSkillSource(t *testing.T) {
	files := validPackageFiles()
	files["custom/skills/summarize/skill.yaml"] = []byte(`name: Package Summarize Skill
description: Summarize package evidence.
tags:
  - package
routingSummary:
  summary: Summarize package evidence for the user.
  examples:
    - Summarize this package.
instruction:
  body: Summarize the package evidence in concise language.
  variablesSchema:
    type: object
requirements:
  toolRefs:
    - gif.create
  modelCapabilities:
    - text-generation
  knowledgeBaseRoles:
    - role: source
      description: Source evidence.
      required: true
  fileInputs:
    - name: source_file
      mimeTypes:
        - text/plain
parametersSchema:
  type: object
outputContract:
  type: object
`)
	data, err := Build(files, "3.0.4")
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	pkg, err := Parse(data, "3.0.4")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	specs, err := CustomSkillSpecs(pkg.Files)
	if err != nil {
		t.Fatalf("CustomSkillSpecs() error = %v", err)
	}
	if len(specs) != 1 ||
		specs[0].PackageDir != "custom/skills/summarize" ||
		specs[0].PackageName != "summarize" ||
		specs[0].Name != "Package Summarize Skill" ||
		specs[0].Instruction.Body != "Summarize the package evidence in concise language." ||
		len(specs[0].Requirements.ToolRefs) != 1 ||
		specs[0].Requirements.ToolRefs[0] != "gif.create" ||
		len(specs[0].Requirements.ModelCapabilities) != 1 {
		t.Fatalf("custom skill specs = %+v", specs)
	}
}

func TestInspectCustomSkillIdentityToleratesLegacyMissingDescription(t *testing.T) {
	files := map[string][]byte{
		"custom/skills/summarize/skill.yaml": []byte("name: Summarize\ninstruction:\n  body: Summarize evidence.\n"),
	}
	identity, err := InspectCustomSkillIdentity(files, "custom/skills/summarize")
	if err != nil {
		t.Fatalf("InspectCustomSkillIdentity() error = %v", err)
	}
	if identity.PackageDir != "custom/skills/summarize" || identity.PackageName != "summarize" {
		t.Fatalf("identity = %+v", identity)
	}
	if _, err := InspectCustomSkill(files, "custom/skills/summarize"); !errors.Is(err, ErrInvalidPackage) || !strings.Contains(err.Error(), "description is required") {
		t.Fatalf("InspectCustomSkill() error = %v, want description is required", err)
	}
}

func TestBuildRejectsInvalidCustomSkillSource(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string][]byte
		wantText string
	}{
		{
			name: "missing manifest",
			files: map[string][]byte{
				"custom/skills/summarize/README.md": []byte("hello"),
			},
			wantText: "must contain skill.yaml",
		},
		{
			name: "direct file under skill root",
			files: map[string][]byte{
				"custom/skills/README.md": []byte("hello"),
			},
			wantText: "must be under custom/skills/<name>/",
		},
		{
			name: "unknown field",
			files: map[string][]byte{
				"custom/skills/summarize/skill.yaml": []byte("name: Summarize\nendpoint: https://example.test\n"),
			},
			wantText: "field endpoint not found",
		},
		{
			name: "missing instruction",
			files: map[string][]byte{
				"custom/skills/summarize/skill.yaml": []byte("name: Summarize\ndescription: Summarize evidence.\n"),
			},
			wantText: "instruction.body or routingSummary.summary is required",
		},
		{
			name: "missing description",
			files: map[string][]byte{
				"custom/skills/summarize/skill.yaml": []byte("name: Summarize\ninstruction:\n  body: Summarize evidence.\n"),
			},
			wantText: "description is required",
		},
		{
			name: "extra file",
			files: map[string][]byte{
				"custom/skills/summarize/skill.yaml": []byte("name: Summarize\ndescription: Summarize evidence.\ninstruction:\n  body: Summarize evidence.\n"),
				"custom/skills/summarize/notes.md":   []byte("ignored?"),
			},
			wantText: "must contain only skill.yaml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := validPackageFiles()
			for name, body := range tt.files {
				files[name] = body
			}
			_, err := Build(files, "3.0.4")
			if !errors.Is(err, ErrInvalidPackage) {
				t.Fatalf("Build() error = %v, want ErrInvalidPackage", err)
			}
			if !strings.Contains(err.Error(), tt.wantText) {
				t.Fatalf("Build() error = %v, want %q", err, tt.wantText)
			}
		})
	}
}

func validPackageFiles() map[string][]byte {
	return map[string][]byte{
		ManifestPath: []byte(`schemaVersion: 1
id: assistant
version: 1.0.0
name: Assistant
model: qwen3.6-plus
minMOIVersion: 3.0.0
instruction:
  path: prompts/main.md
moiResourceRefs:
  tools: []
  skills: []
  knowledgeBases: []
`),
		"prompts/main.md": []byte("You are an assistant."),
	}
}

func zipPackage(t *testing.T, order []string, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, name := range order {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := entry.Write(files[name]); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func checksumFile(files map[string][]byte) []byte {
	var buf bytes.Buffer
	names := make([]string, 0, len(files))
	for name := range files {
		if name != ChecksumPath {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		sum := sha256.Sum256(files[name])
		buf.WriteString(hex.EncodeToString(sum[:]))
		buf.WriteString("  ")
		buf.WriteString(name)
		buf.WriteByte('\n')
	}
	return buf.Bytes()
}

func sortedPackageOrder(files map[string][]byte) []string {
	names := make([]string, 0, len(files)-1)
	for name := range files {
		if name != ManifestPath {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return append([]string{ManifestPath}, names...)
}

func addBuiltCustomToolArtifact(t *testing.T, files map[string][]byte, dir, language, entryFile string) {
	t.Helper()
	artifact := []byte("test artifact")
	sum := sha256.Sum256(artifact)
	manifest := []byte(`{"schemaVersion":1,"artifactFormat":"tar","command":["moi-agent-tool"],"platforms":[{"os":"linux","arch":"amd64","command":["platforms/linux_amd64/moi-agent-tool"]}],"language":"` + language + `","entryFile":"` + entryFile + `","sourceDigest":"sha256:test-source","artifactDigest":"sha256:` + hex.EncodeToString(sum[:]) + `"}` + "\n")
	files[CustomToolArtifactPath(dir)] = artifact
	files[CustomToolArtifactManifestPath(dir)] = manifest
}
