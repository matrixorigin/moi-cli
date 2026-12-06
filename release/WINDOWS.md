# Astra 原生 Windows 安装与更新

## 环境要求

- Windows 10/11 x64。
- Windows PowerShell 5.1 或 PowerShell 7。
- 使用系统自带的 `tar.exe`，不需要安装 WSL、Rust、Git、Visual Studio、Perl、NASM 或 Docker。
- 发布二进制静态链接 CRT，不需要另装 Visual C++ Redistributable。
- 默认安装到当前用户目录，不需要管理员权限。

## 一键安装

下载发布方提供的 `install.ps1`，在该文件所在目录打开 PowerShell，执行：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\install.ps1
```

默认位置：

- 程序：`%LOCALAPPDATA%\moi\client`
- Skill：`%USERPROFILE%\.astra\skills`
- 安装器将 `%LOCALAPPDATA%\moi\client\current` 加入当前用户的 PATH。

安装完成后打开一个新的 PowerShell 窗口：

```powershell
astra --version
astra login
astra
```

`astra.exe`、`astra-edge.exe` 和 `moi-cli.exe` 位于同一受管版本目录。不要在不同目录混用这三个组件。

## 更新与回滚

```powershell
astra update check       # 检查新版本
astra update             # 更新到渠道中的新版本
astra update --rollback  # 回滚到本机保留的上一版本
```

更新和回滚由配套 `moi-cli` 执行：校验清单、下载大小和 SHA256，保留不可变旧版本，并通过事务记录切换。更新前请退出正在运行的 Astra 和配套 CLI 进程；工具不会强制结束它们。正常更新不会删除登录信息、会话或自定义 Skill。

## 自定义安装

```powershell
.\install.ps1 -Dir "$env:LOCALAPPDATA\custom-astra" -SkillDir "$env:USERPROFILE\.astra\skills"
```

不修改用户 PATH：

```powershell
.\install.ps1 -NoModifyPath
```

此时可直接运行：

```powershell
& "$env:LOCALAPPDATA\moi\client\current\astra.exe" --version
```

## 安全与限制

- 正式安装脚本默认只接受固定 HTTPS 渠道及同源组件地址，不跟随重定向，并校验大小与 SHA256。
- 当前预览二进制未做 Authenticode 签名，Windows 可能显示 SmartScreen 提示。
- `AllowLoopbackHttp` 仅用于本机自动化验收，不是正常安装参数。
- 独立 QA snapshot 与正式受管渠道是不同安装方式；本说明只适用于会调用 `moi-cli update install` 的正式 `install.ps1`。
