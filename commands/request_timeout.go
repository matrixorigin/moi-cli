package commands

import "time"

const (
	agentPackageLoadCLITimeout = 5 * time.Minute
	// Creating or extending a document knowledge base synchronously deploys its
	// RAG Workflow; production requests exceed 30 seconds, and a client deadline
	// then cancels the request while the owner is still committing it.
	knowledgeSourceMutationCLITimeout = 5 * time.Minute
)

// RequestTimeout keeps the client and authentication transport within the
// command's existing request budget, instead of truncating image analysis.
func RequestTimeout(command string, args []string) time.Duration {
	if len(args) > 0 && ((command == "file" && args[0] == "analyze-image") ||
		(command == "catalog" && args[0] == "analyze-runtime-image")) {
		return runtimeImageAnalysisCLITimeout
	}
	if command == "workflow" && len(args) > 0 {
		switch args[0] {
		case "invoke-workitem-api-service", "test-candidate", "test-custom-operator":
			return 10 * time.Minute
		}
	}
	if command == "agent" && len(args) > 0 && args[0] == "load-agent-package" {
		// Loading a package rebuilds agent resources server-side and commonly
		// takes 30-70 seconds; a shorter deadline reports failure after success.
		return agentPackageLoadCLITimeout
	}
	if command == "semantic-model" && len(args) > 0 {
		switch args[0] {
		case "create-with-sources", "append-sources":
			return knowledgeSourceMutationCLITimeout
		}
	}
	if command == "sql" && len(args) > 0 {
		switch args[0] {
		case "run", "execute-query", "execute":
			return 10 * time.Minute
		}
	}
	return 30 * time.Second
}
