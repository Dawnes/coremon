package master

// Suggestions for "Connected via", from the guests of Proxmox hosts, from
// the switches that agents hear (LLDP) and from switches read over SNMP. An admin accepts or ignores each one:
// a wrong link would hold back alerts. When in doubt, nothing is suggested.

import (
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"coremon/internal/proto"
)

const (
	tipLink   = "link"   // connect Device via To
	tipNew    = "new"    // a switch that is not in Coremon yet
	tipUnsure = "unsure" // several switches on one network card
	tipMark   = "switch" // Device is a switch, but not marked as one
	tipAP     = "ap"     // the same for an access point

	maxIgnoredTips = 1000
)

type viaTip struct {
	Key     string   `json:"key"`
	Kind    string   `json:"kind"`
	Device  *devRef  `json:"device,omitempty"`
	To      *devRef  `json:"to,omitempty"`
	Now     *devRef  `json:"now,omitempty"`
	Why     string   `json:"why,omitempty"`
	Name    string   `json:"name,omitempty"`
	IPs     []string `json:"ips,omitempty"`
	Devices []devRef `json:"devices,omitempty"`
	Port    string   `json:"port,omitempty"` // on To
	NowPort string   `json:"now_port,omitempty"`
	Marks   bool     `json:"marks,omitempty"` // accepting marks To as a switch

	heard *proto.Neighbor
	seen  *swPort // on To, read over SNMP
}

// places finds devices by address, network card and name. Something that fits
// more than one device fits none.
type places struct{ ip, mac, name map[string]string }

func (s *Server) viaPlaces() places {
	p := places{map[string]string{}, map[string]string{}, map[string]string{}}
	add := func(m map[string]string, k, id string) {
		if k = strings.ToLower(strings.TrimSpace(k)); k == "" {
			return
		}
		if old, ok := m[k]; ok && old != id {
			id = ""
		}
		m[k] = id
	}
	for _, a := range s.st.st.Agents {
		if a.Status == StatusPending {
			continue
		}
		for _, ip := range a.Facts.IPs {
			add(p.ip, canonIP(ip), a.ID)
		}
		if a.Facts.NIC != nil {
			add(p.mac, a.Facts.NIC.MAC, a.ID)
		}
		add(p.name, a.Name, a.ID)
		add(p.name, a.Facts.Hostname, a.ID)
	}
	for _, d := range s.st.st.Locals {
		add(p.ip, canonIP(d.Address), d.ID)
		add(p.ip, d.Resolved, d.ID)
		add(p.name, d.Name, d.ID)
		add(p.mac, d.FollowMAC, d.ID)
	}
	for _, v := range s.st.st.Virtuals {
		if v.Special == "" {
			add(p.name, v.Name, v.ID)
		}
	}
	return p
}

func (p places) neighbor(n *proto.Neighbor) string {
	for _, ip := range n.IPs {
		if id := p.ip[ip]; id != "" {
			return id
		}
	}
	if id := p.mac[n.Chassis]; id != "" {
		return id
	}
	return p.name[strings.ToLower(n.Name)]
}

func (s *Server) viaTips() []viaTip {
	p := s.viaPlaces()
	links := map[string]*viaTip{}
	link := func(id, to, why string, heard *proto.Neighbor) {
		if t, ok := links[id]; ok {
			if t != nil && t.To.ID != to {
				links[id] = nil // two hosts claim it
			}
			return
		}
		links[id] = &viaTip{Key: id + "|" + to, Kind: tipLink, Device: s.devRefOf(id), To: s.devRefOf(to), Why: why, heard: heard}
	}

	guest := map[string]bool{}
	for _, h := range s.st.st.Agents {
		if h.Status == StatusPending || h.Guests == nil || h.Guests.Error != "" {
			continue
		}
		for i := range h.Guests.Guests {
			g := &h.Guests.Guests[i]
			if g.Template {
				continue
			}
			id, same := "", "MAC address"
			for _, m := range g.MACs {
				if id = p.mac[m]; id != "" {
					break
				}
			}
			if id == "" && g.Status == "running" {
				same = "IP address"
				for _, ip := range g.IPs {
					// An agent is known by its network card: addresses like
					// 172.17.0.1 are on every Docker host.
					if x := p.ip[canonIP(ip)]; s.st.st.Locals[x] != nil {
						id = x
						break
					}
				}
			}
			if id != "" && id != h.ID {
				guest[id] = true
				link(id, h.ID, fmt.Sprintf("%s has the same %s.", guestSvcName(g), same), nil)
			}
		}
	}

	out := []viaTip{}
	unknown := map[string]*viaTip{}
	for _, a := range s.st.st.Agents {
		if a.Status == StatusPending || guest[a.ID] {
			continue
		}
		heard := a.uplinks()
		if len(heard) == 0 {
			continue
		}
		n := heard[0]
		if len(heard) > 1 {
			var names []string
			for _, x := range heard {
				names = append(names, x.label())
			}
			sort.Strings(names)
			out = append(out, viaTip{Key: a.ID + "|" + tipUnsure, Kind: tipUnsure, Device: s.devRefOf(a.ID),
				Why: fmt.Sprintf("It hears %d devices: %s.", len(names), clip(strings.Join(names, ", "), 300))})
			continue
		}
		to := p.neighbor(&n.Neighbor)
		if to == "" {
			t := unknown[n.Chassis]
			if t == nil {
				t = &viaTip{Key: tipNew + "|" + n.Chassis, Kind: tipNew, Name: n.label(), IPs: n.IPs}
				unknown[n.Chassis] = t
			}
			t.Devices = append(t.Devices, *s.devRefOf(a.ID))
			continue
		}
		if b := s.st.st.Agents[to]; to == a.ID || (b != nil && b.hears(p, a.ID)) {
			continue
		}
		port := n.Port
		if n.PortDesc != "" && n.PortDesc != n.Port {
			port += " (" + n.PortDesc + ")"
		}
		link(a.ID, to, fmt.Sprintf("Its network card %s is on port %s.", n.Iface, port), &n.Neighbor)
	}

	for _, f := range s.snmpFinds(p, time.Now()) {
		if guest[f.dev] {
			continue
		}
		link(f.dev, f.sw, f.why, nil)
		if t := links[f.dev]; t != nil {
			t.seen = f.port
		}
	}

	marked := map[string]bool{}
	for id, t := range links {
		if t == nil || t.Device == nil || t.To == nil {
			continue
		}
		via := s.viaOf(id)
		if t.heard != nil {
			t.Marks = !s.isSwitch(t.To.ID) && s.looksSwitch(t.To.ID, t.heard)
			if t.Marks || s.isSwitch(t.To.ID) {
				t.Port = lldpPort(t.heard)
			}
		}
		if t.seen != nil {
			t.Port = t.seen.Name
		}
		if s.linked(id, t.To.ID, guest[id]) {
			now := s.wire(id).ViaPort
			if via != t.To.ID || t.Port == "" || t.Marks || (t.heard != nil && onPort(t.heard, now)) || (t.seen != nil && t.seen.is(now)) {
				continue
			}
			t.Key += "|" + t.Port
			t.NowPort = now
			out = append(out, *t)
			continue
		}
		if _, err := s.checkVia(id, t.To.ID); err != nil {
			continue
		}
		if via != "" {
			t.Now = s.devRefOf(via)
		}
		out = append(out, *t)
		if t.Marks && !slices.Contains(s.st.st.IgnoredTips, t.Key) {
			marked[t.To.ID] = true
		}
	}
	for _, a := range s.st.st.Agents {
		if a.Status == StatusPending || guest[a.ID] {
			continue
		}
		for i := range a.Neighbors {
			n := &a.Neighbors[i]
			id := p.neighbor(n)
			if n.Gone || marked[id] || s.isSwitch(id) || !s.looksSwitch(id, n) {
				continue
			}
			marked[id] = true
			out = append(out, viaTip{Key: tipMark + "|" + id, Kind: tipMark, Device: s.devRefOf(id), Why: "LLDP says it is a switch."})
		}
	}
	out = append(out, s.apTips(p, time.Now())...)
	for _, t := range unknown {
		slices.SortFunc(t.Devices, func(a, b devRef) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
		out = append(out, *t)
	}
	order := map[string]string{tipLink: "0", tipMark: "1", tipAP: "1", tipNew: "2", tipUnsure: "3"}
	sortKey := func(t viaTip) string {
		name := t.Name
		if t.Device != nil {
			name = t.Device.Name
		}
		return order[t.Kind] + strings.ToLower(name) + "|" + t.Key
	}
	sort.Slice(out, func(i, j int) bool { return sortKey(out[i]) < sortKey(out[j]) })
	return out
}

// linked: a guest can be behind another guest, such as a router. A switch is
// heard directly: only a virtual device can be in between.
func (s *Server) linked(id, to string, guest bool) bool {
	for _, r := range s.viaChain(id) {
		if r.ID == to {
			return true
		}
		if !guest && !s.isPlainVirtual(r.ID) {
			return false
		}
	}
	return false
}

// openTips: without the ignored ones.
func (s *Server) openTips() (open []viaTip, ignored int) {
	open = []viaTip{}
	for _, t := range s.viaTips() {
		if slices.Contains(s.st.st.IgnoredTips, t.Key) {
			ignored++
		} else {
			open = append(open, t)
		}
	}
	return open, ignored
}

// tipLinks counts what can be accepted, not the notices.
func (s *Server) tipLinks() (n int) {
	open, _ := s.openTips()
	for _, t := range open {
		if t.Kind == tipLink {
			n++
		}
	}
	return n
}

type neighbor struct{ proto.Neighbor }

func (n neighbor) label() string {
	switch {
	case n.Name != "":
		return n.Name
	case len(n.IPs) > 0:
		return n.IPs[0]
	}
	return n.Chassis
}

// uplinks: the switches heard on the card of the default route. Another card
// can be on a storage network, for example.
func (a *Agent) uplinks() (out []neighbor) {
	nic := a.Facts.NIC
	if nic == nil || nic.Virtual {
		return nil
	}
	seen := map[string]bool{}
	for _, n := range a.Neighbors {
		if !n.Other && !n.Gone && (n.Iface == nic.Phys || n.Iface == nic.Iface) && !seen[n.Chassis] {
			seen[n.Chassis] = true
			out = append(out, neighbor{n})
		}
	}
	return out
}

func (a *Agent) hears(p places, id string) bool {
	return slices.ContainsFunc(a.Neighbors, func(n proto.Neighbor) bool { return !n.Gone && p.neighbor(&n) == id })
}

func (s *Server) dropTips(id string) {
	s.st.st.IgnoredTips = slices.DeleteFunc(s.st.st.IgnoredTips, func(k string) bool { return slices.Contains(strings.Split(k, "|"), id) })
}

func (s *Server) linkVia(id, via string) {
	switch {
	case s.st.st.Locals[id] != nil:
		s.st.st.Locals[id].Via = via
	case s.st.st.Agents[id] != nil:
		s.st.st.Agents[id].Via = via
	}
}

func (s *Server) handleViaTips(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	open, ignored := s.openTips()
	writeJSON(w, map[string]any{"tips": open, "ignored": ignored})
}

func (s *Server) handleViaAccept(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Keys []string `json:"keys"`
	}
	if !readJSON(w, r, &req, 256<<10) {
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	open, _ := s.openTips()
	n := 0
	for _, t := range open {
		if !slices.Contains(req.Keys, t.Key) {
			continue
		}
		if t.Kind == tipMark {
			s.markSwitch(r, *t.Device)
			n++
		}
		if t.Kind == tipAP {
			s.markAP(r, *t.Device)
			n++
		}
		if t.Kind != tipLink {
			continue
		}
		via, err := s.checkVia(t.Device.ID, t.To.ID) // an earlier one can make it a loop
		if err != nil {
			continue
		}
		if t.Marks && !s.isSwitch(via) {
			s.markSwitch(r, *t.To)
		}
		old := s.viaOf(t.Device.ID)
		wire, err := s.newWire(*s.wire(t.Device.ID), old, via, wireReq{ViaPort: &t.Port})
		if err != nil {
			continue
		}
		var changes []string
		if via != old {
			changes = append(changes, "connected via "+s.viaName(old)+" \u2192 "+t.To.Name)
		}
		s.linkVia(t.Device.ID, via)
		changes = append(changes, s.setWire(t.Device.ID, wire)...)
		s.audit.add(auditEntry{Actor: actor(r), IP: clientIP(r), Action: "device.via_changed", Agent: t.Device.ID, Target: t.Device.Name,
			Detail: strings.Join(changes, "; ") + " (suggestion accepted)"})
		n++
	}
	if n == 0 {
		http.Error(w, "this suggestion no longer applies", http.StatusConflict)
		return
	}
	s.st.markDirty()
	s.markChecks()
	writeJSON(w, map[string]int{"accepted": n})
}

func (s *Server) markSwitch(r *http.Request, d devRef) {
	w := *s.wire(d.ID)
	w.IsSwitch = true
	s.audit.add(auditEntry{Actor: actor(r), IP: clientIP(r), Action: "device.switch_marked", Agent: d.ID, Target: d.Name,
		Detail: strings.Join(s.setWire(d.ID, w), "; ") + " (suggestion accepted)"})
}

func (s *Server) markAP(r *http.Request, d devRef) {
	w := *s.wire(d.ID)
	w.IsAP = true
	s.audit.add(auditEntry{Actor: actor(r), IP: clientIP(r), Action: "device.ap_marked", Agent: d.ID, Target: d.Name,
		Detail: strings.Join(s.setWire(d.ID, w), "; ") + " (suggestion accepted)"})
}

func (s *Server) handleViaIgnore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key     string `json:"key"`
		Restore bool   `json:"restore"`
	}
	if !readJSON(w, r, &req, 4096) {
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	if req.Restore {
		s.st.st.IgnoredTips = nil
	} else {
		open, _ := s.openTips()
		if !slices.ContainsFunc(open, func(t viaTip) bool { return t.Key == req.Key }) {
			http.Error(w, "this suggestion no longer applies", http.StatusConflict)
			return
		}
		if len(s.st.st.IgnoredTips) >= maxIgnoredTips {
			s.st.st.IgnoredTips = s.st.st.IgnoredTips[1:]
		}
		s.st.st.IgnoredTips = append(s.st.st.IgnoredTips, req.Key)
	}
	s.st.markDirty()
	writeJSON(w, map[string]bool{"ok": true})
}
