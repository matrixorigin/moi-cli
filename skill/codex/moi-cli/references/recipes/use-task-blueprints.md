# Recipe：跨领域任务计划

按[业务目标编排](../contracts/task-composition.md)写下目标、workspace、每步输入、输出 ID、完成条件和如何接续。依赖验证完成后，再用真实结果运行下一步。

| 目标 | 顺序和验收点 |
| --- | --- |
| Catalog → Workflow → Knowledge | 按 [跨域血缘](catalog-workflow-knowledge-pipeline.md) 核对原文件和 Volume，运行 Workflow 并回读对应文件产物，准备知识来源后以问答和正式引用验证。 |
| 修改已有 Workflow | 按 [创建与运行](create-and-run-workflow.md) 记录当前 App 和版本，检查候选和改动，只在明确目标 App 上部署，受控运行并核对新 execution 绑定的版本和输出。 |
| Agent 版本与产物 | 按 [包管理](build-load-and-use-agent-package.md) 确认对象和现有版本，冻结待发布包，加载并回读 runnable 版本，再通过任务核验实际工具和产物。 |

每次继续前按[任务接续](record-and-resume-task.md)分辨已核验、待核验、未知提交和明确失败。先查询原调用，避免超时后再提交同一次写入。
