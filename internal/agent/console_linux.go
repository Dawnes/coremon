package agent

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"coremon/internal/proto"
)

// The environment of a console line: no colours, no pager, no terminal.
var consoleEnv = []string{"TERM=dumb", "PAGER=cat", "SYSTEMD_PAGER=", "SYSTEMD_COLORS=0", "NO_COLOR=1", "LC_ALL=C.UTF-8",
	"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root"}

var unitSafeRe = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// consoleSandbox: systemd can run the line as a temporary unit.
func consoleSandbox() bool {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false
	}
	_, err := exec.LookPath("systemd-run")
	return err == nil
}

// consoleStart runs one console line until it ends or ctx ends, sending its
// output (stdout and stderr) to out; the exit code, -1 when it did not end
// by itself.
//
// With systemd it runs as a temporary unit (systemd-run): a private /dev
// without disks (PrivateDevices), and systemd stops everything it started
// when it ends or after the time limit (RuntimeMaxSec). Without systemd it
// runs in its own process group, killed as a whole.
func consoleStart(ctx context.Context, id string, args []string, shell bool, out io.Writer) (int, error) {
	argv := args
	if shell {
		argv = []string{"/bin/sh", "-c", args[0]}
	}
	unit := ""
	var cmd *exec.Cmd
	if consoleSandbox() {
		unit = "coremon-console-" + unitSafeRe.ReplaceAllString(id, "")
		sr := []string{"--quiet", "--pipe", "--wait", "--collect", "--service-type=exec", "--unit=" + unit,
			"-p", "PrivateDevices=yes", "-p", "RuntimeMaxSec=" + strconv.Itoa(proto.ConsoleLimitSec), "-p", "KillMode=control-group",
			"-p", "TimeoutStopSec=2", "-p", "WorkingDirectory=/root"}
		for _, e := range consoleEnv {
			sr = append(sr, "--setenv="+e)
		}
		cmd = exec.Command("systemd-run", append(append(sr, "--"), argv...)...)
	} else {
		cmd = exec.Command(argv[0], argv[1:]...)
		cmd.Env = consoleEnv
		cmd.Dir = "/"
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
	cmd.Stdin = nil // /dev/null: interactive programs end instead of waiting
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if cmd.ProcessState != nil {
			return cmd.ProcessState.ExitCode(), nil
		}
		return -1, err
	case <-ctx.Done():
	}
	// Stopped or over time: end the whole command, children included.
	if unit != "" {
		exec.Command("systemctl", "kill", "--signal=SIGKILL", unit).Run()
		exec.Command("systemctl", "stop", unit).Run()
		cmd.Process.Kill()
	} else {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		return -1, errors.New("the command did not end after it was killed")
	}
	return -1, nil
}
