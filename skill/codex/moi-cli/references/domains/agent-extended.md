# Agent Team / Ingress 扩展

MOI内插件的发现、正式引用、安装前置和实际工具结果按[插件Recipe](../recipes/manage-plugin-capabilities.md)执行。
插件MCP调用与OAuth、渠道事件分别验收，不整组判通或判不通。

先用 `moi-cli agent --help` 发现 Team 和 Ingress 命令，再用
`moi-cli agent COMMAND --help` 核对各命令的参数。Team 的业务 JSON 和终态见
[Team Recipe](../recipes/configure-agent-team-ingress.md)。

## Team

命令分为：

- `create-team`、`list-teams`、`get-team`、`update-team`、`delete-team`
- `list-team-members`、`add-team-member`、`remove-team-member`
- `list-team-sessions`、`create-team-session`、`rename-team-session`
- `submit-team-message`、`list-team-messages`

Team、成员、会话和消息ID逐步从返回结果取得。创建、更新、删除、成员变更和消息提交
都是写入或外部副作用，按已授权目标与Recipe推进并保留原始返回。单轮、消息防重和显式前文续轮已有实测，
自动历史接续失败另记，不能承诺自动记忆；多步执行也不能扩大到未获授权的成员或外部渠道变更。

## Ingress

命令分为：

- `list-ingress-capabilities`
- `list-ingress-connections`、`create-ingress-connection`、`get-ingress-connection`
- `update-ingress-connection`、`delete-ingress-connection`、`verify-ingress-connection`
- `resolve-we-com-qr-binding`

连接配置可能包含凭证、OAuth 或外部渠道信息，不把 JSON、token、连接地址或二维码绑定数据
写入日志和报告。`verify` 只证明连接检查结果，不等于渠道事件已经到达 Agent。

## 分别判断支持范围

- Team 的已核实命令按 Recipe 执行。自动历史接续和 Ingress 真实事件分别验收。
- 不把 UI 的团队/自动化控件直接当成 CLI 成功。
- Ingress 的字段以实际命令帮助和可用 schema 为准。
