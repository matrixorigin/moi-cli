# 证据记录合同

多步任务使用[本地记录器与任务断点](../recipes/record-and-resume-task.md)保存证据；对话只保留摘要：

```yaml
workspace_id: ""
target:
  type: ""
  id: ""
operations:
  - command: ""
    purpose: ""
    returned_ids: {}
    status: ""
verification:
  command: ""
  result: ""
  evidence: ""
remaining: ""
```

证据至少包含 workspace、目标对象、实际命令的作用、返回 ID、最终状态和核验命令。必要时
记录 query/statement、workflow/execution、task/job、model/source/file 等关联 ID。

凭证（密码、token、Cookie、连接串、PAT、API key）不得写入证据或展示。原始私密业务内容
不得进入聊天、公开报告或共享仓库；本地输入副本仅在明确授权的私有目录按 Recipe 留存。
报告本地文件时只引用安全路径和必要的名称/大小/哈希。

变更请求发送前保存独立正文文件及摘要，后续问答、重放、配置不能复用覆盖该文件。回执中只有`--json-file`路径不等于保留了当时请求正文；发现快照丢失时如实登记，不能将后写文件或从响应重建的内容冒充原请求。表配置、绑定和规则变更均适用。

把实际发送的请求副本保存在经授权的私有目录，并记录本次调用的摘要。在恢复时确认副本和摘要对应原请求。
只留存必要且脱敏的响应字段，按任务要求核对下载产物。摘要用于关联实际文件，授权和业务完成以各自的核验为准。
