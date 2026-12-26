package receiver

import (
	"fmt"

	"coremon/internal/rcvproto"
)

// The words of the health bar, the same as on the website.

type Part struct {
	Text string
	Kind string // red, amber, unr, maint, violet, ink or grey
}

type Fact struct {
	Icon  string // updates, reboot or net
	Parts []Part
}

func plural(n int, w string) string {
	if n == 1 {
		return "1 " + w
	}
	return fmt.Sprintf("%d %ss", n, w)
}

func HealthHead(h rcvproto.Health) string {
	switch {
	case h.Total == 0:
		return "No devices to check yet"
	case h.OK == h.Total && h.Total > 1:
		return fmt.Sprintf("All %d devices OK", h.Total)
	}
	return fmt.Sprintf("%d of %s OK", h.OK, plural(h.Total, "device"))
}

func HealthNotes(h rcvproto.Health) []Part {
	var out []Part
	for _, x := range []struct {
		n          int
		word, kind string
	}{{h.Down, "down", "red"}, {h.Problem, "problem", "red"}, {h.Attention, "attention", "amber"},
		{h.Unreachable, "unreachable", "unr"}, {h.Maint, "in maintenance", "maint"}, {h.Unknown, "unknown", "grey"}} {
		if x.n > 0 {
			out = append(out, Part{fmt.Sprintf("%d %s", x.n, x.word), x.kind})
		}
	}
	return out
}

func HealthFacts(h rcvproto.Health) []Fact {
	upd := []Part{{"No updates", "grey"}}
	if h.Updates > 0 {
		upd = []Part{{plural(h.Updates, "update"), "amber"}}
		if h.Security > 0 {
			upd = append(upd, Part{fmt.Sprintf("%d security", h.Security), "red"})
		}
	}
	boot := Part{"No reboots needed", "grey"}
	if h.Reboots > 0 {
		boot = Part{plural(h.Reboots, "reboot") + " required", "violet"}
	}
	out := []Fact{{"updates", upd}, {"reboot", []Part{boot}}}
	net, ok := map[string]Part{"ok": {"online", "ink"}, "partial": {"partly online", "amber"}, "down": {"offline", "red"}, "wait": {"waiting", "grey"}}[h.NetState]
	if h.Net != "" && ok {
		out = append(out, Fact{"net", []Part{{h.Net + " " + net.Text, net.Kind}}})
	}
	return out
}
