package agent

// The agent's own commands for the person at the device: status, restart
// (reload), stop. Starting, restarting and stopping go through the
// service manager (systemd or OpenRC), never around it.

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"coremon/internal/feature/apps"
)

type AlreadyRunning struct{ PID int }

func (e *AlreadyRunning) Error() string {
	pid := "PID unknown"
	if e.PID > 0 {
		pid = fmt.Sprintf("PID %d", e.PID)
	}
	return fmt.Sprintf("coremon-agent is already running (%s). Use \"coremon-agent restart\" or \"coremon-agent stop\".", pid)
}

func Usage(w io.Writer) {
	fmt.Fprint(w, `Usage:
  coremon-agent                          start the agent (normally done by its service)
  coremon-agent status                   is it running, its version, master, report-only and lock
  coremon-agent restart | reload         restart the agent and read its config again
  coremon-agent stop                     stop the agent (it starts again at the next boot)
  coremon-agent report-lock on|off|status
                                         lock report-only mode on this device (see README)
  coremon-agent console on|off|status    allow or refuse the master's console on this device
  coremon-agent reboot on|off|status     allow or refuse reboots from the master on this device
  coremon-agent version                  print the version
  coremon-agent -h                       this overview

Options:
  -config FILE   config file (default /etc/coremon/agent.json)
  -state DIR     state directory (default /var/lib/coremon)
`)
}

func Command(cmd string, args []string, version string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	cfgPath := fs.String("config", "/etc/coremon/agent.json", "")
	stateDir := fs.String("state", "/var/lib/coremon", "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		fmt.Fprintf(stderr, "coremon-agent %s: unexpected %q\n\n", cmd, args)
		Usage(stderr)
		return 2
	}
	if cmd == "status" {
		return cliStatus(*cfgPath, *stateDir, version, stdout)
	}
	if os.Geteuid() != 0 {
		fmt.Fprintf(stderr, "Run this as root, e.g. sudo coremon-agent %s\n", cmd)
		return 1
	}
	if !serviceInstalled() {
		fmt.Fprintln(stderr, "The coremon-agent service is not installed on this system.")
		return 1
	}
	on, pid, _ := runState()
	if on && !serviceActive() {
		fmt.Fprintf(stderr, "coremon-agent (PID %d) was started by hand, not by its service: stop it where it was started.\n", pid)
		return 1
	}
	switch cmd {
	case "stop":
		if !on {
			fmt.Fprintln(stdout, "coremon-agent is not running.")
			return 0
		}
		if out, err := serviceCmd("stop").CombinedOutput(); err != nil {
			fmt.Fprintf(stderr, "Stopping failed: %v %s\n", err, out)
			return 1
		}
		fmt.Fprintln(stdout, "coremon-agent stopped. It starts again at the next boot (or with \"coremon-agent restart\").")
		return 0
	default:
		if out, err := serviceCmd("restart").CombinedOutput(); err != nil {
			fmt.Fprintf(stderr, "Restarting failed: %v %s\n", err, out)
			return 1
		}
		for i := 0; i < 50; i++ {
			if on2, pid2, _ := runState(); on2 && pid2 != pid {
				fmt.Fprintf(stdout, "coremon-agent restarted (PID %d); its config was read again.\n", pid2)
				return 0
			}
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Fprintln(stderr, "Restart requested, but the agent is not running yet: see \"coremon-agent status\" and the service log.")
		return 1
	}
}

func cliStatus(cfgPath, stateDir, version string, w io.Writer) int {
	fmt.Fprintf(w, "coremon-agent %s\n", version)
	on, pid, since := runState()
	switch {
	case !on:
		fmt.Fprintln(w, "running:      no")
	case pid <= 0:
		fmt.Fprintln(w, "running:      yes")
	case since > 0:
		t := time.Unix(since, 0)
		fmt.Fprintf(w, "running:      yes, PID %d, since %s (%s)\n", pid, t.Format("2006-01-02 15:04"), cliAgo(time.Since(t)))
	default:
		fmt.Fprintf(w, "running:      yes, PID %d\n", pid)
	}
	var cfg Config
	if err := loadJSON(cfgPath, &cfg); err != nil {
		if os.IsPermission(err) {
			fmt.Fprintln(w, "Run as root to also see the master, agent ID and report-only state.")
			return 0
		}
		fmt.Fprintf(w, "config:       cannot read %s: %v\n", cfgPath, err)
		return 1
	}
	var id Identity
	var mode Mode
	loadJSON(stateDir+"/identity.json", &id)
	loadJSON(stateDir+"/mode.json", &mode)
	fmt.Fprintf(w, "master:       %s\n", cfg.MasterURL)
	if id.AgentID != "" {
		fmt.Fprintf(w, "agent ID:     %s\n", id.AgentID)
	} else {
		fmt.Fprintln(w, "agent ID:     not enrolled yet")
	}
	var ref Refused
	if id.AgentID == "" && loadJSON(refusedPath(stateDir), &ref) == nil && ref.At > 0 {
		fmt.Fprintf(w, "stopped:      registration refused on %s: %s\n", time.Unix(ref.At, 0).Format("2006-01-02 15:04"), ref.Reason)
	}
	switch {
	case cfg.ReportOnlyLocked:
		fmt.Fprintf(w, "report only:  yes, locked in %s\n", cfgPath)
	case mode.ReportOnly:
		fmt.Fprintln(w, "report only:  yes, set by the master")
	default:
		fmt.Fprintln(w, "report only:  no")
	}
	if cfg.ConsoleDisabled {
		fmt.Fprintf(w, "console:      disabled in %s\n", cfgPath)
	} else {
		fmt.Fprintln(w, "console:      enabled")
	}
	if cfg.RebootDisabled {
		fmt.Fprintf(w, "reboot:       disabled in %s\n", cfgPath)
	} else {
		fmt.Fprintln(w, "reboot:       enabled")
	}
	return 0
}

func cliAgo(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

func serviceInstalled() bool {
	p := "/etc/systemd/system/coremon-agent.service"
	if apps.OpenRC() {
		p = "/etc/init.d/coremon-agent"
	}
	_, err := os.Stat(p)
	return err == nil
}

func serviceActive() bool {
	if apps.OpenRC() {
		return exec.Command("rc-service", "coremon-agent", "status").Run() == nil
	}
	return exec.Command("systemctl", "is-active", "--quiet", "coremon-agent.service").Run() == nil
}

func serviceCmd(verb string) *exec.Cmd {
	if apps.OpenRC() {
		return exec.Command("rc-service", "coremon-agent", verb)
	}
	return exec.Command("systemctl", verb, "coremon-agent.service")
}
