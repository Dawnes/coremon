package master

// The SNMP settings of a switch, reading it at the chosen interval, the port list on
// its page and what it means for the "Connected via" suggestions. What was read
// is only kept in memory.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"coremon/internal/proto"
)

const (
	snmpDefault   = 15               // minutes
	snmpRetry     = 15 * time.Minute // at most, after a failed reading
	snmpAtOnce    = 4
	maxPortShown  = 64
	maxPortSearch = 1000 // on Network → Topology
	minSNMPPass   = 8    // from the SNMP standard
	maxSNMPSecret = 64
)

var snmpChoices = []int{5, 15, 30, 60, 180, 720, 1440}

type snmpState struct {
	addr    string
	reading bool
	tried   time.Time
	okAt    time.Time
	err     string
	data    *swData
	addrs   map[string]string // the newest list of IP and MAC addresses (follow.go)
	addrsAt time.Time

	// The small check of the ports in between (connectivity.go).
	checking, noBulk bool
	silent           bool // no answer the last time
	asked            time.Time
	ports            *portCheck

	full, quick scanTime
}

type snmpStates struct {
	mu sync.Mutex
	m  map[string]*snmpState

	scanning bool // Scan now, on Settings → General
}

func (x *snmpStates) state(id string) *snmpState {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.m[id]
}

func (s *Server) snmpMin() int { return cmp.Or(s.st.st.Settings.SNMPMin, snmpDefault) }

func (s *Server) snmpEvery() time.Duration { return time.Duration(s.snmpMin()) * time.Minute }

// snmpFresh: older results give no suggestions. A few failed readings are no problem.
func (s *Server) snmpFresh() time.Duration { return max(time.Hour, s.snmpEvery()+2*snmpRetry) }

func (s *Server) snmpDue(x *snmpState) time.Time {
	if x.err != "" {
		return x.tried.Add(min(s.snmpEvery(), snmpRetry))
	}
	return x.tried.Add(s.snmpEvery())
}

func everyText(min int) string {
	switch {
	case min == 60:
		return "every hour"
	case min > 60:
		return "every " + plural(min/60, "hour")
	}
	return "every " + plural(min, "minute")
}

// snmpDev: only agentless devices that the master checks itself. The address of
// another one can be a different device on the master's own network.
func (s *Server) snmpDev(id string) (*LocalDevice, error) {
	d := s.st.st.Locals[id]
	switch {
	case d == nil:
		return nil, errors.New("SNMP needs an agentless device")
	case !d.IsSwitch:
		return nil, errors.New("this device is not marked as a switch")
	case d.Probe != "":
		return nil, errors.New("this switch is checked by an agent; SNMP is only read by the master itself")
	}
	return d, nil
}

func (s *Server) dropSNMP(id string) bool {
	s.snmp.mu.Lock()
	delete(s.snmp.m, id)
	s.snmp.mu.Unlock()
	if s.st.st.SNMP[id] == nil {
		return false
	}
	delete(s.st.st.SNMP, id)
	if d := s.st.st.Locals[id]; d != nil {
		d.devInfo = devInfo{}
	}
	return true
}

func (s *Server) snmpLoop(stop <-chan struct{}) {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.snmpTick(time.Now())
		}
	}
}

func (s *Server) snmpTick(now time.Time) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	busy := 0
	s.snmp.mu.Lock()
	for _, x := range s.snmp.m {
		if x.reading {
			busy++
		}
	}
	s.snmp.mu.Unlock()
	for id := range s.st.st.SNMP {
		if busy >= snmpAtOnce {
			return
		}
		if d, err := s.snmpDev(id); err == nil && d.Maint == nil && s.snmpStart(d, now, false) {
			busy++
		}
	}
}

// snmpStart needs st.mu.
func (s *Server) snmpStart(d *LocalDevice, now time.Time, force bool) bool {
	cfg := s.st.st.SNMP[d.ID]
	if cfg == nil || s.st.st.Settings.SNMPOff {
		return false
	}
	s.snmp.mu.Lock()
	defer s.snmp.mu.Unlock()
	if s.snmp.m == nil {
		s.snmp.m = map[string]*snmpState{}
	}
	x := s.snmp.m[d.ID]
	if x == nil || x.addr != d.Address {
		x = &snmpState{addr: d.Address}
		s.snmp.m[d.ID] = x
	}
	if x.reading || (!force && (x.checking || (!x.tried.IsZero() && now.Before(s.snmpDue(x))))) {
		return false
	}
	x.reading, x.tried = true, now
	go func(c snmpCfg) {
		ctx, cancel := context.WithTimeout(context.Background(), snmpReadTime)
		defer cancel()
		from := time.Now()
		data, err := c.read(ctx, x.addr)
		s.snmp.mu.Lock()
		x.reading, x.full = false, newScanTime(from, err)
		if err != nil {
			x.err = snmpErrText(err, &c)
			s.snmp.mu.Unlock()
			return
		}
		x.err, x.data, x.okAt = "", data, time.Now()
		x.addrs, x.addrsAt = data.Addrs, x.okAt
		s.snmp.mu.Unlock()
		s.noteInfo()
		s.noteSeen(d.ID, data)
		s.followAll()
	}(*cfg)
	return true
}

// snmpNext: how many switches are read, and when the first one is due.
func (s *Server) snmpNext(now time.Time) (n int, next time.Time) {
	if s.st.st.Settings.SNMPOff {
		return 0, next
	}
	for id := range s.st.st.SNMP {
		d, err := s.snmpDev(id)
		if err != nil || d.Maint != nil {
			continue
		}
		at := now
		if x := s.snmpData(id); !x.tried.IsZero() {
			at = s.snmpDue(&x)
		}
		if n++; n == 1 || at.Before(next) {
			next = at
		}
	}
	return n, next
}

// noteInfo keeps what the switches say about themselves, filled up with what
// they announce to their neighbours, and logs another software version.
func (s *Server) noteInfo() {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	heard := map[string]devInfo{}
	hear := func(mac string, i devInfo) {
		if heard[mac].Model == "" && i != (devInfo{}) {
			heard[mac] = i
		}
	}
	look := func(n *proto.Neighbor) {
		i := announced(n.Desc, n.Maker)
		i.Model, i.Software = cmp.Or(n.Model, i.Model), cmp.Or(n.Firmware, i.Software)
		hear(n.Chassis, i)
	}
	data, waiting := map[string]*swData{}, false
	for id := range s.st.st.SNMP {
		d, err := s.snmpDev(id)
		if err != nil {
			continue
		}
		x := s.snmpData(id).data
		if x == nil {
			waiting = waiting || d.Maint == nil
			continue
		}
		data[id] = x
		for _, p := range x.Ports {
			for i := range p.Neighbors {
				look(&p.Neighbors[i])
			}
		}
		for mac, i := range x.Hears {
			hear(mac, i)
		}
	}
	for _, a := range s.st.st.Agents {
		for i := range a.Neighbors {
			look(&a.Neighbors[i])
		}
	}
	for id, x := range data {
		if x.Mute {
			continue
		}
		d, i := s.st.st.Locals[id], x.Info
		for _, mac := range slices.Sorted(maps.Keys(x.Own)) {
			h := heard[mac]
			i = devInfo{cmp.Or(i.Brand, h.Brand), cmp.Or(i.Model, h.Model), cmp.Or(i.Software, h.Software)}
		}
		if old := d.devInfo; waiting && (i.Model == "" || i.Model == old.Model) { // a neighbour that is still to be read may know more
			i = devInfo{cmp.Or(i.Brand, old.Brand), cmp.Or(i.Model, old.Model), cmp.Or(i.Software, old.Software)}
		}
		if i == d.devInfo {
			continue
		}
		if d.Model == i.Model && d.Software != "" && i.Software != "" && d.Software != i.Software {
			s.conn.append(connEntry{Time: time.Now().Unix(), Switch: d.ID, Name: d.Name, Kind: connSoftware, From: d.Software, To: i.Software})
		}
		d.devInfo = i
		s.st.markDirty()
	}
}

func (s *Server) snmpData(id string) (st snmpState) {
	s.snmp.mu.Lock()
	defer s.snmp.mu.Unlock()
	if x := s.snmp.m[id]; x != nil && s.st.st.Locals[id] != nil && x.addr == s.st.st.Locals[id].Address {
		st = *x
	}
	return st
}

// ---- which port is which ----

var plainPort = regexp.MustCompile(`(?i)^(?:p|port|ge|gi|g|fa|e|eth|(?:bridge/)?ether|lan|(?:fast|gigabit|tengigabit)?ethernet)?[\d/.:]*?(\d+)$`)

// portNum: gi0/7 is port 7; SFP1 and te1/0/1 are not port 1.
func portNum(p string) int {
	m := plainPort.FindStringSubmatch(strings.ReplaceAll(p, " ", ""))
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func samePort(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if strings.EqualFold(a, b) {
		return true
	}
	_, errA := strconv.Atoi(a)
	_, errB := strconv.Atoi(b)
	return (errA == nil) != (errB == nil) && portNum(a) == portNum(b) && portNum(a) > 0
}

func (p *swPort) is(name string) bool {
	return samePort(p.Name, name) || samePort(p.Full, name) || slices.ContainsFunc(p.Names, func(n string) bool { return strings.EqualFold(n, name) })
}

// ---- whose MAC address is it ----

type macOwner struct {
	dev   map[string]string // MAC address to device
	host  map[string]string // of a guest: its host
	guest map[string]string // of a guest: its name
	ip    map[string]string
	name  map[string]string // named on Network → MAC Addresses
}

func (s *Server) macOwners(p places) macOwner {
	o := macOwner{map[string]string{}, map[string]string{}, map[string]string{}, map[string]string{}, map[string]string{}}
	add := func(m map[string]string, mac, id string) {
		if old, ok := m[mac]; ok && old != id {
			id = ""
		}
		m[mac] = id
	}
	for m, id := range p.mac {
		o.dev[m] = id
	}
	s.net.mu.Lock()
	for ip, h := range s.net.f.Hosts {
		if h.MAC == "" || !h.Up {
			continue
		}
		o.ip[h.MAC] = ip
		if id := p.ip[ip]; id != "" && !s.otherMAC(id, h.MAC) {
			add(o.dev, h.MAC, id)
		}
	}
	for mac, x := range s.net.f.MACs {
		if x.Name != "" {
			o.name[mac] = x.Name
		}
	}
	s.net.mu.Unlock()
	for id := range s.st.st.SNMP {
		if d := s.snmpData(id).data; d != nil {
			for m := range d.Own {
				add(o.dev, m, id)
			}
		}
	}
	for _, h := range s.st.st.Agents {
		if h.Status == StatusPending || h.Guests == nil || h.Guests.Error != "" {
			continue
		}
		for i := range h.Guests.Guests {
			g := &h.Guests.Guests[i]
			for _, m := range g.MACs {
				if !g.Template && o.dev[m] != h.ID {
					add(o.host, m, h.ID)
					o.guest[m] = g.Name
				}
			}
		}
	}
	return o
}

func masterMACs() map[string]bool {
	out := map[string]bool{}
	cards, _ := net.Interfaces()
	for _, c := range cards {
		if len(c.HardwareAddr) == 6 {
			out[c.HardwareAddr.String()] = true
		}
	}
	return out
}

var ownMACs = masterMACs

type portFind struct {
	dev, sw string
	port    *swPort
	why     string
}

// seenOn: the only port where the switch sees or hears this device.
func (p *places) seenOn(d *swData, o macOwner, id string) *swPort {
	var at *swPort
	for _, x := range d.Ports {
		if slices.ContainsFunc(x.MACs, func(m string) bool { return o.dev[m] == id || o.host[m] == id }) ||
			slices.ContainsFunc(x.Neighbors, func(n proto.Neighbor) bool { return p.neighbor(&n) == id }) {
			if at != nil {
				return nil
			}
			at = x
		}
	}
	return at
}

// uplink: the port to the device the switch itself is connected via.
func (s *Server) uplink(p *places, d *swData, o macOwner, id string) (*swPort, string) {
	for _, r := range s.viaChain(id) {
		if s.st.st.Virtuals[r.ID] == nil {
			return p.seenOn(d, o, r.ID), r.ID
		}
	}
	return nil, ""
}

// snmpFinds: which device is on which port. A port with several devices has
// something in between, so nothing is said about it. A switch or a router is
// only said to be behind this one when the master is on another port.
func (s *Server) snmpFinds(p places, now time.Time) (out []portFind) {
	if len(s.st.st.SNMP) == 0 {
		return nil
	}
	o, me := s.macOwners(p), ownMACs()
	p.mac = o.dev
	gw := ""
	if g := s.gateway(); g != nil {
		gw = g.ID
	}
	var set []portFind // already connected via this switch
	for _, id := range slices.Sorted(maps.Keys(s.st.st.SNMP)) {
		st := s.snmpData(id)
		if _, err := s.snmpDev(id); err != nil || st.data == nil || now.Sub(st.okAt) > s.snmpFresh() {
			continue
		}
		up, _ := s.uplink(&p, st.data, o, id)
		for _, c := range s.connected(id) {
			x := p.seenOn(st.data, o, c.ID)
			if x == nil || x == up || slices.ContainsFunc(x.MACs, func(m string) bool { return o.dev[m] != c.ID && s.isSwitch(o.dev[m]) }) ||
				slices.ContainsFunc(x.Neighbors, func(n proto.Neighbor) bool { return !n.Other && p.neighbor(&n) != c.ID }) {
				continue // it can be behind that other switch
			}
			set = append(set, portFind{c.ID, id, x, fmt.Sprintf("The switch sees it on port %s.", x.Name)})
		}
		var master *swPort
		for _, x := range st.data.Ports {
			if slices.ContainsFunc(x.MACs, func(m string) bool { return me[m] }) {
				master = x
			}
		}
		for _, x := range st.data.Ports {
			below := master != nil && master != x
			heard := map[string]*proto.Neighbor{}
			for i := range x.Neighbors {
				heard[x.Neighbors[i].Chassis] = &x.Neighbors[i]
			}
			if len(heard) > 1 {
				continue
			}
			if len(heard) == 1 {
				n := &x.Neighbors[0]
				if dev := p.neighbor(n); dev != "" && dev != id && dev != gw && (below || (!s.isSwitch(dev) && (n.Other || s.st.st.Agents[dev] != nil))) {
					out = append(out, portFind{dev, id, x, fmt.Sprintf("The switch hears it on port %s (LLDP).", x.Name)})
				}
				continue
			}
			found := map[string]bool{}
			for _, m := range x.MACs {
				switch {
				case o.host[m] != "":
					found[o.host[m]] = true
				case o.dev[m] != "":
					found[o.dev[m]] = true
				default:
					found["?"+m] = true
				}
			}
			if len(found) != 1 {
				continue
			}
			for dev := range found {
				if dev[0] != '?' && dev != id && dev != gw && (below || !s.isSwitch(dev)) {
					out = append(out, portFind{dev, id, x, fmt.Sprintf("The switch sees its MAC address on port %s.", x.Name)})
				}
			}
		}
	}
	for _, f := range set {
		if !slices.ContainsFunc(out, func(x portFind) bool { return x.dev == f.dev }) {
			out = append(out, f)
		}
	}
	return out
}

// ---- the page of the switch ----

type snmpPortDev struct {
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Kind   string `json:"kind,omitempty"`
	On     string `json:"on,omitempty"` // a guest: its host
	MAC    string `json:"mac,omitempty"`
	IP     string `json:"ip,omitempty"`
	Vendor string `json:"vendor,omitempty"`
	Set    bool   `json:"set,omitempty"`     // connected via this port in Coremon
	NoPort bool   `json:"no_port,omitempty"` // connected via this switch, but the port is not set
	LLDP   bool   `json:"lldp,omitempty"`    // it announces itself
}

type snmpPortView struct {
	Name    string        `json:"name"`
	Full    string        `json:"full,omitempty"`
	Alias   string        `json:"alias,omitempty"`
	Off     bool          `json:"off,omitempty"`
	Up      bool          `json:"up,omitempty"`
	Uplink  bool          `json:"uplink,omitempty"` // its first device is the one above the switch
	Speed   int           `json:"speed,omitempty"`
	Devices []snmpPortDev `json:"devices"`
	More    int           `json:"more,omitempty"`
}

// snmpFrom: settings another switch can copy, without the secrets.
type snmpFrom struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	User    string `json:"user,omitempty"`
	Auth    string `json:"auth,omitempty"`
	Priv    string `json:"priv,omitempty"`
}

type snmpView struct {
	Can       bool           `json:"can"`
	Why       string         `json:"why,omitempty"`
	Set       bool           `json:"set"`
	Off       bool           `json:"off,omitempty"` // SNMP is turned off for all switches
	Every     int            `json:"every_min,omitempty"`
	NextAt    int64          `json:"next_at,omitempty"`
	Version   string         `json:"version,omitempty"`
	User      string         `json:"user,omitempty"`
	Auth      string         `json:"auth,omitempty"`
	Priv      string         `json:"priv,omitempty"`
	Reading   bool           `json:"reading,omitempty"`
	ReadAt    int64          `json:"read_at,omitempty"`
	Error     string         `json:"error,omitempty"`
	Partial   string         `json:"partial,omitempty"`
	Knows     int            `json:"knows,omitempty"` // devices whose IP address it knows
	Ports     []snmpPortView `json:"ports,omitempty"`
	From      []snmpFrom     `json:"from,omitempty"`
	Elsewhere []connRef      `json:"elsewhere,omitempty"` // connected via it, but not on one of these ports
}

func (s *Server) snmpViewOf(id string, most int) snmpView {
	v := snmpView{Can: true, Off: s.st.st.Settings.SNMPOff, Every: s.snmpMin()}
	if _, err := s.snmpDev(id); err != nil {
		v.Can, v.Why = false, err.Error()
	}
	cfg := s.st.st.SNMP[id]
	if cfg == nil {
		return v
	}
	v.Set, v.Version, v.User, v.Auth, v.Priv = true, cfg.Version, cfg.User, cfg.Auth, cfg.Priv
	st := s.snmpData(id)
	v.Reading, v.Error = st.reading, st.err
	if v.Can && !v.Off && !st.tried.IsZero() && s.st.st.Locals[id].Maint == nil {
		v.NextAt = s.snmpDue(&st).Unix()
	}
	if st.data == nil || !v.Can {
		return v
	}
	v.ReadAt, v.Partial = st.okAt.Unix(), st.data.Part
	known := map[string]bool{}
	for _, m := range st.addrs {
		known[m] = true
	}
	v.Knows = len(known)
	p := s.viaPlaces()
	o := s.macOwners(p)
	p.mac = o.dev
	conn := s.connected(id)
	up, above := s.uplink(&p, st.data, o, id)
	at := make([]int, len(conn))
	for i, c := range conn {
		at[i] = slices.IndexFunc(st.data.Ports, func(x *swPort) bool { return strings.EqualFold(x.Name, c.Port) })
		if at[i] < 0 && c.Port != "" {
			at[i] = slices.IndexFunc(st.data.Ports, func(x *swPort) bool { return x.is(c.Port) })
		}
		if x := p.seenOn(st.data, o, c.ID); at[i] < 0 && c.Port == "" && x != nil && x != up {
			at[i] = slices.Index(st.data.Ports, x)
		}
		if at[i] < 0 {
			v.Elsewhere = append(v.Elsewhere, c)
		}
	}
	for i, x := range st.data.Ports {
		now := portNow{Up: x.Up, Off: x.Off, Speed: x.Speed}
		if st.ports != nil && st.ports.at.After(st.okAt) {
			if n, ok := st.ports.ports[x.Index]; ok {
				now = n
			}
		}
		pv := snmpPortView{Name: x.Name, Full: x.Full, Off: now.Off, Up: now.Up, Devices: []snmpPortDev{}}
		if x.Alias != x.Name {
			pv.Alias = x.Alias
		}
		if now.Up {
			pv.Speed = now.Speed
		}
		seen := map[string]bool{}
		if ref := s.devRefOf(above); x == up && ref != nil {
			seen[ref.ID], pv.Uplink = true, true
			pv.Devices = append(pv.Devices, snmpPortDev{ID: ref.ID, Name: ref.Name})
		}
		for j, c := range conn {
			if at[j] == i {
				seen[c.ID] = true
				pv.Devices = append(pv.Devices, snmpPortDev{ID: c.ID, Name: c.Name, Kind: c.Kind, Set: true, NoPort: c.Port == ""})
			}
		}
		heard := map[string]bool{}
		for _, n := range x.Neighbors {
			heard[n.Chassis] = true
			dev := snmpPortDev{LLDP: true, Name: neighbor{n}.label()}
			if ref := s.devRefOf(p.neighbor(&n)); ref != nil {
				if seen[ref.ID] {
					continue
				}
				seen[ref.ID] = true
				dev.ID, dev.Name = ref.ID, ref.Name
			} else if len(n.IPs) > 0 {
				dev.IP = n.IPs[0]
			}
			pv.Devices = append(pv.Devices, dev)
		}
		var rest []snmpPortDev
		for _, m := range x.MACs {
			if ref := s.devRefOf(o.dev[m]); ref != nil {
				if !seen[ref.ID] {
					seen[ref.ID] = true
					pv.Devices = append(pv.Devices, snmpPortDev{ID: ref.ID, Name: ref.Name})
				}
				continue
			}
			if heard[m] {
				continue
			}
			dev := snmpPortDev{MAC: m, IP: o.ip[m], Name: o.name[m]}
			if h := s.devRefOf(o.host[m]); h != nil {
				dev.Name, dev.On = o.guest[m], h.Name
			}
			rest = append(rest, dev)
		}
		room := max(most-len(pv.Devices), 0)
		if len(rest) > room {
			pv.More, rest = len(rest)-room, rest[:room]
		}
		for k := range rest {
			rest[k].Vendor = s.ouiVendor(rest[k].MAC)
		}
		pv.Devices = append(pv.Devices, rest...)
		v.Ports = append(v.Ports, pv)
	}
	return v
}

func (s *Server) handleSNMPGet(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	v := s.snmpViewOf(r.PathValue("id"), maxPortShown)
	for id, c := range s.st.st.SNMP {
		if d := s.st.st.Locals[id]; d != nil && id != r.PathValue("id") {
			v.From = append(v.From, snmpFrom{id, d.Name, c.Version, c.User, c.Auth, c.Priv})
		}
	}
	sortByName(v.From, func(x snmpFrom) string { return x.Name })
	writeJSON(w, v)
}

func (s *Server) snmpPorts(id string) (n int) {
	if d := s.snmpData(id).data; d != nil {
		for _, p := range d.Ports {
			if p.physical() {
				n++
			}
		}
	}
	return n
}

type switchRow struct {
	Dev  devRef   `json:"dev"`
	SNMP snmpView `json:"snmp"`
}

type switchesView struct {
	Switches []switchRow `json:"switches"`
	Without  []devRef    `json:"without"` // switches without SNMP
	Off      bool        `json:"off,omitempty"`
	Every    int         `json:"every_min"`
}

func (s *Server) handleNetSwitches(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	v := switchesView{Switches: []switchRow{}, Without: []devRef{}, Off: s.st.st.Settings.SNMPOff, Every: s.snmpMin()}
	for id, d := range s.st.st.Locals {
		ref := devRef{ID: id, Name: d.Name}
		if s.st.st.SNMP[id] != nil {
			v.Switches = append(v.Switches, switchRow{ref, s.snmpViewOf(id, maxPortSearch)})
		} else if d.IsSwitch {
			v.Without = append(v.Without, ref)
		}
	}
	sortByName(v.Switches, func(x switchRow) string { return x.Dev.Name })
	sortByName(v.Without, func(x devRef) string { return x.Name })
	writeJSON(w, v)
}

func checkSNMPSecret(what, v string, min int) error {
	if !utf8.ValidString(v) || strings.ContainsFunc(v, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return fmt.Errorf("%s contains characters that are not allowed", what)
	}
	if n := utf8.RuneCountInString(v); n < min || n > maxSNMPSecret {
		return fmt.Errorf("%s needs %d to %d characters", what, min, maxSNMPSecret)
	}
	return nil
}

// newSNMP: an empty password or community keeps the stored one.
func newSNMP(old *snmpCfg, c snmpCfg) (snmpCfg, error) {
	if old == nil || old.Version != c.Version {
		old = &snmpCfg{}
	}
	keep := func(v *string, stored string) {
		if *v == "" {
			*v = stored
		}
	}
	switch c.Version {
	case "2c":
		keep(&c.Community, old.Community)
		return snmpCfg{Version: "2c", Community: c.Community}, checkSNMPSecret("the community", c.Community, 1)
	case "3":
		c.Community = ""
		if c.User == old.User {
			keep(&c.AuthPass, old.AuthPass)
			keep(&c.PrivPass, old.PrivPass)
		}
		if _, ok := snmpAuth[c.Auth]; !ok {
			return c, errors.New("choose a SHA type")
		}
		if _, ok := snmpPriv[c.Priv]; !ok {
			return c, errors.New("choose the encryption")
		}
		return c, errors.Join(checkSNMPSecret("the user name", c.User, 1), checkSNMPSecret("the first password", c.AuthPass, minSNMPPass),
			checkSNMPSecret("the second password", c.PrivPass, minSNMPPass))
	}
	return c, errors.New("choose SNMP v3 or v2c")
}

func (c *snmpCfg) detail() string {
	if c.Version == "3" {
		return "SNMP v3, user " + c.User + ", " + c.Auth + " and " + c.Priv
	}
	return "SNMP v2c"
}

func (s *Server) handleSNMPSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		snmpCfg
		Test bool   `json:"test"`
		From string `json:"from"` // take what is left empty from this switch
	}
	if !readJSON(w, r, &req, 4096) {
		return
	}
	s.st.mu.Lock()
	d, err := s.snmpDev(r.PathValue("id"))
	if err == nil && s.st.st.Settings.SNMPOff {
		err = errors.New("SNMP is turned off in the settings")
	}
	if err != nil {
		s.st.mu.Unlock()
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	old, copied := s.st.st.SNMP[d.ID], ""
	if req.From != "" {
		src := s.st.st.Locals[req.From]
		if old = s.st.st.SNMP[req.From]; old == nil || src == nil {
			s.st.mu.Unlock()
			http.Error(w, "the switch to copy from has no SNMP settings anymore", http.StatusConflict)
			return
		}
		if req.Community == "" && (req.Version == "2c" || req.AuthPass == "" || req.PrivPass == "") {
			copied = ", copied from " + src.Name
		}
	}
	cfg, err := newSNMP(old, req.snmpCfg)
	if err != nil {
		s.st.mu.Unlock()
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.Test {
		addr := d.Address
		s.st.mu.Unlock()
		s.snmpTest(w, r, cfg, addr)
		return
	}
	defer s.st.mu.Unlock()
	if s.st.st.SNMP == nil {
		s.st.st.SNMP = map[string]*snmpCfg{}
	}
	info := d.devInfo
	s.dropSNMP(d.ID)
	d.devInfo = info
	s.st.st.SNMP[d.ID] = &cfg
	s.writeLocalAudit(r, "device.snmp_set", d, cfg.detail()+copied)
	s.st.markDirty()
	s.snmpStart(d, time.Now(), true)
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) snmpTest(w http.ResponseWriter, r *http.Request, cfg snmpCfg, addr string) {
	ctx, cancel := context.WithTimeout(r.Context(), snmpTestTime)
	defer cancel()
	fail := func(err error) { writeJSON(w, map[string]string{"error": snmpErrText(err, &cfg)}) }
	cl, err := cfg.dial(ctx, addr, "")
	if err != nil {
		fail(err)
		return
	}
	defer cl.close()
	sys, err := cl.get(oidSysDescr, oidSysName)
	if err != nil {
		fail(err)
		return
	}
	ports, err := cl.ports(&swData{Own: map[string]bool{}})
	if err != nil {
		fail(err)
		return
	}
	n, up := 0, 0
	for _, p := range ports {
		if p.physical() {
			n++
			if p.Up {
				up++
			}
		}
	}
	writeJSON(w, map[string]any{"name": pduText(sys[oidSysName], 128), "descr": pduText(sys[oidSysDescr], 256), "ports": n, "up": up})
}

func (s *Server) handleSNMPRead(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	d, err := s.snmpDev(r.PathValue("id"))
	if err == nil && s.st.st.Settings.SNMPOff {
		err = errors.New("SNMP is turned off in the settings")
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if s.st.st.SNMP[d.ID] == nil {
		http.Error(w, "SNMP is not set up for this switch", http.StatusConflict)
		return
	}
	writeJSON(w, map[string]bool{"started": s.snmpStart(d, time.Now(), true)})
}

func (s *Server) handleSNMPRemove(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	d := s.localOr404(w, r)
	if d == nil {
		return
	}
	if s.dropSNMP(d.ID) {
		s.writeLocalAudit(r, "device.snmp_removed", d, "")
		s.st.markDirty()
	}
	writeJSON(w, map[string]bool{"ok": true})
}
