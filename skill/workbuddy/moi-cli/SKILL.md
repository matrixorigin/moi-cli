---
name: moi-cli
description: "Use the local dev moi-cli for MOI workspace, Catalog, Connector, SQL, Workflow, Knowledge, Dashboard, Data Share, IAM and Agent tasks, with the latest verified dev procedures and recovery contracts. 关键词：MOI、工作区、Catalog、数据资产、文件导入导出、SQL 查询、工作流、知识库、看板、数据分享、IAM 权限、智能体、moi-cli-dev。"
allowed-tools: Bash, Read
display_name: "MOI CLI"
display_name_en: "MOI CLI"
description_zh: "来自 matrixorigin/matrixflow 的 Codex 版 MOI CLI Skill 的 WorkBuddy 本地适配版：复用本机 dev moi-cli 与 Astra，覆盖工作区、Catalog、Connector、SQL、Workflow、Knowledge、Dashboard、Data Share、IAM 和 Agent 任务，不复制凭证。"
description_en: "WorkBuddy-local adaptation of the Matrixflow Codex MOI CLI skill; reuses the local dev moi-cli and Astra without copying credentials."
version: "5.4.0"
author: "matrixorigin/matrixflow"
agent_created: true
metadata:
  skill-version: 5.4.0
  package: workbuddy-moi-cli
  source-repo: matrixorigin/matrixflow
  source-path: sdk/cli/skill/codex/moi-cli
  source-commit: fd6fa6f3b7f83bc556db791d5e9bf151673b8150
  content-baseline: moi-cli-dev 0.4.12
  verified-cli-version: 0.1.0-dev.d5c5c3a
  source-skill: moi-cli
  adapter: workbuddy-local
  adapter-version: 1.1.0
---

# MOI product tasks

## WorkBuddy Bash 执行适配

在 WorkBuddy 中通过 Bash 工具执行旁路 dev CLI，不使用 Codex 的终端工具或 shell 工具。CLI 路径使用
`MOI_DEV_CLI_BIN`，未设置时为 `$HOME/.local/bin/moi-cli-dev`；调用时使用
`${MOI_DEV_CLI_BIN:-$HOME/.local/bin/moi-cli-dev}`。每次 Bash 调用只执行一个
独立的 CLI 命令，不要用管道吞掉 stderr、退出码或分页结果。本 Skill 的调用名是
`moi-cli`，内容基线固定为上述 dev CLI；不要回退到旧稳定 CLI 或旧 Skill
（例如 `moi-cli-wyccc`）代替本版能力，也不要改动已安装的 `moi-cli-wyccc`。

Astra 路径使用 `MOI_ASTRA_BINARY`，未设置时用 PATH 中的 `astra`（本机为
`$HOME/.local/share/moi/client/bin/astra`）。Bash 每次都是独立进程，必须每次显式传入
`MOI_DEV_CLI_BIN` 与 `MOI_ASTRA_BINARY`，不能假定上一次 Bash 调用里的 `export` 仍然存在。

把包含本 `SKILL.md` 的目录记为 `$skill_dir`；用户级本地安装时是
`$HOME/.workbuddy/skills/moi-cli`。需要读取本 Skill 自带文件时，用 Bash 或 python3
做只读访问，不读取凭证文件，不输出 token、密码或 Cookie。

### 执行上下文

本 Skill 文档中的所有命令示例统一写作 `"$moi_cli"`，它必须解析到上面的 dev 基线二进制，
不使用 PATH 中可能存在的稳定版。远程命令一律显式携带同一组上下文，不依赖 CLI 默认值、
不依赖上一次 Bash 的残留变量：

```sh
moi_cli="${MOI_DEV_CLI_BIN:-$HOME/.local/bin/moi-cli-dev}"
endpoint='<用户已确认的 Product API 地址>'
auth=pat                                  # 用户确认的通道：native 或 pat
cli_auth="$auth"; [ "$auth" = native ] && cli_auth=moi
workspace_id='<用户选定的 workspace ID>'
"$moi_cli" -version   # 应输出 moi-cli version 0.1.0-dev.d5c5c3a
```

- `endpoint`：整条任务链只用这一个值。发现工作区、预检查、业务命令都不换地址。
- `auth` → `cli_auth`：`native` 映射为 CLI 的 `moi`，`pat` 原样传入。CLI 用 `-auth "$cli_auth"`，
  预检查脚本用 `--auth "$auth"`；两者必须是同一通道，不能发现用 pat、检查用 native。
- `workspace_id`：由用户从发现结果中选定，之后所有工作区内命令沿用同一个值。
- 本地、离线命令不传这三项：`-version`、`-help`、`schema ...`、`agent init|verify|build|unpack`、
  `config show`、`connector upload --help`。
- 辅助脚本沿用同一组值：`catalog_walk.py`、`record_cli.py`、`task_run.py init`、`task_blueprint.py init`
  都接受 `--auth`（取值 `auto|moi|pat`，传 `$cli_auth`），不传时读 `MOI_AUTH`、再退回 `auto`。
  `task_run` 把 `auth` 存进任务 scope，后续 `execute`/`probe` 沿用它，不会中途退回默认认证。

每次 Bash 调用都是独立进程，执行示例前先在同一进程内定义这些变量。

WorkBuddy 本地安装自检（只读，不登录、不上传、不修改 MOI 配置）：

```sh
python3 "${MOI_SKILL_DIR:-$HOME/.workbuddy/skills/moi-cli}/scripts/preflight.py" --expected-version 5.4.0
```

先做本机检查。联网检查需要用户先确认 `-endpoint` 与认证通道；工作区未选定时，先只做一次只读
`workspace list` 发现，把可见工作区列给用户，由用户选定后再带 `-workspace-id` 执行工作区层检查。
不得从浏览器登录态或配置文件推断环境，也不得自动选择工作区或取列表首项。

`moi-cli` 通过现有身份调用 MOI Product API。不要替换成 `core-cli`，不要直接访问
数据库，不要读取凭证文件，不要输出 token、密码或 Cookie，也不要在聊天中索要这些
凭证。native 登录确实失效时才让用户在本机执行 `astra login`；自动化 API 的 PAT
前置与登录态不同，按[自动化认证边界](references/domains/agent-automation.md)判断，不能见401就要求重登。

本 Skill 以产品清单中的 24 个当前菜单为范围基线。产品清单中的字段、分页控件、重复实例和
预留入口用于发现范围，不等于每条界面记录都有一个 CLI 命令。以业务能力、CLI 命令
和端到端 Recipe 组织能力；纳入范围不等于每项都已在线验收。

## 前置条件与快速开始

按顺序确认三步，缺一项就补齐再谈任务：

1. **CLI 基线**：`$HOME/.local/bin/moi-cli-dev`（或设 `MOI_DEV_CLI_BIN`），识别串应为
   `moi-cli version 0.1.0-dev.d5c5c3a`。预检查会把实际版本与 `metadata.verified-cli-version` 比对，
   不是该基线即判未就绪；PATH 里的稳定版不能顶替。
2. **endpoint**：必须由用户给出或确认目标地址。CLI 编译默认值只在装了对应本机 dev 网关的机器上有效，
   连 QA 或生产必须显式传 `-endpoint`；不要沿用默认值，也不要从登录态或配置文件反推环境。
3. **认证通道**：`native`（Astra 登录）或 `pat`（本机已配置 API Key）。
   PAT 自检不要求 Astra 登录；`native` 检查要求 `astra auth status` 显示 `Signed in to MOI`。
   登录态过期时请用户自己在终端执行 `astra login`，不要代跑，也不要索取凭证。

### 从发现工作区到进入工作区

工作区 ID 不能按名称推测，也不能取列表首项。首次进入某个环境时先做一次只读发现，
把可见工作区列给用户，由用户选定后再带 `-workspace-id` 执行：

```sh
# endpoint、auth、cli_auth 用上面「执行上下文」里的同一组值
"$moi_cli" -o -no-interactive -endpoint "$endpoint" -auth "$cli_auth" workspace list
```

返回的每一项都带 `id`、`name`、`status`、`access_status`，把名称和 ID 一起列给用户选择。
这条命令不需要 `-workspace-id`；选定之后所有工作区内命令都显式带 `-workspace-id "$workspace_id"`。

认证通道有两个细节，写错会直接失败：

- CLI 的 `-auth` 只接受 `auto`、`moi`、`pat`。`native` 是预检查脚本的参数名，脚本内部映射成
  `moi`，不能直接传给 CLI。
- 显式传 `-endpoint` 时，`moi` 与 `auto` 会校验该地址是否与 Astra 登录环境一致；不一致返回
  `-endpoint differs from the signed-in MOI environment`。要连其他环境，改用 `-auth pat`
  （本机已配置 API Key），或先在目标环境登录。

域内子命令以 `-help` 和 `references/commands/` 为准，不要照抄未经核验的语法。

自检不合格时按 `checks[].reason` 定位：`cli_missing` / `cli_not_executable` 是路径或权限问题，
`cli_version_unavailable` 是二进制损坏，`cli_version_not_baseline` 是版本不匹配基线，
`cli_baseline_undeclared` 是 SKILL.md 未声明基线，`astra_missing` 是缺 Astra 辅助程序，
`login_required_or_expired` 需要用户自己重新登录。

## 统一执行合同

首次远程操作前，按[环境预检查](references/contracts/environment-preflight.md)运行
`scripts/preflight.py`，区分本机、native/PAT、目标工作区及权限详情的可用状态。
条件未变时复用结果；不自动登录、修改配置或选择工作区，未检查的通道不能说已通过。
后续命令沿用已确认的 `-endpoint`、认证通道及程序路径；终端工具每次启动独立进程时，
每次显式传入相同环境变量，不能假定上一次 shell 的 `export` 会保留。
dev 的版本基线和动态服务字段差异见[兼容合同](references/contracts/dev-compatibility.md)。

执行前先按[能力边界合同](references/contracts/capability-boundary.md#执行前范围判断)判断用户目标是否在当前能力和已验证场景内；超出覆盖范围时，先明确提示操作者具体缺口，再按其授权决定是否进行隔离探索。菜单或命令存在不等于场景已覆盖。

所有任务按“发现 → 执行 → 状态 → 核验”推进，具体规则见：

- [执行合同](references/contracts/execution.md)
- [异步状态](references/contracts/async-state.md)
- [失败恢复](references/contracts/failure-recovery.md)
- [证据记录](references/contracts/evidence.md)
- [部分通过的补测与收口](references/contracts/partial-coverage.md)
- [风险与确认](references/contracts/risk-and-approval.md)
- [能力边界](references/contracts/capability-boundary.md)
- [文件输入与冻结](references/contracts/cli-file-inputs.md)
- [CLI 正式合同缺口](references/contracts/cli-contract-gaps.md)

执行前先确认目标场景是否在已验证范围内。公开版不随包分发场景状态库，按对应领域文档与
CLI `-help` 判断；无法确认的入口先说明不确定，不把命令存在当成场景已通过。复杂任务使用
[本地任务记录与接续](references/recipes/record-and-resume-task.md)，保存范围、依赖和逐次证据。
Catalog→Workflow→Knowledge、Workflow 候选创建修改和 Agent 双版本任务，优先从
[复杂任务模板](references/recipes/use-task-blueprints.md)建立计划；每次继续前用
`scripts/task_blueprint.py recover` 做只读防重判断，未知提交不得重发。

多步任务必须保存前一步返回的真实 ID，再把它作为后一步唯一输入。不能按名称、列表
顺序或模型猜测 workspace、资源、任务、查询、Workflow 或执行 ID。

三条主链路的默认深测要求：

- Workflow：Volume/批处理返回的父 dispatch、文件 execution 和普通 one-shot execution 必须分开保存；
  `list-runs` 后逐个读取 `get-run`、`get-run-result`，并在结果可用时核对 `case_result`、节点状态和 trace。
  父 dispatch 不能直接当 execution 查询；父 ID 查询 404 时先按 `dispatch_job_id` 展开子 execution，再判断是否失败。
- Catalog：交给 Workflow 或 Knowledge 前先读 `volume-info`，再用真实 file ID 做 `file-info`/预览或下载；
  文件数量、文件详情、任务结果和 SQL/产物必须相互印证。输入文件没有派生 artifact 时，
  `catalog-file-lineage-overview` 的 NotFound 只表示没有输出血缘，不能单独判成 Catalog 失败。
- Knowledge：准备完成后仍要读取 `list-sources`、每个目标 source 的文档/分段和 ETag；
  新会话问答必须同时核对最终状态、答案事实、检索工具和 `knowledge.answer` 的正式 `source_refs`，
  且引用要匹配当前 model/source/file/chunk。只看到 ingest succeeded 或模型说“已引用”都不算问答通过。

## 任务边界

- 查询、列表、详情、schema、metadata 和本地 `config show` 属于只读操作，可以直接执行。
- 上传、导入、Workflow 运行、Knowledge 变更、Dashboard/Data Share 写入和 Agent 资源变更，只有用户明确给出目标和动作时才执行；目标不完整时先补齐 workspace、资源 ID、文件或输入。
- 删除、覆盖、发布、取消、重试、成员、IAM、跨工作区和凭证相关操作必须锁定具体对象、影响范围和确认语义；不能自动恢复或替用户选择对象。
- 命令存在不代表环境、权限、后端输入和业务终态都可用；遇到缺口时保留 `partial` 或 `cli_missing`，不要猜参数或切换低层接口。

## Workspace 与 ID

列出账号可见 workspace：

```sh
moi_cli="${MOI_DEV_CLI_BIN:-$HOME/.local/bin/moi-cli-dev}"
"$moi_cli" -o -no-interactive -endpoint "$endpoint" -auth "$cli_auth" workspace list
```

`auth` 只能是 `native` 或 `pat`，传给 CLI 的是映射后的 `$cli_auth`（`native`→`moi`，`pat` 原样），
判定规则同「从发现工作区到进入工作区」。

workspace-scoped 命令显式携带 `-workspace-id ID`。未明确指定时可复用当前会话已确认的
默认 workspace；若 CLI 报告缺少 workspace，先列出可见列表并请求选择。不要选择第一项，
不要创建 workaround workspace。

全局选项放在 domain 前：

```sh
"$moi_cli" -o -no-interactive -endpoint "$endpoint" -auth "$cli_auth" -workspace-id "$workspace_id" DOMAIN COMMAND ...
```

## 相关流程入口

复杂任务先读 [业务目标编排](references/contracts/task-composition.md)，明确结果、输入输出引用和恢复点。
生产环境涉及模型调用时，先读[模型选择与推理等级](references/domains/model.md)：优先使用
`deepseek-v4.1-flash`，默认不传推理等级参数，并核对目标功能对应的模型通道；用户明确指定时遵循其选择。

先按任务类型选组，再打开 [domain index](references/index.md) 定位具体文件。

- **数据与文件**：Catalog、Connector、files、导入导出
- **SQL 与看板**：执行取数、工作簿、图表运行
- **Workflow**：创建运行、状态核验、失败恢复
- **知识库**：准备、问答引用、来源维护
- **智能体**：包构建、工具与文件交付、定时自动化
- **治理与运维**：IAM、成员、计算资源、数据分享、日志

菜单或命令存在不等于场景已覆盖；不确定时先说清缺口，再按用户授权决定是否做隔离探索。
复杂任务从[任务模板](references/recipes/use-task-blueprints.md)起计划，按[业务目标编排](references/contracts/task-composition.md)固定结果、引用和恢复点。

CLI 自带的命令 reference 是命令可用性的真源，通过已安装 CLI 离线读取：

```sh
"${MOI_DEV_CLI_BIN:-$HOME/.local/bin/moi-cli-dev}" skill read --path references/commands/DOMAIN.md
```

使用 `moi-cli schema DOMAIN COMMAND` 检查 typed JSON 输入，用 `--validate-file PATH` 做结构
校验。校验通过不代表资源存在、权限满足或业务输入有效。

## 文件与副作用

- 只上传用户选定的本地文件；文件路径不会自动成为上传授权。
- 不把整文件或 Base64 放进模型上下文，只读取必要的小预览。
- 文件上传、Catalog 挂载、Connector 导入、Knowledge source 和 Agent workspace file 是不同目标，必须先确认目标。
- CLI 超时、连接断开或返回未知状态时先查询原对象；不能因为没有收到结果就再次提交写操作。
- 创建后的响应解码失败也可能已经产生对象。先按本域正式发现入口找回并核实真实 ID；找不到就保持未知，不重复创建或把新对象当原结果。
- 不通过 raw HTTP、数据库、core-cli、复制凭证或切换身份绕过 Product API 和权限边界。

## 完成标准

面向用户的进度、验收记录和最终报告遵循[报告表达](references/contracts/reporting.md)：先说实际做成了什么、哪里没通过、接下来做什么；技术 ID 和命令放到证据附录。

完成必须以 CLI 返回、后续详情/结果查询、文件校验或目标资源查询为证据。提交成功、按钮
存在、列表出现或模型自述完成都不足以证明业务终态。

报告实际命令产生的对象、状态、ID、证据、未完成步骤和限制。异步任务在有限预算内仍
pending 时报告 pending，不伪装成成功。保留服务端 `code`、`reason`、`msg` 或 `message`，
不自行改写根因。

面向用户的日常交付不要求产出迭代报告；只有用户明确要求版本验收时，才按
[迭代报告规范](references/contracts/iteration-reporting.md)组织证据。
