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
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"coremon/internal/proto"
)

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

// A console line looks, it never changes the device: in its own view every
// file system is read-only (so nothing can be planted that runs later
// outside the console), /run with the sockets of systemd, D-Bus and other
// root services is covered (consoleRunKeep stays readable), and it gets an
// empty /tmp, /var/tmp and /dev/shm of its own, gone when the line ends. It
// runs in its own process namespace: ps shows every process, kill reaches
// none outside the line.
var consoleScratch = []string{"/tmp", "/var/tmp", "/dev/shm"}

// What stays readable in /run: the journal, who is logged in, and the DNS
// settings (the target of /etc/resolv.conf is added when it is in /run).
var consoleRunKeep = []string{"/run/log", "/run/utmp"}

// The capabilities a console line runs without, so that it cannot undo
// the hiding (mount), look past it (another process's view of the files,
// raw disks, kernel memory), load kernel code, or cut the device off.
var consoleDropCaps = []uintptr{
	2,  // CAP_DAC_READ_SEARCH (open_by_handle_at)
	7,  // CAP_SETUID (the /proc files of another user's processes)
	12, // CAP_NET_ADMIN (routes, firewall, interfaces)
	16, // CAP_SYS_MODULE
	17, // CAP_SYS_RAWIO
	19, // CAP_SYS_PTRACE (/proc/<pid>/root, nsenter)
	21, // CAP_SYS_ADMIN (mount, umount, setns)
	22, // CAP_SYS_BOOT
	25, // CAP_SYS_TIME (the clock)
	27, // CAP_MKNOD
}

// The whole /dev of a console line, by the numbers their devices always have.
var (
	consoleDevKeep = []string{"/dev/null", "/dev/zero", "/dev/full", "/dev/random", "/dev/urandom", "/dev/tty"}
	consoleDevNums = map[uint64]bool{1<<8 | 3: true, 1<<8 | 5: true, 1<<8 | 7: true, 1<<8 | 8: true, 1<<8 | 9: true, 5 << 8: true}
)

const consoleRunDir = "/run/coremon-console"

var unitSafeRe = regexp.MustCompile(`[^A-Za-z0-9_-]`)

func consoleSandbox() bool {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false
	}
	_, err := exec.LookPath("systemd-run")
	return err == nil
}

// ConsoleExec runs one console line, in two processes. The first gives the
// line its own view of the device, passes its output on and answers its
// getpid calls (consolePids). The second, consoleLine, takes the limits and
// becomes the command. The first must not have the limits itself: Go calls
// getpid too, and would then wait for its own answer.
func ConsoleExec(args []string) {
	// Namespaces, the directory and capabilities belong to the thread that
	// starts the command.
	runtime.LockOSThread()
	if len(args) > 0 && args[0] == consoleLineArg {
		consoleLine(args[1:])
	}
	if len(args) < 2 {
		consoleFail(errors.New("nothing to run"))
	}
	if err := consoleHide(); err != nil {
		consoleFail(err)
	}
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		consoleFail(err)
	}
	theirs := os.NewFile(uintptr(pair[1]), "line")
	cmd := exec.Command("/proc/self/exe", append([]string{"console-exec", consoleLineArg}, args...)...)
	cmd.ExtraFiles = []*os.File{theirs}
	// The line is process 1 of a new process namespace: what it starts ends
	// with it, and no signal reaches the agent or anything else outside
	// (pidfds too are refused across namespaces). /proc stays the
	// device's, so ps shows every process.
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWPID}
	w := &consoleLimited{w: os.Stdout, n: consoleExecMax}
	cmd.Stdout, cmd.Stderr = w, w
	cmd.WaitDelay = time.Second // something left running in the background
	if err := cmd.Start(); err != nil {
		consoleFail(err)
	}
	theirs.Close()
	go consolePids(pair[0])
	cmd.Wait()
	code := cmd.ProcessState.ExitCode()
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		code = 128 + int(ws.Signal())
	}
	os.Exit(code)
}

const (
	consoleLineArg  = "--line"
	consoleLineSock = 3
)

func consoleFail(err error) {
	fmt.Fprintln(os.Stderr, "console:", err)
	os.Exit(126)
}

func consoleLine(args []string) {
	if len(args) < 2 {
		consoleFail(errors.New("nothing to run"))
	}
	// Extra layers: a kernel without them still runs the line.
	consoleLimitCalls(consoleLineSock)
	consoleLimitReach()
	syscall.Close(consoleLineSock)
	if err := consoleLimitCaps(); err != nil {
		consoleFail(err)
	}
	if os.Chdir(args[0]) != nil {
		os.Chdir("/")
	}
	bin, err := exec.LookPath(args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: command not found\n", args[1])
		os.Exit(127)
	}
	err = syscall.Exec(bin, args[1:], os.Environ())
	fmt.Fprintf(os.Stderr, "%s: %v\n", args[1], err)
	os.Exit(126)
}

const consoleExecMax = 4 * proto.ConsoleMaxOutput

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
	keep := append([]string{}, consoleRunKeep...)
	if real, err := filepath.EvalSymlinks("/etc/resolv.conf"); err == nil && strings.HasPrefix(real, "/run/") {
		keep = append(keep, filepath.Dir(real))
	}
	if err := consoleCoverDir("/run", keep); err != nil {
		return fmt.Errorf("covering /run: %w", err)
	}
	if err := consoleOwnDev(); err != nil {
		return fmt.Errorf("hiding the disks: %w", err)
	}
	if err := consoleAllReadOnly(); err != nil {
		return err
	}
	if err := consoleCoverProcs(); err != nil {
		return fmt.Errorf("hiding the disks: %w", err)
	}
	for _, d := range consoleScratch {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			continue
		}
		if err := syscall.Mount("tmpfs", d, "tmpfs", syscall.MS_NOSUID|syscall.MS_NODEV, "mode=1777,size=64m"); err != nil {
			return fmt.Errorf("empty %s: %w", d, err)
		}
	}
	return nil
}

// consoleOwnDev gives the line a /dev without disks or other hardware.
func consoleOwnDev() error {
	if err := consoleCoverDir("/dev", consoleDevKeep); err != nil {
		return err
	}
	for name, to := range map[string]string{"fd": "/proc/self/fd", "stdin": "/proc/self/fd/0", "stdout": "/proc/self/fd/1", "stderr": "/proc/self/fd/2"} {
		if err := os.Symlink(to, "/dev/"+name); err != nil {
			return err
		}
	}
	return os.Mkdir("/dev/shm", 0o755)
}

func consoleCoverDir(dir string, keep []string) error {
	type held struct {
		path string
		fd   int
		dir  bool
	}
	var hold []held
	defer func() {
		for _, h := range hold {
			syscall.Close(h.fd)
		}
	}()
	for _, p := range keep {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		fd, err := syscall.Open(p, 0x200000|syscall.O_CLOEXEC, 0) // O_PATH
		if err != nil {
			return err
		}
		hold = append(hold, held{p, fd, st.IsDir()})
	}
	if err := syscall.Mount("tmpfs", dir, "tmpfs", syscall.MS_NOSUID|syscall.MS_NODEV|syscall.MS_NOEXEC, "mode=0755,size=1m"); err != nil {
		return err
	}
	for _, h := range hold {
		if err := os.MkdirAll(filepath.Dir(h.path), 0o755); err != nil {
			return err
		}
		if h.dir {
			err := os.Mkdir(h.path, 0o755)
			if err != nil && !os.IsExist(err) {
				return err
			}
		} else if f, err := os.Create(h.path); err == nil {
			f.Close()
		} else {
			return err
		}
		if err := syscall.Mount("/proc/self/fd/"+strconv.Itoa(h.fd), h.path, "", syscall.MS_BIND|syscall.MS_REC, ""); err != nil {
			return err
		}
	}
	return nil
}

// What ps shows of a process.
var consoleProcKeep = []string{"stat", "statm", "status", "cmdline", "comm", "cgroup"}

// consoleCoverProcs closes the way to the device's own files and /dev through
// /proc/<pid>/root, cwd and fd. The kernel refuses it for a process with a
// right the line does not have; a root process without any is covered here,
// with what ps shows left in place. A thread also has a /proc/<tid>, not
// listed but there.
func consoleCoverProcs() error {
	tasks, err := filepath.Glob("/proc/[0-9]*/task/[0-9]*")
	if err != nil {
		return err
	}
	for _, t := range tasks {
		if !consoleOpenProc(t) {
			continue
		}
		pid, tid := strings.Split(t, "/")[2], filepath.Base(t)
		dir := "/proc/" + pid
		if tid == pid {
			var keep []string
			for _, f := range consoleProcKeep {
				keep = append(keep, dir+"/"+f)
			}
			err = consoleCoverDir(dir, keep)
		} else if err = syscall.Mount("/dev/shm", "/proc/"+tid, "", syscall.MS_BIND, ""); err == nil {
			if _, e := os.Stat(dir + "/task"); e == nil {
				err = syscall.Mount("/dev/shm", dir+"/task", "", syscall.MS_BIND, "")
			}
		}
		if err != nil && consoleOpenProc("/proc/"+tid) {
			return err
		}
	}
	return nil
}

func consoleOpenProc(dir string) bool {
	b, err := os.ReadFile(dir + "/status")
	if err != nil {
		return false // ended, or covered
	}
	root, open := false, false
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		switch {
		case len(f) >= 4 && f[0] == "Uid:":
			root = f[1] == "0" && f[2] == "0" && f[3] == "0"
		case len(f) == 2 && f[0] == "CapPrm:":
			has, err := strconv.ParseUint(f[1], 16, 64)
			open = err == nil
			for _, c := range consoleDropCaps {
				open = open && has&(1<<c) == 0
			}
		}
	}
	return root && open
}

func consoleAllReadOnly() error {
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 6 {
			continue
		}
		mp, opts := consoleUnescape(f[4]), f[5]
		if strings.Contains(line, " - proc ") && !strings.HasPrefix(mp+"/", "/proc/") {
			if _, err := os.Stat(mp); err == nil { // a second /proc, without the covers
				if err := consoleCover(mp, true); err != nil {
					return fmt.Errorf("protecting %s: %w", mp, err)
				}
			}
			continue
		}
		if consoleRemountRO(mp, opts) == nil {
			continue
		}
		if mp == "/" {
			return errors.New("the file system cannot be made read-only for the console")
		}
		st, err := os.Stat(mp)
		if err != nil {
			continue // not reachable from here (under a cover)
		}
		if err := consoleCover(mp, st.IsDir()); err != nil {
			return fmt.Errorf("protecting %s: %w", mp, err)
		}
	}
	return nil
}

func consoleRemountRO(mp, opts string) error {
	// Read-only does not stop writing to a disk through its device file;
	// nodev keeps every device file from opening, wherever it is.
	flags := uintptr(syscall.MS_BIND | syscall.MS_REMOUNT | syscall.MS_RDONLY | syscall.MS_NODEV)
	// Only these can be one of our device files. Not asked of any other: a
	// network share that is gone would never answer.
	ours := slices.Contains(consoleDevKeep, mp) || slices.Contains(consoleOffLimits, mp)
	var st syscall.Stat_t
	if ours && syscall.Lstat(mp, &st) == nil && st.Mode&syscall.S_IFMT == syscall.S_IFCHR && consoleDevNums[uint64(st.Rdev)] {
		flags &^= syscall.MS_NODEV
	}
	atime := false
	for _, o := range strings.Split(opts, ",") {
		switch o {
		case "nosuid":
			flags |= syscall.MS_NOSUID
		case "nodev":
			flags |= syscall.MS_NODEV // may not be taken away in a container
		case "noexec":
			flags |= syscall.MS_NOEXEC
		case "noatime":
			flags, atime = flags|syscall.MS_NOATIME, true
		case "relatime":
			flags, atime = flags|syscall.MS_RELATIME, true
		case "nodiratime":
			flags |= syscall.MS_NODIRATIME
		}
	}
	if !atime {
		flags |= syscall.MS_STRICTATIME
	}
	return syscall.Mount("", mp, "", flags, "")
}

func consoleUnescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func consoleCover(p string, dir bool) error {
	if dir {
		return syscall.Mount("tmpfs", p, "tmpfs", syscall.MS_RDONLY|syscall.MS_NOSUID|syscall.MS_NODEV|syscall.MS_NOEXEC, "size=4k,mode=0500")
	}
	return syscall.Mount("/dev/null", p, "", syscall.MS_BIND, "")
}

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
		cmd.Stdout, cmd.Stderr = &msg, &msg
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
