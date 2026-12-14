package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestKnowledgeReadingViewUsesPreviewIndexLabels(t *testing.T) {
	artifact, err := structpb.NewStruct(map[string]any{"data": map[string]any{"chunks": []any{
		map[string]any{"file_name": "spec.md", "content": "Later fact", "chunk_index": 8, "chunk_index_scope": "file", "source_context": []any{map[string]any{"chunk_id": "title", "content": "Archived specification: 2024 only."}}},
		map[string]any{"file_name": "spec.md", "content": "Earlier fact", "chunk_index": 2, "chunk_index_scope": "file"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	view, err := knowledgeReadingView(&sdk.KnowledgeRuntimeResult{Artifacts: []*structpb.Struct{artifact}}, "spec.json", true)
	if err != nil {
		t.Fatal(err)
	}
	text := string(view.text)
	if !strings.Contains(text, "Archived specification: 2024 only.") || !strings.Contains(text, `"chunk_id":"title"`) {
		t.Fatalf("saved reading view lost context: %s", text)
	}
	for _, index := range []string{"INDEX 0 |", "INDEX 1 |"} {
		if !strings.Contains(text, index) {
			t.Fatalf("preview locator %s cannot be found in reading view: %s", index, text)
		}
	}
	if !(strings.Index(text, "INDEX 1 |") < strings.Index(text, "Earlier fact") && strings.Index(text, "Earlier fact") < strings.Index(text, "INDEX 0 |") && strings.Index(text, "INDEX 0 |") < strings.Index(text, "Later fact")) {
		t.Fatalf("source ordering renumbered citation indices: %s", text)
	}
}

func TestKnowledgeReadKeepsTableContextAndOversizedEvidence(t *testing.T) {
	for _, oversized := range []bool{false, true} {
		t.Run(map[bool]string{false: "inline", true: "saved"}[oversized], func(t *testing.T) {
			content := "<tr><td>Component</td><td>10</td><td>20</td></tr>"
			if oversized {
				content = "<tr><td>" + strings.Repeat("x", 7001) + "</td></tr>"
			}
			const context = "Unit: mm<table><tr><th>Item</th><th>Minimum</th><th>Maximum</th></tr>"
			output := map[string]any{"content": content, "table_context": context, "cursor": 100, "next_cursor": 200, "has_more": true, "chunk_id": "table", "artifact_id": "source"}
			output["source_context"] = []any{map[string]any{"chunk_id": "title", "parent_index": 4, "content": "Archived specification: 2024 only."}}
			full, err := knowledgeInlineJSON(map[string]any{"call_id": "read", "output": output})
			if err != nil {
				t.Fatal(err)
			}
			printed := captureStdout(t, func() {
				if err := printKnowledgeReadPassage(filepath.Join(t.TempDir(), "search.json"), "read", output, 3, full); err != nil {
					t.Fatal(err)
				}
			})
			if !knowledgeInlineFits([]byte(printed)) {
				t.Fatal("visible receipt exceeds the delivery budget")
			}
			var result map[string]any
			if err := json.Unmarshal([]byte(printed), &result); err != nil {
				t.Fatal(err)
			}
			if oversized {
				stored, err := os.ReadFile(result["path"].(string))
				if err != nil {
					t.Fatal(err)
				}
				if string(stored) != string(full) {
					t.Fatal("saved receipt lost source content or provenance")
				}
				text, err := os.ReadFile(result["reading_path"].(string))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(text), context+content) || !strings.Contains(string(text), "Archived specification: 2024 only.") || !strings.Contains(string(text), `"chunk_id":"title"`) {
					t.Fatal("reading view lost table context or content")
				}
			} else {
				passage := result["output"].(map[string]any)["passages"].([]any)[0].(map[string]any)
				if passage["content"] != content || passage["table_context"] != context || passage["next_cursor"] != float64(200) {
					t.Fatalf("inline table read lost context or continuation: %v", passage)
				}
				nearby := passage["source_context"].([]any)[0].(map[string]any)
				if nearby["chunk_id"] != "title" || nearby["content"] != "Archived specification: 2024 only." {
					t.Fatalf("inline read lost source context: %v", nearby)
				}
			}
		})
	}
}
