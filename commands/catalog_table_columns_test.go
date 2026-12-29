package commands

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

func TestWorkspaceTableColumnsCLIUsesOnlyCompleteNames(t *testing.T) {
	for _, tc := range []struct{ name, body, wantError string }{
		{"named", `{"db_name":"sales","table_name":"91"}`, ""},
		{"old only", `{"table_id":42}`, "table_id"},
		{"mixed", `{"db_name":"sales","table_name":"91","database_id":7,"table_id":42}`, "database_id"},
		{"null old selector", `{"db_name":"sales","table_name":"91","table_id":null}`, "table_id"},
		{"unknown", `{"db_name":"sales","table_name":"91","other":0}`, "other"},
		{"missing table", `{"db_name":"sales"}`, "table_name"},
		{"missing database", `{"table_name":"91"}`, "db_name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sent := false
			transport := aiStudioSandboxTestTransport(func(r *http.Request) (*http.Response, error) {
				sent = true
				if tc.wantError != "" {
					t.Fatal("invalid selector reached HTTP")
				}
				var body map[string]string
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatal(err)
				}
				if r.Method != http.MethodPost || r.URL.Path != "/newmoi/table/columns" || !reflect.DeepEqual(body, map[string]string{"db_name": "sales", "table_name": "91"}) {
					t.Fatalf("unexpected request: %s %s %v", r.Method, r.URL.Path, body)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"code":"OK","data":{"db_name":"sales","table_name":"91","col_names":["id"]}}`))}, nil
			})
			client, err := sdk.New("https://product.example/newmoi", sdk.WithAPIKey("test-key"), sdk.WithHTTPClient(&http.Client{Transport: transport}))
			if err != nil {
				t.Fatal(err)
			}
			err = runCatalogServiceWorkspaceTableColumns(NewContext(client, "workspace-1", false, true, true), []string{"--json", tc.body})
			if tc.wantError == "" {
				if err != nil || !sent {
					t.Fatalf("expected name request: sent=%t err=%v", sent, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) || sent {
				t.Fatalf("expected local %s error: sent=%t err=%v", tc.wantError, sent, err)
			}
		})
	}
}
