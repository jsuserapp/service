package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// StartType defines how the OS starts the service.
type StartType int

const (
	// StartTypeDefault uses automatic start (Windows: delayed auto-start when applicable).
	StartTypeDefault StartType = iota
	StartManual
	StartAutomatic
	StartDelayedAutomatic
)

// Options holds all settings for registering and running a system service.
type Options struct {
	// Name is the service identifier (SCM name / systemd unit name). Required.
	Name string

	// Description is the human-readable service description.
	// Default: "<Name> service"
	Description string

	// DisplayName is shown in service managers (Windows SCM, some Linux UIs).
	// Default: same as Description.
	DisplayName string

	// Executable is the binary path registered with the service manager.
	// Default: absolute path of the current executable.
	Executable string

	// WorkDir is the process working directory at service start.
	// Default: directory of Executable.
	WorkDir string

	// Args are extra command-line arguments passed to the executable.
	Args []string

	// Env lists additional environment variables in KEY=value format.
	Env []string

	// StartType controls boot/start behavior. Default: StartTypeDefault (automatic).
	StartType StartType

	// StopTimeout is the max wait for Run to exit after a stop signal.
	// Default: 30s.
	StopTimeout time.Duration

	// Run is the business logic invoked on direct start or when running as a service.
	// Listen on ctx.Done() for graceful shutdown.
	Run func(ctx context.Context)

	// Linux holds systemd-specific settings. Nil fields use platform defaults.
	Linux *LinuxOptions

	// Windows holds SCM-specific settings. Nil fields use platform defaults.
	Windows *WindowsOptions
}

// LinuxOptions holds systemd-specific settings.
type LinuxOptions struct {
	// UnitPath overrides the unit file location.
	// Default: "/etc/systemd/system/<Name>.service"
	UnitPath string

	// After lists systemd After= dependencies.
	// Default: ["network.target"]
	After []string

	// Wants lists systemd Wants= dependencies.
	Wants []string

	// Requires lists systemd Requires= dependencies.
	Requires []string

	// User runs the service as this user.
	User string

	// Group runs the service as this group.
	Group string

	// Restart is the systemd restart policy: "always", "on-failure", "no".
	// Default: "always"
	Restart string

	// RestartSec is the delay before restart (e.g. "5s").
	// Default: "5s"
	RestartSec string

	// Type is the systemd service type: "simple", "forking", "notify", etc.
	// Default: "simple"
	Type string

	// EnableOnInstall runs systemctl enable after install.
	// Default: true
	EnableOnInstall *bool

	// ExtraLines are raw lines appended to the [Service] section.
	ExtraLines []string
}

// WindowsOptions holds SCM-specific settings.
type WindowsOptions struct {
	// Dependencies are services that must start before this one.
	Dependencies []string

	// ServiceAccount is the account the service runs under.
	// Default: LocalSystem (empty string).
	ServiceAccount string

	// Password for ServiceAccount when not a built-in account.
	Password string

	// DelayedAutoStart enables SCM delayed auto-start.
	// Default: true
	DelayedAutoStart *bool

	// InstallEventLog registers an event log source on install.
	// Default: true
	InstallEventLog *bool
}

func normalizeOptions(opt *Options) error {
	if opt == nil {
		return errors.New("options must not be nil")
	}
	if opt.Name == "" {
		return errors.New("service name must not be empty")
	}
	if opt.Description == "" {
		opt.Description = opt.Name + " service"
	}
	if opt.DisplayName == "" {
		opt.DisplayName = opt.Description
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get executable path: %w", err)
	}
	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return fmt.Errorf("failed to get absolute executable path: %w", err)
	}

	if opt.Executable == "" {
		opt.Executable = exePath
	} else {
		opt.Executable, err = filepath.Abs(opt.Executable)
		if err != nil {
			return fmt.Errorf("failed to resolve executable path: %w", err)
		}
	}

	if opt.WorkDir == "" {
		opt.WorkDir = filepath.Dir(opt.Executable)
	} else {
		opt.WorkDir, err = filepath.Abs(opt.WorkDir)
		if err != nil {
			return fmt.Errorf("failed to resolve work dir: %w", err)
		}
	}

	if opt.StopTimeout == 0 {
		opt.StopTimeout = 30 * time.Second
	}

	if opt.Linux == nil {
		opt.Linux = &LinuxOptions{}
	}
	if len(opt.Linux.After) == 0 {
		opt.Linux.After = []string{"network.target"}
	}
	if opt.Linux.Restart == "" {
		opt.Linux.Restart = "always"
	}
	if opt.Linux.RestartSec == "" {
		opt.Linux.RestartSec = "5s"
	}
	if opt.Linux.Type == "" {
		opt.Linux.Type = "simple"
	}
	if opt.Linux.EnableOnInstall == nil {
		v := true
		opt.Linux.EnableOnInstall = &v
	}

	if opt.Windows == nil {
		opt.Windows = &WindowsOptions{}
	}
	if opt.Windows.DelayedAutoStart == nil {
		v := opt.StartType == StartTypeDefault || opt.StartType == StartAutomatic || opt.StartType == StartDelayedAutomatic
		opt.Windows.DelayedAutoStart = &v
	}
	if opt.Windows.InstallEventLog == nil {
		v := true
		opt.Windows.InstallEventLog = &v
	}

	return nil
}

func effectiveStartType(opt *Options) StartType {
	if opt.StartType == StartTypeDefault {
		return StartAutomatic
	}
	return opt.StartType
}

func buildExecStart(executable string, args []string) string {
	line := strconv.Quote(executable)
	for _, arg := range args {
		line += " " + strconv.Quote(arg)
	}
	return line
}

func joinUnitDeps(values []string) string {
	return strings.Join(values, " ")
}

func buildEnvLines(env []string) string {
	if len(env) == 0 {
		return ""
	}
	var b strings.Builder
	for _, e := range env {
		b.WriteString("Environment=")
		b.WriteString(e)
		b.WriteByte('\n')
	}
	return b.String()
}

func buildExtraLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

const (
	CmdInstall   = "install"
	CmdUninstall = "uninstall"
	CmdStart     = "start"
	CmdStop      = "stop"
	CmdHelp      = "help"

	// CmdRestart is Linux-only; Windows services rely on the system for restart behavior.
	CmdRestart = "restart"
	// CmdStatus is Linux-only.
	CmdStatus = "status"

	cmdDisable      = "disable"
	cmdEnable       = "enable"
	cmdDaemonReload = "daemon-reload"

	cmdPause    = "pause"
	cmdContinue = "continue"
)
