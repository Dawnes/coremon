package probe

import "testing"

func TestParseNBStat(t *testing.T) {
	m := make([]byte, 12)
	m[7] = 1 // one answer
	m = append(m, 32)
	for i := 0; i < 32; i++ {
		m = append(m, 'A')
	}
	m = append(m, 0, 0, 0x21, 0, 1, 0, 0, 0, 0, 0, 0)
	m = append(m, 2) // two names
	entry := func(name string, suffix byte, group bool) []byte {
		e := []byte(name + "               ")[:15]
		flags := byte(0)
		if group {
			flags = 0x80
		}
		return append(e, suffix, flags, 0)
	}
	m = append(m, entry("WORKGROUP", 0, true)...)
	m = append(m, entry("LASERPRINTER", 0, false)...)
	if n := parseNBStat(m); n != "LASERPRINTER" {
		t.Errorf("got %q", n)
	}
	if n := parseNBStat(m[:20]); n != "" {
		t.Errorf("cut answer: %q", n)
	}
}
