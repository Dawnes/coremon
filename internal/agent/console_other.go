//go:build !linux

package agent

import (
	"context"
	"io"
	"os/exec"
	"runtime"
	"strconv"
	"time"
)

// consoleStart on a development build (Windows, macOS): the line runs with
// the system's own shell, without a sandbox; for trying the console out.
func consoleStart(ctx context.Context, id string, args []string, shell bool, out io.Writer) (int, error) {
	argv := args
	if shell {
		if runtime.GOOS == "windows" {
			argv = []string{"cmd.exe", "/C", args[0]}
		} else {
			argv = []string{"/bin/sh", "-c", args[0]}
		}
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
		return cmd.ProcessState.ExitCode(), nil
	case <-ctx.Done():
	}
	if runtime.GOOS == "windows" {
		exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
	}
	cmd.Process.Kill()
	<-done
	return -1, nil
}
