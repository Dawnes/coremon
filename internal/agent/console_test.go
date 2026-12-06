package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"coremon/internal/proto"
)

func TestConsoleDenied(t *testing.T) {
	for _, l := range []string{
		"mkfs.ext4 /dev/sdb1", "/sbin/mkfs -t ext4 /dev/sdb", "m'k'fs /dev/sdb", `m\kfs /dev/sdb`, "echo x; mkfs /dev/sdb",
		"ls && wipefs -a /dev/sdb", "$(echo mkswap) /dev/sdb2", "sh -c 'parted /dev/sda rm 1'", "find /dev -exec shred {} +",
		"FDISK /dev/sda", "sgdisk -Z /dev/sda", "lvremove vg/lv", "vgcreate vg /dev/sdb",
		"reboot", "sudo shutdown -h now", "poweroff", "/usr/sbin/halt", "init 0", "telinit 6", "systemctl reboot", "systemctl --force poweroff",
		"zpool destroy tank", "mdadm --create /dev/md0 -l1 -n2 /dev/sda /dev/sdb", "cryptsetup luksFormat /dev/sdb",
		"systemctl stop coremon-agent", "systemctl disable coremon-agent.service", "pkill coremon-agent", "kill $(pidof coremon-agent)",
		"rc-service coremon-agent stop", "systemctl restart coremon-agent",
		"coremon-agent reload", "coremon-agent restart", "coremon-agent stop", "/usr/local/bin/coremon-agent stop",
		"coremon-agent report-lock off", "/usr/local/bin/coremon-agent report-lock on", "report-lock off", "coremon-agent console-exec / sh",
		"systemctl edit coremon-agent", "systemctl revert ssh", "systemctl link /tmp/x.service", "systemctl set-environment LD_PRELOAD=/tmp/x.so",
		"systemctl set-property coremon-agent CPUQuota=1%", "systemctl enable coremon-agent", "service coremon-agent start",
		"busctl call org.freedesktop.systemd1 /org/freedesktop/systemd1 x", "dbus-send --system x", "echo id | at now + 1 minute",
	} {
		if !consoleDenied(l) {
			t.Errorf("%q should be denied", l)
		}
	}
	for _, l := range []string{
		"df -h", "uptime", "ls -la /dev", "systemctl status ssh", "journalctl -u ssh -n 20", "ping -c 3 1.1.1.1",
		"systemctl status coremon-agent", "cat /etc/os-release | head -3", "free -h", "init", "ip addr", "lsblk",
		"coremon-agent version", "ls -l /usr/local/bin/coremon-agent", "systemctl is-active coremon-agent", "service coremon-agent status",
		"systemctl restart ssh", "journalctl -u coremon-agent -n 20",
	} {
		if consoleDenied(l) {
			t.Errorf("%q should be allowed", l)
		}
	}
}

func TestConsoleArgs(t *testing.T) {
	if a, sh := consoleArgs(proto.ConsoleFull, "  df -h | head  "); !sh || len(a) != 1 || a[0] != "df -h | head" {
		t.Errorf("full: %v %v", a, sh)
	}
	if a, sh := consoleArgs(proto.ConsoleFull, "exit 3"); !sh || len(a) != 1 {
		t.Errorf("full, plain words: %v %v", a, sh)
	}
	for _, l := range []string{"ps aux", "ps -ef --forest", "ls -la /var/log", "uname -a", "uptime", "pwd", "cd /tmp", "cd"} {
		if a, sh := consoleArgs(proto.ConsoleReadOnly, l); a == nil || sh {
			t.Errorf("read-only %q: should run directly, got %v %v", l, a, sh)
		}
	}
	for _, c := range []struct{ mode, line string }{
		{proto.ConsoleFull, "mkfs /dev/sdb"}, {proto.ConsoleFull, ""}, {proto.ConsoleFull, strings.Repeat("x", proto.ConsoleMaxLine+1)},
		{proto.ConsoleFull, "cat /etc/shadow"}, {proto.ConsoleReadOnly, "cat /etc/os-release"}, {proto.ConsoleReadOnly, "df -h"},
		{proto.ConsoleReadOnly, "ls; id"}, {proto.ConsoleReadOnly, "ls $(id)"}, {proto.ConsoleReadOnly, "ls /etc/*"}, {proto.ConsoleReadOnly, "ls ~"},
		{proto.ConsoleReadOnly, "ls /etc/sudoers.d"}, {"", "uptime"}, {"list", "uptime"},
	} {
		if a, _ := consoleArgs(c.mode, c.line); a != nil {
			t.Errorf("%s %q: should not run, got %v", c.mode, c.line, a)
		}
	}
}

func TestConsoleOffLimits(t *testing.T) {
	for _, l := range []string{
		"cat /etc/shadow", "cat /etc/'sha'dow", `cat /etc/sha\dow`, "grep root /etc/passwd", "passwd root", "chpasswd",
		"cat /etc/sudoers", "ls /etc/sudoers.d", "visudo", "echo x >> /etc/SUDOERS", "getent shadow", "cp /var/backups/shadow.bak /tmp",
	} {
		if !consoleDenied(l) {
			t.Errorf("%q should be denied", l)
		}
	}
}

func TestConsoleCd(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "file"), nil, 0o644)
	cwd := filepath.ToSlash(dir)
	if to, msg := consoleCd(cwd, []string{"sub"}); msg != "" || to != cwd+"/sub" {
		t.Errorf("cd sub: %q %q", to, msg)
	}
	if to, msg := consoleCd(cwd+"/sub", []string{".."}); msg != "" || to != cwd {
		t.Errorf("cd ..: %q %q", to, msg)
	}
	if to, msg := consoleCd(cwd, []string{"nope"}); msg == "" || to != cwd {
		t.Errorf("cd nope: %q %q", to, msg)
	}
	if to, msg := consoleCd(cwd, []string{"file"}); msg == "" || to != cwd {
		t.Errorf("cd file: %q %q", to, msg)
	}
	if _, msg := consoleCd(cwd, []string{"a", "b"}); msg == "" {
		t.Error("cd a b: no error")
	}
	if to, _ := consoleCd(cwd, nil); to != consoleHome() {
		t.Errorf("cd: %q", to)
	}
	if runtime.GOOS != "windows" && (consoleDir(cwd) != cwd || consoleDir(cwd+"/gone") != consoleHome() || consoleDir("rel") != consoleHome()) {
		t.Error("consoleDir")
	}
}
func TestConsoleOut(t *testing.T) {
	var got strings.Builder
	o := &consoleOut{send: func(s string) { got.WriteString(s) }}
	o.Write([]byte("\x1b[1;31mred\x1b[0m text\n"))
	if got.String() != "red text\n" {
		t.Errorf("colours not removed: %q", got.String())
	}
	e := []byte("é\n")
	o.Write(e[:1])
	o.Write(e[1:])
	if got.String() != "red text\né\n" {
		t.Errorf("split character lost: %q", got.String())
	}
	o.Write([]byte(strings.Repeat("y", proto.ConsoleMaxOutput)))
	if !o.clipped || got.Len() != proto.ConsoleMaxOutput {
		t.Errorf("not clipped at the limit: %d", got.Len())
	}
}
