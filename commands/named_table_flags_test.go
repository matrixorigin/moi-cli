package commands

import (
	"strings"
	"testing"
)

func TestRemovedTableIDsFlagPointsToNamedSelector(t *testing.T) {
	for _, tc := range []struct {
		name        string
		run         func(*Context, []string) error
		replacement string
	}{
		{"knowledge existence", runKnowledgeServiceCheckSourceExistence, "--tables"},
		{"create publication", runDataShareServiceCreatePublish, "--table-names"},
		{"update publication", runDataShareServiceUpdatePublish, "--table-names"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run(nil, []string{"--table-ids=0", tc.replacement, ""})
			if err == nil || !strings.Contains(err.Error(), "--table-ids") || !strings.Contains(err.Error(), tc.replacement) {
				t.Fatalf("missing migration guidance: %v", err)
			}
		})
	}
	err := runCatalogServiceDownloadTable(nil, []string{"--table-id=0"})
	if err == nil || !strings.Contains(err.Error(), "--db-name and --table-name") {
		t.Fatalf("missing download migration guidance: %v", err)
	}
}

func TestCatalogReadFlagsRejectOldSelectors(t *testing.T) {
	for name, run := range map[string]func(*Context, []string) error{
		"table-info":     runCatalogServiceTableInfo,
		"table-data":     runCatalogServiceTableData,
		"preview-table":  runCatalogServicePreviewTable,
		"download-table": runCatalogServiceDownloadTable,
	} {
		t.Run(name, func(t *testing.T) {
			err := run(nil, []string{"--db-name", "sales", "--table-name", "91", "--table-id=0"})
			if err == nil || err.Error() != "--table-id is no longer supported. Use --db-name and --table-name" {
				t.Fatalf("unexpected old selector error: %v", err)
			}
		})
	}
}
