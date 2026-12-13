# MOI CLI Skill 5.4.0 使用指南（WorkBuddy / macOS）

本 Skill 以当前验证充分的 `moi-cli-dev` 为内容基线，安装名为 `moi-cli`，版本为 `5.4.0`。稳定旧版不再作为内容来源。

## 来源与安装

- 源仓库：`matrixorigin/matrixflow`
- 固定提交：`fd6fa6f3b7f83bc556db791d5e9bf151673b8150`
- 源目录：`sdk/cli/skill/codex/moi-cli/`
- 本机安装目录：`~/.workbuddy/skills/moi-cli`（目录名与入口 `name` 一致）

从 Matrixflow 仓库取得 `sdk/cli/skill/workbuddy/moi-cli/` 整个目录，复制到上述 WorkBuddy 用户级技能目录。保留 `references/`、`scripts/` 和 `assets/`，预检查和任务模板会读取这些资源。上面的提交是移植来源，安装使用 WorkBuddy 适配后的目录。

GitHub 只提供 Skill，不提供 CLI、Astra、登录态、PAT 或 workspace。本 Skill 不复制凭证，不改 MOI 配置。

## 当前执行程序

本版沿用最新 dev CLI 的执行方式：`MOI_DEV_CLI_BIN` 指向已确认的二进制，未设置时使用 `$HOME/.local/bin/moi-cli-dev`；Astra 使用 `MOI_ASTRA_BINARY`，未设置时使用 PATH 中的 `astra`。不要回退到旧稳定 CLI 冒充本版能力。

0.4.12 内容基线的已验证 CLI 识别串是 `moi-cli version 0.1.0-dev.d5c5c3a`。

## 在 WorkBuddy 中调用

安装后新开 WorkBuddy 对话，让客户端重新扫描技能目录。调用 `moi-cli` 检查安装：

```text
用 moi-cli 先检查 Skill 是否为 5.4.0，验证三套任务模板和 CLI 合同，并做本机预检查。只做只读检查，不要登录或执行线上写入。
```

需要联网时，再明确 QA 或生产的 endpoint、workspace 和认证通道。不要仅凭浏览器登录状态判断环境。

## 更新

从旧版升级时，先安装到 `~/.workbuddy/skills/moi-cli`，再在新对话中确认调用名为 `moi-cli`、版本为 `5.4.0`。如果 WorkBuddy 仍显示旧调用名 `moi-cli-matrixflow`，在客户端停用旧条目。更新已有安装前，核对 `metadata.skill-version` 并备份旧包到技能扫描目录之外。

## 内容与边界

`assets/task-blueprints/` 保存三套复杂任务模板，`scripts/` 保存预检查、合同与恢复工具，`references/` 保存领域文档、端到端 Recipe、执行契约、命令参考与能力 ID 清单 `capability-ids.json`。

不上传或复制登录文件、PAT、Cookie、固定工作区、本机私有路径和原始测试证据目录。超出正式 CLI 合同时明确说明缺口，不使用 raw HTTP、core-cli 或数据库直连绕过。
