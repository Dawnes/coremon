package agent

// Remote console: one command line from the console popup, run on this
// device. What may run is decided here, never by the master alone:
//   - full (admins): anything through /bin/sh, except the fixed list of
//     forbidden commands below;
//   - read-only: only cd, ls, pwd, uname, uptime and ps, started directly
//     (no shell, plain words only).
// In both modes the account and sudo files (consoleOffLimits) and
// Coremon's own files are hidden from the line, lines naming the first are
// refused, the whole file system is read-only and no signal reaches a
// process outside the line, all in the line's own view only (see
// ConsoleExec). Every line stops after
// proto.ConsoleLimitSec seconds, gets no input and no terminal, and sends at
// most proto.ConsoleMaxOutput bytes of output. cd and pwd are answered here:
// the master keeps the current directory of the session.

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"coremon/internal/proto"
)

// The commands of the read-only mode (first word of the line).
var consoleReadOnlyList = []string{"cd", "ls", "pwd", "uname", "uptime", "ps"}

// Never run from the console, whatever the mode: making, changing or
// removing filesystems, partitions and volumes, wiping disks, switching
// the device off, and starting commands outside the console's limits. A
// prefix ends in "*".
var consoleForbidden = []string{
	"mkfs*", "mke2fs", "mkswap", "mkdosfs", "mkntfs", "mkexfatfs", "mkfs.*",
	"fdisk", "sfdisk", "cfdisk", "gdisk", "sgdisk", "cgdisk", "fixparts", "parted", "partprobe",
	"wipefs", "blkdiscard", "shred", "fsck*", "e2fsck", "tune2fs", "resize2fs", "xfs_repair", "xfs_admin", "debugfs",
	"pvcreate", "pvremove", "pvresize", "vgcreate", "vgremove", "vgextend", "vgreduce",
	"lvcreate", "lvremove", "lvresize", "lvextend", "lvreduce",
	"reboot", "shutdown", "poweroff", "halt",
	"systemd-run", "nsenter",
	"visudo", "vipw", "vigr", // the off-limits files (consoleOffLimitWords)
	// Talking to systemd past systemctl (it would start work outside the
	// console), and scheduling a command for later.
	"busctl", "dbus-send", "gdbus", "machinectl", "at", "batch",
	// The agent's own commands (its files are hidden from the console too).
	"report-lock", "console-exec",
}

// Forbidden when both words appear in the line: the first word, and any
// of the others.
var consoleForbiddenPairs = []struct {
	cmd  string
	args []string
}{
	{"systemctl", []string{"reboot", "poweroff", "halt", "kexec", "soft-reboot"}},
	// systemd writes these itself, outside the console's view of the files,
	// or passes them to every service it starts.
	{"systemctl", []string{"edit", "revert", "link", "set-environment", "unset-environment", "import-environment"}},
	{"zpool", []string{"create", "destroy", "labelclear"}},
	{"mdadm", []string{"--create", "-c", "--zero-superblock"}},
	{"cryptsetup", []string{"luksformat", "erase", "lukserase"}},
	{"btrfs", []string{"resize", "add", "delete", "remove", "balance", "replace", "rescue", "--repair"}},
}

// Stopping, disabling or killing the agent itself.
var consoleAgentVerbs = []string{"stop", "disable", "kill", "mask", "restart", "reload", "try-restart", "reload-or-restart", "pkill", "killall"}

// The only systemctl, service and rc-service actions allowed on the agent's
// own service: looking at it.
var consoleAgentLook = map[string]bool{"status": true, "show": true, "is-active": true, "is-enabled": true, "is-failed": true}

// consoleAgentLine: the line does more than look at the agent's service.
func consoleAgentLine(words, base []string) bool {
	for i, b := range base {
		if b == "systemctl" || b == "service" || b == "rc-service" || b == "rc-update" {
			mentions, verb := false, ""
			for _, w := range words[i+1:] {
				if strings.Contains(w, "coremon") {
					mentions = true
				} else if verb == "" && !strings.HasPrefix(w, "-") {
					verb = w
				}
			}
			if mentions && !consoleAgentLook[verb] {
				return true
			}
		}
	}
	return false
}

// Never read or changed from the console: a line with a word containing
// one of these is refused, and the files themselves are hidden from every
// line (consoleOffLimits).
var consoleOffLimitWords = []string{"passwd", "shadow", "sudoers"}

// consoleWords: every word of a line in lower case, with quotes and
// backslashes removed and shell operators taken as separators, so that
// "m'k'fs", "$(mkfs …)", "a;mkfs" and "sh -c 'mkfs …'" show the word mkfs.
func consoleWords(line string) []string {
	line = strings.ToLower(line)
	line = strings.NewReplacer(`'`, "", `"`, "", `\`, "").Replace(line)
	line = strings.Map(func(r rune) rune {
		if strings.ContainsRune(";|&()`$<>{}!\n\r\t", r) {
			return ' '
		}
		return r
	}, line)
	return strings.Fields(line)
}

// consoleDenied: the line contains a forbidden command or names an
// off-limits file.
func consoleDenied(line string) bool {
	words := consoleWords(line)
	base := make([]string, len(words))
	has := map[string]bool{}
	for i, w := range words {
		base[i] = path.Base(w)
		has[base[i]] = true
		has[w] = true
		for _, o := range consoleOffLimitWords {
			if strings.Contains(w, o) {
				return true
			}
		}
	}
	for i, b := range base {
		for _, f := range consoleForbidden {
			if p, ok := strings.CutSuffix(f, "*"); ok && strings.HasPrefix(b, p) || b == f {
				return true
			}
		}
		// init 0 / init 6, telinit 0 / 6
		if (b == "init" || b == "telinit") && i+1 < len(words) && (words[i+1] == "0" || words[i+1] == "6") {
			return true
		}
	}
	for _, p := range consoleForbiddenPairs {
		if has[p.cmd] {
			for _, a := range p.args {
				if has[a] {
					return true
				}
			}
		}
	}
	if consoleAgentLine(words, base) {
		return true
	}
	for _, w := range words {
		if strings.Contains(w, "coremon") {
			for _, v := range consoleAgentVerbs {
				if has[v] {
					return true
				}
			}
		}
	}
	return false
}

// Characters that make a line need the shell.
const consoleShellChars = ";|&()`$<>{}!\\'\"*?[~\n"

// consoleArgs: what to start for a line in a mode, and whether it goes
// through the shell; nil when it may not run.
func consoleArgs(mode, line string) (args []string, shell bool) {
	line = strings.TrimSpace(line)
	if line == "" || len(line) > proto.ConsoleMaxLine || strings.ContainsRune(line, 0) || consoleDenied(line) {
		return nil, false
	}
	switch mode {
	case proto.ConsoleFull:
		return []string{line}, true
	case proto.ConsoleReadOnly:
		// Without the shell: plain words only.
		if strings.ContainsAny(line, consoleShellChars) {
			return nil, false
		}
		f := strings.Fields(line)
		for _, c := range consoleReadOnlyList {
			if f[0] == c {
				return f, false
			}
		}
	}
	return nil, false
}

// consoleHome: where a session starts.
func consoleHome() string {
	if st, err := os.Stat("/root"); err == nil && st.IsDir() {
		return "/root"
	}
	return "/"
}

// consoleDir: the session's directory if it still exists, else the start.
func consoleDir(cwd string) string {
	if cwd != "" && path.IsAbs(cwd) && path.Clean(cwd) == cwd && !strings.ContainsRune(cwd, 0) {
		if st, err := os.Stat(cwd); err == nil && st.IsDir() {
			return cwd
		}
	}
	return consoleHome()
}

// consoleCd: the directory after "cd args" in cwd, or an error text.
func consoleCd(cwd string, args []string) (string, string) {
	if len(args) > 1 {
		return cwd, "cd: too many arguments\n"
	}
	if len(args) == 0 {
		return consoleHome(), ""
	}
	to := args[0]
	if to == "~" || strings.HasPrefix(to, "~/") {
		to = consoleHome() + to[1:]
	}
	if !path.IsAbs(to) {
		to = path.Join(cwd, to)
	}
	to = path.Clean(to)
	st, err := os.Stat(to)
	switch {
	case err != nil:
		return cwd, "cd: " + args[0] + ": No such directory\n"
	case !st.IsDir():
		return cwd, "cd: " + args[0] + ": Not a directory\n"
	}
	return to, ""
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[@-Z\\-_]`)

// consoleOut: the output of one line, to the master as it comes, at most
// proto.ConsoleMaxOutput bytes.
type consoleOut struct {
	mu      sync.Mutex
	n       int
	clipped bool
	rest    []byte
	send    func(string)
}

func (o *consoleOut) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.clipped {
		return len(p), nil
	}
	// A character split over two writes waits for its other part.
	buf := append(o.rest, p...)
	cut := len(buf)
	for i := len(buf) - 1; i >= 0 && i >= len(buf)-3; i-- {
		if utf8.RuneStart(buf[i]) {
			if !utf8.FullRune(buf[i:]) {
				cut = i
			}
			break
		}
	}
	o.rest = append([]byte(nil), buf[cut:]...)
	s := ansiRe.ReplaceAllString(string(buf[:cut]), "")
	if o.n+len(s) > proto.ConsoleMaxOutput {
		s = s[:proto.ConsoleMaxOutput-o.n]
		o.clipped = true
	}
	o.n += len(s)
	if s != "" {
		o.send(s)
	}
	return len(p), nil
}

// consoleStops: the running lines, to stop one early.
var consoleStops = struct {
	sync.Mutex
	m map[string]context.CancelFunc
}{m: map[string]context.CancelFunc{}}

func consoleStopRun(id string) bool {
	consoleStops.Lock()
	defer consoleStops.Unlock()
	if c := consoleStops.m[id]; c != nil {
		c()
		return true
	}
	return false
}

// console runs one line and says how it ended. Refused lines run nothing.
func (a *Agent) console(ctx context.Context, c proto.Command) proto.ConsoleEnd {
	end := proto.ConsoleEnd{Code: -1}
	var p proto.ConsoleParams
	if json.Unmarshal(c.Params, &p) != nil || a.reportOnly() {
		end.Denied = true
		return end
	}
	args, shell := consoleArgs(p.Mode, p.Line)
	if args == nil {
		end.Denied = true
		return end
	}
	cwd := consoleDir(p.Cwd)
	end.Cwd = cwd
	send := func(s string) { a.out.addRaw(c.ID, s) }
	// cd and pwd on their own are answered here; in a longer line (cd x &&
	// ls) cd lasts for that line only, as with sh -c.
	f := strings.Fields(p.Line)
	plain := !strings.ContainsAny(strings.TrimSpace(p.Line), strings.ReplaceAll(consoleShellChars, "~", ""))
	switch {
	case plain && f[0] == "cd":
		to, msg := consoleCd(cwd, f[1:])
		end.Cwd, end.Code = to, 0
		if msg != "" {
			send(msg)
			end.Code = 1
		}
		return end
	case plain && len(f) == 1 && f[0] == "pwd":
		send(cwd + "\n")
		end.Code = 0
		return end
	}
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	consoleStops.Lock()
	consoleStops.m[c.ID] = cancel
	consoleStops.Unlock()
	defer func() {
		consoleStops.Lock()
		delete(consoleStops.m, c.ID)
		consoleStops.Unlock()
	}()
	out := &consoleOut{send: send}
	limit, stopLimit := context.WithTimeout(run, proto.ConsoleLimitSec*time.Second)
	defer stopLimit()
	code, err := consoleStart(limit, c.ID, cwd, args, shell, out)
	switch {
	case run.Err() != nil && ctx.Err() == nil:
		end.Stopped = true
	case limit.Err() == context.DeadlineExceeded:
		end.Timeout = true
	case err != nil:
		out.Write([]byte(err.Error() + "\n"))
	}
	end.Code = code
	end.Clipped = out.clipped
	return end
}
