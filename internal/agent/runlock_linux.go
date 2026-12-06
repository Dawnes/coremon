package agent

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The running agent holds a lock on this file; the system frees it when the
// process ends, also after a crash. The file holds "PID start-time".
const runLockPath = "/run/coremon-agent.lock"

// takeRunLock makes sure this is the only agent running; the lock lasts
// until the process ends.
func takeRunLock() error {
	if on, pid, _ := runState(); on {
		return &AlreadyRunning{PID: pid}
	}
	f, err := os.OpenFile(runLockPath, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return errors.New("Run this as root, e.g. sudo coremon-agent")
		}
		return fmt.Errorf("lock file %s: %w", runLockPath, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		_, pid, _ := runState()
		return &AlreadyRunning{PID: pid}
	}
	f.Truncate(0)
	f.WriteAt([]byte(fmt.Sprintf("%d %d\n", os.Getpid(), time.Now().Unix())), 0)
	runLockFile = f // kept open (and locked) for the life of the process
	return nil
}

var runLockFile *os.File

// runState: whether an agent holds the lock, with its PID and start time.
// Works without root.
func runState() (on bool, pid int, since int64) {
	f, err := os.Open(runLockPath)
	if err != nil {
		return false, 0, 0
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) == nil {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		return false, 0, 0
	}
	b := make([]byte, 64)
	n, _ := f.Read(b)
	fs := strings.Fields(string(b[:n]))
	if len(fs) >= 2 {
		pid, _ = strconv.Atoi(fs[0])
		since, _ = strconv.ParseInt(fs[1], 10, 64)
	}
	return true, pid, since
}
