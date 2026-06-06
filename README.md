# service

A lightweight runtime library for Windows and Linux services.

[中文](README.zh-CN.md)

## Usage

### Lightweight entry

```go
if err := service.StartService("myapp", "My application service", run); err != nil {
    log.Fatal(err)
}
```

### Full options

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
func StartServiceWithOptions(opt *Options) error
```

### Options (common)

| Field | Default | Description |
|-------|---------|-------------|
| `Name` | — | Service name (required) |
| `Description` | `"<Name> service"` | Service description |
| `DisplayName` | same as `Description` | Display name in service managers |
| `Executable` | current binary | Path registered with the service manager |
| `WorkDir` | executable directory | Working directory at start |
| `Args` | — | Extra CLI arguments |
| `Env` | — | Extra environment variables (`KEY=value`) |
| `StartType` | automatic | `StartTypeDefault`, `StartManual`, `StartAutomatic`, `StartDelayedAutomatic` |
| `StopTimeout` | `30s` | Max wait for `Run` to exit after stop |
| `Run` | — | Business logic; listen on `ctx.Done()` |

### LinuxOptions

| Field | Default | Description |
|-------|---------|-------------|
| `UnitPath` | `/etc/systemd/system/<Name>.service` | Unit file path |
| `After` | `network.target` | systemd `After=` |
| `Wants` / `Requires` | — | systemd dependencies |
| `User` / `Group` | — | Run-as user/group |
| `Restart` | `always` | Restart policy |
| `RestartSec` | `5s` | Delay before restart |
| `Type` | `simple` | systemd service type |
| `EnableOnInstall` | `true` | Run `systemctl enable` after install |
| `ExtraLines` | — | Extra `[Service]` section lines |

### WindowsOptions

| Field | Default | Description |
|-------|---------|-------------|
| `Dependencies` | — | Services that must start first |
| `ServiceAccount` | LocalSystem | Service account |
| `Password` | — | Account password |
| `DelayedAutoStart` | `true` | SCM delayed auto-start |
| `InstallEventLog` | `true` | Register event log source on install |

## Platform notes

- **Linux:** Installs a systemd unit. Working directory defaults to the executable directory.
- **Windows:** Uses Service Control Manager. Supports `pause` / `continue`. Reports `Stopped` after `Run` exits (or after `StopTimeout`).
