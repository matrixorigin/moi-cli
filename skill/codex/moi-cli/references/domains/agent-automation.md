# Agent 自动化领域

自动化菜单包含定时/API任务、运行记录、callback规则和channel实例。定时/API任务通过正式通用
资源 `agent-automation-tasks`、`agent-automation-runs` 管理，完整流程见[任务 Recipe](../recipes/configure-agent-automation.md)。
不能因 CLI 没有同名独立子命令就认定功能不存在。

Callback 和 channel 另用：

```sh
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent list-callback-rules
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent get-callback-rule --rule-id "$rule_id"
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent list-channel-instances --provider "$provider"
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent get-channel-instance --provider "$provider" --instance-id "$instance_id"
```

创建/更新/删除规则和渠道实例，以及测试、启用、停用和 OAuth 都是外部副作用或权限敏感
操作。typed JSON 先用 `schema` 和 `--validate-file`；连接凭证只放入用户本机安全输入，
不进入日志和报告。定时/API配置、实际触发、执行结果和外部事件分别验收；不要从一种成功外推另一种。

## 自动化 API 的认证边界

先分清 native 登录与 UC PAT。当前 native moi-cli 通过 Astra 登录发送 Bearer；自动化 API
策略虽名为 `workspace_api_key`，实际接收的是同一UC用户的有效PAT，经UC校验身份、
`aistudio-api` audience、`aistudio:user` scope，再校验工作区权限和目标 `agent.use`。
不能据策略名承诺这是仅限某个workspace/service的key。

调用返回 401 时先确认实际认证通道和该服务要求。能通过 Astra 读取工作区仍需独立核对触发 API 的 PAT。

已有正式配置的PAT时，先由其正式安全配置owner确认凭据来自预期的同一账号；
以下只读命令仅验证PAT在目标工作区可用及返回的角色/能力，不返回可比较的UC主体ID，
不能据能力相同声称已经证明同一用户。归属无法确认时不继续写入。随后按Recipe启用并单次触发隔离任务：

```sh
moi-cli -auth pat -endpoint "$endpoint" -o -no-interactive -workspace-id "$workspace_id" iam current-principal-capabilities
moi-cli -auth pat -endpoint "$endpoint" -o -no-interactive -workspace-id "$workspace_id" workflow invoke-dynamic-service --json-file "$invoke_file"
```

dev 的 invoke JSON 使用实际返回的 `service_name` 及所需 `payload`（小写字段）；不能按任务名称猜服务名。
稳定版 0.1.8 使用 `ServiceName` / `Payload`，两版字段不能混用。两条
`invoke-dynamic-service` / `invoke-workflow-dynamic-service` 路径不同，但归同一handler和认证边界，
换命令名不能解决此401。成功仍须回读run/result，核对trigger_type=api和业务输出。

持久配置字段为 `api_key`，没有 `auth` 字段；`-auth pat` 是每次调用的全局参数。
配置PAT后auto/moi仍使用Astra native登录，不会自动切PAT；需要PAT的入口显式指定-auth pat。
CLI只消费PAT，不提供创建/轮换命令。正式 `config set-api-key` 只有位置参数，无隐藏输入、
stdin/fd入口；不要让用户把key贴进聊天、截图、命令历史或验收日志，也不读取已有凭证文件。
缺PAT时说明需通过账号凭据管理owner及本机安全配置流程提供，不要求重新Astra登录。

MOI 沙箱里的 CLI 使用发起用户的 UC runtime PAT调用动态服务。服务在目标工作区检查当前用户对
该动态服务的执行权限。

## 带参数 API 的当前失败边界

`trigger.input_schema` 和 `output_contract` 分别约束输入和输出。固定指令的成功不能代表
动态参数已经传入执行器。核对原运行的输入、`structured_output`、字段值和最终结果。

如果合法输入仍报 `WORKFLOW_SUBMIT_FAILED` 或 `INPUT_VALIDATION_FAILED`，查看该任务的原运行，
不要通过放宽 schema 或重复触发规避。输出为空且要求结构化结果时，保留失败或待核验状态。

发现渠道时先读 `list-connector-catalog` 和 `list-channel-instances --help`，再按实际
provider 筛选。空列表只适用于该 provider 和请求范围；OAuth、连接验证和事件投递分别核验。
