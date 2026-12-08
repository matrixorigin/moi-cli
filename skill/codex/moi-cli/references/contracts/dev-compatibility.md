# CLI 兼容性

Codex 从 `MOI_DEV_CLI_BIN` 或 `$HOME/.local/bin/moi-cli-dev` 启动本机 CLI。运行 `--version` 查看版本，并使用同一个可执行文件核对目标命令的 `--help`、`schema` 和部署兼容性。

使用 Workflow 动态服务命令时，按该二进制的 typed schema 构造请求。支持小写字段的版本使用：

```json
{"service_name":"service-name","payload":{}}
```

请求文件应与当前命令合同匹配。遇到缺少的 flag、类型差异或服务端解码错误，核对本机二进制和 endpoint，保留原调用状态并按[失败恢复](failure-recovery.md)处理。
