# service

适用于 Windows 和 Linux 的轻量级服务运行时库。

[English](README.md)

## 用法

### 轻量入口

```go
if err := service.StartService("myapp", "My application service", run); err != nil {
    log.Fatal(err)
}
```

### 完整配置

```go
if err := service.StartServiceWithOptions(&service.Options{
    Name:        "myapp",
    Description: "My application service",
    Args:        []string{"--config", "/etc/myapp.yaml"},
    StopTimeout: 15 * time.Second,
    Linux: &service.LinuxOptions{
        User:  "myapp",
        Group: "myapp",
        After: []string{"network-online.target"},
    },
    Windows: &service.WindowsOptions{
        Dependencies: []string{"Tcpip"},
    },
    Run: run,
}); err != nil {
    log.Fatal(err)
}
```

## 命令

| 命令 | Linux | Windows |
|------|-------|---------|
| 无参数 | 直接运行业务逻辑 | 直接运行业务逻辑 |
| `install` | 写入 systemd unit 并 enable | 注册到 SCM |
| `uninstall` | 删除 systemd unit | 从 SCM 移除 |
| `start` / `stop` | `systemctl start/stop` | SCM 控制 |
| `restart` / `status` | `systemctl restart/status` | — |
| `help` / `?` | 打印用法 | 打印用法 |

安装需要 root 权限（Linux）或管理员权限（Windows）。

## API

```go
func StartService(name, desc string, run func(context.Context)) error
func StartServiceWithOptions(opt *Options) error
```

### Options（通用字段）

| 字段 | 默认值 | 说明 |
|------|--------|------|
| `Name` | — | 服务名（必填） |
| `Description` | `"<Name> service"` | 服务描述 |
| `DisplayName` | 同 `Description` | 服务管理器显示名称 |
| `Executable` | 当前可执行文件 | 注册到服务管理器的路径 |
| `WorkDir` | 可执行文件目录 | 启动时工作目录 |
| `Args` | — | 额外命令行参数 |
| `Env` | — | 额外环境变量（`KEY=value`） |
| `StartType` | 自动启动 | `StartTypeDefault`、`StartManual`、`StartAutomatic`、`StartDelayedAutomatic` |
| `StopTimeout` | `30s` | 停止后等待 `Run` 退出的最长时间 |
| `Run` | — | 业务逻辑；应监听 `ctx.Done()` |

### LinuxOptions

| 字段 | 默认值 | 说明 |
|------|--------|------|
| `UnitPath` | `/etc/systemd/system/<Name>.service` | unit 文件路径 |
| `After` | `network.target` | systemd `After=` |
| `Wants` / `Requires` | — | systemd 依赖 |
| `User` / `Group` | — | 运行用户/组 |
| `Restart` | `always` | 重启策略 |
| `RestartSec` | `5s` | 重启间隔 |
| `Type` | `simple` | systemd 服务类型 |
| `EnableOnInstall` | `true` | 安装后执行 `systemctl enable` |
| `ExtraLines` | — | 追加到 `[Service]` 段的行 |

### WindowsOptions

| 字段 | 默认值 | 说明 |
|------|--------|------|
| `Dependencies` | — | 必须先启动的依赖服务 |
| `ServiceAccount` | LocalSystem | 服务运行账户 |
| `Password` | — | 账户密码 |
| `DelayedAutoStart` | `true` | SCM 延迟自动启动 |
| `InstallEventLog` | `true` | 安装时注册事件日志源 |

## 平台说明

- **Linux：** 安装 systemd unit，工作目录默认可执行文件所在目录。
- **Windows：** 使用服务控制管理器（SCM），支持 `pause` / `continue`，`Run` 退出后（或超过 `StopTimeout`）报告 `Stopped`。
