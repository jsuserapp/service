//go:build !windows

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"text/template"

	"github.com/jsuserapp/jufmt"
)

// serviceTemplate is the systemd unit file template.
const serviceTemplate = `[Unit]
Description={{.Desc}}
{{if .After}}After={{.After}}
{{end}}{{if .Wants}}Wants={{.Wants}}
{{end}}{{if .Requires}}Requires={{.Requires}}
{{end}}
[Service]
Type={{.Type}}
WorkingDirectory={{.WorkDir}}
ExecStart={{.ExecStart}}
{{.EnvLines}}Restart={{.Restart}}
RestartSec={{.RestartSec}}
{{if .User}}User={{.User}}
{{end}}{{if .Group}}Group={{.Group}}
{{end}}{{.ExtraLines}}
[Install]
WantedBy=multi-user.target
`

type unitFileData struct {
	Desc       string
	After      string
	Wants      string
	Requires   string
	Type       string
	WorkDir    string
	ExecStart  string
	EnvLines   string
	Restart    string
	RestartSec string
	User       string
	Group      string
	ExtraLines string
}

var serviceTmpl = template.Must(template.New("service").Parse(serviceTemplate))

// StartWithOptions parses CLI arguments and runs or manages the service using opt.
func StartWithOptions(opt *Options) error {
	if err := normalizeOptions(opt); err != nil {
		return err
	}
	if opt.WorkDir != "" {
		changeWorkingDirectory(opt.WorkDir)
	}

	args := os.Args
	if len(args) < 2 {
		if opt.Run == nil {
			return errors.New("service run function is nil")
		}
		ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer cancel()
		opt.Run(ctx)
		return nil
	}

	action := strings.ToLower(args[1])
	switch action {
	case CmdHelp, "?":
		printHelp(opt.Name)
		return nil
	case CmdInstall:
		return installService(opt)
	case CmdUninstall:
		return uninstallService(opt)
	case CmdStart:
		return systemctl(opt.Name, CmdStart)
	case CmdStop:
		return systemctl(opt.Name, CmdStop)
	case CmdRestart:
		return systemctl(opt.Name, CmdRestart)
	case CmdStatus:
		return systemctl(opt.Name, CmdStatus)
	case "systemd", "run", "serve":
		return runService(opt)
	default:
		printHelp(opt.Name)
		return nil
	}
}

func runService(opt *Options) error {
	if opt.Run == nil {
		return errors.New("service run function is nil")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	opt.Run(ctx)
	return nil
}

// StartService is a lightweight entry point equivalent to StartWithOptions
// with name, description, and run only.
func StartService(name, desc string, run func(context.Context)) error {
	return StartWithOptions(&Options{
		Name:        name,
		Description: desc,
		Run:         run,
	})
}

func changeWorkingDirectory(workDir string) {
	if err := os.Chdir(workDir); err != nil {
		jufmt.Red.Println(err.Error())
	}
}

func unitFilePath(opt *Options) string {
	if opt.Linux.UnitPath != "" {
		return opt.Linux.UnitPath
	}
	return fmt.Sprintf("/etc/systemd/system/%s.service", opt.Name)
}

func buildUnitFileData(opt *Options) unitFileData {
	return unitFileData{
		Desc:       opt.Description,
		After:      joinUnitDeps(opt.Linux.After),
		Wants:      joinUnitDeps(opt.Linux.Wants),
		Requires:   joinUnitDeps(opt.Linux.Requires),
		Type:       opt.Linux.Type,
		WorkDir:    opt.WorkDir,
		ExecStart:  buildExecStart(opt.Executable, opt.Args),
		EnvLines:   buildEnvLines(opt.Env),
		Restart:    opt.Linux.Restart,
		RestartSec: opt.Linux.RestartSec,
		User:       opt.Linux.User,
		Group:      opt.Linux.Group,
		ExtraLines: buildExtraLines(opt.Linux.ExtraLines),
	}
}

func installService(opt *Options) error {
	serviceFile := unitFilePath(opt)

	if _, err := os.Stat(serviceFile); err == nil {
		return fmt.Errorf("service %s already exists", opt.Name)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to check service file: %w", err)
	}

	f, err := os.Create(serviceFile)
	if err != nil {
		return fmt.Errorf("failed to create service file (run with sudo): %w", err)
	}
	defer func() { _ = f.Close() }()

	if err := serviceTmpl.Execute(f, buildUnitFileData(opt)); err != nil {
		return fmt.Errorf("failed to write service file: %w", err)
	}

	jufmt.Green.Println(fmt.Sprintf("Service file created: %s", serviceFile))

	if !runCmd("systemctl", cmdDaemonReload) {
		return errors.New("systemctl daemon-reload failed")
	}
	if *opt.Linux.EnableOnInstall {
		if !runCmd("systemctl", cmdEnable, opt.Name) {
			return fmt.Errorf("systemctl enable %s failed", opt.Name)
		}
	}
	jufmt.Green.Println(fmt.Sprintf("Service installed. Run '%s start' to start it.", opt.Name))
	return nil
}

func uninstallService(opt *Options) error {
	runCmd("systemctl", CmdStop, opt.Name)
	runCmd("systemctl", cmdDisable, opt.Name)

	serviceFile := unitFilePath(opt)
	if err := os.Remove(serviceFile); err != nil && !os.IsNotExist(err) {
		jufmt.Red.Println(fmt.Sprintf("Warning: failed to remove service file: %v", err))
	} else if err == nil {
		jufmt.Green.Println(fmt.Sprintf("Removed service file: %s", serviceFile))
	}

	if !runCmd("systemctl", cmdDaemonReload) {
		return errors.New("systemctl daemon-reload failed")
	}
	jufmt.Green.Println("Service uninstalled.")
	return nil
}

func systemctl(name, action string) error {
	jufmt.Green.Println(fmt.Sprintf("Running: systemctl %s %s ...", action, name))
	args := []string{action, name}
	if action == CmdStatus {
		args = []string{action, "--no-pager", name}
	}
	if !runCmd("systemctl", args...) {
		return fmt.Errorf("systemctl %s %s failed", action, name)
	}
	jufmt.Green.Println("Done.")
	return nil
}

func runCmd(name string, args ...string) bool {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err != nil {
		jufmt.Red.Println(err.Error())
	}
	return err == nil
}

func printHelp(name string) {
	fmt.Printf("Usage: %s [command]\n", name)
	fmt.Println("Commands:")
	fmt.Printf("  (no args)\tRun the business function directly\n")
	fmt.Printf("  %s\tInstall system service (requires root)\n", jufmt.Blue.Sprintf("%s", CmdInstall))
	fmt.Printf("  %s\tUninstall system service (requires root)\n", jufmt.Blue.Sprintf("%s", CmdUninstall))
	fmt.Printf("  %s\t\tStart service\n", jufmt.Blue.Sprintf("%s", CmdStart))
	fmt.Printf("  %s\t\tStop service\n", jufmt.Blue.Sprintf("%s", CmdStop))
	fmt.Printf("  %s\tRestart service\n", jufmt.Blue.Sprintf("%s", CmdRestart))
	fmt.Printf("  %s\tShow status\n", jufmt.Blue.Sprintf("%s", CmdStatus))
	fmt.Printf("  %s or %s\tPrint this help\n", jufmt.Blue.Sprintf("%s", CmdHelp), jufmt.Blue.Sprintf("%s", "?"))
}
