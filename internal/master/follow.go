package master

// Following a device with a changing address (DHCP): it is recognized by its MAC
// address. The new address comes from what routers and switches list over SNMP
// and from the network scan. It is only taken over when the device is no longer
// at the old one and answers at the new one.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"coremon/internal/probe"
)

const (
	followAtOnce   = 8
	followListTime = 20 * time.Second
	followScanWait = 5 * time.Minute
)

// After a port came up: first the device needs a moment to get its address.
var followWaits = []time.Duration{15 * time.Second, 30 * time.Second}

type followStates struct {
	mu      sync.Mutex
	busy    map[string]bool
	waiting map[string]bool
	seen    map[string]map[string]bool // MAC address: the ports it was on, as switch|port
	taken   map[string]ipConflict      // device: its new address belongs to another device
	scanned time.Time
}

func (f *followStates) drop(id string) {
	f.mu.Lock()
	delete(f.taken, id)
	f.mu.Unlock()
}

type followReq struct {
	Follow *bool  `json:"follow"`
	MAC    string `json:"mac"`
}

func parseMAC(v string) (string, error) {
	v = strings.TrimSpace(v)
	if len(v) == 12 && !strings.ContainsAny(v, ":-.") {
		v = v[:4] + "." + v[4:8] + "." + v[8:]
	}
	b, err := net.ParseMAC(v)
	if err != nil || macText(b) == "" || b[0]&1 != 0 {
		return "", errors.New("enter a MAC address like 00:1a:2b:3c:4d:5e")
	}
	return b.String(), nil
}

func canFollow(addr, probe string) bool {
	ip := net.ParseIP(addr)
	return probe == "" && ip != nil && ip.To4() != nil
}

// newFollow: the MAC address to follow, or none. Needs st.mu.
func (s *Server) newFollow(id, addr, probe, cur string, req followReq) (string, int, error) {
	switch {
	case req.Follow == nil && canFollow(addr, probe):
		return cur, 0, nil
	case req.Follow == nil || !*req.Follow:
		return "", 0, nil
	case !canFollow(addr, probe):
		return "", http.StatusBadRequest, errors.New("only a device with an IP address that the master checks itself can be followed by its MAC address")
	}
	if req.MAC == "" {
		if req.MAC = cmp.Or(cur, s.knownMAC(addr)); req.MAC == "" {
			return "", http.StatusBadRequest, errors.New("Coremon does not know the MAC address of this device yet: enter it")
		}
	}
	mac, err := parseMAC(req.MAC)
	if err != nil {
		return "", http.StatusBadRequest, err
	}
	for _, d := range s.st.st.Locals {
		if d.ID != id && d.FollowMAC == mac {
			return "", http.StatusConflict, fmt.Errorf("%s already follows this MAC address", d.Name)
		}
	}
	return mac, 0, nil
}

func (s *Server) follows(d *LocalDevice) bool {
	return d != nil && d.FollowMAC != "" && canFollow(d.Address, d.Probe) && d.Maint == nil && d.PingMode != pingPaused
}

// ---- who has which address ----

type addrList struct {
	id string
	at time.Time
	m  map[string]string // IP address to MAC address
}

// addrLists of the devices read over SNMP, newest first. Needs st.mu.
func (s *Server) addrLists() (out []addrList) {
	if s.st.st.Settings.SNMPOff {
		return nil
	}
	for id := range s.st.st.SNMP {
		if x := s.snmpData(id); len(x.addrs) > 0 && time.Since(x.addrsAt) < s.snmpFresh() {
			out = append(out, addrList{id, x.addrsAt, x.addrs})
		}
	}
	slices.SortFunc(out, func(a, b addrList) int { return b.at.Compare(a.at) })
	return out
}

func listedMAC(lists []addrList, ip string) string {
	for _, l := range lists {
		if m := l.m[ip]; m != "" {
			return m
		}
	}
	return ""
}

func (s *Server) knownMAC(ip string) string {
	s.net.mu.Lock()
	mac := ""
	if h := s.net.f.Hosts[ip]; h != nil {
		mac = h.MAC
	}
	s.net.mu.Unlock()
	return cmp.Or(mac, listedMAC(s.addrLists(), ip))
}

// otherMAC: this device follows another MAC address, so someone else has its
// old address now. Needs st.mu.
func (s *Server) otherMAC(id, mac string) bool {
	d := s.st.st.Locals[id]
	return d != nil && d.FollowMAC != "" && d.FollowMAC != mac
}

// newPlaces: other addresses where this MAC address was seen. Needs st.mu.
func (s *Server) newPlaces(mac, old string, lists []addrList) []string {
	found := map[string]bool{}
	for _, l := range lists {
		for ip, m := range l.m {
			if m == mac {
				found[ip] = true
			}
		}
	}
	s.net.mu.Lock()
	for ip, h := range s.net.f.Hosts {
		if h.Up && h.MAC == mac {
			found[ip] = true
		}
	}
	s.net.mu.Unlock()
	delete(found, old)
	return slices.Sorted(maps.Keys(found))
}

func (s *Server) handleKnownMAC(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	writeJSON(w, map[string]string{"mac": s.knownMAC(canonIP(r.URL.Query().Get("ip")))})
}

// ---- looking for a device ----

// holds: the device with this MAC address answers at ip. The master sees the MAC
// address itself on its own network; elsewhere it depends on what is listed.
func (s *Server) holds(ip, mac, listed string, timeout time.Duration) bool {
	ok := false
	for i := 0; i < 2 && !ok; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), timeout+time.Second)
		_, err := s.pinger(ctx, net.ParseIP(ip), timeout)
		cancel()
		var se *probe.SetupError
		if errors.As(err, &se) {
			return false
		}
		ok = err == nil || neighReachable(ip)
	}
	if !ok {
		return false
	}
	m := cmp.Or(neighbours()[ip], listed)
	return m == "" || m == mac
}

// followLook is true when there is nothing left to look for.
func (s *Server) followLook(id string) bool {
	f := &s.follow
	f.mu.Lock()
	if f.busy[id] {
		f.mu.Unlock()
		return false
	}
	if f.busy == nil {
		f.busy = map[string]bool{}
	}
	f.busy[id] = true
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		delete(f.busy, id)
		f.mu.Unlock()
	}()

	s.st.mu.Lock()
	d := s.st.st.Locals[id]
	if !s.follows(d) {
		s.st.mu.Unlock()
		return true
	}
	mac, old, timeout := d.FollowMAC, d.Address, time.Duration(s.st.st.Local.TimeoutSec)*time.Second
	lists := s.addrLists()
	places := s.newPlaces(mac, old, lists)
	s.st.mu.Unlock()

	if s.holds(old, mac, listedMAC(lists, old), timeout) {
		f.drop(id)
		return true
	}
	own := s.ownIPs()
	for _, ip := range places {
		if _, err := parseDeviceIP(ip); err == nil && !own[ip] && s.holds(ip, mac, mac, timeout) {
			s.followTo(id, mac, old, ip)
			return true
		}
	}
	return false
}

// followTo moves the device. Its history stays: it is the same device.
func (s *Server) followTo(id, mac, old, ip string) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	d := s.st.st.Locals[id]
	if !s.follows(d) || d.FollowMAC != mac || d.Address != old {
		return
	}
	if other, name := s.ipOwner(ip, id, ""); other != "" {
		s.follow.mu.Lock()
		if s.follow.taken == nil {
			s.follow.taken = map[string]ipConflict{}
		}
		s.follow.taken[id] = ipConflict{IP: ip, ID: other, Name: name}
		s.follow.mu.Unlock()
		return
	}
	s.follow.drop(id)
	d.Address, d.Resolved, d.Fails = ip, "", 0
	s.loc.mu.Lock()
	delete(s.loc.next, id)
	for _, sv := range d.Services {
		delete(s.loc.next, sv.ID)
	}
	s.loc.mu.Unlock()
	s.st.markDirty()
	s.markChecks()
	s.audit.add(auditEntry{Actor: "scheduler", Action: "device.local_changed", Agent: id, Target: d.Name, Detail: "address " + old + " → " + ip + " (followed MAC address)"})
}

// followAll runs after new lists or a network scan came in.
func (s *Server) followAll() {
	s.st.mu.Lock()
	var ids []string
	lists := s.addrLists()
	for id, d := range s.st.st.Locals {
		if s.follows(d) && len(s.newPlaces(d.FollowMAC, d.Address, lists)) > 0 {
			ids = append(ids, id)
		}
	}
	s.st.mu.Unlock()
	var wg sync.WaitGroup
	sem := make(chan struct{}, followAtOnce)
	for _, id := range ids {
		sem <- struct{}{}
		wg.Go(func() {
			s.followLook(id)
			<-sem
		})
	}
	wg.Wait()
}

// ---- a port that comes up ----

// noteSeen remembers on which ports the followed devices are: a device that is
// off soon disappears from the lists of the switch.
func (s *Server) noteSeen(sw string, data *swData) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	s.follow.mu.Lock()
	defer s.follow.mu.Unlock()
	for _, d := range s.st.st.Locals {
		if d.FollowMAC == "" {
			continue
		}
		now := map[string]bool{}
		for _, p := range data.Ports {
			if slices.Contains(p.MACs, d.FollowMAC) {
				now[sw+"|"+p.Name] = true
			}
		}
		if len(now) == 0 {
			continue
		}
		for k := range s.follow.seen[d.FollowMAC] {
			if !strings.HasPrefix(k, sw+"|") {
				now[k] = true
			}
		}
		if s.follow.seen == nil {
			s.follow.seen = map[string]map[string]bool{}
		}
		s.follow.seen[d.FollowMAC] = now
	}
}

// followPorts needs st.mu.
func (s *Server) followPorts(sw string, found []connEntry) {
	var ids []string
	s.follow.mu.Lock()
	for id, d := range s.st.st.Locals {
		if !s.follows(d) || s.follow.waiting[id] {
			continue
		}
		seen := s.follow.seen[d.FollowMAC]
		if slices.ContainsFunc(found, func(e connEntry) bool {
			if !e.cameUp() {
				return false
			}
			unknown := len(seen) == 0 && d.ViaPort == "" && d.Checked && !d.Up
			return seen[sw+"|"+e.Port] || (d.Via == sw && samePort(d.ViaPort, e.Port)) || unknown
		}) {
			if s.follow.waiting == nil {
				s.follow.waiting = map[string]bool{}
			}
			s.follow.waiting[id] = true
			ids = append(ids, id)
		}
	}
	s.follow.mu.Unlock()
	if len(ids) > 0 {
		go s.followSoon(ids)
	}
}

func (s *Server) followSoon(ids []string) {
	defer func() {
		s.follow.mu.Lock()
		for _, id := range ids {
			delete(s.follow.waiting, id)
		}
		s.follow.mu.Unlock()
	}()
	left := slices.Clone(ids)
	for _, wait := range followWaits {
		time.Sleep(wait)
		if left = slices.DeleteFunc(left, s.followLook); len(left) == 0 {
			return
		}
		s.askAddrs(left)
		if left = slices.DeleteFunc(left, s.followLook); len(left) == 0 {
			return
		}
	}
	s.follow.mu.Lock()
	scan := time.Since(s.follow.scanned) > followScanWait
	if scan {
		s.follow.scanned = time.Now()
	}
	s.follow.mu.Unlock()
	if scan {
		s.kickNetScan()
	}
}

// askAddrs reads the lists again, the longest first: that is the router. It
// stops when all these devices are listed at a new address.
func (s *Server) askAddrs(ids []string) {
	type source struct {
		id, addr string
		x        *snmpState
		cfg      snmpCfg
		n        int
		noBulk   bool
	}
	var from []source
	s.st.mu.Lock()
	for _, l := range s.addrLists() {
		if d, err := s.snmpDev(l.id); err == nil && d.Maint == nil {
			s.snmp.mu.Lock()
			if x := s.snmp.m[l.id]; x != nil && !x.reading {
				from = append(from, source{l.id, x.addr, x, *s.st.st.SNMP[l.id], len(l.m), x.noBulk})
			}
			s.snmp.mu.Unlock()
		}
	}
	s.st.mu.Unlock()
	slices.SortFunc(from, func(a, b source) int { return cmp.Or(cmp.Compare(b.n, a.n), cmp.Compare(a.id, b.id)) })
	for _, f := range from {
		ctx, cancel := context.WithTimeout(context.Background(), followListTime)
		m, err := f.cfg.readAddrs(ctx, f.addr, f.noBulk)
		cancel()
		if err != nil || len(m) == 0 {
			continue
		}
		s.snmp.mu.Lock()
		f.x.addrs, f.x.addrsAt = m, time.Now()
		s.snmp.mu.Unlock()
		s.st.mu.Lock()
		lists, all := s.addrLists(), true
		for _, id := range ids {
			if d := s.st.st.Locals[id]; s.follows(d) && len(s.newPlaces(d.FollowMAC, d.Address, lists)) == 0 {
				all = false
			}
		}
		s.st.mu.Unlock()
		if all {
			return
		}
	}
}
