package master

// Activity > Connectivity: what changes on the ports of the switches that are
// read over SNMP. Between two full readings only the state of the ports is
// asked for. Most switches also say when a port last changed, which gives the
// exact time and shows an interruption that no check saw.

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"time"
)

const (
	connFile         = "connectivity.jsonl"
	portCheckDefault = 60 // seconds
	portCheckTime    = 25 * time.Second
	portChecksAtOnce = 8
)

var portCheckChoices = []int{30, 60, 300, 600}

const (
	connDown    = "down"
	connUp      = "up"
	connBrief   = "brief"    // down and up again between two checks
	connBriefUp = "brief_up" // up and down again between two checks
	connSpeed   = "speed"
	connOff     = "off" // turned off in the switch
	connOn      = "on"
	connRestart = "restart"
)

type portNow struct {
	Up, Off bool
	Speed   int
	Changed uint32    // the uptime of the switch at the last change, in 1/100 s; 0 is unknown
	since   time.Time // down since, when known
	about   bool
}

type portCheck struct {
	at     time.Time
	uptime uint32 // 1/100 s
	ports  map[int]portNow
}

type connEntry struct {
	Time    int64  `json:"time"`
	Switch  string `json:"switch"`
	Name    string `json:"name"` // of the switch
	Port    string `json:"port,omitempty"`
	Alias   string `json:"alias,omitempty"`
	Kind    string `json:"kind"`
	Speed   int    `json:"speed,omitempty"` // Mbit/s
	Was     int    `json:"was,omitempty"`
	Sec     int64  `json:"sec,omitempty"` // how long it was down; brief: at most
	About   bool   `json:"about,omitempty"`
	Dev     string `json:"dev,omitempty"` // the only device on the port
	DevName string `json:"dev_name,omitempty"`
}

func (s *Server) portCheckSec() int { return cmp.Or(s.st.st.Settings.SNMPPortSec, portCheckDefault) }

func secText(sec int) string {
	if sec < 60 {
		return plural(sec, "second")
	}
	return plural(sec/60, "minute")
}

func everySecText(sec int) string {
	switch {
	case sec < 60:
		return "every " + plural(sec, "second")
	case sec == 60:
		return "every minute"
	}
	return everyText(sec / 60)
}

func linkSpeed(m int) string {
	if m >= 1000 {
		return strconv.FormatFloat(float64(m/100)/10, 'f', -1, 64) + " Gbit/s"
	}
	return itoa(m) + " Mbit/s"
}

func downText(sec int64) string {
	switch {
	case sec < 120:
		return plural(int(max(sec, 1)), "second")
	case sec < 2*3600:
		return plural(int((sec+30)/60), "minute")
	}
	return spanText(sec)
}

func (e *connEntry) text() string {
	speed := ""
	if e.Speed > 0 {
		speed = ", " + linkSpeed(e.Speed)
	}
	switch e.Kind {
	case connDown:
		return "Down"
	case connUp:
		if e.Sec == 0 {
			return "Up" + speed
		}
		about := ""
		if e.About {
			about = "about "
		}
		return "Up" + speed + ", after being down for " + about + downText(e.Sec)
	case connBrief:
		return "Down for less than " + downText(e.Sec) + ", up again" + speed
	case connBriefUp:
		return "Up briefly, then down again"
	case connSpeed:
		return "Speed changed from " + linkSpeed(e.Was) + " to " + linkSpeed(e.Speed)
	case connOff:
		return "Turned off in the switch"
	case connOn:
		if speed != "" {
			return "Turned on in the switch, up" + speed
		}
		return "Turned on in the switch"
	case connRestart:
		return "The switch restarted"
	}
	return e.Kind
}

// ---- comparing two checks ----

// when: the moment of a change, from the uptime the switch noted for it. A
// change of just now is left for the next check: some switches always say "now".
func (c *portCheck) when(ticks uint32) (time.Time, bool) {
	age := time.Duration(c.uptime-ticks) * 10 * time.Millisecond
	if ticks == 0 || ticks > c.uptime || age < 2*time.Second {
		return time.Time{}, false
	}
	return c.at.Add(-age), true
}

// restarted: the uptime is far behind the time that passed. It starts at 0
// again by itself after 497 days.
func (c *portCheck) restarted(old *portCheck) bool {
	if c.uptime == 0 || old.uptime == 0 {
		return false
	}
	passed := c.at.Sub(old.at)
	gone, slack := time.Duration(c.uptime-old.uptime)*10*time.Millisecond, time.Minute/2+passed/20
	return passed-gone > slack || (c.uptime < old.uptime && gone-passed > slack)
}

// changes since the check before. It also notes in c since when ports are down.
func (c *portCheck) changes(old *portCheck, ports []*swPort) (out []connEntry) {
	if old != nil && c.restarted(old) {
		out = append(out, connEntry{Time: c.at.Add(-time.Duration(c.uptime) * 10 * time.Millisecond).Unix(), Kind: connRestart})
		old = nil
	}
	for _, p := range ports {
		n, ok := c.ports[p.Index]
		if !ok || !p.physical() {
			continue
		}
		var o portNow
		if old != nil {
			o, ok = old.ports[p.Index]
		}
		if old == nil || !ok {
			if !n.Up {
				n.since, _ = c.when(n.Changed)
				c.ports[p.Index] = n
			}
			continue
		}
		at, exact := c.when(n.Changed)
		moved := exact && n.Changed != o.Changed && at.After(old.at.Add(-3*time.Second))
		if !moved {
			at = c.at
		}
		add := func(e connEntry) {
			e.Time, e.Port = at.Unix(), p.Name
			if p.Alias != p.Name {
				e.Alias = p.Alias
			}
			out = append(out, e)
		}
		n.since, n.about = o.since, o.about
		down := func() { n.since, n.about = at, !moved }
		speed := 0
		if n.Up {
			speed = n.Speed
		}
		switch {
		case n.Off && !o.Off:
			add(connEntry{Kind: connOff})
			if o.Up {
				down()
			}
		case o.Off && !n.Off:
			add(connEntry{Kind: connOn, Speed: speed})
		case o.Up && !n.Up:
			add(connEntry{Kind: connDown})
			down()
		case n.Up && !o.Up:
			e := connEntry{Kind: connUp, Speed: speed}
			if !o.since.IsZero() {
				e.Sec, e.About = max(int64(at.Sub(o.since).Round(time.Second)/time.Second), 1), o.about || !moved
			}
			add(e)
		case moved && n.Up:
			most := at.Sub(old.at)
			if most <= 0 {
				most = c.at.Sub(old.at)
			}
			add(connEntry{Kind: connBrief, Speed: speed, Sec: int64((most + time.Second - 1) / time.Second)})
		case moved:
			add(connEntry{Kind: connBriefUp})
			down()
		case n.Changed != o.Changed && n.Changed != 0 && !exact && n.Up == o.Up:
			n.Changed = o.Changed // see when
		}
		if n.Up && o.Up && n.Speed > 0 && o.Speed > 0 && n.Speed != o.Speed {
			at = c.at
			add(connEntry{Kind: connSpeed, Speed: n.Speed, Was: o.Speed})
		}
		c.ports[p.Index] = n
	}
	slices.SortStableFunc(out, func(a, b connEntry) int { return cmp.Compare(a.Time, b.Time) })
	return out
}

// ---- the checks ----

func (s *Server) portCheckLoop(stop <-chan struct{}) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-t.C:
			s.portCheckTick(now)
		}
	}
}

func (s *Server) portCheckTick(now time.Time) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	if s.st.st.Settings.SNMPOff {
		return
	}
	every := time.Duration(s.portCheckSec()) * time.Second
	s.startPortChecks(now, now.Add(time.Second-every))
}

// startPortChecks checks the switches not asked since then, and returns the
// ones still to be done. Needs st.mu.
func (s *Server) startPortChecks(now, since time.Time) (left []string) {
	s.snmp.mu.Lock()
	defer s.snmp.mu.Unlock()
	busy := 0
	for _, x := range s.snmp.m {
		if x.checking {
			busy++
		}
	}
	for id, cfg := range s.st.st.SNMP {
		x := s.snmp.m[id]
		d, err := s.snmpDev(id)
		if err != nil || d.Maint != nil || x == nil || x.data == nil || x.addr != d.Address || (!x.checking && x.asked.After(since)) {
			continue
		}
		left = append(left, id)
		if x.reading || x.checking || busy >= portChecksAtOnce {
			continue
		}
		busy++
		x.checking, x.asked = true, now
		go s.checkPorts(id, x, *cfg, x.noBulk)
	}
	return left
}

// handleConnCheck checks all switches now and answers when they are done.
func (s *Server) handleConnCheck(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), portCheckTime+5*time.Second)
	defer cancel()
	for {
		s.st.mu.Lock()
		if s.st.st.Settings.SNMPOff {
			s.st.mu.Unlock()
			http.Error(w, "SNMP is turned off in the settings", http.StatusConflict)
			return
		}
		left := s.startPortChecks(time.Now(), start.Add(-time.Nanosecond))
		if len(left) == 0 || ctx.Err() != nil {
			break // still locked
		}
		s.st.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-time.After(200 * time.Millisecond):
		}
	}
	defer s.st.mu.Unlock()
	checked, failed := 0, []string{}
	for id := range s.st.st.SNMP {
		d, err := s.snmpDev(id)
		if err != nil || d.Maint != nil {
			continue
		}
		if x := s.snmpData(id); x.checking || x.silent || x.asked.Before(start) {
			failed = append(failed, d.Name)
		} else {
			checked++
		}
	}
	slices.Sort(failed)
	writeJSON(w, map[string]any{"checked": checked, "failed": failed})
}

func (s *Server) checkPorts(id string, x *snmpState, cfg snmpCfg, noBulk bool) {
	ctx, cancel := context.WithTimeout(context.Background(), portCheckTime)
	defer cancel()
	c, noBulk, err := cfg.checkPorts(ctx, x.addr, noBulk)
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	s.snmp.mu.Lock()
	x.checking, x.silent = false, err != nil
	if err == nil {
		x.noBulk = noBulk
	}
	d := s.st.st.Locals[id]
	if err != nil || d == nil || s.snmp.m[id] != x {
		s.snmp.mu.Unlock()
		return
	}
	found := c.changes(x.ports, x.data.Ports)
	x.ports = c
	s.snmp.mu.Unlock()
	if len(found) > 0 {
		s.noteConn(d, found)
	}
}

// portNext: when the first switch is checked again.
func (s *Server) portNext(now time.Time) (next time.Time) {
	for id := range s.st.st.SNMP {
		d, err := s.snmpDev(id)
		if err != nil || d.Maint != nil {
			continue
		}
		at := now
		if x := s.snmpData(id); !x.asked.IsZero() {
			at = x.asked.Add(time.Duration(s.portCheckSec()) * time.Second)
		}
		if next.IsZero() || at.Before(next) {
			next = at
		}
	}
	return next
}

// noteConn needs st.mu.
func (s *Server) noteConn(d *LocalDevice, found []connEntry) {
	alone := map[string]snmpPortDev{}
	for _, p := range s.snmpViewOf(d.ID, maxPortShown).Ports {
		if x := p.onlyDevice(); x != nil {
			alone[p.Name] = *x
		}
	}
	for _, e := range found {
		e.Switch, e.Name = d.ID, d.Name
		if e.Port != "" {
			e.Dev, e.DevName = alone[e.Port].ID, alone[e.Port].Name
		}
		s.conn.append(e)
	}
}

// onlyDevice: a host with its own guests is one device.
func (p *snmpPortView) onlyDevice() *snmpPortDev {
	var one *snmpPortDev
	for i := range p.Devices {
		x := &p.Devices[i]
		if x.On != "" && slices.ContainsFunc(p.Devices, func(h snmpPortDev) bool { return h.ID != "" && h.Name == x.On }) {
			continue
		}
		if one != nil {
			return nil
		}
		one = x
	}
	if one == nil || one.Name == "" || p.More > 0 {
		return nil
	}
	return one
}

// ---- the page ----

type connRow struct {
	connEntry
	Text string `json:"text"`
}

func (s *Server) handleConnectivity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	all, seen := []connRow{}, map[string]string{}
	for _, l := range s.conn.newest() {
		var e connEntry
		if json.Unmarshal(l, &e) != nil {
			continue
		}
		all = append(all, connRow{e, e.text()})
		if seen[e.Switch] == "" {
			seen[e.Switch] = e.Name
		}
	}
	slices.SortStableFunc(all, func(a, b connRow) int { return cmp.Compare(b.Time, a.Time) })
	s.st.mu.Lock()
	names := s.deviceNames()
	set := s.st.st.Settings
	sec, read := s.portCheckSec(), 0
	for id := range s.st.st.SNMP {
		if _, err := s.snmpDev(id); err == nil {
			seen[id] = names[id]
			read++
		}
	}
	s.st.mu.Unlock()
	for id := range seen {
		seen[id] = cmp.Or(names[id], seen[id])
	}
	sw, kind := q.Get("switch"), q.Get("kind")
	f := readLogFilter(q, time.Now())
	p := pageOf(f, all, func(e *connRow) int64 { return e.Time }, func(e *connRow) bool {
		return (sw == "" || e.Switch == sw) && (kind == "" || connGroup(e.Kind) == kind) &&
			f.has("port "+e.Port, e.Alias, e.Text, e.Name, names[e.Switch], e.DevName, names[e.Dev])
	})
	writeJSON(w, struct {
		logPage[connRow]
		Names     map[string]string `json:"names"`
		Switches  map[string]string `json:"switches"`
		Read      int               `json:"read"` // switches with SNMP
		Off       bool              `json:"off"`
		Every     string            `json:"every"`
		Interval  string            `json:"interval"`
		Retention int               `json:"retention_days"`
	}{p, names, seen, read, set.SNMPOff, everySecText(sec), secText(sec), set.RetentionDays})
}

// connGroup: the kinds of the filter.
func connGroup(kind string) string {
	switch kind {
	case connBriefUp:
		return connBrief
	case connOn:
		return connOff
	}
	return kind
}
