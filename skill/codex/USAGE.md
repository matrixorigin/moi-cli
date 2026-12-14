# 在 Codex 中使用 MOI CLI

[English usage guide](USAGE.en.md)

在 Codex 中调用 `$moi-cli`，可通过本机 CLI 查询 MOI 数据、查看工作流结果、管理知识库或运行智能体。可执行的操作取决于目标环境和你在工作区中的权限。

## 1. 准备本机环境

- 安装 Codex 和 Git。Git 需要能读取 Matrixflow 仓库。
- 从 MOI 环境管理员处获取兼容的 MOI CLI。默认路径为 `$HOME/.local/bin/moi-cli-dev`。若程序装在其他位置，为 Codex 的终端进程设置 `MOI_DEV_CLI_BIN`，或在请求中提供实际绝对路径。用下面的命令查看版本，适用版本见[兼容说明](moi-cli/references/contracts/dev-compatibility.md)。
- 准备目标环境的 MOI Product API 地址，以及能访问目标工作区的 MOI 账号。使用 Astra 登录时，`astra` 应在 Codex 终端的 `PATH` 中，也可以用 `MOI_ASTRA_BINARY` 指定绝对路径。

```bash
"${MOI_DEV_CLI_BIN:-$HOME/.local/bin/moi-cli-dev}" --version
```

## 2. 安装 Skill

把下面这段发给 Codex。

```text
请用 $skill-installer，以 Git 方式（--method git）安装这个 Skill：
https://github.com/matrixorigin/matrixflow/tree/5.4.0-dev/sdk/cli/skill/codex/moi-cli
```

默认安装目录为 `~/.codex/skills/moi-cli`。安装后打开一个新的 Codex 对话，使用 `$moi-cli` 调用。若同名目录已存在，先核对已装版本，更新时备份旧目录后再安装。

## 3. 登录并验证连接

先在 Codex 中确认本机工具可用。

```text
$moi-cli 请检查本机 CLI 的路径、版本和 Astra 登录状态。
```

如果 Astra 提示首次登录或登录已失效，在本机终端运行以下命令，登录要连接的 MOI 环境。

```bash
"${MOI_ASTRA_BINARY:-astra}" login
```

将下列占位符换成实际的 **MOI Product API 地址**，包括部署要求的路径前缀，然后发给 Codex。先看返回的工作区列表，再选择后续要使用的工作区。

```text
$moi-cli 请使用 Astra 登录访问 <MOI Product API 地址>，列出我可见的工作区和 ID，等我选择。选定后，请做只读连接检查并列出该工作区的 Catalog。
```

能读取目标工作区的 Catalog，即可开始使用相同连接做只读查询。如任务需要 PAT，请在本机通过正式方式配置，并在请求中明确使用 PAT 通道。登录信息和 PAT 保留在本机。详见[环境预检查](moi-cli/references/contracts/environment-preflight.md)和[自动化认证](moi-cli/references/domains/agent-automation.md)。

## 4. 使用示例

在已确认环境和工作区的同一对话中，可复制以下任一条，并替换占位符。

```text
$moi-cli 在已选工作区列出 Catalog 中的数据库，查看 <数据库> 下的表，并汇总表名。
```

```text
$moi-cli 在已选工作区查询 <数据库>.<表> 的前 10 行。只执行 SELECT，并返回列名和结果。
```

```text
$moi-cli 查看 <工作流名称或 ID> 最近一次已有运行的状态，汇总节点结果，列出可下载的产物。
```

文件导入、知识库问答、智能体文件交付等更多操作，见[领域和操作指南](moi-cli/references/domains/index.md)。

## 常见问题

| 现象 | 处理方式 |
| --- | --- |
| Codex 找不到 `$moi-cli` | 核对安装目录中有 `SKILL.md`，再打开新的 Codex 对话。 |
| 找不到 CLI 或 Astra | 在 Codex 的终端环境中核对 `MOI_DEV_CLI_BIN`、`MOI_ASTRA_BINARY` 和相应程序的执行权限。 |
| 工作区未出现在列表中 | 核对 Product API 地址、登录账号和工作区成员资格。 |
| 能进入工作区，但操作被拒绝 | 核对当前角色对目标资源和操作的权限。 |
