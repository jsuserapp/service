package service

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
