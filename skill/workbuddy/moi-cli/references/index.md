# CLI domain index

Generated references describe command availability, not environment readiness.
Use --help for defaults and schema for typed JSON.
Read a linked document without filesystem discovery using
`moi-cli skill read --path references/commands/DOMAIN.md` with the actual domain.
Command presence is not proof that every required SDK/backend input is exposed.
For example, Catalog file placement/listing currently has the gaps documented
in [files](files.md). Stop on a missing required input instead of guessing flags.

本包所有 shell 示例都以 `"$moi_cli"` 调用 CLI。执行前先在同一个 shell 里定义一次完整上下文
（`moi_cli`、`endpoint`、`auth`、`cli_auth`、`workspace_id`，定义见 `SKILL.md` 的「执行上下文」）：

```sh
moi_cli="${MOI_DEV_CLI_BIN:-$HOME/.local/bin/moi-cli-dev}"
```

远程示例里的 `$endpoint`、`$cli_auth`、`$workspace_id` 都来自那一组变量；本地命令
（`-version`、`-help`、`schema ...`、`agent build` 等）不需要它们。
变量名只能含字母、数字和下划线；`moi-cli` 含连字符，不能当变量名用，否则 `$moi` 会先展开、
`-cli` 被当成命令，报 `command not found`。未定义时变量为空，同样会失败。

- [workspace](commands/workspace.md), [workspace-member](commands/workspace-member.md)
- [catalog](commands/catalog.md), [connector](commands/connector.md), [sql](commands/sql.md)
- [workflow](commands/workflow.md), [semantic-model](commands/semantic-model.md)
- [agent](commands/agent.md), [model](commands/model.md), [provider-backend](commands/provider-backend.md)
- [compute](commands/compute.md), [dashboard](commands/dashboard.md)
- [data-share](commands/data-share.md), [iam](commands/iam.md), [account](commands/account.md)
- [config](commands/config.md)

把有限功能组织为可编排能力时，先读[能力边界合同](contracts/capability-boundary.md)；命令 surface
只提供原料，不直接定义覆盖完成度。本包只提供能力 ID 清单
[capability-ids.json](capability-ids.json)，供任务模板校验；逐场景观测、历史证据与覆盖状态留在
内部，不随包分发。

- [能力边界合同](contracts/capability-boundary.md)
- [部分通过的补测与收口](contracts/partial-coverage.md)
- [业务目标编排合同](contracts/task-composition.md)

按实际目标继续：

- [SQL工作簿与版本](recipes/manage-sql-workbook.md)
- [下载与核对](recipes/export-and-verify.md)
- [CLI结果的本地筛选、排序和分页](recipes/query-cli-results-locally.md)
- [知识维护与复用](recipes/maintain-knowledge-sources.md)
- [Catalog → Workflow → Knowledge 端到端血缘](recipes/catalog-workflow-knowledge-pipeline.md)
- [工作流运行时检索知识库](recipes/run-runtime-knowledge-workflow.md)
- [作业失败、版本与定向恢复](recipes/inspect-and-recover-workflow-job.md)
- [解析节点参数与结果核验](recipes/verify-parser-workitems.md)
- [数据/知识/报告组合](recipes/compose-data-knowledge-report.md)
- [Agent 工具与文件](recipes/agent-tools-and-deliver-files.md)
- [托管 Skill 脚本与冻结版本](recipes/use-script-skill-attachments.md)
- [Agent 定时/API 任务](recipes/configure-agent-automation.md)
- [计算资源](recipes/manage-compute-lifecycle.md)
- [MOI插件能力](recipes/manage-plugin-capabilities.md)

高风险编排 Recipe：

- [受控管理 Workspace 成员](recipes/manage-workspace-members.md)
- [审查并变更 IAM](recipes/review-and-change-iam.md)
- [配置 Agent Team 或 Ingress](recipes/configure-agent-team-ingress.md)（当前为 partial）

Administrative and permission changes require explicit intent and normal server
authorization, never automatic recovery. MOI-hosted agent/skill resources are
separate from this local Skill. Do not expose credentials from configuration.

## 任务类型路由

由 SKILL.md 下沉，用于从业务目标定位领域文档与 Recipe。

先按任务类型路由，只读命中的那一组；跨域组合再叠加 Recipe。完整清单见
[domain index](index.md)。

| 任务类型 | 先读 | 常用 Recipe |
|---|---|---|
| 数据与文件 | [Catalog](domains/catalog.md)、[Connector](domains/connector.md)、[files](files.md) | [验证文件与表](recipes/verify-catalog-file-and-table.md)、[文件导入到表](recipes/import-file-to-table.md)、[导出与核对](recipes/export-and-verify.md) |
| SQL 与看板 | [SQL](domains/sql.md)、[看板](domains/dashboard.md)、[query](query.md) | [SQL 查询闭环](recipes/run-sql-and-fetch-result.md)、[SQL 工作簿](recipes/manage-sql-workbook.md)、[看板与图表](recipes/create-dashboard-and-run-chart.md)、[本地筛选分页](recipes/query-cli-results-locally.md) |
| Workflow | [Workflow](domains/workflow.md)、[workflows](workflows.md) | [创建并运行](recipes/create-and-run-workflow.md)、[作业恢复](recipes/inspect-and-recover-workflow-job.md)、[解析节点核验](recipes/verify-parser-workitems.md) |
| 知识库 | [knowledge](knowledge.md) | [准备知识库](recipes/create-and-prepare-knowledge-base.md)、[问答与引用](recipes/query-knowledge-and-check-citations.md)、[来源维护](recipes/maintain-knowledge-sources.md) |
| 智能体 | [Agent](domains/agent.md)、[扩展](domains/agent-extended.md)、[自动化](domains/agent-automation.md) | [Agent 包](recipes/build-load-and-use-agent-package.md)、[工具与交付](recipes/agent-tools-and-deliver-files.md)、[定时/API](recipes/configure-agent-automation.md) |
| 治理与运维 | [IAM](domains/iam.md)、[成员](domains/workspace-member.md)、[计算](domains/compute.md)、[日志](domains/operation-logs.md) | [IAM 变更](recipes/review-and-change-iam.md)、[成员管理](recipes/manage-workspace-members.md)、[计算生命周期](recipes/manage-compute-lifecycle.md) |

本包不含逐场景验收记录。判断某个场景能不能做，只能依据对应领域文档与 CLI `-help` 的实际合同；
菜单或命令存在不等于该场景已验过，不确定就先说明缺口。
复杂任务从[任务模板](recipes/use-task-blueprints.md)起计划，按[业务目标编排](contracts/task-composition.md)
固定结果、引用和恢复点。
