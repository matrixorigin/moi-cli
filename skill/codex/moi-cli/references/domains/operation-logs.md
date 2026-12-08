# 操作日志领域

产品操作日志页面展示请求方法、状态码、请求/响应详情。当前 CLI 可用的相关入口分散在
`workspace-member audit-logs`、`audit-log-overview`、Account/Agent 任务详情和各领域的
get/detail 命令中，没有一个通用 CLI 操作日志查询模型。

```sh
moi-cli -o -no-interactive -workspace-id "$workspace_id" workspace-member audit-log-overview
moi-cli -o -no-interactive -workspace-id "$workspace_id" workspace-member audit-logs
```

这些命令只能证明返回的审计记录可见，不能保证覆盖 UI 上所有服务请求字段。需要核对某次
操作时优先使用该操作返回的 request/task/execution ID，再到对应 domain 查询；不要从同名
日志猜测关联关系。当前覆盖等级为 `read_only/partial`。

## 关联请求和分页

优先用回执中的 request/task/execution ID、时间窗口和领域详情关联。先看
`audit-logs --help`，有正式的 method、status-code、result、时间范围或分页参数时使用对应入口。
结果枚举以实际返回为准。首屏未找到记录只说明该返回窗口未匹配。

投影方法、路由、状态、时间和 request ID 等必要字段。报告避免展开请求或响应正文，以及操作者、IP、
User-Agent 和 headers。业务结果以对应领域的原对象为准，筛选器的能力按当前 CLI 逐项核对。
