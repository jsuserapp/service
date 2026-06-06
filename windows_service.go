//go:build windows

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/jsuserapp/jufmt"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"
)

// StartServiceWithOptions parses CLI arguments and runs or manages the service using opt.
func StartServiceWithOptions(opt *Options) error {
	if err := normalizeOptions(opt); err != nil {
		return err
	}
	if opt.WorkDir != "" {
		changeWorkingDirectory(opt.WorkDir)
	}

	inService, err := svc.IsWindowsService()
	if err != nil {
		return fmt.Errorf("failed to determine if we are running in service: %w", err)
	}
	if inService {
		return svc.Run(opt.Name, &winService{opt: opt})
	}

	if len(os.Args) < 2 {
		if opt.Run == nil {
			return errors.New("service run function is nil")
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		opt.Run(ctx)
		return nil
	}

	cmd := strings.ToLower(os.Args[1])
	switch cmd {
	case CmdHelp, "?":
		printHelp(opt.Name)
		return nil
	case CmdInstall:
		return installService(opt)
	case CmdUninstall:
		return removeService(opt.Name, opt.Windows)
	case CmdStart:
		return startService(opt.Name)
	case CmdStop:
		return controlService(opt.Name, svc.Stop, svc.Stopped)
	case cmdPause:
		return controlService(opt.Name, svc.Pause, svc.Paused)
	case cmdContinue:
		return controlService(opt.Name, svc.Continue, svc.Running)
	default:
		printHelp(opt.Name)
		return nil
	}
}

// StartService is a lightweight entry point equivalent to StartServiceWithOptions
// with name, description, and run only.
func StartService(name, desc string, run func(context.Context)) error {
	return StartServiceWithOptions(&Options{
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

type winService struct {
	opt *Options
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
		if m.opt.Run != nil {
			m.opt.Run(ctx)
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

	waitDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(waitDone)
	}()
	select {
	case <-waitDone:
	case <-time.After(m.opt.StopTimeout):
	}

	changes <- svc.Status{State: svc.Stopped}
	return
}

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

func windowsStartType(opt *Options) uint32 {
	switch effectiveStartType(opt) {
	case StartManual:
		return mgr.StartManual
	case StartDelayedAutomatic:
		return mgr.StartAutomatic
	default:
		return mgr.StartAutomatic
	}
}

func windowsDelayedAutoStart(opt *Options) bool {
	if effectiveStartType(opt) == StartDelayedAutomatic {
		return true
	}
	if effectiveStartType(opt) == StartManual {
		return false
	}
	return *opt.Windows.DelayedAutoStart
}

func installService(opt *Options) error {
	binaryPath := opt.Executable
	for _, arg := range opt.Args {
		binaryPath += " " + arg
	}

	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer func(m *mgr.Mgr) {
		_ = m.Disconnect()
	}(m)
	s, err := m.OpenService(opt.Name)
	if err == nil {
		_ = s.Close()
		return fmt.Errorf("service %s already exists", opt.Name)
	}

	cfg := mgr.Config{
		DisplayName:      opt.DisplayName,
		Description:      opt.Description,
		StartType:        windowsStartType(opt),
		DelayedAutoStart: windowsDelayedAutoStart(opt),
		Dependencies:     opt.Windows.Dependencies,
		ServiceStartName: opt.Windows.ServiceAccount,
		Password:         opt.Windows.Password,
	}

	s, err = m.CreateService(opt.Name, binaryPath, cfg)
	if err != nil {
		return err
	}
	defer func(s *mgr.Service) {
		_ = s.Close()
	}(s)

	if *opt.Windows.InstallEventLog {
		if err = eventlog.InstallAsEventCreate(opt.Name, eventlog.Error|eventlog.Warning|eventlog.Info); err != nil {
			_ = s.Delete()
			return fmt.Errorf("SetupEventLogSource() failed: %s", err)
		}
	}
	return nil
}

func removeService(name string, win *WindowsOptions) error {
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
	if win != nil && win.InstallEventLog != nil && *win.InstallEventLog {
		if err = eventlog.Remove(name); err != nil {
			return fmt.Errorf("RemoveEventLogSource() failed: %s", err)
		}
	}
	return nil
}
