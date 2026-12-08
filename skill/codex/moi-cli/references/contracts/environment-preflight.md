# 连接检查 / Connection checks

## 本机 / Local

从 Codex 使用的终端运行。若 CLI 或 Astra 位于自定义位置，通过环境变量指定绝对路径。

```sh
"${MOI_DEV_CLI_BIN:-$HOME/.local/bin/moi-cli-dev}" --version
"${MOI_ASTRA_BINARY:-astra}" auth status
```

CLI 版本检查只确认本机程序可用。普通任务默认使用 Astra 已建立的登录态。若状态明确提示需要登录，由用户在本机运行 `"${MOI_ASTRA_BINARY:-astra}" login`。使用已配置 PAT 的任务可跳过 Astra 状态检查。浏览器登录和 CLI 登录分别核对。

## 只读联网 / Read-only connection test

使用明确的 MOI Product API 地址，包含部署要求的路径前缀。设定 `endpoint` 后，用 `workspace list` 获得可见工作区。由用户选择或复用对话已明确的工作区，再将真实 ID 设为 `workspace_id`。以下示例使用 Astra 通道，已配置 PAT 的任务使用 `-auth pat`。

```sh
"${MOI_DEV_CLI_BIN:-$HOME/.local/bin/moi-cli-dev}" -endpoint "$endpoint" -auth moi -o -no-interactive workspace list
"${MOI_DEV_CLI_BIN:-$HOME/.local/bin/moi-cli-dev}" -endpoint "$endpoint" -auth moi -workspace-id "$workspace_id" -o -no-interactive catalog list
```

向用户说明实际使用的 endpoint、认证通道和值得关注的失败步骤，凭据保留在本机。分别记录本机程序检查、工作区发现、Catalog 读取的结果。若任务需要核对权限，使用 `iam current-principal-capabilities`，再按目标资源验证实际操作。

| 现象 | 处理 |
| --- | --- |
| CLI 或 Astra 找不到 | 检查 Codex 终端的可执行路径和权限。 |
| native 凭据不可用 | 核对 Astra 路径、登录状态和目标环境。 |
| PAT 缺失或被拒 | 核对本机 PAT 配置和目标环境，具体条件见[自动化认证](../domains/agent-automation.md#自动化-api-的认证边界)。 |
| 工作区不可见或操作被拒 | 核对账号、工作区成员资格和当前角色。 |
| 网络超时或响应解码失败 | 保留服务端错误，分别核对连通性和 CLI 兼容性。 |
