# Model 领域

## 模型选择

先发现目标 workspace 可用的模型、模型类型和对应运行通道。LLM、embedding、解析或重排使用各自支持的配置。
优先使用用户明确指定且目标入口支持的模型；用户未指定时核对环境默认值和任务要求。推理等级以模型和调用入口的
正式 schema 为准。需要验证实际效果时用受控请求核对响应、终态及必要的产物。

## 发现与运行

只读发现：

```sh
moi-cli -o -no-interactive -workspace-id "$workspace_id" model list
moi-cli -o -no-interactive -workspace-id "$workspace_id" model list-workspace-llm-models
moi-cli -o -no-interactive -workspace-id "$workspace_id" model list-workspace-embedding-endpoints --backend-id "$backend_id"
```

`workspace-chat-completion` 和 embedding 调用是有额度、模型和输入副作用的运行请求；执行前
必须明确模型、服务 slot、输入和 workspace。后端/endpoint 创建、更新、状态切换属于配置
写入，不能用 probe 成功替代运行成功。

`runtime-gateway resolve-model` 和 `runtime-gateway invoke-model` 使用当前 Product 身份访问目标工作区。
通过全局工作区选项或命令的 `--workspace-id` 选定工作区，调用前用 `moi-cli schema` 核对请求 JSON。

## 模型类型筛选的证据边界

当前正式筛选参数是 `model list --query-param type=...`，不是 `model_type=...`；后者在本次
调用中被忽略并返回未筛选的 chat 列表。检查返回值的类型、范围和数量。不要把参数名猜成响应字段名。

## 采样、Seed 与开放 JSON 字段

先运行 `moi-cli schema model workspace-chat-completion`，把字段分成“typed 正式输入”和
`additionalProperties` 允许的开放输入。当前 typed schema 明确列出 `max_tokens`、`temperature`
和 `top_p`，没有列出 `seed`、`frequency_penalty`、`presence_penalty`。后三者被请求接受不等于
上游已经执行，不能用 HTTP 200 或回答生成成功证明参数生效。

采样参数验收要针对具体效果设计：Max Tokens 看终态和 token 数；Seed 看同一完整输入的多次
完整输出；频率惩罚不能仅凭回答是否命中某个标记推断概率分布。模型有随机性时，记录实际
输入、模型、服务 slot 和完整输出，不把单次文本差异写成稳定结论。
