package agent

// Remote console: one command line from the console popup, run on this
// device. What may run is decided here, never by the master alone:
//   - full access: anything through /bin/sh, except the fixed list of
//     forbidden commands below;
//   - allowed list / read-only list: only those commands, started directly
//     (no shell). Both lists are empty for now: nothing runs.
// Every line stops after proto.ConsoleLimitSec seconds, gets no input and no
// terminal, and sends at most proto.ConsoleMaxOutput bytes of output. On a
// systemd system it also runs without access to disks (consoleStart).

import (
	"context"
	"encoding/json"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"coremon/internal/proto"
)

// The commands allowed without full access (first word of the line), per
// mode. Empty for now.
var (
	consoleAllowList    = []string{}
	consoleReadOnlyList = []string{}
)

// Never run from the console, whatever the mode: making or removing
// filesystems, partitions and volumes, wiping disks, and switching the
// device off. A prefix ends in "*".
var consoleForbidden = []string{
	"mkfs*", "mke2fs", "mkswap", "mkdosfs", "mkntfs", "mkexfatfs", "mkfs.*",
	"fdisk", "sfdisk", "cfdisk", "gdisk", "sgdisk", "cgdisk", "fixparts", "parted",
	"wipefs", "blkdiscard", "shred",
	"pvcreate", "pvremove", "vgcreate", "vgremove", "lvcreate", "lvremove",
	"reboot", "shutdown", "poweroff", "halt",
}

// Forbidden when both words appear in the line: the first word, and any
// of the others.
var consoleForbiddenPairs = []struct {
	cmd  string
	args []string
}{
	{"systemctl", []string{"reboot", "poweroff", "halt", "kexec", "soft-reboot"}},
	{"zpool", []string{"create", "destroy", "labelclear"}},
	{"mdadm", []string{"--create", "-c", "--zero-superblock"}},
	{"cryptsetup", []string{"luksformat", "erase", "lukserase"}},
}

// Stopping, disabling or killing the agent itself.
var consoleAgentVerbs = []string{"stop", "disable", "kill", "mask", "restart", "try-restart", "reload-or-restart", "pkill", "killall"}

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

// consoleDenied: the line contains a forbidden command.
func consoleDenied(line string) bool {
	words := consoleWords(line)
	base := make([]string, len(words))
	has := map[string]bool{}
	for i, w := range words {
		base[i] = path.Base(w)
		has[base[i]] = true
		has[w] = true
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

// consoleArgs: what to start for a line in a mode, and whether it goes
// through the shell; nil when it may not run.
func consoleArgs(mode, line string) (args []string, shell bool) {
	line = strings.TrimSpace(line)
	if line == "" || len(line) > proto.ConsoleMaxLine || strings.ContainsRune(line, 0) || consoleDenied(line) {
		return nil, false
	}
	var list []string
	switch mode {
	case proto.ConsoleFull:
		return []string{line}, true
	case proto.ConsoleList:
		list = consoleAllowList
	case proto.ConsoleReadOnly:
		list = consoleReadOnlyList
	default:
		return nil, false
	}
	// Without the shell: plain words only.
	if strings.ContainsAny(line, ";|&()`$<>{}!\\'\"*?~\n") {
		return nil, false
	}
	f := strings.Fields(line)
	for _, c := range list {
		if f[0] == c {
			return f, false
		}
	}
	return nil, false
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
	out := &consoleOut{send: func(s string) { a.out.addRaw(c.ID, s) }}
	limit, stopLimit := context.WithTimeout(run, proto.ConsoleLimitSec*time.Second)
	defer stopLimit()
	code, err := consoleStart(limit, c.ID, args, shell, out)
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
