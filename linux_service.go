//go:build !windows

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/template"

	"github.com/jsuserapp/jufmt"
)

// linuxService holds the service name and description for Linux/systemd operations.
//
// Application invocation:
//
//	./appname              run the main service logic (no arguments)
//	./appname install      install the service
//	./appname uninstall    uninstall the service
//	./appname start        start the service (or: systemctl start appname)
//	./appname restart      restart the service (or: systemctl restart appname)
//	./appname stop         stop the service (or: systemctl stop appname)
//	./appname status       show service status (or: systemctl status appname)
//	./appname help or ?    print usage
type linuxService struct {
	name string
	desc string
}

// serviceTemplate is the systemd unit file template.
// {{.Path}} is the absolute path to the executable.
// {{.WorkDir}} is the working directory.
const serviceTemplate = `[Unit]
Description={{.Desc}}
After=network.target

[Service]
Type=simple
WorkingDirectory={{.WorkDir}}
ExecStart="{{.Path}}"
Restart=always
RestartSec=5s

[Install]
WantedBy=multi-user.target
`

var serviceTmpl = template.Must(template.New("service").Parse(serviceTemplate))

// StartService parses CLI arguments from main. When no arguments are given, it runs the business logic directly.
//
// name is the service name, usually the same as the executable; must not be empty.
//
// desc is the service description; defaults to "name service" when empty.
//
// run is the business function invoked on direct start; listen on ctx.Done() for graceful shutdown.
func StartService(name, desc string, run func(context.Context)) error {
	if name == "" {
		return errors.New("service name must not be empty")
	}
	if desc == "" {
		desc = name + " service"
	}
	if workDir := getExeDirectory(); workDir != "" {
		changeWorkingDirectory(workDir)
	}

	args := os.Args
	if len(args) < 2 {
		if run == nil {
			return errors.New("service run function is nil")
		}
		ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer cancel()
		run(ctx)
		return nil
	}

	ls := &linuxService{name: name, desc: desc}
	action := strings.ToLower(args[1])

	switch action {
	case CmdHelp, "?":
		ls.printHelp()
		return nil
	case CmdInstall:
		return ls.installService()
	case CmdUninstall:
		return ls.uninstallService()
	case CmdStart:
		return ls.systemctl(CmdStart)
	case CmdStop:
		return ls.systemctl(CmdStop)
	case CmdRestart:
		return ls.systemctl(CmdRestart)
	case CmdStatus:
		return ls.systemctl(CmdStatus)
	default:
		ls.printHelp()
		return nil
	}
}

func getExeDirectory() string {
	exePath, err := os.Executable()
	if err != nil {
		jufmt.Red.Println(err.Error())
		return ""
	}
	exePath, err = filepath.Abs(exePath)
	if err != nil {
		jufmt.Red.Println(err.Error())
		return ""
	}
	return filepath.Dir(exePath)
}

func changeWorkingDirectory(workDir string) {
	if err := os.Chdir(workDir); err != nil {
		jufmt.Red.Println(err.Error())
	}
}

func (ls *linuxService) installService() error {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to get executable path: %w", err)
	}
	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return fmt.Errorf("failed to get absolute executable path: %w", err)
	}
	workDir := filepath.Dir(exePath)

	serviceContent := struct {
		Desc    string
		Path    string
		WorkDir string
	}{
		Desc:    ls.desc,
		Path:    exePath,
		WorkDir: workDir,
	}

	serviceFile := fmt.Sprintf("/etc/systemd/system/%s.service", ls.name)

	if _, err := os.Stat(serviceFile); err == nil {
		return fmt.Errorf("service %s already exists", ls.name)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to check service file: %w", err)
	}

	f, err := os.Create(serviceFile)
	if err != nil {
		return fmt.Errorf("failed to create service file (run with sudo): %w", err)
	}
	defer func() { _ = f.Close() }()

	if err := serviceTmpl.Execute(f, serviceContent); err != nil {
		return fmt.Errorf("failed to write service file: %w", err)
	}

	jufmt.Green.Println(fmt.Sprintf("Service file created: %s", serviceFile))

	if !ls.runCmd("systemctl", cmdDaemonReload) {
		return errors.New("systemctl daemon-reload failed")
	}
	if !ls.runCmd("systemctl", cmdEnable, ls.name) {
		return fmt.Errorf("systemctl enable %s failed", ls.name)
	}
	jufmt.Green.Println(fmt.Sprintf("Service installed. Run '%s start' to start it.", ls.name))
	return nil
}

func (ls *linuxService) uninstallService() error {
	ls.runCmd("systemctl", CmdStop, ls.name)
	ls.runCmd("systemctl", cmdDisable, ls.name)

	serviceFile := fmt.Sprintf("/etc/systemd/system/%s.service", ls.name)
	if err := os.Remove(serviceFile); err != nil && !os.IsNotExist(err) {
		jufmt.Red.Println(fmt.Sprintf("Warning: failed to remove service file: %v", err))
	} else if err == nil {
		jufmt.Green.Println(fmt.Sprintf("Removed service file: %s", serviceFile))
	}

	if !ls.runCmd("systemctl", cmdDaemonReload) {
		return errors.New("systemctl daemon-reload failed")
	}
	jufmt.Green.Println("Service uninstalled.")
	return nil
}

func (ls *linuxService) systemctl(action string) error {
	jufmt.Green.Println(fmt.Sprintf("Running: systemctl %s %s ...", action, ls.name))
	args := []string{action, ls.name}
	if action == CmdStatus {
		args = []string{action, "--no-pager", ls.name}
	}
	if !ls.runCmd("systemctl", args...) {
		return fmt.Errorf("systemctl %s %s failed", action, ls.name)
	}
	jufmt.Green.Println("Done.")
	return nil
}

func (ls *linuxService) runCmd(name string, args ...string) bool {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if err != nil {
		jufmt.Red.Println(err.Error())
	}
	return err == nil
}

func (ls *linuxService) printHelp() {
	fmt.Printf("Usage: %s [command]\n", ls.name)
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
