package commands

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

func TestReviewDiffDownload(t *testing.T) {
	plain := []byte("complete diff\x00\xff")
	digest := sha256.Sum256(plain)
	for _, tc := range []struct {
		name string
		data []byte
		size int
		hash string
		ok   bool
	}{
		{"complete", plain, len(plain), hex.EncodeToString(digest[:]), true},
		{"truncated", plain[:len(plain)-1], len(plain), hex.EncodeToString(digest[:]), false},
		{"extra", append(bytes.Clone(plain), 1), len(plain), hex.EncodeToString(digest[:]), false},
		{"wrong digest", plain, len(plain), strings.Repeat("0", 64), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deleted := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method {
				case http.MethodGet:
					_, _ = w.Write(tc.data)
				case http.MethodDelete:
					deleted = true
					w.WriteHeader(http.StatusNoContent)
				default:
					t.Errorf("unexpected request %s", r.Method)
				}
			}))
			defer server.Close()
			client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"), sdk.WithRuntimeAuthorization("Bearer runtime-proof"))
			if err != nil {
				t.Fatal(err)
			}
			receipt, err := json.Marshal(map[string]any{"file_id": "file-1", "size": tc.size, "sha256": tc.hash})
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			err = runReviewDiffDownload(NewContext(client, "ws-1", false, false, true), nil, bytes.NewReader(receipt), &output)
			if tc.ok {
				if err != nil || !bytes.Equal(output.Bytes(), plain) || !deleted {
					t.Fatalf("transfer: %v deleted=%v", err, deleted)
				}
			} else if err == nil || !bytes.Equal(output.Bytes(), tc.data) || deleted {
				t.Fatalf("invalid transfer: %v deleted=%v", err, deleted)
			}
		})
	}
}

func TestCatalogDeleteWorkspaceFileUsesRuntimeIdentity(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/newmoi/workspaces/ws-1/files/file-1" || r.Header.Get("X-MOI-Runtime-Authorization") != "Bearer runtime-proof" {
			t.Errorf("unexpected delete request: %s %s", r.Method, r.URL.Path)
		}
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"), sdk.WithRuntimeAuthorization("Bearer runtime-proof"))
	if err != nil {
		t.Fatal(err)
	}
	captureStdout(t, func() {
		if err := ExecuteCatalogCommand(NewContext(client, "ws-1", false, false, true), []string{"delete-workspace-file", "--file-id", "file-1"}); err != nil {
			t.Fatal(err)
		}
	})
	if !called {
		t.Fatal("delete request was not sent")
	}
}

func TestFileListUsesWorkspaceDiscoveryAndRuntimeIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Path != "/newmoi/workspaces/ws-1/files" {
			t.Errorf("request = %s %s", request.Method, request.URL.Path)
		}
		if request.Header.Get("X-MOI-Runtime-Authorization") != "Bearer runtime-proof" || request.Header.Get("X-Workspace-ID") != "ws-1" {
			t.Error("workspace discovery lost the runtime identity")
		}
		query := request.URL.Query()
		if query.Get("page_size") != "2" || query.Get("page_token") != "next" || query.Get("filter_file_name_fuzzy") != "report" ||
			strings.Join(query["filter_file_id"], ",") != "f1,f2" || strings.Join(query["filter_file_ext"], ",") != "csv,txt" {
			t.Errorf("query = %v", query)
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{"id": 7, "volume_id": 3, "file_id": "f1", "file_name": "report.csv", "size": 12}}, "total": 1}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"), sdk.WithRuntimeAuthorization("Bearer runtime-proof"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ExecuteFileCommand(NewContext(client, "ws-1", false, true, true), []string{"list", "--name", "report", "--file-ids", "f1,f2", "--extensions", "csv,txt", "--page-size", "2", "--page-token", "next"}); err != nil {
		t.Fatal(err)
	}
}

func TestFileListEmptyPageIsIterableJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		_, _ = w.Write([]byte(`{"code":"OK","data":{"items":[],"total":0}}`))
	}))
	t.Cleanup(server.Close)
	client, err := sdk.New(server.URL, sdk.WithAPIKey("user-key"))
	if err != nil {
		t.Fatal(err)
	}
	output := captureStdout(t, func() {
		if err := ExecuteFileCommand(NewContext(client, "ws-1", false, true, true), []string{"list"}); err != nil {
			t.Fatal(err)
		}
	})
	var result struct {
		Items json.RawMessage `json:"items"`
		Total int64           `json:"total"`
	}
	if err := json.Unmarshal([]byte(output), &result); err != nil {
		t.Fatal(err)
	}
	if string(result.Items) != "[]" || result.Total != 0 {
		t.Fatalf("empty list = %s", output)
	}
}

func TestFileUploadPublicationFlagDirectsCallerToAttachmentTool(t *testing.T) {
	err := ExecuteFileCommand(nil, []string{"upload", "--file", "report.txt", "--publish-artifact"})
	if !sdk.IsCode(err, "CLI_ATTACHMENT_TOOL_REQUIRED") || !strings.Contains(err.Error(), "attach_catalog_file") {
		t.Fatalf("error = %v", err)
	}
}

func TestFileDownloadUsesProductSDKTaskVisibleRoute(t *testing.T) {
	output := filepath.Join(t.TempDir(), "download.txt")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.EscapedPath() != "/newmoi/workspaces/ws-1/files/file-1/download" {
			t.Fatalf("request = %s %s", request.Method, request.URL.EscapedPath())
		}
		if got := request.Header.Get("X-MOI-Runtime-Authorization"); got != "Bearer runtime-proof" {
			t.Fatalf("runtime authorization = %q", got)
		}
		_, _ = w.Write([]byte("downloaded bytes"))
	}))
	t.Cleanup(server.Close)

	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"), sdk.WithRuntimeAuthorization("Bearer runtime-proof"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewContext(client, "ws-1", false, false, true)
	if err := ExecuteFileCommand(ctx, []string{"download", "--yes", "--file-id", "file-1", "--output", output}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "downloaded bytes" {
		t.Fatalf("download = %q", data)
	}
}

func TestFileAnalyzeImageUsesProductSDKTaskScopedRoute(t *testing.T) {
	input := filepath.Join(t.TempDir(), "prepared.jpg")
	if err := os.WriteFile(input, []byte("prepared jpeg bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	var gotWorkspace, gotRuntimeAuthorization, gotFilename, gotQuestion, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.EscapedPath() != "/newmoi/workspaces/ws-1/runtime-image-analysis" {
			t.Fatalf("request = %s %s", request.Method, request.URL.EscapedPath())
		}
		gotWorkspace = request.Header.Get("X-Workspace-ID")
		gotRuntimeAuthorization = request.Header.Get("X-MOI-Runtime-Authorization")
		gotQuestion = request.FormValue("question")
		file, header, err := request.FormFile("file")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		gotFilename = header.Filename
		body, err := io.ReadAll(file)
		if err != nil {
			t.Fatal(err)
		}
		gotBody = string(body)
		_, _ = w.Write([]byte(`{"answer":"a cat"}`))
	}))
	t.Cleanup(server.Close)
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"), sdk.WithRuntimeAuthorization("Bearer runtime-proof"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewContext(client, "ws-1", false, true, true)
	if err := ExecuteFileCommand(ctx, []string{"analyze-image", "--yes", "--file", input, "--question", "what is shown?"}); err != nil {
		t.Fatal(err)
	}
	if gotWorkspace != "ws-1" || gotRuntimeAuthorization != "Bearer runtime-proof" ||
		gotFilename != "prepared.jpg" || gotQuestion != "what is shown?" || gotBody != "prepared jpeg bytes" {
		t.Fatalf("request = workspace=%q runtime=%q filename=%q question=%q body=%q", gotWorkspace, gotRuntimeAuthorization, gotFilename, gotQuestion, gotBody)
	}
}

func TestFileUploadReturnsCatalogIDWithoutRuntimeAuthorization(t *testing.T) {
	file := filepath.Join(t.TempDir(), "report.txt")
	if err := os.WriteFile(file, []byte("report"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/newmoi/workspaces/ws-1/catalog-files/uploads" || r.Header.Get("X-MOI-Runtime-Authorization") != "" {
			t.Errorf("unexpected upload request %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"code":"OK","data":{"file_id":"catalog-file-1","original_name":"report.txt","size":6}}`))
	}))
	t.Cleanup(server.Close)
	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewContext(client, "ws-1", false, true, true)
	if err := ExecuteFileCommand(ctx, []string{"upload", "--file", file}); err != nil {
		t.Fatal(err)
	}
}
