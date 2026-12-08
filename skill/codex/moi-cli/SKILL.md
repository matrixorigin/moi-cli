---
name: moi-cli
description: Use the local MOI CLI to discover workspaces and Catalog assets, query data, run or inspect workflows, manage knowledge sources, and work with MOI agents and workspace resources.
metadata:
  skill-version: 5.4.0
  package: codex-moi-cli
---

# MOI CLI

Use the local Product CLI for MOI tasks. Follow the user's language and load only the relevant domain and recipe.

## Connect and discover

Use `MOI_DEV_CLI_BIN` if set, otherwise `$HOME/.local/bin/moi-cli-dev`. Check the executable and confirm the Product API endpoint before remote calls. For ordinary work, use the existing Astra session for that environment. Use PAT only when the user chooses that channel or the operation requires it. Follow [connection checks](references/contracts/environment-preflight.md).

Discover accessible workspaces first. Use the workspace the user selects or one already confirmed in the conversation. Pass its real `-workspace-id` for workspace-scoped commands. Put global options before the domain.

```sh
"${MOI_DEV_CLI_BIN:-$HOME/.local/bin/moi-cli-dev}" -endpoint "$endpoint" -auth moi -o -no-interactive workspace list
```

Check command-specific `--help` and `moi-cli schema DOMAIN COMMAND` on the executable you use. Typed inputs can be checked with `--validate-file`. If the deployment or CLI lacks a required field or operation, explain the gap and stop the affected step.

## Route by task

| Task | Start here |
| --- | --- |
| Workspace selection, members, roles, audit logs | [Workspace](references/domains/workspace.md), [Members](references/domains/workspace-member.md), [IAM](references/domains/iam.md), [Audit logs](references/domains/operation-logs.md) |
| Catalog, files, connectors, SQL, and exports | [Catalog](references/domains/catalog.md), [Connectors](references/domains/connector.md), [SQL](references/domains/sql.md), [Import a file](references/recipes/import-file-to-table.md), [Verify an export](references/recipes/export-and-verify.md) |
| Workflow deployment, execution, and recovery | [Workflow](references/domains/workflow.md), [Create and run](references/recipes/create-and-run-workflow.md), [Inspect and recover](references/recipes/inspect-and-recover-workflow-job.md) |
| Knowledge preparation and cited answers | [Knowledge](references/domains/semantic-model.md), [Prepare a knowledge base](references/recipes/create-and-prepare-knowledge-base.md), [Verify citations](references/recipes/query-knowledge-and-check-citations.md) |
| Agent packages, tools, artifacts, and automation | [Agent](references/domains/agent.md), [Packages](references/recipes/build-load-and-use-agent-package.md), [Tools and files](references/recipes/agent-tools-and-deliver-files.md), [Automation](references/domains/agent-automation.md) |
| Dashboards, data shares, compute, and models | [Dashboard](references/domains/dashboard.md), [Data Share](references/domains/data-share.md), [Compute](references/domains/compute.md), [Models](references/domains/model.md) |

Use the [domain and recipe index](references/domains/index.md) for more specific tasks.

## Execute and verify

- Discover → execute → check status → verify the result. Carry the actual, typed IDs returned by each step. Use the target workspace, selected inputs and known versions for writes.
- Keep query, async job, batch dispatch and child execution IDs distinct. Follow the original task to a terminal state and verify its data, file, node result or citation.
- If a write times out or the result is unknown, query the original object or request first. Preserve the unknown state when you cannot prove what happened. See [failure recovery](references/contracts/failure-recovery.md) and [resuming a task](references/recipes/record-and-resume-task.md).
- Use the approved local terminal and Product CLI. Keep credentials out of commands shown in chat, logs and task notes. Upload only files the user selected for the task.
- Report the observed result, the relevant object or run, and anything still pending. See [execution](references/contracts/execution.md), [capability boundaries](references/contracts/capability-boundary.md) and [file inputs](references/contracts/cli-file-inputs.md).
