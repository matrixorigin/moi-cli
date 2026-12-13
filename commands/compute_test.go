package commands

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

func TestComputePlatformCommandAllowsEmptyWorkspace(t *testing.T) {
	t.Parallel()

	var workspaces []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.EscapedPath() != "/newmoi/compute-resource-specs" {
			t.Errorf("path = %q", r.URL.EscapedPath())
		}
		workspaces = append(workspaces, r.Header.Get("X-Workspace-ID"))
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "OK", "data": []any{}})
	}))
	t.Cleanup(server.Close)

	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewContext(client, "", false, true, true)
	if err := ExecuteComputeCommand(ctx, []string{"specs"}); err != nil {
		t.Fatalf("compute specs without workspace: %v", err)
	}
	if len(workspaces) != 1 {
		t.Fatalf("requests = %d, want 1", len(workspaces))
	}
	if workspaces[0] != "" {
		t.Fatalf("workspace header = %q, want empty", workspaces[0])
	}
}

func TestComputeWorkspaceCommandRejectsEmptyWorkspace(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "OK", "data": []any{}})
	}))
	t.Cleanup(server.Close)

	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewContext(client, "", false, true, true)
	for _, args := range [][]string{{"list"}, {"worker-images"}} {
		if err := ExecuteComputeCommand(ctx, args); err == nil {
			t.Fatalf("compute %v without workspace succeeded", args)
		}
	}
}

func TestComputeGetOptsInToWorkerImagePins(t *testing.T) {
	for _, test := range []struct {
		name  string
		args  []string
		query string
	}{
		{name: "普通详情"},
		{name: "包含锁定信息", args: []string{"--include-worker-image-pins"}, query: "include_worker_image_pins=true"},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := make(chan string, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests <- r.Method + " " + r.URL.RequestURI()
				_, _ = w.Write([]byte(`{"code":"OK","data":{"id":"cr-1"}}`))
			}))
			t.Cleanup(server.Close)

			client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"))
			if err != nil {
				t.Fatal(err)
			}
			ctx := NewContext(client, "ws-1", false, true, true)
			args := append([]string{"get", "--id", "cr-1"}, test.args...)
			if err := ExecuteComputeCommand(ctx, args); err != nil {
				t.Fatal(err)
			}
			want := "GET /newmoi/compute-resources/cr-1"
			if test.query != "" {
				want += "?" + test.query
			}
			select {
			case request := <-requests:
				if request != want {
					t.Fatalf("请求 = %q，预期 %q", request, want)
				}
			default:
				t.Fatal("计算资源详情请求未发出")
			}
		})
	}
}

func TestComputeAdoptLegacyOwnershipUsesScopedProductRoute(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.EscapedPath() != "/newmoi/compute-resources/cr-1/adopt-legacy-ownership" {
			t.Errorf("path = %q", r.URL.EscapedPath())
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "OK",
			"data": map[string]any{
				"workspace_id":      "ws-1",
				"resource_type":     "compute_resource",
				"resource_id":       "cr-1",
				"owner_role_id":     "superadmin-role",
				"status":            "active",
				"ownership_version": 1,
			},
		})
	}))
	t.Cleanup(server.Close)

	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewContext(client, "ws-1", false, true, true)
	if err := ExecuteComputeCommand(ctx, []string{"adopt-legacy-ownership", "--id", "cr-1"}); err != nil {
		t.Fatalf("compute adoption: %v", err)
	}
}

func TestComputeAdoptLegacyOwnershipRequiresResourceID(t *testing.T) {
	ctx := &Context{WorkspaceID: "ws-1"}
	if err := ExecuteComputeCommand(ctx, []string{"adopt-legacy-ownership"}); err == nil {
		t.Fatal("compute adoption without --id succeeded")
	}
}

func TestComputeAdminUpdateUsesAdminProductRoute(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		if r.URL.EscapedPath() != "/newmoi/admin/compute-resources/cr-1" {
			t.Errorf("path = %q", r.URL.EscapedPath())
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		for key, want := range map[string]any{
			"name":         "renamed",
			"description":  "updated description",
			"cpu":          float64(4),
			"memory_gib":   float64(16),
			"min_replicas": float64(2),
		} {
			if body[key] != want {
				t.Errorf("body[%q] = %#v, want %#v", key, body[key], want)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "OK",
			"data": map[string]any{
				"id":     "cr-1",
				"status": "active",
			},
		})
	}))
	t.Cleanup(server.Close)

	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := NewContext(client, "ws-1", false, true, true)
	if err := ExecuteComputeCommand(ctx, []string{
		"admin-update",
		"--id", "cr-1",
		"--name", "renamed",
		"--description", "updated description",
		"--cpu", "4",
		"--memory-gib", "16",
		"--min-replicas", "2",
	}); err != nil {
		t.Fatalf("compute admin update: %v", err)
	}
}

func TestComputeAdminUpdateRequiresResourceID(t *testing.T) {
	ctx := &Context{WorkspaceID: "ws-1"}
	if err := ExecuteComputeCommand(ctx, []string{"admin-update"}); err == nil {
		t.Fatal("compute admin update without --id succeeded")
	}
}

func TestComputeAdminUpdateRequiresChanges(t *testing.T) {
	ctx := &Context{WorkspaceID: "ws-1"}
	if err := ExecuteComputeCommand(ctx, []string{"admin-update", "--id", "cr-1"}); err == nil {
		t.Fatal("compute admin update without update options succeeded")
	}
}
