package agent

import (
	"strings"
	"testing"
)

// Only a unit of the device's own failed list is answered for, matched by
// the name the master shows (without the backslash of \x2d escapes).
func TestFailedUnit(t *testing.T) {
	failed := []string{`quotaon@srv-dev\x2ddisk.service`, "kdump.service", "-evil.service", "a;b.service"}
	for want, got := range map[string]string{
		"quotaon@srv-devx2ddisk.service": `quotaon@srv-dev\x2ddisk.service`,
		"kdump.service":                  "kdump.service",
		"sshd.service":                   "",
		"":                               "",
		"-evil.service":                  "",
		"ab.service":                     "",
	} {
		if g := failedUnit(want, failed); g != got {
			t.Errorf("failedUnit(%q) = %q, want %q", want, g, got)
		}
	}
	long := strings.Repeat("x\n", 40<<10)
	if s := clipTail(long); len(s) > maxUnitLogPart+8 || !strings.HasPrefix(s, "[…]\n") {
		t.Error("clipTail")
	}
	if s := clipHead(long); len(s) > maxUnitLogPart+8 || !strings.HasSuffix(s, "\n[…]") {
		t.Error("clipHead")
	}
	if l := lastLinesWith("a x\nb\nc x\nd x", "x", 2); l != "c x\nd x" {
		t.Errorf("lastLinesWith: %q", l)
	}
}
