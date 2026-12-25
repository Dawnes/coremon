package agent

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// runFilter does what the kernel does with the filter, for one call.
func runFilter(t *testing.T, arch, nr, arg0 uint32) uint32 {
	f := consoleFilter(consoleAsk)
	var acc uint32
	for i := 0; i < len(f); i++ {
		in, yes := f[i], false
		switch in.Code {
		case 0x20:
			acc = map[uint32]uint32{0: nr, 4: arch, 16: arg0}[in.K]
			continue
		case 0x06:
			return in.K
		case 0x15:
			yes = acc == in.K
		case 0x35:
			yes = acc >= in.K
		case 0x45:
			yes = acc&in.K != 0
		}
		if yes {
			i += int(in.Jt)
		} else {
			i += int(in.Jf)
		}
	}
	t.Fatal("the filter ends without an answer")
	return 0
}

func TestConsoleFilter(t *testing.T) {
	const allow, eperm, enosys = 0x7fff0000, 0x00050000 | uint32(syscall.EPERM), 0x00050000 | uint32(syscall.ENOSYS)
	for _, a := range consoleArches {
		for _, c := range []struct{ nr, arg, want uint32 }{
			{a.clone, 0x11, allow}, {a.clone, 0x20000011, allow}, // a plain fork, and the one of ConsoleExec
			{a.clone, 0x10000011, eperm}, {a.clone, 0x30000011, eperm}, {a.clone, 0x00020011, eperm},
			{a.deny[0], 0, eperm}, {a.deny[len(a.deny)-1], 0, eperm}, {442, 0, eperm}, {435, 0, enosys}, {425, 0, enosys},
			{3, 0, allow}, {4, 0, allow}, {63, 0, allow}, {a.getpid, 0, consoleAsk},
		} {
			if got := runFilter(t, a.audit, c.nr, c.arg); got != c.want {
				t.Errorf("%x: call %d (%x): %x, want %x", a.audit, c.nr, c.arg, got, c.want)
			}
		}
	}
	if runFilter(t, 0xC000003E, 0x40000001, 0) != enosys || runFilter(t, 1, 1, 0) != eperm {
		t.Error("x32 or an unknown architecture gets through")
	}
}

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "console-exec" {
		ConsoleExec(os.Args[2:])
	}
	os.Exit(m.Run())
}

// A line must never wait for itself: with one CPU, and with Go collecting
// garbage all the time.
func TestConsoleNeverHangs(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	for _, env := range []string{"X=1", "GOMAXPROCS=1", "GOGC=1"} {
		for range 40 {
			ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			cmd := exec.CommandContext(ctx, os.Args[0], "console-exec", "/", "/bin/sh", "-c", "echo hello; ps aux | grep -c .")
			cmd.Env = append(os.Environ(), env)
			out, _ := cmd.CombinedOutput()
			late := ctx.Err() != nil
			stop()
			if strings.Contains(string(out), "console:") {
				t.Skip("no console here: " + string(out))
			}
			if late || !strings.HasPrefix(string(out), "hello\n") || strings.Contains(string(out), "error") {
				t.Fatalf("%s: late %v, %q", env, late, out)
			}
		}
	}
}

// The real thing, as root: a console line and what it can still open.
func TestConsoleProtected(t *testing.T) {

	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	run := func(line string) string {
		out, _ := exec.Command(os.Args[0], "console-exec", "/", "/bin/sh", "-c", line).CombinedOutput()
		return strings.TrimSpace(string(out))
	}
	if out := run("echo works"); out != "works" {
		t.Skip("no console here: " + out)
	}
	if out := run("ls /dev | tr '\\n' ' '"); out != "fd full null random shm stderr stdin stdout tty urandom zero" {
		t.Errorf("/dev: %q", out)
	}
	if out := run("find / -xdev -type b 2>/dev/null; find /dev /run -type b; echo x >/dev/null && head -c 4 /dev/zero | wc -c"); out != "4" {
		t.Errorf("disks, null and zero: %q", out)
	}
	for _, l := range []string{"ps aux", "true; ps -ef", "ps aux | cat", "ps", "(ps -e; true) | cat"} {
		if out := run(l); !strings.Contains(out, "PID") || strings.Contains(out, "error") {
			t.Errorf("%s: %q", l, out)
		}
	}
	// Every other program gets its own number, and still reaches only itself.
	if out := run("[ $(sh -c 'echo $$') -lt 50 ] && echo own; sleep 9 & kill $! && wait $! 2>/dev/null; echo $?; kill -0 " + strconv.Itoa(os.Getpid()) + " 2>/dev/null || echo unreachable"); strings.Replace(out, "Terminated\n", "", 1) != "own\n143\nunreachable" {
		t.Errorf("numbers and kill: %q", out)
	}
	// A root process without rights: ps still shows it, its files are shut.
	bare := exec.Command("setpriv", "--bounding-set=-all", "--inh-caps=-all", "sleep", "20")
	if bare.Start() == nil {
		defer bare.Wait()
		defer bare.Process.Kill()
		time.Sleep(300 * time.Millisecond)
		p := "/proc/" + strconv.Itoa(bare.Process.Pid)
		if out := run("cat " + p + "/comm; ls -d " + p + "/root/dev " + p + "/fd " + p + "/task " + p + "/cwd/ 2>/dev/null"); out != "sleep" {
			t.Errorf("a root process without rights: %q", out)
		}
	}
	for _, l := range []string{"setpriv --reuid=1 true", "unshare -U true", "unshare -m true", "mknod /tmp/d b 8 0", "mount -t tmpfs x /mnt", "ls /proc/$PPID/root/", "ls /proc/1/root/"} {
		if out := run(l + " >/dev/null 2>&1 && echo open || echo shut"); out != "shut" {
			t.Errorf("%s: %q", l, out)
		}
	}
}

func TestConsolePid(t *testing.T) {
	st := func(name string) string {
		return "Name:\t" + name + "\nTgid:\t812\nPid:\t815\nNStgid:\t812\t3\nNSpid:\t815\t4\n"
	}
	if consolePid(st("ps")) != 812 || consolePid(st("sh")) != 3 || consolePid("") != 0 {
		t.Error("wrong process number")
	}
}
