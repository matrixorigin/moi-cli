# 上架元数据与检查清单

公开版包体说明。安装版（含内部状态库与证据回溯）不在此目录。

## 基本信息

| 字段 | 值 |
|---|---|
| name | `moi-cli` |
| display_name | MOI CLI |
| version | 5.4.0 |
| 上游仓库 | `matrixorigin/matrixflow` |
| 初次移植的上游提交 | `fd6fa6f3b7f83bc556db791d5e9bf151673b8150` |
| 上游路径 | `sdk/cli/skill/codex/moi-cli/` |
| 适配宿主 | WorkBuddy（Bash 工具），原为 Codex |
| 仓库内分发路径 | `sdk/cli/skill/workbuddy/moi-cli/` |

## 描述文案

**一句话（副标题）**
用本机 MOI CLI 完成 MOI 的工作区、数据资产、查询、工作流、知识库和智能体任务。

**中文简介（约 120 字）**
覆盖 MOI 的 Catalog 与文件、SQL 查询、Workflow 运行、知识库准备与问答、看板图表、智能体包与自动化、成员与权限等场景。按「发现 → 执行 → 状态 → 核验」推进，完成必须有 CLI 返回或后续查询作证据；写入类操作要求明确对象与影响范围。

**English description**
Drive MOI through the local CLI: workspace and Catalog discovery, SQL queries, workflow runs, knowledge base preparation and citation checks, dashboards, agent packages and automations, members and permissions. Every task follows discover → execute → verify, and completion must be backed by CLI output or a follow-up query rather than a submitted request.

**分类建议**：数据与分析 / 开发工具。**语言**：zh 为主，附 en。

## 前置依赖（必须在详情页显式声明）

1. 本机已安装 MOI dev CLI，默认路径 `$HOME/.local/bin/moi-cli-dev`，可用 `MOI_DEV_CLI_BIN` 覆盖。
2. 本机已安装 Python 3，用于预检查、任务模板和接续工具。
3. 联网前确认目标 endpoint 和认证通道。Native 使用本机 Astra 登录，PAT 使用本机已配置的 API Key。工作区内操作需要选定有访问权限的工作区。

包内提供 Skill、操作指引和辅助脚本。CLI、Astra 和认证由使用者在本机准备。

## 包含与不包含

**包含**：`SKILL.md`、`references/` 的领域文档（domains）、端到端 Recipe（recipes）、执行契约（contracts）、命令参考（commands）、能力 ID 清单（`capability-ids.json`）、索引与三个根级说明；`scripts/` 的预检查、命令合同、任务模板与断点恢复工具；`assets/task-blueprints/` 三套复杂任务模板。

**不包含**：内部场景状态库（`capability-cards.json` 及由它生成的四份视图）、迭代验收报告、历史观测证据、内部校验脚本。这些留在内部，不进公开包。

模板校验只依赖 `capability-ids.json` 的能力 ID 集合，因此 `task_blueprint.py` 的 `list`、`validate`、`show`、`init` 在公开包内可直接运行，不需要内部状态库。

## 上架步骤

1. 投稿走灵感社区的可安装资产：`assetType` 取 `skill`，`assetRef` 按投稿表单要求填写本 Skill 的引用标识，`required` 为 true，`needOwnKey` 为 false。
2. 提交后进入 `pending` 待审，审核通过才公开可见；未通过可修改后重新提交。
3. 需要封面（横图或长图）与分类 ID；场景 ID 需命中平台上线字典。

## 审核前自查

- [ ] 描述中的能力与包内文档一致，不出现「全部已验证」这类超出实际的说法
- [ ] 前置依赖写在详情页首屏，不让用户装完才发现缺 CLI
- [ ] 未包含任何凭证、本机绝对路径、内部账号、真实 endpoint 或真实对象 ID；可执行示例统一用 `<已确认的 …>` 占位符，CLI 变量名统一为 `moi_cli`（已实跑验证）
- [ ] 远程示例都带 `-endpoint "$endpoint" -auth "$cli_auth"`，发现、预检查、业务命令使用同一组地址与认证通道；本地命令（`-version`、`schema`、`agent build` 等）不带
- [ ] 未引用包内不存在的文件：覆盖矩阵、能力目录、迭代报告、`scripts/doctor.sh` 均已移除或改为内部说明
- [ ] 辅助脚本（`catalog_walk.py`、`record_cli.py`、`task_run.py init`、`task_blueprint.py init`）都接受 `--auth`，任务 scope 记录通道，后续步骤沿用同一认证
- [ ] 已知限制如实列出（见下）

## 已知限制（建议同步写进详情页）

- 界面菜单与 CLI 命令不是一一对应，部分入口没有正式命令。
- SQL 空结果集的异步读取与下载、纯常量零行查询、看板 JOIN 钻取存在已知失败路径。
- Catalog 文件列表的部分筛选输入在 CLI 合同上缺失。
- 智能体自动化的动态参数与 schema 场景未打通。
- 权限判断以服务端返回为准，不在本地推断。

## 维护

更新内容基线时，先比较 `metadata.source-commit` 指向的上游内容，再同步领域指引和命令契约。保留 WorkBuddy 的 Bash 执行方式，复测独立安装、CLI 基线及任务接续。
