package commands

import (
	"context"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	sdk "github.com/matrixorigin/moi-go-sdk/v5"
)

func TestSemanticModelSourceListCLIOptionsPassFilters(t *testing.T) {
	var query url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "OK",
			"msg":  "OK",
			"data": map[string]any{"items": []any{}, "total": 0},
		})
	}))
	defer server.Close()

	client, err := sdk.New(server.URL+"/newmoi", sdk.WithAPIKey("user-key"), sdk.WithTimeout(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Knowledge("workspace").ListSources(context.Background(), "101", semanticModelSourceListCLIOptions(
		"orders", "file", "failed", "false", "updated_desc", flag.NewFlagSet("test", flag.ContinueOnError), false,
	)...)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"search": "orders", "source_type": "file", "status": "failed", "enabled": "false", "sort": "updated_desc",
	} {
		if got := query.Get(key); got != want {
			t.Errorf("query %s = %q, want %q", key, got, want)
		}
	}
}
