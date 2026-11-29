package agent

// The status and last log lines of one failed service, only when an
// administrator asks for them on the master (CmdUnitLog): nothing of it is
// sent otherwise. Only a unit in this device's own failed list now is
// answered for, by fixed commands without a shell.

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// unitKey: a unit name as the master shows it: the master drops shell and
// markup characters, such as the backslash of systemd's \x2d escapes.
func unitKey(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune("<>\"'`$\\;|&", r) || unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

var unitNameRe = regexp.MustCompile(`^[A-Za-z0-9:_.@\\-]{1,256}$`)

// failedUnit: the unit of the failed list that the master means, or "".
func failedUnit(want string, failed []string) string {
	for _, n := range failed {
		if want != "" && unitKey(n) == want && unitNameRe.MatchString(n) && !strings.HasPrefix(n, "-") {
			return n
		}
	}
	return ""
}

func notFailed(want string) error {
	return fmt.Errorf("%s is not in the failed services of this device now", clipStr(want, 128))
}

const maxUnitLogPart = 32 << 10

// clipHead keeps the start of s, clipTail the end (whole lines).
func clipHead(s string) string {
	if len(s) <= maxUnitLogPart {
		return s
	}
	s = s[:maxUnitLogPart]
	if i := strings.LastIndexByte(s, '\n'); i > 0 {
		s = s[:i]
	}
	return s + "\n[…]"
}

func clipTail(s string) string {
	if len(s) <= maxUnitLogPart {
		return s
	}
	s = s[len(s)-maxUnitLogPart:]
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	return "[…]\n" + s
}

// lastLinesWith: the last n lines of text that mention name.
func lastLinesWith(text, name string, n int) string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, name) {
			out = append(out, l)
		}
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return strings.Join(out, "\n")
}
