# 工作区文件

`file` 使用当前 Product 身份和目标工作区的 IAM 权限。本地 CLI 使用登录态，智能体沙箱使用发起用户的 UC runtime PAT。

```text
moi-cli -o file list --name report --extensions pdf,csv --page-size 100
moi-cli -o file upload --file ./report.pdf
moi-cli file download --file-id "$file_id" --output ./downloaded.pdf
moi-cli file analyze-image --file ./prepared.jpg --question "What is shown?"
```

`file upload` 和 `catalog upload-runtime-artifact` 都上传到调用者的私有 Catalog Volume，返回 `file_id`。
智能体用内置的 `attach_catalog_file` 工具把这个 ID 挂到当前回答。发布验收时，核对成果记录的
`artifact_id`、`file_id` 和 `task_id`，并下载核对文件。

下载前从 `file list` 或上传回执取得真实 file ID。下载后检查本地文件、类型和大小。
`analyze-image` 分析准备好的 JPEG 和用户问题。

当前 `references/commands/file.md` 只生成了 `list`，其它命令需先运行 `file COMMAND --help`。
因此自动化覆盖等级为 `partial`。
