# Recipe：记录和接续多步任务

适用：一个任务跨越多个对象、异步执行或多个对话，需要安全接续或回读结果。

## 开始前

在用户允许的私有目录记录环境、认证通道、workspace ID、目标、依赖和验收条件。每步发送前记录目标类型、既有资源 ID、输入摘要及原对象的查询方式。凭据和私密业务数据按[证据规则](../contracts/evidence.md)处理。

把 CLI 返回的实际对象 ID、execution ID、服务端状态和错误写回该步骤。确认过的上游输出才能作为下一步输入。Workflow 父 dispatch 与子 execution，SQL query 与 statement，Catalog file 与 Knowledge source 分别记录。

## 接续时

1. 先读取任务记录和原始安全回执。已核验步骤直接复用。
2. 已提交或响应未知时，先对原 request、作业或真实对象做详情查询。有原 execution 时沿它查状态和结果；无可靠对象关联时保留未知。
3. 已有结果但尚未验收时，只补对应的查询、下载或内容核对。
4. 明确失败时，按[失败恢复](../contracts/failure-recovery.md)和领域操作指南核对可恢复范围。新的写入应有明确目标和授权，并记录新旧执行的关联。
