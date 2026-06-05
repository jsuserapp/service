//go:build windows

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jsuserapp/jufmt"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"
)

func printHelp(name string) {
	fmt.Printf("Usage: %s [command]\n", name)
	fmt.Println("Commands:")
	fmt.Printf("  (no args)\tRun the business function directly\n")
	fmt.Printf("  %s\tInstall system service (requires administrator)\n", jufmt.Blue.Sprintf("%s", CmdInstall))
	fmt.Printf("  %s\tUninstall system service (requires administrator)\n", jufmt.Blue.Sprintf("%s", CmdUninstall))
	fmt.Printf("  %s\t\tStart service\n", jufmt.Blue.Sprintf("%s", CmdStart))
	fmt.Printf("  %s\t\tStop service\n", jufmt.Blue.Sprintf("%s", CmdStop))
	fmt.Printf("  %s or %s\tPrint this help\n", jufmt.Blue.Sprintf("%s", CmdHelp), jufmt.Blue.Sprintf("%s", "?"))
}

func getExeDirectory() string {
	exePath, err := os.Executable()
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

	inService, err := svc.IsWindowsService()
	if err != nil {
		return fmt.Errorf("failed to determine if we are running in service: %w", err)
	}
	if inService {
		return svc.Run(name, &winService{onRun: run})
	}

	if len(os.Args) < 2 {
		if run == nil {
			return errors.New("service run function is nil")
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		run(ctx)
		return nil
	}

	cmd := strings.ToLower(os.Args[1])
	switch cmd {
	case CmdHelp, "?":
		printHelp(name)
		return nil
	case CmdInstall:
		return installService(name, desc, desc)
	case CmdUninstall:
		return removeService(name)
	case CmdStart:
		return startService(name)
	case CmdStop:
		return controlService(name, svc.Stop, svc.Stopped)
	case cmdPause:
		return controlService(name, svc.Pause, svc.Paused)
	case cmdContinue:
		return controlService(name, svc.Continue, svc.Running)
	default:
		printHelp(name)
		return nil
	}
}

type winService struct {
	onRun func(context.Context)
}

func (m *winService) Execute(args []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (ssec bool, errno uint32) {
	const cmdsAccepted = svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPauseAndContinue
	changes <- svc.Status{State: svc.StartPending}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if m.onRun != nil {
			m.onRun(ctx)
		}
	}()

	changes <- svc.Status{State: svc.Running, Accepts: cmdsAccepted}
loop:
	for {
		select {
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				changes <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				cancel()
				break loop
			case svc.Pause:
				changes <- svc.Status{State: svc.Paused, Accepts: cmdsAccepted}
			case svc.Continue:
				changes <- svc.Status{State: svc.Running, Accepts: cmdsAccepted}
			default:
			}
		}
	}
	changes <- svc.Status{State: svc.StopPending}
	wg.Wait()
	changes <- svc.Status{State: svc.Stopped}
	return
}

func startService(name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func(m *mgr.Mgr) {
		_ = m.Disconnect()
	}(m)
	s, err := m.OpenService(name)
	if err != nil {
		return fmt.Errorf("could not access service: %v", err)
	}
	defer func(s *mgr.Service) {
		_ = s.Close()
	}(s)
	if err = s.Start(); err != nil {
		return fmt.Errorf("could not start service: %v", err)
	}
	return nil
}

func controlService(name string, c svc.Cmd, to svc.State) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func(m *mgr.Mgr) {
		_ = m.Disconnect()
	}(m)
	s, err := m.OpenService(name)
	if err != nil {
		return fmt.Errorf("could not access service: %v", err)
	}
	defer func(s *mgr.Service) {
		_ = s.Close()
	}(s)
	status, err := s.Control(c)
	if err != nil {
		return fmt.Errorf("could not send control=%d: %v", c, err)
	}
	timeout := time.Now().Add(10 * time.Second)
	for status.State != to {
		if timeout.Before(time.Now()) {
			return fmt.Errorf("timeout waiting for service to go to state=%d", to)
		}
		time.Sleep(300 * time.Millisecond)
		status, err = s.Query()
		if err != nil {
			return fmt.Errorf("could not retrieve service status: %v", err)
		}
	}
	return nil
}

func installService(name, displayName, desc string) error {
	exepath, err := os.Executable()
	if err != nil {
		return err
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func(m *mgr.Mgr) {
		_ = m.Disconnect()
	}(m)
	s, err := m.OpenService(name)
	if err == nil {
		_ = s.Close()
		return fmt.Errorf("service %s already exists", name)
	}
	s, err = m.CreateService(name, exepath, mgr.Config{DisplayName: displayName, Description: desc, DelayedAutoStart: true, StartType: mgr.StartAutomatic})
	if err != nil {
		return err
	}
	defer func(s *mgr.Service) {
		_ = s.Close()
	}(s)
	if err = eventlog.InstallAsEventCreate(name, eventlog.Error|eventlog.Warning|eventlog.Info); err != nil {
		_ = s.Delete()
		return fmt.Errorf("SetupEventLogSource() failed: %s", err)
	}
	return nil
}

func removeService(name string) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func(m *mgr.Mgr) {
		_ = m.Disconnect()
	}(m)
	s, err := m.OpenService(name)
	if err != nil {
		return fmt.Errorf("service %s is not installed", name)
	}
	defer func(s *mgr.Service) {
		_ = s.Close()
	}(s)
	if err = s.Delete(); err != nil {
		return err
	}
	if err = eventlog.Remove(name); err != nil {
		return fmt.Errorf("RemoveEventLogSource() failed: %s", err)
	}
	return nil
}
