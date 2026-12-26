package master

import (
	"cmp"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"coremon/internal/proto"
)

// apTips: devices that call themselves an access point. Not those with an
// agent, as any computer with a Wi-Fi card can do that.
func (s *Server) apTips(p places, now time.Time) (out []viaTip) {
	seen := map[string]bool{}
	look := func(n *proto.Neighbor) {
		id := p.neighbor(n)
		w := s.wire(id)
		if n.Gone || w == nil || w.IsAP || seen[id] || s.st.st.Agents[id] != nil || !slices.Contains(n.Types, "access point") {
			return
		}
		seen[id] = true
		out = append(out, viaTip{Key: tipAP + "|" + id, Kind: tipAP, Device: s.devRefOf(id), Why: "LLDP says it is an access point."})
	}
	for _, a := range s.st.st.Agents {
		if a.Status == StatusPending {
			continue
		}
		for i := range a.Neighbors {
			look(&a.Neighbors[i])
		}
	}
	if len(s.st.st.SNMP) == 0 {
		return out
	}
	p.mac = s.macOwners(p).dev
	for id := range s.st.st.SNMP {
		st := s.snmpData(id)
		if st.data == nil || now.Sub(st.okAt) > s.snmpFresh() {
			continue
		}
		for _, x := range st.data.Ports {
			for i := range x.Neighbors {
				look(&x.Neighbors[i])
			}
		}
	}
	return out
}

type apView struct {
	SNMP    bool          `json:"snmp"` // a switch is read
	Switch  *devRef       `json:"switch,omitempty"`
	Port    string        `json:"port,omitempty"`
	ReadAt  int64         `json:"read_at,omitempty"`
	Others  []string      `json:"others,omitempty"` // on the same port, but not behind it
	Devices []snmpPortDev `json:"devices"`
}

// behindAP: what a switch sees on the port of the access point. Its Wi-Fi
// clients are there too, but so is everything else on that cable. Of several
// switches the nearest one counts: it sees the fewest others there.
func (s *Server) behindAP(id string) apView {
	v := apView{SNMP: len(s.st.st.SNMP) > 0 && !s.st.st.Settings.SNMPOff, Devices: []snmpPortDev{}}
	if w := s.wire(id); !v.SNMP || w == nil || !w.IsAP {
		return v
	}
	p := s.viaPlaces()
	o, me := s.macOwners(p), ownMACs()
	p.mac = o.dev
	under := func(dev string) bool {
		return dev == id || slices.ContainsFunc(s.viaChain(dev), func(r devRef) bool { return r.ID == id })
	}
	// A device can be known by what it says in LLDP only.
	owner := func(x *swPort, m string) string {
		dev := cmp.Or(o.host[m], o.dev[m])
		for i := range x.Neighbors {
			if n := &x.Neighbors[i]; dev == "" && n.Chassis == m {
				dev = p.neighbor(n)
			}
		}
		return dev
	}
	var port *swPort
	for _, sw := range slices.Sorted(maps.Keys(s.st.st.SNMP)) {
		st := s.snmpData(sw)
		if _, err := s.snmpDev(sw); err != nil || sw == id || st.data == nil {
			continue
		}
		x := p.seenOn(st.data, o, id)
		if up, _ := s.uplink(&p, st.data, o, sw); x == nil || x == up {
			continue
		}
		others := map[string]bool{}
		for _, m := range x.MACs {
			dev := owner(x, m)
			if ref := s.devRefOf(dev); ref != nil && !under(dev) {
				others[ref.Name] = true
			} else if ref == nil && me[m] {
				others["the master"] = true
			}
		}
		for i := range x.Neighbors {
			n := &x.Neighbors[i]
			dev := p.neighbor(n)
			if ref := s.devRefOf(dev); ref != nil && !under(dev) {
				others[ref.Name] = true
			} else if ref == nil && !n.Other {
				others[neighbor{*n}.label()] = true
			}
		}
		if port != nil && cmp.Or(cmp.Compare(len(others), len(v.Others)), cmp.Compare(len(x.MACs), len(port.MACs))) >= 0 {
			continue
		}
		port = x
		v.Switch, v.Port, v.ReadAt, v.Others = s.devRefOf(sw), x.Name, st.okAt.Unix(), slices.Sorted(maps.Keys(others))
	}
	if port == nil || len(v.Others) > 0 {
		return v
	}
	seen := map[string]bool{id: true}
	for _, m := range port.MACs {
		dev := owner(port, m)
		if ref := s.devRefOf(dev); ref != nil {
			if !seen[dev] {
				seen[dev] = true
				v.Devices = append(v.Devices, snmpPortDev{ID: ref.ID, Name: ref.Name, IP: o.ip[m], MAC: m})
			}
			continue
		}
		v.Devices = append(v.Devices, snmpPortDev{MAC: m, IP: o.ip[m], Name: o.name[m], Vendor: s.ouiVendor(m)})
	}
	slices.SortFunc(v.Devices, func(a, b snmpPortDev) int {
		rank := func(d snmpPortDev) int {
			switch {
			case d.ID != "":
				return 0
			case d.Name != "":
				return 1
			case d.IP != "":
				return 2
			}
			return 3
		}
		return cmp.Or(cmp.Compare(rank(a), rank(b)), strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(len(a.IP), len(b.IP)), strings.Compare(a.IP, b.IP), strings.Compare(a.MAC, b.MAC))
	})
	return v
}

func (s *Server) handleBehindAP(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	writeJSON(w, s.behindAP(r.PathValue("id")))
}
