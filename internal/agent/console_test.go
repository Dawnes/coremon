package agent

import (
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
	} {
		if !consoleDenied(l) {
			t.Errorf("%q should be denied", l)
		}
	}
	for _, l := range []string{
		"df -h", "uptime", "ls -la /dev", "systemctl status ssh", "journalctl -u ssh -n 20", "ping -c 3 1.1.1.1",
		"systemctl status coremon-agent", "cat /etc/os-release | head -3", "free -h", "init", "ip addr", "lsblk",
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
	for _, c := range []struct{ mode, line string }{
		{proto.ConsoleFull, "mkfs /dev/sdb"}, {proto.ConsoleFull, ""}, {proto.ConsoleFull, strings.Repeat("x", proto.ConsoleMaxLine+1)},
		{proto.ConsoleList, "df -h"}, {proto.ConsoleReadOnly, "uptime"}, {"", "uptime"}, {"other", "uptime"},
	} {
		if a, _ := consoleArgs(c.mode, c.line); a != nil {
			t.Errorf("%s %q: should not run, got %v", c.mode, c.line, a)
		}
	}
	// The lists, once they have commands: plain words only, started directly.
	consoleAllowList = []string{"df"}
	defer func() { consoleAllowList = []string{} }()
	if a, sh := consoleArgs(proto.ConsoleList, "df -h"); sh || len(a) != 2 || a[0] != "df" {
		t.Errorf("list: %v %v", a, sh)
	}
	for _, l := range []string{"df -h; ls", "df $(id)", "uptime"} {
		if a, _ := consoleArgs(proto.ConsoleList, l); a != nil {
			t.Errorf("list %q: should not run", l)
		}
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
