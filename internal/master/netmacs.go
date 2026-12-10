package master

// Network → MAC Addresses: every MAC address the scan saw (only on subnets
// the master sits in: routers hide the MAC addresses of routed ones), whether
// it belongs to a Coremon device, and whether an admin marked it as known.
// Kept in netscan.json; one not seen for ForgetDays is forgotten, except a
// Coremon device's.

import (
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"
)

// macRound records the MAC addresses that answered and forgets old ones.
// Caller holds s.net.mu.
func (s *Server) macRound(cfg NetScanSettings, answered map[string]bool, match netMatch, now int64) {
	if s.net.f.MACs == nil {
		s.net.f.MACs = map[string]*netMAC{}
	}
	ips := make([]string, 0, len(answered))
	for ip := range answered {
		ips = append(ips, ip)
	}
	// Highest address first, so a MAC at several addresses keeps the lowest.
	sort.Slice(ips, func(i, j int) bool { return ipToU32(net.ParseIP(ips[i]).To4()) > ipToU32(net.ParseIP(ips[j]).To4()) })
	for _, ip := range ips {
		h := s.net.f.Hosts[ip]
		if h == nil || h.MAC == "" {
			continue
		}
		m := s.net.f.MACs[h.MAC]
		if m == nil {
			m = &netMAC{MAC: h.MAC, First: now}
			s.net.f.MACs[h.MAC] = m
		}
		m.IP, m.Last = ip, now
	}
	forget := int64(cfg.ForgetDays) * 86400
	for mac, m := range s.net.f.MACs {
		if now-m.Last > forget && !macIsDevice(match, m) {
			delete(s.net.f.MACs, mac)
		}
	}
}

func macIsDevice(match netMatch, m *netMAC) bool {
	_, byMAC := match.byMAC[m.MAC]
	_, byIP := match.byIP[m.IP]
	return byMAC || byIP
}

type netMACView struct {
	MAC      string  `json:"mac"`
	IP       string  `json:"ip"`
	First    int64   `json:"first"`
	Last     int64   `json:"last"`
	Online   bool    `json:"online"`
	Status   string  `json:"status"` // device, known, unknown
	Private  bool    `json:"private,omitempty"`
	Name     string  `json:"name,omitempty"`
	NameFrom string  `json:"name_from,omitempty"`
	Vendor   string  `json:"vendor,omitempty"`
	Device   *devRef `json:"device,omitempty"`
	KnownBy  string  `json:"known_by,omitempty"`
	KnownAt  int64   `json:"known_at,omitempty"`
}

// macViews: the MAC list for the website. hosts: the address views of
// handleNetwork (for the current name).
func (s *Server) macViews(hosts []netHostView, m netMatch, own map[string]bool) []netMACView {
	byIP, up := map[string]netHostView{}, map[string]bool{}
	for _, h := range hosts {
		if h.MAC != "" {
			byIP[h.IP] = h
			up[h.MAC] = up[h.MAC] || h.Up
		}
	}
	s.net.mu.Lock()
	macs := make([]netMAC, 0, len(s.net.f.MACs))
	for _, x := range s.net.f.MACs {
		macs = append(macs, *x)
	}
	s.net.mu.Unlock()

	out := make([]netMACView, 0, len(macs))
	for _, x := range macs {
		v := netMACView{MAC: x.MAC, IP: x.IP, First: x.First, Last: x.Last, Private: privateMAC(x.MAC), KnownBy: x.KnownBy, KnownAt: x.KnownAt, Status: "unknown"}
		v.Vendor = s.ouiVendor(x.MAC)
		v.Online = up[x.MAC]
		if h, ok := byIP[x.IP]; ok && h.MAC == x.MAC {
			v.Name, v.NameFrom, v.Device = h.Name, h.NameFrom, h.Device
		}
		if ref, ok := m.byMAC[x.MAC]; ok && v.Device == nil {
			v.Device = &ref
		} else if ref, ok := m.byIP[x.IP]; ok && v.Device == nil {
			v.Device = &ref
		}
		switch {
		case v.Device != nil || own[x.IP]:
			v.Status = "device"
			if v.Device != nil && v.NameFrom != "device" {
				v.Name, v.NameFrom = m.name(*v.Device), "device"
			}
		case x.Known:
			v.Status = "known"
		}
		if x.Name != "" && v.Status != "device" {
			v.Name, v.NameFrom = x.Name, "known"
		}
		if v.Name == "" && v.Vendor != "" {
			v.Name, v.NameFrom = v.Vendor, "vendor"
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := net.ParseIP(out[i].IP).To4(), net.ParseIP(out[j].IP).To4()
		if a != nil && b != nil && ipToU32(a) != ipToU32(b) {
			return ipToU32(a) < ipToU32(b)
		}
		return out[i].MAC < out[j].MAC
	})
	return out
}

// handleNetMACs marks MAC addresses as known (with an optional name) or as
// unknown again. Coremon devices' addresses are always known.
func (s *Server) handleNetMACs(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MACs  []string `json:"macs"`
		Known bool     `json:"known"`
		Name  *string  `json:"name"` // only with known; nil keeps the name
	}
	if !readJSON(w, r, &req, 64<<10) {
		return
	}
	if len(req.MACs) == 0 || len(req.MACs) > 1000 {
		http.Error(w, "choose 1 to 1000 MAC addresses", http.StatusBadRequest)
		return
	}
	name := ""
	if req.Name != nil {
		n, err := checkName("name", *req.Name, maxNetNote)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		name = n
	}
	s.st.mu.Lock()
	match := s.netMatches()
	s.st.mu.Unlock()
	now := time.Now().Unix()
	var done []string
	s.net.mu.Lock()
	for _, raw := range req.MACs {
		hw, err := net.ParseMAC(strings.TrimSpace(raw))
		if err != nil {
			continue
		}
		m := s.net.f.MACs[hw.String()]
		if m == nil || macIsDevice(match, m) {
			continue
		}
		if req.Known {
			if !m.Known {
				m.Known, m.KnownBy, m.KnownAt = true, actor(r), now
			}
			if req.Name != nil {
				m.Name = name
			}
		} else {
			m.Known, m.KnownBy, m.KnownAt, m.Name = false, "", 0, ""
		}
		done = append(done, m.MAC)
	}
	s.net.mu.Unlock()
	if len(done) == 0 {
		http.Error(w, "none of these MAC addresses can be changed", http.StatusBadRequest)
		return
	}
	s.saveNetScan()
	detail := strings.Join(done, ", ")
	if len(done) > 10 {
		detail = fmt.Sprintf("%d addresses", len(done))
	}
	action := "network.mac_unknown"
	if req.Known {
		action = "network.mac_known"
		if req.Name != nil {
			detail += " as " + orNone(name)
		}
	}
	s.audit.write(actor(r), clientIP(r), action, "", detail)
	writeJSON(w, map[string]any{"changed": len(done)})
}
