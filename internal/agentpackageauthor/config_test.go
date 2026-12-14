package agentpackageauthor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/matrixorigin/matrixflow/sdk/cli/internal/agentpackage"
)

func TestRenderCandidateSourceBuildsValidPackage(t *testing.T) {
	files, err := RenderCandidateSource(RenderInput{
		LoadVersion: "1.0.0",
		Config: CandidateConfig{
			AgentID:            "com.example.sales",
			Name:               "Sales Assistant",
			Description:        "Uses sales policy references.",
			ModelName:          "qwen-plus",
			ModelConfigRef:     "mcfg_qwen_plus",
			ToolNames:          []string{"policy_search", "doc_reader"},
			SkillNames:         []string{"policy_qa"},
			KnowledgeBaseNames: []string{"sales-policy"},
			AgentMD:            "Answer with citations.",
			ChangeReason:       "Created from the user request.",
		},
	})
	if err != nil {
		t.Fatalf("RenderCandidateSource() error = %v", err)
	}
	if string(files[agentpackage.ManifestPath]) != `schemaVersion: 1

id: "com.example.sales"
version: "1.0.0"
name: "Sales Assistant"
description: "Uses sales policy references."
model: "qwen-plus"
model_config_ref: "mcfg_qwen_plus"

instruction:
  path: prompts/role.md

moiResourceRefs:
  tools:
    - name: "policy_search"
    - name: "doc_reader"
  skills:
    - name: "policy_qa"
  knowledgeBases:
    - name: "sales-policy"
  catalogFiles: []
  channelBindings: []
` {
		t.Fatalf("unexpected manifest:\n%s", string(files[agentpackage.ManifestPath]))
	}
	if string(files["prompts/role.md"]) != "Answer with citations." {
		t.Fatalf("prompt was not preserved")
	}
	data, err := agentpackage.Build(files, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Build() error = %v", err)
	}
	pkg, err := agentpackage.Parse(data, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Parse() error = %v", err)
	}
	if pkg.Manifest.Version != "1.0.0" ||
		pkg.Manifest.Model != "qwen-plus" ||
		pkg.Manifest.ModelConfigRef != "mcfg_qwen_plus" ||
		stringValue(pkg.Manifest.Description) != "Uses sales policy references." {
		t.Fatalf("unexpected manifest after parse: %+v", pkg.Manifest)
	}
}

func TestRenderCandidateSourcePreservesResourceRefWorkspaceID(t *testing.T) {
	files, err := RenderCandidateSource(RenderInput{
		LoadVersion: "1.0.0",
		Config: CandidateConfig{
			AgentID:            "com.example.system.refs",
			Name:               "System Ref Agent",
			Description:        "Uses system defaults.",
			ModelName:          "qwen-plus",
			ToolNames:          []string{"Enterprise WeChat Directory"},
			SkillNames:         []string{"PDF Extract"},
			KnowledgeBaseNames: []string{},
			AgentMD:            "Use selected system defaults.",
			ChangeReason:       "Created from selected defaults.",
		},
		ToolRefs:  []agentpackage.NamedResourceRef{{Name: "Enterprise WeChat Directory", WorkspaceID: "system"}},
		SkillRefs: []agentpackage.NamedResourceRef{{Name: "PDF Extract", WorkspaceID: "system"}},
	})
	if err != nil {
		t.Fatalf("RenderCandidateSource() error = %v", err)
	}
	manifest := string(files[agentpackage.ManifestPath])
	if !strings.Contains(manifest, "workspaceID: \"system\"") {
		t.Fatalf("manifest missing system workspaceID:\n%s", manifest)
	}
	data, err := agentpackage.Build(files, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Build() error = %v", err)
	}
	pkg, err := agentpackage.Parse(data, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Parse() error = %v", err)
	}
	if len(pkg.Manifest.MOIResourceRefs.Tools) != 1 || pkg.Manifest.MOIResourceRefs.Tools[0].WorkspaceID != "system" {
		t.Fatalf("tool refs = %+v", pkg.Manifest.MOIResourceRefs.Tools)
	}
	if len(pkg.Manifest.MOIResourceRefs.Skills) != 1 || pkg.Manifest.MOIResourceRefs.Skills[0].WorkspaceID != "system" {
		t.Fatalf("skill refs = %+v", pkg.Manifest.MOIResourceRefs.Skills)
	}
}

func TestCandidateCatalogFilesRoundTrip(t *testing.T) {
	first := []agentpackage.CatalogFileRef{
		{WorkspaceID: "ws_1", VolumeID: 42, FileID: "2765842e-ec4f-4d15-a659-3f3cf056cfc3"},
		{WorkspaceID: "ws_1", VolumeID: 42, FileID: "93867890-9dc8-4367-afde-2a3a8050f0be"},
		{WorkspaceID: "ws_1", VolumeID: 99, FileID: "1666bdb9-317e-4684-ae03-fbe8d613b653"},
	}
	second := []agentpackage.CatalogFileRef{first[0], first[2], {WorkspaceID: "ws_1", VolumeID: 99, FileID: "4be04b24-1145-4ca7-b434-e43e121c75bd"}}
	for _, refs := range [][]agentpackage.CatalogFileRef{first, second} {
		files, err := RenderCandidateSource(RenderInput{LoadVersion: "1.0.0", Config: CandidateConfig{
			AgentID: "com.example.files", Name: "File Agent", Description: "", ModelName: "qwen-plus",
			ToolNames: []string{}, SkillNames: []string{}, KnowledgeBaseNames: []string{}, CatalogFiles: refs,
			AgentMD: "Use bound files.", ChangeReason: "Update file bindings.",
		}})
		if err != nil {
			t.Fatalf("RenderCandidateSource() error = %v", err)
		}
		data, err := agentpackage.Build(files, "3.0.0")
		if err != nil {
			t.Fatalf("agentpackage.Build() error = %v", err)
		}
		pkg, err := agentpackage.Parse(data, "3.0.0")
		if err != nil {
			t.Fatalf("agentpackage.Parse() error = %v", err)
		}
		editable, err := ProjectEditableConfig(pkg)
		if err != nil {
			t.Fatalf("ProjectEditableConfig() error = %v", err)
		}
		if fmt.Sprint(editable.CatalogFiles) != fmt.Sprint(refs) {
			t.Fatalf("catalog_files = %+v, want %+v", editable.CatalogFiles, refs)
		}
	}
}

func TestCandidateChannelBindingRoundTrip(t *testing.T) {
	bindings := []agentpackage.ChannelBindingRef{{
		ToolName:        "GitHub Issue",
		ToolWorkspaceID: "system",
		WorkspaceID:     "ws_1",
		InstanceID:      "github_prod",
	}}
	files, err := RenderCandidateSource(RenderInput{
		LoadVersion: "1.0.0",
		Config: CandidateConfig{
			AgentID: "com.example.channel", Name: "Channel Agent", ModelName: "qwen-plus",
			ToolNames: []string{"GitHub Issue"}, SkillNames: []string{}, KnowledgeBaseNames: []string{}, CatalogFiles: []agentpackage.CatalogFileRef{}, ChannelBindings: bindings,
			AgentMD: "Use the selected GitHub instance.", ChangeReason: "Bind GitHub.",
		},
		ToolRefs: []agentpackage.NamedResourceRef{{Name: "GitHub Issue", WorkspaceID: "system"}},
	})
	if err != nil {
		t.Fatalf("RenderCandidateSource() error = %v", err)
	}
	data, err := agentpackage.Build(files, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Build() error = %v", err)
	}
	pkg, err := agentpackage.Parse(data, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Parse() error = %v", err)
	}
	editable, err := ProjectEditableConfig(pkg)
	if err != nil {
		t.Fatalf("ProjectEditableConfig() error = %v", err)
	}
	if fmt.Sprint(editable.ChannelBindings) != fmt.Sprint(bindings) {
		t.Fatalf("channel_bindings = %+v, want %+v", editable.ChannelBindings, bindings)
	}
}

func TestCandidateSkillProviderChannelBindingRoundTrip(t *testing.T) {
	bindings := []agentpackage.ChannelBindingRef{{
		SkillName:        "GitHub",
		SkillWorkspaceID: "system",
		Provider:         "github",
		WorkspaceID:      "ws_1",
		InstanceID:       "github_prod",
	}}
	files, err := RenderCandidateSource(RenderInput{
		LoadVersion: "1.0.0",
		Config: CandidateConfig{
			AgentID: "com.example.github-skill", Name: "GitHub Agent", ModelName: "qwen-plus",
			ToolNames: []string{}, SkillNames: []string{"GitHub"}, KnowledgeBaseNames: []string{}, CatalogFiles: []agentpackage.CatalogFileRef{}, ChannelBindings: bindings,
			AgentMD: "Use the selected GitHub instance.", ChangeReason: "Bind GitHub Skill.",
		},
		SkillRefs: []agentpackage.NamedResourceRef{{Name: "GitHub", WorkspaceID: "system"}},
	})
	if err != nil {
		t.Fatalf("RenderCandidateSource() error = %v", err)
	}
	data, err := agentpackage.Build(files, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Build() error = %v", err)
	}
	pkg, err := agentpackage.Parse(data, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Parse() error = %v", err)
	}
	editable, err := ProjectEditableConfig(pkg)
	if err != nil {
		t.Fatalf("ProjectEditableConfig() error = %v", err)
	}
	if !reflect.DeepEqual(editable.ChannelBindings, bindings) {
		t.Fatalf("channel_bindings = %+v, want %+v", editable.ChannelBindings, bindings)
	}
}

func TestParseCandidateConfigJSONAcceptsSkillProviderChannelBinding(t *testing.T) {
	body := []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":["GitHub"],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[{"skill_name":"GitHub","skill_workspace_id":"system","provider":"github","workspace_id":"ws_1","instance_id":"github_prod"}],"agent_md":"p","change_reason":""}`)
	cfg, err := ParseCandidateConfigJSON(body)
	if err != nil {
		t.Fatalf("ParseCandidateConfigJSON() error = %v", err)
	}
	if len(cfg.ChannelBindings) != 1 || cfg.ChannelBindings[0].SkillName != "GitHub" || cfg.ChannelBindings[0].Provider != "github" {
		t.Fatalf("channel_bindings = %+v", cfg.ChannelBindings)
	}
}

func TestParseCandidateConfigJSONRejectsPluralChannelInstanceIDs(t *testing.T) {
	body := []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":["GitHub Issue"],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[{"tool_name":"GitHub Issue","workspace_id":"ws_1","instance_ids":["github_prod"]}],"agent_md":"p","change_reason":""}`)
	if _, err := ParseCandidateConfigJSON(body); !errors.Is(err, ErrInvalidAuthoringInput) {
		t.Fatalf("ParseCandidateConfigJSON() error = %v, want ErrInvalidAuthoringInput", err)
	}
}

func TestProjectEditableConfigKeepsEmptyCatalogFilesAsJSONArray(t *testing.T) {
	files, err := CreateInitialSource(InitialSourceInput{
		AgentID: "com.example.no-files", Name: "No Files", Version: "1.0.0", Model: "qwen-plus", Instruction: "No files yet.",
	})
	if err != nil {
		t.Fatalf("CreateInitialSource() error = %v", err)
	}
	data, err := agentpackage.Build(files, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Build() error = %v", err)
	}
	pkg, err := agentpackage.Parse(data, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Parse() error = %v", err)
	}
	editable, err := ProjectEditableConfig(pkg)
	if err != nil {
		t.Fatalf("ProjectEditableConfig() error = %v", err)
	}
	raw, err := json.Marshal(editable)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	if !bytes.Contains(raw, []byte(`"catalog_files":[]`)) {
		t.Fatalf("editable JSON = %s, want catalog_files array", raw)
	}
	if _, err := ParseEditableConfigJSON(raw); err != nil {
		t.Fatalf("ParseEditableConfigJSON() error = %v", err)
	}
}

func TestParseCandidateConfigJSONRejectsInvalidCatalogFiles(t *testing.T) {
	base := `{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":%s,"channel_bindings":[],"agent_md":"p","change_reason":""}`
	for name, catalogFiles := range map[string]string{
		"empty":     `[{"workspace_id":"","volume_id":1,"file_id":"2765842e-ec4f-4d15-a659-3f3cf056cfc3"}]`,
		"volume":    `[{"workspace_id":"ws_1","volume_id":0,"file_id":"2765842e-ec4f-4d15-a659-3f3cf056cfc3"}]`,
		"file_id":   `[{"workspace_id":"ws_1","volume_id":1,"file_id":"folder/file-a"}]`,
		"unknown":   `[{"workspace_id":"ws_1","volume_id":1,"file_id":"2765842e-ec4f-4d15-a659-3f3cf056cfc3","path":"resume.pdf"}]`,
		"duplicate": `[{"workspace_id":"ws_1","volume_id":1,"file_id":"2765842e-ec4f-4d15-a659-3f3cf056cfc3"},{"workspace_id":"ws_1","volume_id":1,"file_id":"2765842e-ec4f-4d15-a659-3f3cf056cfc3"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseCandidateConfigJSON([]byte(fmt.Sprintf(base, catalogFiles))); !errors.Is(err, ErrInvalidAuthoringInput) {
				t.Fatalf("ParseCandidateConfigJSON() error = %v, want ErrInvalidAuthoringInput", err)
			}
		})
	}
}

func TestParseCandidateConfigJSONAcceptsSameFileIDInDistinctCatalogLocations(t *testing.T) {
	body := []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[{"workspace_id":"ws_1","volume_id":1,"file_id":"2765842e-ec4f-4d15-a659-3f3cf056cfc3"},{"workspace_id":"ws_1","volume_id":2,"file_id":"2765842e-ec4f-4d15-a659-3f3cf056cfc3"}],"agent_md":"p","change_reason":""}`)
	if _, err := ParseCandidateConfigJSON(body); err != nil {
		t.Fatalf("ParseCandidateConfigJSON() error = %v", err)
	}
}

func TestParseCandidateConfigJSONAcceptsMissingCatalogFilesButRejectsNull(t *testing.T) {
	legacy := []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"agent_md":"p","change_reason":""}`)
	cfg, err := ParseCandidateConfigJSON(legacy)
	if err != nil {
		t.Fatalf("ParseCandidateConfigJSON(legacy) error = %v", err)
	}
	if cfg.CatalogFiles == nil || len(cfg.CatalogFiles) != 0 {
		t.Fatalf("CatalogFiles = %#v, want non-nil empty list", cfg.CatalogFiles)
	}

	withNull := []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":null,"agent_md":"p","change_reason":""}`)
	if _, err := ParseCandidateConfigJSON(withNull); !errors.Is(err, ErrInvalidAuthoringInput) {
		t.Fatalf("ParseCandidateConfigJSON(null) error = %v, want strict rejection", err)
	}
}

func TestParseCandidateConfigJSONRejectsMissingUnknownAndNull(t *testing.T) {
	valid := []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p","change_reason":""}`)
	if _, err := ParseCandidateConfigJSON(valid); err != nil {
		t.Fatalf("ParseCandidateConfigJSON(valid) error = %v", err)
	}
	withModelConfigRef := []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","model_config_ref":"mcfg_1","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p","change_reason":""}`)
	cfg, err := ParseCandidateConfigJSON(withModelConfigRef)
	if err != nil {
		t.Fatalf("ParseCandidateConfigJSON(withModelConfigRef) error = %v", err)
	}
	if cfg.ModelConfigRef != "mcfg_1" {
		t.Fatalf("model_config_ref = %q, want mcfg_1", cfg.ModelConfigRef)
	}

	for name, body := range map[string][]byte{
		"missing":          []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p"}`),
		"unknown":          []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p","change_reason":"","version":"1.0.0"}`),
		"null":             []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":null,"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p","change_reason":""}`),
		"catalog_files":    []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":null,"channel_bindings":[],"agent_md":"p","change_reason":""}`),
		"channel_bindings": []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":null,"agent_md":"p","change_reason":""}`),
		"model_config_ref": []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","model_config_ref":null,"tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p","change_reason":""}`),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseCandidateConfigJSON(body); !errors.Is(err, ErrInvalidAuthoringInput) {
				t.Fatalf("ParseCandidateConfigJSON() error = %v, want ErrInvalidAuthoringInput", err)
			}
		})
	}
}

func TestParseEditableConfigJSONRejectsMissingUnknownAndNull(t *testing.T) {
	valid := []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p"}`)
	if _, err := ParseEditableConfigJSON(valid); err != nil {
		t.Fatalf("ParseEditableConfigJSON(valid) error = %v", err)
	}
	withModelConfigRef := []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","model_config_ref":"mcfg_1","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p"}`)
	cfg, err := ParseEditableConfigJSON(withModelConfigRef)
	if err != nil {
		t.Fatalf("ParseEditableConfigJSON(withModelConfigRef) error = %v", err)
	}
	if cfg.ModelConfigRef != "mcfg_1" {
		t.Fatalf("model_config_ref = %q, want mcfg_1", cfg.ModelConfigRef)
	}

	for name, body := range map[string][]byte{
		"missing":          []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[]}`),
		"unknown":          []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p","version":"1.0.0"}`),
		"change_reason":    []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p","change_reason":""}`),
		"null":             []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":null,"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p"}`),
		"catalog_files":    []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":null,"channel_bindings":[],"agent_md":"p"}`),
		"channel_bindings": []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":null,"agent_md":"p"}`),
		"model_config_ref": []byte(`{"agent_id":"a","name":"n","description":"","model_name":"m","model_config_ref":null,"tool_names":[],"skill_names":[],"knowledge_base_names":[],"catalog_files":[],"channel_bindings":[],"agent_md":"p"}`),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseEditableConfigJSON(body); !errors.Is(err, ErrInvalidAuthoringInput) {
				t.Fatalf("ParseEditableConfigJSON() error = %v, want ErrInvalidAuthoringInput", err)
			}
		})
	}
}

func TestProjectEditableConfigFromPackage(t *testing.T) {
	files, err := RenderCandidateSource(RenderInput{
		LoadVersion: "2.3.4",
		Config: CandidateConfig{
			AgentID:            "com.example.sales",
			Name:               "Sales Assistant",
			Description:        "Projected from package manifest.",
			ModelName:          "qwen-plus",
			ModelConfigRef:     "mcfg_qwen",
			ToolNames:          []string{"policy_search", "doc_reader"},
			SkillNames:         []string{"policy_qa"},
			KnowledgeBaseNames: []string{"sales-policy"},
			AgentMD:            "  Preserve exact prompt text.\n",
			ChangeReason:       "Revision.",
		},
	})
	if err != nil {
		t.Fatalf("RenderCandidateSource() error = %v", err)
	}
	data, err := agentpackage.Build(files, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Build() error = %v", err)
	}
	pkg, err := agentpackage.Parse(data, "3.0.0")
	if err != nil {
		t.Fatalf("agentpackage.Parse() error = %v", err)
	}
	editable, err := ProjectEditableConfig(pkg)
	if err != nil {
		t.Fatalf("ProjectEditableConfig() error = %v", err)
	}
	if editable.AgentID != "com.example.sales" ||
		editable.Name != "Sales Assistant" ||
		editable.Description != "Projected from package manifest." ||
		editable.ModelName != "qwen-plus" ||
		editable.ModelConfigRef != "mcfg_qwen" ||
		editable.AgentMD != "  Preserve exact prompt text.\n" {
		t.Fatalf("editable config = %+v", editable)
	}
	if len(editable.ToolNames) != 2 || editable.ToolNames[0] != "policy_search" || editable.ToolNames[1] != "doc_reader" {
		t.Fatalf("tool names = %+v", editable.ToolNames)
	}
	if len(editable.SkillNames) != 1 || editable.SkillNames[0] != "policy_qa" {
		t.Fatalf("skill names = %+v", editable.SkillNames)
	}
	if len(editable.KnowledgeBaseNames) != 1 || editable.KnowledgeBaseNames[0] != "sales-policy" {
		t.Fatalf("knowledge base names = %+v", editable.KnowledgeBaseNames)
	}
}

func TestCreateInitialSourceOmitsAbsentDescription(t *testing.T) {
	files, err := CreateInitialSource(InitialSourceInput{
		AgentID:     "com.example.cli",
		Name:        "CLI Agent",
		Version:     "1.0.0",
		Model:       "qwen-plus",
		Instruction: "Answer directly.",
	})
	if err != nil {
		t.Fatalf("CreateInitialSource() error = %v", err)
	}
	if string(files[agentpackage.ManifestPath]) != `schemaVersion: 1

id: "com.example.cli"
version: "1.0.0"
name: "CLI Agent"
model: "qwen-plus"

instruction:
  path: prompts/role.md

moiResourceRefs:
  tools: []
  skills: []
  knowledgeBases: []
  catalogFiles: []
  channelBindings: []
` {
		t.Fatalf("unexpected manifest:\n%s", string(files[agentpackage.ManifestPath]))
	}
}

func TestEditableSourceFilesRemovesGeneratedPackageFiles(t *testing.T) {
	files := map[string][]byte{
		agentpackage.ManifestPath: []byte("manifest"),
		"prompts/role.md":         []byte("prompt"),
		agentpackage.ChecksumPath: []byte("checksum"),
		"custom/tools/search/" + agentpackage.CustomToolArtifactFile:         []byte("archive"),
		"custom/tools/search/" + agentpackage.CustomToolArtifactManifestFile: []byte("artifact manifest"),
		"custom/tools/search/main.go":                                        []byte("source"),
	}
	editable, err := EditableSourceFiles(files)
	if err != nil {
		t.Fatalf("EditableSourceFiles() error = %v", err)
	}
	for _, generated := range []string{
		agentpackage.ChecksumPath,
		"custom/tools/search/" + agentpackage.CustomToolArtifactFile,
		"custom/tools/search/" + agentpackage.CustomToolArtifactManifestFile,
	} {
		if _, exists := editable[generated]; exists {
			t.Fatalf("generated file %s was not removed: %+v", generated, editable)
		}
	}
	if string(editable[agentpackage.ManifestPath]) != "manifest" ||
		string(editable["prompts/role.md"]) != "prompt" ||
		string(editable["custom/tools/search/main.go"]) != "source" {
		t.Fatalf("editable files = %+v", editable)
	}
	files[agentpackage.ManifestPath][0] = 'x'
	if string(editable[agentpackage.ManifestPath]) != "manifest" {
		t.Fatalf("editable files did not clone content")
	}
}

func TestSourceDigestIsDeterministic(t *testing.T) {
	left := map[string][]byte{
		"agent.yaml":      []byte("a"),
		"prompts/role.md": []byte("b"),
	}
	right := map[string][]byte{
		"prompts/role.md": []byte("b"),
		"agent.yaml":      []byte("a"),
	}
	leftDigest, err := SourceDigest(left)
	if err != nil {
		t.Fatalf("SourceDigest(left) error = %v", err)
	}
	rightDigest, err := SourceDigest(right)
	if err != nil {
		t.Fatalf("SourceDigest(right) error = %v", err)
	}
	if leftDigest != rightDigest {
		t.Fatalf("digest differs: %s != %s", leftDigest, rightDigest)
	}
}
