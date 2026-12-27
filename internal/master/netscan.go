package master

// Network scan (Settings → Network scan; Network → List, Matrix): every interval the master pings
// every address of up to five private subnets (once, then again with a
// longer wait; optionally a confirmed ARP entry on its own subnets also
// counts as an answer). An address that answers is
// remembered with its MAC address (from the master's own neighbour table,
// so only for subnets it sits in) and its reverse-DNS name; one that stops
// answering stays listed for the keep time. The hosts live in netscan.json
// (not in backups); the settings in state.dat.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"coremon/internal/probe"
)

type NetScanSettings struct {
	On          bool        `json:"on"`
	IntervalMin int         `json:"interval_min"`
	KeepMin     int         `json:"keep_min"` // see netKeepOK
	Subnets     []NetSubnet `json:"subnets"`
	ForgetDays  int         `json:"forget_days"`
	UseARP      bool        `json:"use_arp"`
	DetailOff   bool        `json:"detail_off,omitempty"` // the detailed scan (ports.go); on by default
	DetailHours int         `json:"detail_hours"`
}

const (
	defaultNetForget = 14
	maxNetForget     = 31
)

type netMAC struct {
	MAC     string `json:"mac"`
	IP      string `json:"ip"`
	First   int64  `json:"first"`
	Last    int64  `json:"last"`
	Known   bool   `json:"known,omitempty"`
	Name    string `json:"name,omitempty"` // given when marking it as known
	KnownBy string `json:"known_by,omitempty"`
	KnownAt int64  `json:"known_at,omitempty"`
}

func privateMAC(mac string) bool {
	m, err := net.ParseMAC(mac)
	return err == nil && len(m) > 0 && m[0]&0x02 != 0
}

type NetSubnet struct {
	CIDR     string `json:"cidr"`
	On       bool   `json:"on"`
	DHCPFrom string `json:"dhcp_from,omitempty"`
	DHCPTo   string `json:"dhcp_to,omitempty"`
}

func parseDHCPRange(n *net.IPNet, from, to string) (string, string, error) {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == "" && to == "" {
		return "", "", nil
	}
	if from == "" || to == "" {
		return "", "", fmt.Errorf("%s: fill in both ends of the DHCP range", n)
	}
	ips := netHostIPs(n)
	lo, hi := ipToU32(ips[0]), ipToU32(ips[len(ips)-1])
	var v [2]uint32
	for i, s := range []string{from, to} {
		ip := net.ParseIP(s).To4()
		if ip == nil {
			return "", "", fmt.Errorf("%s: %q is not an IPv4 address", n, clip(s, 40))
		}
		if v[i] = ipToU32(ip); v[i] < lo || v[i] > hi {
			return "", "", fmt.Errorf("%s: the DHCP range must be inside the subnet (%s to %s)", n, ips[0], ips[len(ips)-1])
		}
	}
	if v[0] > v[1] {
		return "", "", fmt.Errorf("%s: the DHCP range starts after it ends", n)
	}
	return u32ToIP(v[0]).String(), u32ToIP(v[1]).String(), nil
}

func inDHCP(subs []NetSubnet, ip string) bool {
	x := net.ParseIP(ip).To4()
	if x == nil {
		return false
	}
	v := ipToU32(x)
	for _, sn := range subs {
		a, b := net.ParseIP(sn.DHCPFrom).To4(), net.ParseIP(sn.DHCPTo).To4()
		if a != nil && b != nil && v >= ipToU32(a) && v <= ipToU32(b) {
			return true
		}
	}
	return false
}

var netScanIntervals = []int{5, 15, 30, 60, 120, 180, 360, 540, 720, 1440}

const (
	defaultNetInterval = 60
	defaultNetKeep     = 8 * 60 // minutes
	maxNetKeep         = 7 * 24 * 60
	maxNetSubnets      = 5
	minNetPrefix       = 20 // at most 4094 addresses per subnet
	maxNetPrefix       = 30
	netPingTimeout     = time.Second
	netRetryTimeout    = 2 * time.Second
	netPingsAtOnce     = 12
	netLookupsAtOnce   = 16
	netLocalRetry      = 24 * time.Hour // ask an unnamed device for its own name again
	maxNetNote         = 48
)

func netMinKeep(intervalMin int) int { return max(30, (intervalMin+29)/30*30) }

func netKeepOK(keep, intervalMin int) bool {
	step := 30
	if keep > 24*60 {
		step = 60
	}
	return keep >= netMinKeep(intervalMin) && keep <= maxNetKeep && keep%step == 0
}

func (n *NetScanSettings) normalize() {
	if !containsInt(netScanIntervals, n.IntervalMin) {
		n.IntervalMin = defaultNetInterval
	}
	if n.KeepMin == 0 {
		n.KeepMin = defaultNetKeep
	}
	n.KeepMin = clamp(n.KeepMin, netMinKeep(n.IntervalMin), maxNetKeep)
	if n.ForgetDays == 0 {
		n.ForgetDays = defaultNetForget
	}
	n.ForgetDays = clamp(n.ForgetDays, 1, maxNetForget)
	if n.Subnets == nil {
		n.Subnets = []NetSubnet{}
	}
	if !containsInt(detailHours, n.DetailHours) {
		n.DetailHours = defaultDetailHours
	}
}

var privateNets = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"} {
		_, n, _ := net.ParseCIDR(c)
		out = append(out, n)
	}
	return out
}()

func parseNetSubnet(s string) (*net.IPNet, error) {
	s = strings.TrimSpace(s)
	ip, n, err := net.ParseCIDR(s)
	if err != nil || ip.To4() == nil {
		return nil, fmt.Errorf("%q is not an IPv4 subnet such as 192.168.1.0/24", clip(s, 64))
	}
	ones, _ := n.Mask.Size()
	if ones < minNetPrefix || ones > maxNetPrefix {
		return nil, fmt.Errorf("%s: the subnet must be /%d to /%d", n, minNetPrefix, maxNetPrefix)
	}
	for _, p := range privateNets {
		pOnes, _ := p.Mask.Size()
		if p.Contains(n.IP) && ones >= pOnes {
			return n, nil
		}
	}
	return nil, fmt.Errorf("%s is not a private network (10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16)", n)
}

func netOverlap(a, b *net.IPNet) bool { return a.Contains(b.IP) || b.Contains(a.IP) }

func netHostIPs(n *net.IPNet) []net.IP {
	base := ipToU32(n.IP.To4())
	ones, _ := n.Mask.Size()
	size := uint32(1) << (32 - ones)
	var out []net.IP
	for i := uint32(1); i < size-1; i++ {
		out = append(out, u32ToIP(base+i))
	}
	return out
}

func ipToU32(ip net.IP) uint32 {
	return uint32(ip[0])<<24 | uint32(ip[1])<<16 | uint32(ip[2])<<8 | uint32(ip[3])
}

func u32ToIP(v uint32) net.IP { return net.IPv4(byte(v>>24), byte(v>>16), byte(v>>8), byte(v)).To4() }

// ---- the hosts ----

type netHost struct {
	IP         string `json:"ip"`
	MAC        string `json:"mac,omitempty"`
	DNS        string `json:"dns,omitempty"`
	Local      string `json:"local,omitempty"`
	LocalTried string `json:"local_tried,omitempty"`
	LocalAt    int64  `json:"local_at,omitempty"`
	Note       string `json:"note,omitempty"`
	FirstSeen  int64  `json:"first"`
	LastSeen   int64  `json:"last"`
	Up         bool   `json:"up"`
	Routed     bool   `json:"routed,omitempty"`
	ARP        bool   `json:"arp,omitempty"` // the last scan found it by ARP only
}

type netScanFile struct {
	LastScan int64                 `json:"last_scan"`
	Found    int                   `json:"found"`   // answers in the last scan
	TookMS   int64                 `json:"took_ms"` // how long it took
	Hosts    map[string]*netHost   `json:"hosts"`
	Log      map[string][]netEvent `json:"log,omitempty"` // per subnet, oldest first
	MACs     map[string]*netMAC    `json:"macs,omitempty"`
	OUIAt    int64                 `json:"oui_at,omitempty"`
	OUITry   int64                 `json:"oui_try,omitempty"`
	OUIErr   string                `json:"oui_error,omitempty"`
}

type netScanState struct {
	mu       sync.Mutex
	f        netScanFile
	scanning bool
	err      string // why the last scan could not run
	kick     chan struct{}
	oui      map[string]string // "AABBCC" → maker
	ouiKick  chan struct{}
	saveMu   sync.Mutex
	ouiMu    sync.Mutex // one vendor-list download at a time
}

var neighbours = readARP

var neighReachable = neighReachableOS

func readARP() map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile("/proc/net/arp")
	if err != nil {
		return out
	}
	for i, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if i == 0 || len(f) < 4 || f[2] == "0x0" {
			continue
		}
		if mac, err := net.ParseMAC(f[3]); err == nil && f[3] != "00:00:00:00:00:00" {
			out[f[0]] = mac.String()
		}
	}
	return out
}

var localName = func(ctx context.Context, ip string) string { return probe.LocalName(ctx, ip, time.Second) }

var reverseName = func(ctx context.Context, ip string) string {
	names, err := net.DefaultResolver.LookupAddr(ctx, ip)
	if err != nil || len(names) == 0 {
		return ""
	}
	return strings.TrimSuffix(names[0], ".")
}

const netScanFileName = "netscan.json"

func (s *Server) netScanPath() string { return filepath.Join(s.cfg.DataDir, netScanFileName) }

func (s *Server) loadNetScan() {
	s.net.kick, s.net.ouiKick = make(chan struct{}, 1), make(chan struct{}, 1)
	s.net.f.Hosts = map[string]*netHost{}
	if b, err := os.ReadFile(s.netScanPath()); err == nil {
		var f netScanFile
		if json.Unmarshal(b, &f) == nil {
			if f.Hosts == nil {
				f.Hosts = map[string]*netHost{}
			}
			s.net.f = f
		}
	}
	s.loadOUI()
}

func (s *Server) saveNetScan() {
	s.net.saveMu.Lock()
	defer s.net.saveMu.Unlock()
	s.st.mu.Lock()
	frozen := s.st.frozen // a restore is in progress: the restored file stays
	s.st.mu.Unlock()
	if frozen {
		return
	}
	s.net.mu.Lock()
	b, err := json.Marshal(s.net.f)
	s.net.mu.Unlock()
	if err == nil {
		if err := writeAtomic(s.netScanPath(), b); err != nil {
			log.Printf("network scan: %v", err)
		}
	}
}

func (s *Server) netSettings() NetScanSettings {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	n := s.st.st.NetScan
	n.Subnets = append([]NetSubnet{}, n.Subnets...)
	return n
}

func (s *Server) kickNetScan() {
	select {
	case s.net.kick <- struct{}{}:
	default:
	}
}

func (s *Server) netScanLoop(stop <-chan struct{}) {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		force := false
		select {
		case <-stop:
			return
		case <-t.C:
		case <-s.net.kick:
			force = true
		}
		cfg := s.netSettings()
		if !cfg.On {
			continue
		}
		s.net.mu.Lock()
		last := s.net.f.LastScan
		s.net.mu.Unlock()
		if force || time.Now().Unix() >= last+int64(cfg.IntervalMin)*60 {
			s.netScanRound(cfg, time.Now())
		}
	}
}

func (s *Server) netScanRound(cfg NetScanSettings, start time.Time) {
	s.net.mu.Lock()
	if s.net.scanning {
		s.net.mu.Unlock()
		return
	}
	s.net.scanning = true
	s.net.mu.Unlock()
	defer func() {
		s.net.mu.Lock()
		s.net.scanning = false
		s.net.mu.Unlock()
	}()

	own := s.ownIPs()
	type target struct {
		ip     net.IP
		routed bool
	}
	var targets []target
	scanned := map[string]bool{}
	for _, sn := range cfg.Subnets {
		n, err := parseNetSubnet(sn.CIDR)
		if !sn.On || err != nil {
			continue
		}
		routed := true
		for ip := range own {
			if x := net.ParseIP(ip); x != nil && n.Contains(x) {
				routed = false
			}
		}
		for _, ip := range netHostIPs(n) {
			if !scanned[ip.String()] {
				scanned[ip.String()] = true
				targets = append(targets, target{ip, routed})
			}
		}
	}

	var mu sync.Mutex
	answered := map[string]bool{}
	routedOf := map[string]bool{}
	var setupErr error
	var missed []target
	arpOnly := map[string]bool{}
	sem := make(chan struct{}, netPingsAtOnce)
	var wg sync.WaitGroup
	// With use_arp the retry also accepts a just-confirmed ARP entry on the
	// master's own subnets: a firewall that drops pings still answers ARP.
	ping := func(list []target, timeout time.Duration, retry bool) {
		for _, t := range list {
			wg.Add(1)
			sem <- struct{}{}
			go func(t target) {
				defer func() { <-sem; wg.Done() }()
				ctx, cancel := context.WithTimeout(context.Background(), 2*timeout)
				_, err := s.pinger(ctx, t.ip, timeout)
				cancel()
				arp := err != nil && retry && cfg.UseARP && !t.routed && neighReachable(t.ip.String())
				mu.Lock()
				defer mu.Unlock()
				var se *probe.SetupError
				switch {
				case err == nil || arp:
					answered[t.ip.String()] = true
					arpOnly[t.ip.String()] = err != nil
				case errors.As(err, &se):
					setupErr = err
				case !retry:
					missed = append(missed, t)
				}
			}(t)
		}
		wg.Wait()
	}
	for _, t := range targets {
		routedOf[t.ip.String()] = t.routed
	}
	ping(targets, netPingTimeout, false)
	if setupErr == nil {
		ping(missed, netRetryTimeout, true)
	}

	if setupErr != nil && len(answered) == 0 {
		s.net.mu.Lock()
		s.net.err = setupErr.Error()
		s.net.mu.Unlock()
		log.Printf("network scan: %v", setupErr)
		return
	}

	macs := neighbours()
	names := map[string]string{}
	lsem := make(chan struct{}, netLookupsAtOnce)
	for ip := range answered {
		wg.Add(1)
		lsem <- struct{}{}
		go func(ip string) {
			defer func() { <-lsem; wg.Done() }()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			n := reverseName(ctx, ip)
			cancel()
			if n != "" {
				mu.Lock()
				names[ip] = clip(cleanText(n, 253), 253)
				mu.Unlock()
			}
		}(ip)
	}
	wg.Wait()

	s.st.mu.Lock()
	match := s.netMatches()
	s.st.mu.Unlock()

	locals := map[string]string{}
	var ask []string
	s.net.mu.Lock()
	named := map[string]bool{}
	for _, h := range s.net.f.Hosts {
		if h.MAC != "" && (h.Note != "" || h.DNS != "" || h.Local != "") {
			named[h.MAC] = true
		}
	}
	for mac, m := range s.net.f.MACs {
		if m.Name != "" {
			named[mac] = true
		}
	}
	for ip := range answered {
		if routedOf[ip] {
			continue
		}
		h, mac := s.net.f.Hosts[ip], macs[ip]
		tried := mac
		if tried == "" {
			tried = "-"
		}
		_, byIP := match.byIP[ip]
		_, byMAC := match.byMAC[mac]
		asked := h != nil && h.LocalTried == tried && (h.Local != "" || time.Since(time.Unix(h.LocalAt, 0)) < netLocalRetry)
		if own[ip] || byIP || (mac != "" && (byMAC || named[mac])) || names[ip] != "" || (h != nil && (h.Note != "" || h.DNS != "")) || asked {
			continue
		}
		ask = append(ask, ip)
	}
	s.net.mu.Unlock()
	for _, ip := range ask {
		wg.Add(1)
		lsem <- struct{}{}
		go func(ip string) {
			defer func() { <-lsem; wg.Done() }()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			n := localName(ctx, ip)
			cancel()
			mu.Lock()
			locals[ip] = clip(cleanText(n, 253), 253)
			mu.Unlock()
		}(ip)
	}
	wg.Wait()

	now := time.Now().Unix()
	keep := int64(cfg.KeepMin) * 60
	ev := newNetEvents(cfg, now)
	s.net.mu.Lock()
	label := func(h *netHost) string { return netLabel(h, own, match, s.net.f.MACs) }
	var found, back []string
	for ip := range answered {
		h := s.net.f.Hosts[ip]
		switch {
		case h == nil:
			h = &netHost{IP: ip, FirstSeen: now}
			s.net.f.Hosts[ip] = h
			found = append(found, ip)
		case !h.Up:
			back = append(back, ip)
		}
		h.LastSeen, h.Up, h.Routed, h.ARP = now, true, routedOf[ip], arpOnly[ip]
		if m := macs[ip]; m != "" && !h.Routed {
			h.MAC = m
		}
		if h.Routed {
			h.MAC = ""
		}
		if n := names[ip]; n != "" {
			h.DNS = n
		}
		if n, ok := locals[ip]; ok {
			h.Local, h.LocalTried, h.LocalAt = n, macs[ip], now
			if h.LocalTried == "" {
				h.LocalTried = "-"
			}
		}
	}
	movedTo := map[string]bool{}
	for ip := range answered {
		h := s.net.f.Hosts[ip]
		if h.MAC == "" {
			continue
		}
		for oip, o := range s.net.f.Hosts {
			if oip == ip || answered[oip] || o.MAC != h.MAC {
				continue
			}
			if h.Note == "" {
				h.Note = o.Note
			}
			ev.add("moved", o, label(o), ip)
			movedTo[ip] = true
			delete(s.net.f.Hosts, oip)
		}
	}
	for _, ip := range found {
		if !movedTo[ip] {
			ev.add("found", s.net.f.Hosts[ip], label(s.net.f.Hosts[ip]), "")
		}
	}
	for _, ip := range back {
		ev.add("back", s.net.f.Hosts[ip], label(s.net.f.Hosts[ip]), "")
	}
	for ip, h := range s.net.f.Hosts {
		if scanned[ip] && !answered[ip] {
			if h.Up {
				ev.add("lost", h, label(h), "")
			}
			h.Up = false
		}
		if now-h.LastSeen > keep {
			ev.add("gone", h, label(h), "")
			delete(s.net.f.Hosts, ip)
		}
	}
	ev.commit(&s.net.f, answered)
	s.macRound(cfg, answered, match, now)
	s.net.f.LastScan = now
	s.net.err, s.net.f.Found, s.net.f.TookMS = "", len(answered), time.Since(start).Milliseconds()
	s.net.mu.Unlock()
	s.saveNetScan()
	s.followAll()
	s.kickPorts() // new addresses get their detailed scan right away
}

// ---- matching with Coremon's devices ----

type netMatch struct {
	byIP  map[string]devRef
	byMAC map[string]devRef
	label map[string]string // device ID → name shown in the network pages
}

func (m netMatch) name(r devRef) string {
	if l := m.label[r.ID]; l != "" {
		return l
	}
	return r.Name
}

func agentNetName(a *Agent) string {
	h := strings.TrimSpace(a.Facts.Hostname)
	if h == "" || strings.EqualFold(h, a.Name) {
		return a.Name
	}
	return a.Name + " (" + h + ")"
}

func (s *Server) netMatches() netMatch {
	m := netMatch{byIP: map[string]devRef{}, byMAC: map[string]devRef{}, label: map[string]string{}}
	for _, a := range s.st.st.Agents {
		if a.Status == StatusPending {
			continue
		}
		ref := devRef{ID: a.ID, Name: a.Name}
		m.label[a.ID] = agentNetName(a)
		for _, ip := range a.Facts.IPs {
			if c := canonIP(ip); c != "" {
				m.byIP[c] = ref
			}
		}
		if a.Facts.NIC != nil && a.Facts.NIC.MAC != "" {
			if mac, err := net.ParseMAC(a.Facts.NIC.MAC); err == nil {
				m.byMAC[mac.String()] = ref
			}
		}
	}
	for _, d := range s.st.st.Locals {
		ref := devRef{ID: d.ID, Name: d.Name}
		if c := canonIP(d.Address); c != "" {
			m.byIP[c] = ref
		}
		if d.Resolved != "" {
			m.byIP[d.Resolved] = ref
		}
		if d.FollowMAC != "" {
			m.byMAC[d.FollowMAC] = ref
		}
	}
	return m
}

type netHostView struct {
	netHost
	Name     string   `json:"name,omitempty"`
	NameFrom string   `json:"name_from,omitempty"` // device, master, note, dns, local, vendor
	Vendor   string   `json:"vendor,omitempty"`
	Device   *devRef  `json:"device,omitempty"`
	Master   bool     `json:"master,omitempty"`
	DHCP     bool     `json:"dhcp,omitempty"` // inside a subnet's DHCP range
	RemoveAt int64    `json:"remove_at"`
	Ports    []string `json:"ports,omitempty"` // open ports from the detailed scan, e.g. "80 (http)"; not for Coremon devices
}

func (s *Server) handleNetwork(w http.ResponseWriter, r *http.Request) {
	cfg := s.netSettings()
	own := s.ownIPs()
	s.net.mu.Lock()
	hosts := make([]netHost, 0, len(s.net.f.Hosts))
	for _, h := range s.net.f.Hosts {
		hosts = append(hosts, *h)
	}
	status := map[string]any{"last_scan": s.net.f.LastScan, "scanning": s.net.scanning, "error": s.net.err, "found": s.net.f.Found,
		"took_ms": s.net.f.TookMS, "oui_at": s.net.f.OUIAt, "oui_error": s.net.f.OUIErr, "oui_count": len(s.net.oui)}
	if cfg.On && s.net.f.LastScan > 0 {
		status["next_scan"] = s.net.f.LastScan + int64(cfg.IntervalMin)*60
	}
	netLog := map[string][]netEvent{}
	for c, l := range s.net.f.Log {
		netLog[c] = append([]netEvent(nil), l...)
	}
	macName := map[string]string{}
	for mac, x := range s.net.f.MACs {
		if x.Name != "" {
			macName[mac] = x.Name
		}
	}
	s.net.mu.Unlock()

	s.st.mu.Lock()
	m := s.netMatches()
	ouiOff := s.st.st.Settings.OUIOff
	s.st.mu.Unlock()
	status["oui_off"] = ouiOff

	out := make([]netHostView, 0, len(hosts))
	for _, h := range hosts {
		v := netHostView{netHost: h, RemoveAt: h.LastSeen + int64(cfg.KeepMin)*60, DHCP: inDHCP(cfg.Subnets, h.IP)}
		v.Vendor = s.ouiVendor(h.MAC)
		if ref, ok := m.byIP[h.IP]; ok {
			v.Device = &ref
		} else if ref, ok := m.byMAC[h.MAC]; ok && h.MAC != "" {
			v.Device = &ref
		}
		switch {
		case own[h.IP]:
			v.Master, v.Name, v.NameFrom = true, "Coremon master", "master"
		case v.Device != nil:
			v.Name, v.NameFrom = m.name(*v.Device), "device"
		case macName[h.MAC] != "":
			v.Name, v.NameFrom = macName[h.MAC], "known"
		case h.Note != "":
			v.Name, v.NameFrom = h.Note, "note"
		case h.DNS != "":
			v.Name, v.NameFrom = h.DNS, "dns"
		case h.Local != "":
			v.Name, v.NameFrom = h.Local, "local"
		case v.Vendor != "":
			v.Name, v.NameFrom = v.Vendor, "vendor"
		}
		out = append(out, v)
	}

	nameOf := map[string]string{}
	for mac, ref := range m.byMAC {
		nameOf[mac] = m.name(ref)
	}
	best := map[string]netHostView{}
	for _, v := range out {
		if v.MAC == "" || v.Name == "" || v.NameFrom == "vendor" {
			continue
		}
		b, ok := best[v.MAC]
		if !ok || (v.Up && !b.Up) || (v.Up == b.Up && (v.LastSeen > b.LastSeen ||
			v.LastSeen == b.LastSeen && ipToU32(net.ParseIP(v.IP).To4()) < ipToU32(net.ParseIP(b.IP).To4()))) {
			best[v.MAC] = v
		}
	}
	for mac, v := range best {
		nameOf[mac] = v.Name
	}
	for _, l := range netLog {
		for i := range l {
			if n := nameOf[l[i].MAC]; l[i].MAC != "" && n != "" {
				l[i].Name = n
			}
			if l[i].Name == "" && l[i].MAC != "" {
				l[i].Vendor = s.ouiVendor(l[i].MAC)
			}
		}
	}

	dhcpUse := map[string]map[string]int{}
	if last, _ := status["last_scan"].(int64); last > 0 {
		for _, sn := range cfg.Subnets {
			a, b := net.ParseIP(sn.DHCPFrom).To4(), net.ParseIP(sn.DHCPTo).To4()
			if a == nil || b == nil {
				continue
			}
			lo, hi := ipToU32(a), ipToU32(b)
			up := 0
			for _, v := range out {
				if x := net.ParseIP(v.IP).To4(); v.Up && x != nil && ipToU32(x) >= lo && ipToU32(x) <= hi {
					up++
				}
			}
			dhcpUse[sn.CIDR] = map[string]int{"size": int(hi - lo + 1), "up": up}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return ipToU32(net.ParseIP(out[i].IP).To4()) < ipToU32(net.ParseIP(out[j].IP).To4())
	})
	open := s.portLabels()
	for i := range out {
		if out[i].Device == nil {
			out[i].Ports = open[out[i].IP]
		}
	}
	writeJSON(w, map[string]any{"settings": cfg, "hosts": out, "log": netLog, "dhcp_use": dhcpUse, "macs": s.macViews(out, m, own), "status": status, "intervals": netScanIntervals,
		"detail_hours": detailHours, "detail": s.portStatus(),
		"limits": map[string]int{"keep_max": maxNetKeep, "subnets_max": maxNetSubnets, "prefix_min": minNetPrefix, "prefix_max": maxNetPrefix}})
}

func (s *Server) handleNetScanSave(w http.ResponseWriter, r *http.Request) {
	var req NetScanSettings
	if !readJSON(w, r, &req, 8192) {
		return
	}
	bad := func(msg string) { http.Error(w, msg, http.StatusBadRequest) }
	if !containsInt(netScanIntervals, req.IntervalMin) {
		bad("choose how often to scan")
		return
	}
	if !netKeepOK(req.KeepMin, req.IntervalMin) {
		bad(fmt.Sprintf("keep recently offline devices %s to 7 days, in half hours up to a day and whole hours above it (not less than the scan interval)", pushDur(int64(netMinKeep(req.IntervalMin))*60)))
		return
	}
	if len(req.Subnets) > maxNetSubnets {
		bad(fmt.Sprintf("at most %d subnets", maxNetSubnets))
		return
	}
	var subs []NetSubnet
	var nets []*net.IPNet
	for _, sn := range req.Subnets {
		if strings.TrimSpace(sn.CIDR) == "" {
			continue
		}
		n, err := parseNetSubnet(sn.CIDR)
		if err != nil {
			bad(err.Error())
			return
		}
		for _, o := range nets {
			if netOverlap(n, o) {
				bad(fmt.Sprintf("%s overlaps %s", n, o))
				return
			}
		}
		from, to, err := parseDHCPRange(n, sn.DHCPFrom, sn.DHCPTo)
		if err != nil {
			bad(err.Error())
			return
		}
		nets = append(nets, n)
		subs = append(subs, NetSubnet{CIDR: n.String(), On: sn.On, DHCPFrom: from, DHCPTo: to})
	}
	anyOn := false
	for _, sn := range subs {
		anyOn = anyOn || sn.On
	}
	if req.On && !anyOn {
		bad("set at least one subnet to On")
		return
	}
	if req.ForgetDays < 1 || req.ForgetDays > maxNetForget {
		bad(fmt.Sprintf("forget MAC addresses after 1 to %d days", maxNetForget))
		return
	}
	if req.DetailHours == 0 {
		req.DetailHours = s.netSettings().DetailHours
	}
	if !containsInt(detailHours, req.DetailHours) {
		bad("choose how often to run the detailed scan")
		return
	}
	nu := NetScanSettings{On: req.On, IntervalMin: req.IntervalMin, KeepMin: req.KeepMin, Subnets: subs, ForgetDays: req.ForgetDays, UseARP: req.UseARP,
		DetailOff: req.DetailOff, DetailHours: req.DetailHours}
	if nu.Subnets == nil {
		nu.Subnets = []NetSubnet{}
	}

	s.st.mu.Lock()
	old := s.st.st.NetScan
	s.st.st.NetScan = nu
	s.st.markDirty()
	s.st.mu.Unlock()

	forgot := 0
	s.net.mu.Lock()
	for ip := range s.net.f.Hosts {
		x, keep := net.ParseIP(ip), false
		for _, n := range nets {
			keep = keep || (x != nil && n.Contains(x))
		}
		if !keep {
			delete(s.net.f.Hosts, ip)
			forgot++
		}
	}
	for mac, m := range s.net.f.MACs {
		x, keep := net.ParseIP(m.IP), false
		for _, n := range nets {
			keep = keep || (x != nil && n.Contains(x))
		}
		if !keep {
			delete(s.net.f.MACs, mac)
			forgot++
		}
	}
	logGone := false
	for c := range s.net.f.Log {
		if !slices.ContainsFunc(subs, func(x NetSubnet) bool { return x.CIDR == c }) {
			delete(s.net.f.Log, c)
			logGone = true
		}
	}
	s.net.mu.Unlock()
	if forgot > 0 || logGone {
		s.saveNetScan()
	}

	var changes []string
	if nu.On != old.On {
		changes = append(changes, "scan "+onOff(nu.On))
	}
	if nu.IntervalMin != old.IntervalMin {
		changes = append(changes, fmt.Sprintf("every %s", pushDur(int64(nu.IntervalMin)*60)))
	}
	if nu.KeepMin != old.KeepMin {
		changes = append(changes, "keep recently offline devices "+pushDur(int64(nu.KeepMin)*60))
	}
	if nu.UseARP != old.UseARP {
		changes = append(changes, "count ARP answers "+onOff(nu.UseARP))
	}
	if nu.ForgetDays != old.ForgetDays {
		changes = append(changes, fmt.Sprintf("forget MAC addresses after %d days", nu.ForgetDays))
	}
	if nu.DetailOff != old.DetailOff {
		changes = append(changes, "detailed scan "+onOff(!nu.DetailOff))
	}
	if nu.DetailHours != old.DetailHours {
		changes = append(changes, fmt.Sprintf("detailed scan every %d hours", nu.DetailHours))
	}
	subText := func(xs []NetSubnet) string {
		var p []string
		for _, x := range xs {
			t := x.CIDR
			if x.DHCPFrom != "" {
				t += " DHCP " + x.DHCPFrom + "-" + x.DHCPTo
			}
			p = append(p, t+map[bool]string{true: "", false: " (paused)"}[x.On])
		}
		return orNone(strings.Join(p, ", "))
	}
	if subText(nu.Subnets) != subText(old.Subnets) {
		changes = append(changes, "subnets "+subText(nu.Subnets))
	}
	if forgot > 0 {
		changes = append(changes, fmt.Sprintf("forgot %d addresses outside the subnets", forgot))
	}
	if len(changes) > 0 {
		s.audit.write(actor(r), clientIP(r), "network.scan", "", strings.Join(changes, "; "))
	}
	sweep := nu.On && (!old.On || subText(nu.Subnets) != subText(old.Subnets))
	if sweep {
		s.kickNetScan()
	}
	if nu.On && !nu.DetailOff {
		s.kickPorts()
	}
	if nu.On {
		select {
		case s.net.ouiKick <- struct{}{}:
		default:
		}
	}
	writeJSON(w, map[string]any{"settings": nu, "sweep": sweep})
}

func (s *Server) handleNetScanNow(w http.ResponseWriter, r *http.Request) {
	if !s.netSettings().On {
		http.Error(w, "the network scan is switched off", http.StatusConflict)
		return
	}
	s.net.mu.Lock()
	busy := s.net.scanning
	s.net.mu.Unlock()
	if !busy {
		s.audit.write(actor(r), clientIP(r), "network.scan_now", "", "network scan started by hand")
		s.kickNetScan()
	}
	writeJSON(w, map[string]any{"started": !busy})
}

// Forget and rescan: what was found in one subnet goes (addresses with their
// resolved names, open ports, its log); names given by hand and the MAC
// Addresses list stay. Then a fresh sweep, logged as a first scan.
func (s *Server) handleNetForget(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CIDR string `json:"cidr"`
	}
	if !readJSON(w, r, &req, 1024) {
		return
	}
	cfg := s.netSettings()
	var n *net.IPNet
	for _, sn := range cfg.Subnets {
		if sn.CIDR == req.CIDR && sn.On {
			n, _ = parseNetSubnet(sn.CIDR)
		}
	}
	if n == nil || !cfg.On {
		http.Error(w, "only a saved subnet that is switched on, while the network scan is on", http.StatusConflict)
		return
	}
	in := func(ip string) bool { x := net.ParseIP(ip); return x != nil && n.Contains(x) }
	forgot := 0
	s.net.mu.Lock()
	for ip, h := range s.net.f.Hosts {
		if !in(ip) {
			continue
		}
		forgot++
		if h.Note != "" {
			s.net.f.Hosts[ip] = &netHost{IP: ip, Note: h.Note, FirstSeen: h.FirstSeen, LastSeen: h.LastSeen}
			continue
		}
		delete(s.net.f.Hosts, ip)
	}
	delete(s.net.f.Log, n.String())
	s.net.mu.Unlock()
	s.ports.mu.Lock()
	for ip := range s.ports.f.Hosts {
		if in(ip) {
			delete(s.ports.f.Hosts, ip)
		}
	}
	s.ports.mu.Unlock()
	s.saveNetScan()
	s.savePorts()
	what := fmt.Sprintf("%d addresses", forgot)
	if forgot == 1 {
		what = "1 address"
	}
	s.audit.write(actor(r), clientIP(r), "network.forget", n.String(), "forgot "+what+" and scanned again")
	s.kickNetScan()
	writeJSON(w, map[string]any{"forgot": forgot})
}

// Remove a subnet: its row is emptied and everything found in it goes,
// names given by hand and its MAC addresses included (those of Coremon
// devices stay). Without a subnet set to Scan the network scan switches off.
func (s *Server) handleNetSubnetRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CIDR string `json:"cidr"`
	}
	if !readJSON(w, r, &req, 1024) {
		return
	}
	s.st.mu.Lock()
	cfg := &s.st.st.NetScan
	i := slices.IndexFunc(cfg.Subnets, func(x NetSubnet) bool { return x.CIDR == req.CIDR })
	n, err := parseNetSubnet(req.CIDR)
	if i < 0 || err != nil {
		s.st.mu.Unlock()
		http.Error(w, "subnet not found", http.StatusNotFound)
		return
	}
	cfg.Subnets = slices.Delete(slices.Clone(cfg.Subnets), i, i+1)
	off := cfg.On && !slices.ContainsFunc(cfg.Subnets, func(x NetSubnet) bool { return x.On })
	if off {
		cfg.On = false
	}
	s.st.markDirty()
	match := s.netMatches()
	s.st.mu.Unlock()

	in := func(ip string) bool { x := net.ParseIP(ip); return x != nil && n.Contains(x) }
	hosts, macs := 0, 0
	s.net.mu.Lock()
	for ip := range s.net.f.Hosts {
		if in(ip) {
			delete(s.net.f.Hosts, ip)
			hosts++
		}
	}
	for mac, m := range s.net.f.MACs {
		if in(m.IP) && !macIsDevice(match, m) {
			delete(s.net.f.MACs, mac)
			macs++
		}
	}
	delete(s.net.f.Log, n.String())
	s.net.mu.Unlock()
	s.ports.mu.Lock()
	for ip := range s.ports.f.Hosts {
		if in(ip) {
			delete(s.ports.f.Hosts, ip)
		}
	}
	s.ports.mu.Unlock()
	s.saveNetScan()
	s.savePorts()
	detail := fmt.Sprintf("removed; forgot %d addresses and %d MAC addresses", hosts, macs)
	if off {
		detail += "; network scan switched off (no subnet left to scan)"
	}
	s.audit.write(actor(r), clientIP(r), "network.subnet_remove", n.String(), detail)
	writeJSON(w, map[string]any{"forgot": hosts, "macs": macs, "scan_off": off})
}

func (s *Server) handleNetHostNote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note string `json:"note"`
	}
	if !readJSON(w, r, &req, 1024) {
		return
	}
	note, err := checkName("name", req.Note, maxNetNote)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ip := r.PathValue("ip")
	s.net.mu.Lock()
	h := s.net.f.Hosts[ip]
	if h != nil {
		h.Note = note
	}
	s.net.mu.Unlock()
	if h == nil {
		http.Error(w, "address not found", http.StatusNotFound)
		return
	}
	s.saveNetScan()
	s.audit.write(actor(r), clientIP(r), "network.name", ip, orNone(note))
	writeJSON(w, map[string]any{"ok": true})
}
