# Recipe：构建、加载并使用 Agent 包

适用于把本地 Agent 指令和包内自定义技能加载到已确认的 MOI workspace，并验证技能确实能用。
需要确认包结构时先参照 `agent-package` Skill。endpoint、workspace 和凭据通过加载命令传入。

## 本地包

以下命令在用户选定的工作目录执行；路径变量需事先设为本次隔离文件。`init` 和 `unpack`
的输出目录不能已存在，构建不擅自覆盖已有包。包 ID 与语义版本使用本次唯一值。

```sh
moi-cli agent init --output "$source_dir" --agent-id "$package_agent_id" --name "$agent_name" --version "$package_version" --model "$model" --instruction "$agent_instruction"
moi-cli agent verify --source "$source_dir"
moi-cli agent build --source "$source_dir" --output "$package_file"
moi-cli agent verify --file "$package_file"
```

`init` 的默认模型不一定是本次希望使用的模型，按模型领域规则显式选择 DeepSeek，默认不传
effort。需要包内技能时，在 verify/build 前加入 `custom/skills/<name>/skill.yaml`，按包格式
owner 的当前示例填写 instruction、routingSummary 和 requirements。技能正文必须去掉首尾
空白；YAML 多行正文可用 `body: |-`，避免 `body: |` 保留末尾换行导致校验失败。

技能可用一个可独立核对的合成规则，例如转换短码并输出只存在于技能正文中的固定标记。
Agent 指令只要求遵循绑定技能，不应同时复制该规则。这里不要求业务数据、外部连接或付费资源。

## 加载并确认绑定

加载会在目标 workspace 创建或更新包对应 Agent，并材料化包内资源，属于受控写入；只对
已授权 workspace 和隔离包操作。线上命令显式使用本次 endpoint、认证方式和 workspace。

```sh
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent load-agent-package --file-path "$package_file"
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent resource-get --resource agents --tail-path "/$agent_id"
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent resource-get --resource skills --tail-path "/$skill_id"
```

从加载结果保存真实 `plan.agent_id`、版本、source_digest 和 version.status；从该 Agent 的
`binding.skill_refs` 保存真实材料化技能 ID、owner workspace 和 binding_source，不能按名称
推测生成 ID。应确认 Agent 可运行、技能 active、正文与本次包一致。产品可能继承 MOMO 基础能力，
这不表示本次修改了系统 Agent，也不证明继承工具已通过验收。

加载超时或 runtime registration 失败时先查原 ID、版本和绑定，不换 ID/版本重复建资源。

## 真实使用与结果

按 `schema agent a2a` 和当前领域合同构造 `message/send` 请求，指向该 Agent 的真实 ID 和
owner workspace，使用 DeepSeek、不传 effort。提示只给合成输入和“使用绑定技能”的要求；
不要给技能内部规则、专用标记或预期答案。

```sh
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent a2a --json-file "$request_file"
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent get-task --agent-id "$agent_id" --task-id "$task_id"
```

保存原 task/context ID，回读同一任务到终态。成功至少同时满足：实际 `moi.tool.call` 指向
本次技能、`moi.tool.result` 返回正确技能正文、最终回答符合正文规则。包加载、列表出现、
模型声称“已使用”和 completed 状态各自都不充分。系统 Agent 的 task 查询用其正式
`--agent-code` 合同；不要把系统 owner 自动替换为当前 workspace。

## 导出与保留状态

```sh
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent export-agent-package --agent-id "$agent_id" --version "$package_version" --output "$exported_file"
moi-cli agent verify --file "$exported_file"
moi-cli agent unpack --file "$exported_file" --output "$unpacked_dir"
```

核对导出包的 Agent ID、版本和 digest，比较源指令、技能正文等可编辑文件；本次可重复合成包
已验证原包和导出包字节一致。一般任务仍需按实际包核对，不把该结果推断为任意包都可无损往返。
报告Agent/技能最终状态、是否保留供复验，以及本次确实调用过的工具范围。指令技能、可执行工具、
托管文件技能附件、知识库绑定或外部连接分别验收。

## 同一 Agent 多版本、默认切换与回滚

仅对指定目标和获准版本操作；验收用全新Agent ID，保留原包和每轮真实任务证据。
同 ID 加载新版本会立即发布，并将新版设为默认。核对版本、`lineage.default_version` 和绑定，再运行
新一轮对话，确认使用了新版。发布期间若默认版本或配置被其他操作更新，请重新读取当前配置并核对提交内容。

```sh
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent resource-get --resource agents --tail-path "/$agent_id/versions"
```

已启动的任务继续使用启动时选定的版本。同一会话内后续发起的新任务使用届时的默认版本。
需要回滚时，将仍可运行的旧版设为默认。

```sh
moi-cli -o -no-interactive -workspace-id "$workspace_id" agent resource-post --resource agents --tail-path "/$agent_id/versions/$previous_version/default" --json '{}'
```

回滚是把default指向仍runnable的旧版并读回，不是重复load同一已runnable版本。
先核对默认已离开目标版本，再按正式 `.../versions/{version}/disable` 禁用非默认版，
已disabled且非默认的版本才可删除。默认版的禁用/删除约束要保留，不能为清理绕开。根Agent删除不等于包版本级联删除：
本次根对象读取404后，versions仍保留默认v1及lineage元数据；正式owner禁止删除默认版本，
未发现清空lineage入口。回读并如实登记元数据残留，不把它说成活跃任务，也不伪称零残留。
此前验证顺序升级、默认切换及回滚；不同新版本和同版本相同包双请求的限定补验见下文，同版本不同内容双请求首发补验见下文；并发默认切换仍未验。
服务内部的expectedCurrent/CAS不等于CLI请求已支持显式预期版本参数，不编造CAS flag。
