# service

A lightweight runtime library for Windows and Linux services.

[中文](README.zh-CN.md)

## Usage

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
    // Listen on ctx.Done() for graceful shutdown (SIGTERM on Linux, SCM stop on Windows).
    <-ctx.Done()
}
```

## Commands

| Command | Linux | Windows |
|---------|-------|---------|
| (no args) | Run business logic directly | Run business logic directly |
| `install` | Write systemd unit, enable | Register with SCM |
| `uninstall` | Remove systemd unit | Remove from SCM |
| `start` / `stop` | `systemctl start/stop` | SCM control |
| `restart` / `status` | `systemctl restart/status` | — |
| `help` / `?` | Print usage | Print usage |

Install requires root (Linux) or administrator (Windows).

## API

```go
func StartService(name, desc string, run func(context.Context)) error
```

- `name` must not be empty.
- `desc` defaults to `"<name> service"` when empty.
- `run` is invoked when started with no arguments or as a managed service. Cancel `ctx` triggers on stop/shutdown; wait for cleanup before returning from `run`.
- Returns an error on invalid input or failed CLI operations.

## Platform notes

- **Linux:** Installs a systemd unit at `/etc/systemd/system/<name>.service`. Working directory is set to the executable directory.
- **Windows:** Uses Service Control Manager. Supports `pause` / `continue` in addition to start/stop. Reports `Stopped` to SCM after `run` exits following a stop request.
