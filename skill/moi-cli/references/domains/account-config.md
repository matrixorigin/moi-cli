# Account / Config 领域

本地配置检查：

```text
moi-cli -o -no-interactive config show
moi-cli -o -no-interactive account browser-session
moi-cli -o -no-interactive account preferences
```

`config show` 显示 Astra 登录（默认 `-auth auto`）实际使用的 endpoint 和默认工作区，以及已保存设置（endpoint、api_key、
workspace_id 只在 `-auth pat` 下生效，workspace Role 映射对所有认证方式生效）；token 和 PAT 不会输出。省略 `--workspace-id` 的命令使用这里的默认工作区。不要把 PAT 等凭证复制进对话。`config set-*`、
account preferences 更新、浏览器登录/登出和 API key 变更属于身份或持久配置操作，除非用户
明确要求，不自动执行。认证缺失时让用户在本机运行 `astra login`，不读取凭证文件。
