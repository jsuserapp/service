# service

适用于 Windows 和 Linux 的轻量级服务运行时库。

[English](README.md)

## 用法

```go
package main

import (
    "context"
    "log"

    "github.com/jsuserapp/service"
)

func main() {
    if err := service.StartService("myapp", "My application service", run); err != nil {
        log.Fatal(err)
    }
}

func run(ctx context.Context) {
    // 监听 ctx.Done() 实现优雅退出（Linux 为 SIGTERM，Windows 为 SCM 停止信号）。
    <-ctx.Done()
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
```

- `name` 不能为空。
- `desc` 为空时默认为 `"<name> service"`。
- 无参数启动或作为系统服务运行时，会调用 `run`。收到停止/关闭信号时会 cancel `ctx`；请在 `run` 返回前完成清理工作。
- 输入无效或 CLI 操作失败时返回 error。

## 平台说明

- **Linux：** 在 `/etc/systemd/system/<name>.service` 安装 systemd unit。工作目录设置为可执行文件所在目录。
- **Windows：** 使用服务控制管理器（SCM）。除 start/stop 外还支持 `pause` / `continue`。收到停止请求后，等待 `run` 退出并向 SCM 报告 `Stopped` 状态。
