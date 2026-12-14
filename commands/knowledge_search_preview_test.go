package commands

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

func TestSavedSearchReceiptFitsBashWithManyRerankGroups(t *testing.T) {
	t.Chdir(t.TempDir())
	content := strings.Repeat(`a\`, 900)
	preview := "INDEX 0 | FILE Manual | preview_truncated=true | citable=true\n" + content
	rankings := make([]any, 36)
	for i := range rankings {
		rankings[i] = map[string]any{
			"semantic_model_id": float64(i + 1), "status": "skipped", "attempts": float64(0),
			"candidate_count": float64(1), "reason": "sandbox_local_ranking",
		}
	}
	rankings[0].(map[string]any)["status"] = "degraded"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/read-evidence") {
			var request struct {
				ArtifactID string `json:"artifact_id"`
				ChunkID    string `json:"chunk_id"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.ArtifactID != "search" || request.ChunkID != "spec" {
				t.Errorf("read did not resolve the saved search hit: %+v (%v)", request, err)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": "OK", "data": map[string]any{"call_id": "read", "output": map[string]any{"content": "Complete evidence", "has_more": false}}})
			return
		}
		chunk := map[string]any{"semantic_model_id": 1, "file_id": "manual", "chunk_id": "spec", "content": content + " Complete evidence"}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "OK", "data": map[string]any{
			"call_id": "search", "output": map[string]any{
				"model_view": preview, "model_view_indices": []int{0}, "rerank": rankings,
				"chunks": []any{map[string]any{"content_preview_truncated": true}},
			},
			"artifacts": []any{map[string]any{"artifact_id": "search", "data": map[string]any{"chunks": []any{chunk}}}},
		}})
	}))
	t.Cleanup(server.Close)
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("test"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	ctx := NewContext(client, "workspace", false, true, true)
	printed := captureStdout(t, func() {
		if err := ExecuteSemanticModelCommand(ctx, []string{"search", "--keyword", "manual", "--output", "result.json"}); err != nil {
			t.Fatal(err)
		}
	})
	wrapped, err := json.Marshal(map[string]any{"tool_id": "bash", "output": map[string]any{
		"stdout": printed, "stderr": "", "exit_code": 0, "state": "exited", "working_directory": "/workspace",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if size := utf8.RuneCount(wrapped); size > 8000 {
		t.Fatalf("Bash result exceeded its budget with ranking metadata: %d characters", size)
	}
	var summary knowledgeResultSummary
	if err := json.Unmarshal([]byte(printed), &summary); err != nil || summary.EvidencePreview != preview {
		t.Fatalf("search lost its complete owner preview: %v", err)
	}
	if summary.Rerank != nil || summary.RerankSummary == nil || *summary.RerankSummary != (knowledgeRerankSummary{Groups: len(rankings), Degraded: 1}) {
		t.Fatalf("search lost the ranking summary: %+v", summary.RerankSummary)
	}
	raw, err := os.ReadFile(summary.Path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Output struct {
			Rerank []any `json:"rerank"`
		} `json:"output"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil || !reflect.DeepEqual(saved.Output.Rerank, rankings) {
		t.Fatalf("saved search lost ranking details: %v", err)
	}
	command := summary.ReadCommands["passage"]
	if len(command) < 3 {
		t.Fatalf("missing evidence read command: %v", command)
	}
	read := captureStdout(t, func() {
		if err := ExecuteSemanticModelCommand(ctx, command[2:]); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(read, "Complete evidence") {
		t.Fatalf("read command lost the selected passage: %s", read)
	}
}

func TestSearchSummaryUsesOriginalIndexWhenBashCannotFitThePreview(t *testing.T) {
	printed := captureStdout(t, func() {
		summary := knowledgeResultSummary{Path: "result.json", CallID: "search", EvidencePreview: strings.Repeat("<", 1500)}
		output := map[string]any{"model_view_indices": []any{float64(2)}, "chunks": make([]any, 3)}
		if err := printKnowledgeSearchSummary(summary, output); err != nil {
			t.Fatal(err)
		}
	})
	var receipt knowledgeResultSummary
	if err := json.Unmarshal([]byte(printed), &receipt); err != nil {
		t.Fatal(err)
	}
	if !knowledgeInlineFits([]byte(printed)) || receipt.Path != "result.json" || receipt.EvidenceIndex == nil || *receipt.EvidenceIndex != 2 || receipt.EvidencePreview != "" {
		t.Fatalf("expected a bounded locator for the original index: %s", printed)
	}
}

func TestSearchPreservesOwnerPreview(t *testing.T) {
	t.Chdir(t.TempDir())
	preview := "INDEX 0 | FILE Manual | citable=true\n" + strings.Repeat("正文", 1800)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "OK", "data": map[string]any{
			"call_id": "search", "output": map[string]any{"model_view": preview, "model_view_indices": []int{0}, "chunk_count": 1},
			"artifacts": []any{map[string]any{"artifact_id": "search", "data": map[string]any{"chunks": []any{map[string]any{"semantic_model_id": 1, "file_id": "file", "chunk_id": "short", "content": preview}}}}},
		}})
	}))
	defer server.Close()
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("synthetic-key"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	printed := captureStdout(t, func() {
		if err := runKnowledgeRuntime(NewContext(client, "workspace", false, true, true), "search", []string{"--keyword", "inspection", "--output", "result.json"}); err != nil {
			t.Fatal(err)
		}
	})
	var summary struct {
		Preview string `json:"evidence_preview"`
	}
	if err := json.Unmarshal([]byte(printed), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Preview != preview {
		t.Fatal("CLI changed owner-registered preview")
	}
	if !knowledgeInlineFits([]byte(printed)) {
		t.Fatal("receipt exceeds inline budget")
	}
}

func TestSearchExpansionCommandTracksVisiblePartialPassage(t *testing.T) {
	for _, tc := range []struct {
		name    string
		visible []int
		partial []bool
		want    int
	}{
		{"complete passages", []int{1, 0}, []bool{false, false, false, false}, -1},
		{"omitted candidates do not request a read", []int{1}, []bool{true, false, true, true}, -1},
		{"reordered partial passages use canonical index", []int{1, 3, 2}, []bool{true, false, true, true}, 3},
		{"no displayed passages", nil, []bool{true, true, true, true}, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var canonical, chunks []any
			for i, partial := range tc.partial {
				body := fmt.Sprintf("Passage %d. Applicable only to indoor equipment.", i)
				canonical = append(canonical, map[string]any{"semantic_model_id": 1, "file_id": "manual", "chunk_id": fmt.Sprintf("chunk-%d", i), "content": body})
				preview := body
				if partial {
					preview = fmt.Sprintf("Passage %d.", i)
				}
				chunks = append(chunks, map[string]any{"content_preview": preview, "content_preview_truncated": partial})
			}
			var parts []string
			for _, i := range tc.visible {
				parts = append(parts, fmt.Sprintf("INDEX %d | preview_truncated=%t\n%s", i, tc.partial[i], chunks[i].(map[string]any)["content_preview"]))
			}
			preview := strings.Join(parts, "\n\n")
			reads := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/read-evidence") {
					reads++
					var request struct {
						ArtifactID string `json:"artifact_id"`
						ChunkID    string `json:"chunk_id"`
					}
					if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
						t.Error(err)
					}
					if request.ArtifactID != "search" || request.ChunkID != fmt.Sprintf("chunk-%d", tc.want) {
						t.Errorf("expansion selected the wrong original passage: %+v", request)
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"code": "OK", "data": map[string]any{"call_id": "read", "output": map[string]any{"content": canonical[tc.want].(map[string]any)["content"], "has_more": false}}})
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"code": "OK", "data": map[string]any{
					"call_id": "search", "output": map[string]any{"model_view": preview, "model_view_indices": tc.visible, "chunks": chunks},
					"artifacts": []any{map[string]any{"artifact_id": "search", "data": map[string]any{"chunks": canonical}}},
				}})
			}))
			t.Cleanup(server.Close)
			client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("synthetic-key"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = client.Close() })
			ctx := NewContext(client, "workspace", false, true, true)
			path := filepath.Join(t.TempDir(), "evidence with spaces.json")
			printed := captureStdout(t, func() {
				if err := ExecuteSemanticModelCommand(ctx, []string{"search", "--keyword", "equipment", "--output", path}); err != nil {
					t.Fatal(err)
				}
			})
			var summary knowledgeResultSummary
			if err := json.Unmarshal([]byte(printed), &summary); err != nil {
				t.Fatal(err)
			}
			if summary.EvidencePreview != preview {
				t.Fatal("CLI changed the delivered evidence")
			}
			command := summary.ReadCommands["passage"]
			if tc.want < 0 {
				if len(command) != 0 {
					t.Fatalf("unnecessary expansion command: %v", command)
				}
				return
			}
			want := []string{"moi-cli", "semantic-model", "read-evidence", "--from", path, "--index", strconv.Itoa(tc.want)}
			if !reflect.DeepEqual(command, want) {
				t.Fatalf("expansion command = %v, want %v", command, want)
			}
			captureStdout(t, func() {
				if err := ExecuteSemanticModelCommand(ctx, command[2:]); err != nil {
					t.Fatal(err)
				}
			})
			if reads != 1 {
				t.Fatalf("expansion requests = %d, want 1", reads)
			}
		})
	}
}
