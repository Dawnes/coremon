package master

// The change log of the network scan (Network → Matrix): per subnet the last
// netLogMax changes, kept in netscan.json and in backups.

import (
	"net"
	"sort"
)

const netLogMax = 15

// netEvent: one change. Kind: found, lost, back, gone (forgotten after the
// keep time), moved (forgotten: its MAC answers at To) or first (the first
// scan of the subnet, Count addresses found).
type netEvent struct {
	At   int64  `json:"at"`
	Kind string `json:"kind"`
	IP   string `json:"ip,omitempty"`
	Name string `json:"name,omitempty"`
	MAC  string `json:"mac,omitempty"` // to show the device's current name later
	// Vendor: filled in for the website only, when there is no name.
	Vendor string `json:"vendor,omitempty"`
	To     string `json:"to,omitempty"`
	Count  int    `json:"count,omitempty"`
}

var netKindOrder = map[string]int{"moved": 0, "found": 1, "back": 2, "lost": 3, "gone": 4}

type netSub struct {
	cidr string
	n    *net.IPNet
	on   bool
}

// netEvents collects the changes of one scan round.
type netEvents struct {
	now  int64
	subs []netSub
	got  map[string][]netEvent
}

func newNetEvents(cfg NetScanSettings, now int64) *netEvents {
	e := &netEvents{now: now, got: map[string][]netEvent{}}
	for _, sn := range cfg.Subnets {
		if n, err := parseNetSubnet(sn.CIDR); err == nil {
			e.subs = append(e.subs, netSub{sn.CIDR, n, sn.On})
		}
	}
	return e
}

func (e *netEvents) subnetOf(ip string) string {
	x := net.ParseIP(ip)
	for _, s := range e.subs {
		if x != nil && s.n.Contains(x) {
			return s.cidr
		}
	}
	return ""
}

func (e *netEvents) add(kind string, h *netHost, name, to string) {
	if c := e.subnetOf(h.IP); c != "" {
		e.got[c] = append(e.got[c], netEvent{At: e.now, Kind: kind, IP: h.IP, Name: name, MAC: h.MAC, To: to})
	}
}

// commit adds the round's changes to the logs. A scanned subnet without a log
// yet gets one line for its first scan instead of a line per address.
// Caller holds s.net.mu.
func (e *netEvents) commit(f *netScanFile, answered map[string]bool) {
	if f.Log == nil {
		f.Log = map[string][]netEvent{}
	}
	for _, s := range e.subs {
		if _, ok := f.Log[s.cidr]; !ok {
			if !s.on {
				continue
			}
			n := 0
			for ip := range answered {
				if x := net.ParseIP(ip); x != nil && s.n.Contains(x) {
					n++
				}
			}
			f.Log[s.cidr] = []netEvent{{At: e.now, Kind: "first", Count: n}}
			continue
		}
		got := e.got[s.cidr]
		sort.SliceStable(got, func(i, j int) bool {
			if a, b := netKindOrder[got[i].Kind], netKindOrder[got[j].Kind]; a != b {
				return a < b
			}
			return ipToU32(net.ParseIP(got[i].IP).To4()) < ipToU32(net.ParseIP(got[j].IP).To4())
		})
		l := append(f.Log[s.cidr], got...)
		if len(l) > netLogMax {
			l = l[len(l)-netLogMax:]
		}
		f.Log[s.cidr] = l
	}
}

// netLabel: the best name of a host for the log ("" when it has none).
func netLabel(h *netHost, own map[string]bool, m netMatch, macs map[string]*netMAC) string {
	switch {
	case own[h.IP]:
		return "Coremon master"
	case m.byIP[h.IP].Name != "":
		return m.name(m.byIP[h.IP])
	case h.MAC != "" && m.byMAC[h.MAC].Name != "":
		return m.name(m.byMAC[h.MAC])
	case h.MAC != "" && macs[h.MAC] != nil && macs[h.MAC].Name != "":
		return macs[h.MAC].Name
	case h.Note != "":
		return h.Note
	case h.DNS != "":
		return h.DNS
	}
	return h.Local
}
