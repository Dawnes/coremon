package agent

import (
	"testing"
	"time"
)

func TestOwnCPU(t *testing.T) {
	stat := "usage_usec 501215991\nuser_usec 329429340\nsystem_usec 171786650\n"
	if d, ok := parseCPUStat(stat); !ok || d != 501215991*time.Microsecond {
		t.Errorf("cpu.stat: %v %v", d, ok)
	}
	for _, bad := range []string{"", "user_usec 5\n", "usage_usec x\n"} {
		if _, ok := parseCPUStat(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	var o ownCPU
	t0 := time.Now()
	if _, ok := o.next(time.Hour, t0, 2); ok {
		t.Error("a percentage from one reading")
	}
	if p, ok := o.next(time.Hour+42*time.Second, t0.Add(time.Minute), 2); !ok || p < 34.99 || p > 35.01 {
		t.Errorf("42 s of 2 cores in a minute: %v %v", p, ok)
	}
	if p, ok := o.next(2*time.Hour, t0.Add(2*time.Minute), 2); !ok || p != 100 {
		t.Errorf("over all cores: %v %v", p, ok)
	}
	if _, ok := o.next(time.Second, t0.Add(3*time.Minute), 2); ok {
		t.Error("a counter that started again gave a percentage")
	}
	if p, ok := o.next(7*time.Second, t0.Add(4*time.Minute), 1); !ok || p != 10 {
		t.Errorf("after the restart: %v %v", p, ok)
	}
	for v, want := range map[string]bool{"lxc": true, "docker": true, "kvm": false, "none": false, "unknown": false, "wsl": false} {
		if isContainer(v) != want {
			t.Errorf("%s: container %v", v, !want)
		}
	}
}
