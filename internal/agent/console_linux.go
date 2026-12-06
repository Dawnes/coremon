package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"coremon/internal/proto"
)

// The environment of a console line: no colours, no pager, no terminal.
var consoleEnv = []string{"TERM=dumb", "PAGER=cat", "SYSTEMD_PAGER=", "SYSTEMD_COLORS=0", "NO_COLOR=1", "LC_ALL=C.UTF-8",
	"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root"}

// The files no console line may read or change, even an admin's: hidden
// by ConsoleExec. Missing ones are skipped.
var consoleOffLimits = []string{
	"/etc/passwd", "/etc/passwd-", "/etc/shadow", "/etc/shadow-", "/etc/gshadow", "/etc/gshadow-",
	"/etc/sudoers", "/etc/sudoers.d", "/etc/security/opasswd",
	"/var/backups/passwd.bak", "/var/backups/shadow.bak", "/var/backups/gshadow.bak",
}

// Coremon's own files (config with the report-only lock, mode, agent key):
// hidden from every console line, so the console cannot change how the
// agent behaves.
var consoleHiddenDirs = []string{"/etc/coremon", "/var/lib/coremon"}

// Read-only for a console line (only in its own view of the files): the
// agent program, and where services and scheduled jobs are defined, so
// that nothing can be planted that runs later outside the console. A "*"
// is a file name pattern. Missing ones are skipped.
var consoleReadOnly = []string{
	"/usr/local/bin/coremon-agent",
	"/etc/systemd", "/run/systemd", "/lib/systemd", "/usr/lib/systemd", "/usr/local/lib/systemd",
	"/etc/init.d", "/etc/conf.d", "/etc/runlevels", "/etc/local.d",
	"/etc/cron*", "/etc/anacrontab", "/etc/periodic", "/var/spool/cron", "/var/spool/at", "/var/spool/anacron",
}

// The capabilities a console line runs without, so that it cannot undo
// the hiding (mount), look past it (another process's view of the files,
// raw disks, kernel memory) or load kernel code.
var consoleDropCaps = []uintptr{
	2,  // CAP_DAC_READ_SEARCH (open_by_handle_at)
	16, // CAP_SYS_MODULE
	17, // CAP_SYS_RAWIO
	19, // CAP_SYS_PTRACE (/proc/<pid>/root, nsenter)
	21, // CAP_SYS_ADMIN (mount, umount, setns)
	22, // CAP_SYS_BOOT
	27, // CAP_MKNOD
}

const consoleRunDir = "/run/coremon-console"

var unitSafeRe = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// consoleSandbox: systemd can run the line as a temporary unit.
func consoleSandbox() bool {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false
	}
	_, err := exec.LookPath("systemd-run")
	return err == nil
}

// ConsoleExec ("coremon-agent console-exec DIR COMMAND…") is the last step
// before a console line runs, as root: it hides the off-limits files in a
// mount namespace of its own, gives up the capabilities that could get
// around that, goes to DIR and runs COMMAND, passing on at most
// consoleExecMax bytes of its output. It never returns (it exits with the
// command's exit code); when the hiding fails, nothing runs.
func ConsoleExec(args []string) {
	// Namespaces, the directory and capabilities belong to the thread that
	// starts the command.
	runtime.LockOSThread()
	fail := func(err error) {
		fmt.Fprintln(os.Stderr, "console:", err)
		os.Exit(126)
	}
	if len(args) < 2 {
		fail(errors.New("nothing to run"))
	}
	if err := consoleHide(); err != nil {
		fail(err)
	}
	if err := consoleLimitCaps(); err != nil {
		fail(err)
	}
	if os.Chdir(args[0]) != nil {
		os.Chdir("/")
	}
	bin, err := exec.LookPath(args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: command not found\n", args[1])
		os.Exit(127)
	}
	cmd := exec.Command(bin)
	cmd.Args = args[1:]
	w := &consoleLimited{w: os.Stdout, n: consoleExecMax}
	cmd.Stdout, cmd.Stderr = w, w
	cmd.WaitDelay = time.Second // something left running in the background
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", args[1], err)
		os.Exit(126)
	}
	cmd.Wait()
	code := cmd.ProcessState.ExitCode()
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		code = 128 + int(ws.Signal())
	}
	os.Exit(code)
}

// The most output ConsoleExec passes on: the console shows less (it also
// drops terminal codes), the rest is not kept anywhere.
const consoleExecMax = 4 * proto.ConsoleMaxOutput

// consoleLimited passes on the first n bytes and drops the rest.
type consoleLimited struct {
	mu sync.Mutex
	w  io.Writer
	n  int
}

func (l *consoleLimited) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.n > 0 {
		q := p[:min(len(p), l.n)]
		l.n -= len(q)
		l.w.Write(q)
	}
	return len(p), nil
}

// consoleHide covers the off-limits files with an empty, read-only one in
// a new mount namespace, seen only by this process and what it starts.
func consoleHide() error {
	if err := syscall.Unshare(syscall.CLONE_NEWNS); err != nil {
		return fmt.Errorf("mount namespace: %w", err)
	}
	if err := syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""); err != nil {
		return fmt.Errorf("mount namespace: %w", err)
	}
	for _, f := range consoleOffLimits {
		st, err := os.Stat(f)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if st.IsDir() {
			err = syscall.Mount("tmpfs", f, "tmpfs", syscall.MS_RDONLY|syscall.MS_NOSUID|syscall.MS_NODEV|syscall.MS_NOEXEC, "size=4k,mode=0500")
		} else {
			err = syscall.Mount("/dev/null", f, "", syscall.MS_BIND, "")
			if err == nil {
				// Best effort: in a container the remount may be refused;
				// writes then go nowhere.
				syscall.Mount("", f, "", syscall.MS_BIND|syscall.MS_REMOUNT|syscall.MS_RDONLY, "")
			}
		}
		if err != nil {
			return fmt.Errorf("hiding %s: %w", f, err)
		}
	}
	for _, d := range consoleHiddenDirs {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			continue
		}
		if err := consoleCover(d, true); err != nil {
			return fmt.Errorf("hiding %s: %w", d, err)
		}
	}
	return consoleMakeReadOnly()
}

// consoleCover hides a directory behind an empty read-only one, or a file
// behind /dev/null.
func consoleCover(p string, dir bool) error {
	if dir {
		return syscall.Mount("tmpfs", p, "tmpfs", syscall.MS_RDONLY|syscall.MS_NOSUID|syscall.MS_NODEV|syscall.MS_NOEXEC, "size=4k,mode=0500")
	}
	return syscall.Mount("/dev/null", p, "", syscall.MS_BIND, "")
}

// consoleMakeReadOnly makes the consoleReadOnly paths (and the running
// agent program) read-only in this mount namespace. Where that is refused
// (some containers) the path is hidden instead: never left writable.
func consoleMakeReadOnly() error {
	paths := []string{}
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, exe)
	}
	for _, p := range consoleReadOnly {
		if strings.Contains(p, "*") {
			m, _ := filepath.Glob(p)
			paths = append(paths, m...)
		} else {
			paths = append(paths, p)
		}
	}
	done := map[string]bool{}
	for _, p := range paths {
		real, err := filepath.EvalSymlinks(p)
		if err != nil || done[real] {
			continue // missing, or the same place as one already done (/lib → /usr/lib)
		}
		done[real] = true
		st, err := os.Stat(real)
		if err != nil {
			continue
		}
		if consoleBindReadOnly(real) == nil {
			continue
		}
		if err := consoleCover(real, st.IsDir()); err != nil {
			return fmt.Errorf("protecting %s: %w", real, err)
		}
	}
	return nil
}

// consoleBindReadOnly mounts p over itself and makes that mount read-only.
// The remount keeps the flags the place already has: in a container they
// are locked and a remount without them is refused.
func consoleBindReadOnly(p string) error {
	if err := syscall.Mount(p, p, "", syscall.MS_BIND|syscall.MS_REC, ""); err != nil {
		return err
	}
	var sf syscall.Statfs_t
	if err := syscall.Statfs(p, &sf); err != nil {
		return err
	}
	flags := uintptr(syscall.MS_BIND | syscall.MS_REMOUNT | syscall.MS_RDONLY)
	for st, ms := range map[int64]uintptr{2: syscall.MS_NOSUID, 4: syscall.MS_NODEV, 8: syscall.MS_NOEXEC,
		1024: syscall.MS_NOATIME, 2048: syscall.MS_NODIRATIME, 4096: syscall.MS_RELATIME} {
		if int64(sf.Flags)&st != 0 {
			flags |= ms
		}
	}
	return syscall.Mount("", p, "", flags, "")
}

// consoleLimitCaps takes consoleDropCaps out of every capability set the
// command could get them from after exec.
func consoleLimitCaps() error {
	const prCapbsetDrop, prCapAmbient, prCapAmbientClearAll = 24, 47, 4
	for _, c := range consoleDropCaps {
		if _, _, e := syscall.RawSyscall(syscall.SYS_PRCTL, prCapbsetDrop, c, 0); e != 0 && e != syscall.EINVAL {
			return fmt.Errorf("capabilities: %w", e)
		}
	}
	syscall.RawSyscall6(syscall.SYS_PRCTL, prCapAmbient, prCapAmbientClearAll, 0, 0, 0, 0) // EINVAL before Linux 4.3
	hdr := struct {
		version uint32
		pid     int32
	}{0x20080522, 0}
	var data [2]struct{ effective, permitted, inheritable uint32 }
	if _, _, e := syscall.RawSyscall(syscall.SYS_CAPGET, uintptr(unsafe.Pointer(&hdr)), uintptr(unsafe.Pointer(&data[0])), 0); e != 0 {
		return fmt.Errorf("capabilities: %w", e)
	}
	for _, c := range consoleDropCaps {
		data[c/32].inheritable &^= 1 << (c % 32)
	}
	if _, _, e := syscall.RawSyscall(syscall.SYS_CAPSET, uintptr(unsafe.Pointer(&hdr)), uintptr(unsafe.Pointer(&data[0])), 0); e != 0 {
		return fmt.Errorf("capabilities: %w", e)
	}
	return nil
}

// consoleStart runs one console line in cwd through ConsoleExec, sending
// its output to out; the exit code, -1 when it did not end by itself.
// With systemd it runs as a temporary unit with a private /dev and
// RuntimeMaxSec as a backstop; its output goes to a file systemd opens
// (passing a pipe is refused under SELinux), read here as it grows.
// Without systemd it runs in its own process group, killed as a whole.
func consoleStart(ctx context.Context, id, cwd string, args []string, shell bool, out io.Writer) (int, error) {
	self, err := os.Executable()
	if err != nil {
		return -1, err
	}
	argv := []string{self, "console-exec", cwd}
	if shell {
		argv = append(argv, "/bin/sh", "-c", args[0])
	} else {
		argv = append(argv, args...)
	}
	unit, file := "", ""
	var cmd *exec.Cmd
	var msg bytes.Buffer
	if consoleSandbox() {
		unit = "coremon-console-" + unitSafeRe.ReplaceAllString(id, "")
		if err := os.MkdirAll(consoleRunDir, 0o700); err != nil {
			return -1, err
		}
		os.Chmod(consoleRunDir, 0o700)
		file = filepath.Join(consoleRunDir, unit+".out")
		os.Remove(file)
		defer os.Remove(file)
		sr := []string{"--quiet", "--wait", "--collect", "--service-type=exec", "--unit=" + unit,
			"-p", "StandardOutput=truncate:" + file, "-p", "StandardError=inherit",
			"-p", "PrivateDevices=yes", "-p", "RuntimeMaxSec=" + strconv.Itoa(proto.ConsoleLimitSec+3), "-p", "KillMode=control-group",
			"-p", "TimeoutStopSec=2"}
		for _, e := range consoleEnv {
			sr = append(sr, "--setenv="+e)
		}
		cmd = exec.Command("systemd-run", append(append(sr, "--"), argv...)...)
		cmd.Stdout, cmd.Stderr = &msg, &msg // systemd-run's own messages
	} else {
		cmd = exec.Command(argv[0], argv[1:]...)
		cmd.Env = consoleEnv
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Stdout, cmd.Stderr = out, out
	}
	cmd.Stdin = nil // /dev/null: interactive programs end instead of waiting
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	stopTail := make(chan struct{})
	tailed := make(chan struct{})
	if file != "" {
		go consoleTail(file, out, stopTail, tailed)
	} else {
		close(tailed)
	}
	// finish: the rest of the output, then systemd-run's own messages.
	finish := func(ended bool) {
		close(stopTail)
		<-tailed
		if s := strings.TrimSpace(msg.String()); ended && s != "" {
			out.Write([]byte(s + "\n"))
		}
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		finish(true)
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
		finish(false)
		return -1, errors.New("the command did not end after it was killed")
	}
	finish(true)
	return -1, nil
}

// consoleTail sends what is added to file to out, until stop (and then
// what is left); the file appears once the unit starts.
func consoleTail(file string, out io.Writer, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	var f *os.File
	defer func() {
		if f != nil {
			f.Close()
		}
	}()
	buf := make([]byte, 32<<10)
	read := func() {
		if f == nil {
			if f, _ = os.Open(file); f == nil {
				return
			}
		}
		for {
			n, _ := f.Read(buf)
			if n == 0 {
				return
			}
			out.Write(buf[:n])
		}
	}
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			read()
			return
		case <-t.C:
			read()
		}
	}
}
