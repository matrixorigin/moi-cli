# Recipe：在本地筛选 CLI 结果

优先使用命令正式支持的服务端筛选。需要本地整理时，读取已取回的 JSON，核对实际列表字段及分页范围，然后按目标字段筛选、排序和投影。原列表的可见范围、取回条数和本地匹配条数分别记录。

例如，在已确认 JSON 含 `items` 数组后，使用本机已安装的 `jq` 筛选知识库名称：

```sh
jq --arg term "$search_term" '[.items[] | select((.name // "" | ascii_downcase) | contains($term | ascii_downcase)) | {id, name}] | sort_by(.name)' response.json
```

若使用 Python 或其他本地 JSON 工具，遵循相同条件。字段名以实际响应为准；列表缺失时先检查输出合同。只输出需要的列，避免复制配置正文、凭据或业务秘密。对未知的通用查询参数，使用返回内容和数量验证支持情况。
