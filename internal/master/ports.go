package master

// Detailed scan (Settings → Network scan): every few hours a TCP connect to a
// fixed list of well-known ports, to see what a device may run. No
// monitoring: nothing is good or bad, a port that does not answer is simply
// not listed. The master scans the addresses its ping sweep found in the
// subnets that are on; an agentless device checked by an agent is scanned
// by that agent (CmdPortScan, with this list), whatever its subnet, and the
// master never takes over. Results live in ports.json (not in backups).

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"coremon/internal/probe"
	"coremon/internal/proto"
)

type scanPort struct {
	Port int
	Name string
}

// Each port once; where two things commonly use it, both names.
var scanPorts = []scanPort{
	{21, "ftp"}, {22, "ssh"}, {23, "telnet"}, {25, "smtp"}, {53, "dns"}, {80, "http"}, {88, "kerberos"},
	{110, "pop3"}, {139, "netbios"}, {143, "imap"}, {389, "ldap"}, {443, "https"}, {445, "smb"},
	{465, "smtps"}, {636, "ldaps"}, {873, "rsync"}, {990, "ftps"}, {993, "imaps"}, {995, "pop3s"},
	{1433, "mssql"}, {1521, "oracle"}, {1883, "mqtt"}, {2049, "nfs"}, {2375, "docker"},
	{2376, "docker-tls"}, {3000, "http-alt"}, {3268, "global catalog"}, {3306, "mysql / mariadb"},
	{3389, "rdp"}, {5000, "synology"}, {5001, "synology-https"}, {5432, "postgresql"},
	{5900, "vnc"}, {5901, "vnc"}, {5985, "winrm"}, {5986, "winrm-https"}, {6443, "kubernetes-api"},
	{8000, "http-alt"}, {8006, "proxmox"}, {8007, "proxmox backup"}, {8008, "http-alt"},
	{8080, "http-alt"}, {8081, "http-alt"}, {8443, "https-alt"}, {8883, "mqtts"}, {8888, "http-alt"},
	{9000, "http-alt"}, {9090, "cockpit / prometheus"}, {9443, "https-alt"}, {10000, "webmin"},
}

var detailHours = []int{3, 12, 24, 48, 168}

const (
	defaultDetailHours = 24
	portTimeout        = time.Second
	masterPortsAtOnce  = 50
	agentPortsAtOnce   = 20
	portHostsAtOnce    = 8                // addresses the master scans at the same time
	portScanRetry      = 30 * time.Minute // after an agent's scan failed
	portsFileName      = "ports.json"
)

func portNumbers() []int {
	out := make([]int, len(scanPorts))
	for i, p := range scanPorts {
		out[i] = p.Port
	}
	return out
}

var portNames = func() map[int]string {
	m := map[int]string{}
	for _, p := range scanPorts {
		m[p.Port] = p.Name
	}
	return m
}()

type portScan struct {
	At   int64  `json:"at"`
	IP   string `json:"ip,omitempty"` // device results: the address the agent scanned
	By   string `json:"by,omitempty"` // device results: the agent that scanned
	Open []int  `json:"open"`
	Err  string `json:"error,omitempty"` // device results: the agent could not scan it
}

type portFile struct {
	Hosts map[string]*portScan `json:"hosts"` // by IP: the master's scans
	Devs  map[string]*portScan `json:"devs"`  // by device ID: scanned by the agent that checks it
}

type portState struct {
	mu     sync.Mutex
	f      portFile
	busy   map[string]bool // IPs being scanned by the master now
	runs   int             // scans of the master running now
	kick   chan struct{}
	save   sync.Mutex
	saving sync.WaitGroup // work started in the background (tests wait for it)
}

func (s *Server) portsPath() string { return filepath.Join(s.cfg.DataDir, portsFileName) }

func (s *Server) loadPorts() {
	s.ports.kick = make(chan struct{}, 1)
	s.ports.busy = map[string]bool{}
	s.ports.f = portFile{Hosts: map[string]*portScan{}, Devs: map[string]*portScan{}}
	if b, err := os.ReadFile(s.portsPath()); err == nil {
		var f portFile
		if json.Unmarshal(b, &f) == nil {
			if f.Hosts != nil {
				s.ports.f.Hosts = f.Hosts
			}
			if f.Devs != nil {
				s.ports.f.Devs = f.Devs
			}
		}
	}
}

func (s *Server) savePorts() {
	s.ports.save.Lock()
	defer s.ports.save.Unlock()
	s.st.mu.Lock()
	frozen := s.st.frozen
	s.st.mu.Unlock()
	if frozen {
		return
	}
	s.ports.mu.Lock()
	b, err := json.Marshal(s.ports.f)
	s.ports.mu.Unlock()
	if err == nil {
		if err := writeAtomic(s.portsPath(), b); err != nil {
			log.Printf("detailed scan: %v", err)
		}
	}
}

func (s *Server) kickPorts() {
	select {
	case s.ports.kick <- struct{}{}:
	default:
	}
}

func portLabel(p int) string {
	if n := portNames[p]; n != "" {
		return fmt.Sprintf("%d (%s)", p, n)
	}
	return strconv.Itoa(p)
}

// Network pages: the open ports per address the master scanned.
func (s *Server) portLabels() map[string][]string {
	s.ports.mu.Lock()
	defer s.ports.mu.Unlock()
	out := map[string][]string{}
	for ip, r := range s.ports.f.Hosts {
		for _, p := range r.Open {
			out[ip] = append(out[ip], portLabel(p))
		}
	}
	return out
}

func activeNets(cfg NetScanSettings) []*net.IPNet {
	var out []*net.IPNet
	for _, sn := range cfg.Subnets {
		if n, err := parseNetSubnet(sn.CIDR); err == nil && sn.On {
			out = append(out, n)
		}
	}
	return out
}

func inScanNets(nets []*net.IPNet, ip string) bool {
	x := net.ParseIP(ip).To4()
	for _, n := range nets {
		if x != nil && n.Contains(x) {
			return true
		}
	}
	return false
}

func (s *Server) portScanLoop(stop <-chan struct{}) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		case <-s.ports.kick:
		}
		s.portRound(time.Now(), "")
	}
}

// portRound scans what is due. With by (the user who pressed "Detailed scan
// now") it scans every address and device at once.
func (s *Server) portRound(now time.Time, by string) {
	cfg := s.netSettings()
	if !cfg.On || cfg.DetailOff {
		return
	}
	every := int64(cfg.DetailHours) * 3600
	if by != "" {
		every = 0
	}
	nets := activeNets(cfg)

	s.st.mu.Lock()
	byProbe := map[string]bool{} // addresses an agent scans
	for _, d := range s.st.st.Locals {
		if d.Probe != "" {
			byProbe[d.Address] = true
			if d.Resolved != "" {
				byProbe[d.Resolved] = true
			}
		}
	}
	s.probePortJobs(every, now, by)
	s.st.mu.Unlock()

	s.net.mu.Lock()
	up := map[string]bool{}
	known := map[string]bool{}
	for ip, h := range s.net.f.Hosts {
		known[ip] = true
		if h.Up && inScanNets(nets, ip) && !byProbe[ip] {
			up[ip] = true
		}
	}
	s.net.mu.Unlock()

	var due []string
	changed := false
	s.ports.mu.Lock()
	for ip := range s.ports.f.Hosts {
		if !known[ip] || byProbe[ip] {
			delete(s.ports.f.Hosts, ip) // forgotten by the ping sweep, or now an agent's
			changed = true
		}
	}
	for ip := range up {
		if r := s.ports.f.Hosts[ip]; (r == nil || r.At+every <= now.Unix()) && !s.ports.busy[ip] {
			due = append(due, ip)
			s.ports.busy[ip] = true
		}
	}
	s.ports.mu.Unlock()
	if len(due) > 0 {
		slices.SortFunc(due, func(a, b string) int { return int(ipToU32(net.ParseIP(a).To4())) - int(ipToU32(net.ParseIP(b).To4())) })
		s.scanAddresses(due)
	} else if changed {
		s.savePorts()
	}
}

var portSem = make(chan struct{}, masterPortsAtOnce)

// scanAddresses scans from the master; the IPs are marked busy by the caller.
func (s *Server) scanAddresses(ips []string) {
	s.ports.mu.Lock()
	s.ports.runs++
	s.ports.mu.Unlock()
	defer func() {
		s.ports.mu.Lock()
		s.ports.runs--
		s.ports.mu.Unlock()
	}()
	ports := portNumbers()
	work := make(chan string)
	var wg sync.WaitGroup
	for w := 0; w < min(portHostsAtOnce, len(ips)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range work {
				open := probe.OpenPorts(context.Background(), net.ParseIP(ip), ports, portTimeout, portSem)
				s.ports.mu.Lock()
				s.ports.f.Hosts[ip] = &portScan{At: time.Now().Unix(), Open: open}
				delete(s.ports.busy, ip)
				s.ports.mu.Unlock()
			}
		}()
	}
	for _, ip := range ips {
		work <- ip
	}
	close(work)
	wg.Wait()
	s.savePorts()
}

// probePortJobs asks every agent that checks devices to scan those that are
// due, in one job per agent. Under s.st.mu.
func (s *Server) probePortJobs(every int64, now time.Time, by string) {
	s.ports.mu.Lock()
	for id, r := range s.ports.f.Devs {
		if d := s.st.st.Locals[id]; d == nil || d.Probe == "" || d.Probe != r.By {
			delete(s.ports.f.Devs, id)
		}
	}
	due := map[string][]proto.PortTarget{}
	for _, d := range s.st.st.Locals {
		if d.Probe == "" || d.Maint != nil || d.Address == "" {
			continue
		}
		if r := s.ports.f.Devs[d.ID]; r == nil || r.At+every <= now.Unix() {
			due[d.Probe] = append(due[d.Probe], proto.PortTarget{ID: d.ID, Address: d.Address})
		}
	}
	s.ports.mu.Unlock()
	for agentID, list := range due {
		a := s.st.st.Agents[agentID]
		if a == nil || !s.portAgentReady(a, now) || (by == "" && s.recentFailure(a.ID, proto.CmdPortScan, "", portScanRetry)) {
			continue
		}
		slices.SortFunc(list, func(x, y proto.PortTarget) int { return cmpStr(x.ID, y.ID) })
		s.enqueuePortScan(a, list[:min(len(list), probe.MaxScanTargets)], cmp.Or(by, "scheduler"))
	}
}

func cmpStr(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func (s *Server) portAgentReady(a *Agent, now time.Time) bool {
	return a.ProbeCap && !s.belowMin(a) && !a.Removing && a.Status != StatusPending && s.online(a, now.Unix()) &&
		!s.openJob(a.ID, proto.CmdPortScan, "")
}

func (s *Server) enqueuePortScan(a *Agent, list []proto.PortTarget, actor string) *Job {
	p := proto.PortScanParams{Targets: list, Ports: portNumbers(), TimeoutMs: int(portTimeout / time.Millisecond), AtOnce: agentPortsAtOnce}
	params, _ := json.Marshal(p)
	// Worst case every port waits the full second, plus a name lookup per device.
	secs := len(list)*((len(p.Ports)+agentPortsAtOnce-1)/agentPortsAtOnce)*int(portTimeout/time.Second) + 5*len(list) + 60
	return s.enqueue(a, &Job{Type: proto.CmdPortScan, Params: params, Actor: actor, Timeout: min(secs, 3600)})
}

// portScanAnswered stores an agent's results for the devices it was asked
// about and still checks. Under s.st.mu.
func (s *Server) portScanAnswered(a *Agent, j *Job, res proto.Result) {
	if !res.OK {
		return
	}
	var p proto.PortScanParams
	var r proto.PortScanResult
	if json.Unmarshal(j.Params, &p) != nil || json.Unmarshal(res.Data, &r) != nil {
		return
	}
	asked := map[string]bool{}
	for _, t := range p.Targets {
		asked[t.ID] = true
	}
	want := map[int]bool{}
	for _, n := range p.Ports {
		want[n] = true
	}
	now := time.Now().Unix()
	s.ports.mu.Lock()
	for _, h := range r.Hosts {
		d := s.st.st.Locals[h.ID]
		if !asked[h.ID] || d == nil || d.Probe != a.ID {
			continue
		}
		open := []int{}
		for _, n := range h.Open {
			if want[n] && !slices.Contains(open, n) {
				open = append(open, n)
			}
		}
		slices.Sort(open)
		ip := ""
		if x := net.ParseIP(h.IP); x != nil {
			ip = x.String()
		}
		s.ports.f.Devs[h.ID] = &portScan{At: now, IP: ip, By: a.ID, Open: open, Err: clip(cleanLog(h.Error), 200)}
		asked[h.ID] = false
	}
	s.ports.mu.Unlock()
	s.ports.saving.Add(1)
	go func() { defer s.ports.saving.Done(); s.savePorts() }()
}

// ---- the device page ----

type portName struct {
	Port int    `json:"port"`
	Name string `json:"name,omitempty"`
}

type portsHostView struct {
	IP    string     `json:"ip"`
	At    int64      `json:"at"` // 0: not scanned yet
	Open  []portName `json:"open"`
	Error string     `json:"error,omitempty"`
}

type portsView struct {
	Off      bool            `json:"off,omitempty"`     // switched off (or the network scan is)
	Outside  bool            `json:"outside,omitempty"` // not in a subnet that is on
	By       *devRef         `json:"by,omitempty"`      // scanned by this agent
	ByDown   bool            `json:"by_down,omitempty"` // that agent cannot scan now
	Scanning bool            `json:"scanning,omitempty"`
	Hours    int             `json:"hours"`
	Hosts    []portsHostView `json:"hosts"`
}

func namedPorts(open []int) []portName {
	out := make([]portName, 0, len(open))
	for _, p := range open {
		out = append(out, portName{Port: p, Name: portNames[p]})
	}
	return out
}

// devicePorts: which addresses of a device the master scans.
func devicePorts(ips []string, nets []*net.IPNet) []string {
	var out []string
	for _, x := range ips {
		if ip := canonIP(x); ip != "" && inScanNets(nets, ip) && !slices.Contains(out, ip) {
			out = append(out, ip)
		}
	}
	return out
}

// portsFor builds the section for an agent device (a) or an agentless one
// (d). Under s.st.mu.
func (s *Server) portsFor(a *Agent, d *LocalDevice) *portsView {
	cfg := s.st.st.NetScan
	v := &portsView{Off: !cfg.On || cfg.DetailOff, Hours: cfg.DetailHours, Hosts: []portsHostView{}}
	now := time.Now()
	s.ports.mu.Lock()
	defer s.ports.mu.Unlock()
	if d != nil && d.Probe != "" {
		pa := s.st.st.Agents[d.Probe]
		v.By = &devRef{ID: d.Probe, Name: s.probeName(d.Probe)}
		v.ByDown = pa == nil || !pa.ProbeCap || s.belowMin(pa) || pa.Removing || pa.Status == StatusPending || !s.online(pa, now.Unix())
		if pa != nil {
			for _, j := range s.st.st.Jobs {
				if j.AgentID == pa.ID && j.Type == proto.CmdPortScan && !j.done() && portJobHas(j, d.ID) {
					v.Scanning = true
				}
			}
		}
		h := portsHostView{IP: d.Address, Open: []portName{}}
		if r := s.ports.f.Devs[d.ID]; r != nil && r.By == d.Probe {
			h.At, h.Open, h.Error = r.At, namedPorts(r.Open), r.Err
			if r.IP != "" {
				h.IP = r.IP
			}
		}
		v.Hosts = append(v.Hosts, h)
		return v
	}
	var ips []string
	if a != nil {
		ips = a.Facts.IPs
	} else if d != nil {
		ips = []string{d.Address, d.Resolved}
	}
	for _, ip := range devicePorts(ips, activeNets(cfg)) {
		h := portsHostView{IP: ip, Open: []portName{}}
		if r := s.ports.f.Hosts[ip]; r != nil {
			h.At, h.Open = r.At, namedPorts(r.Open)
		}
		v.Scanning = v.Scanning || s.ports.busy[ip]
		v.Hosts = append(v.Hosts, h)
	}
	v.Outside = len(v.Hosts) == 0
	return v
}

func portJobHas(j *Job, devID string) bool {
	var p proto.PortScanParams
	if json.Unmarshal(j.Params, &p) != nil {
		return false
	}
	return slices.ContainsFunc(p.Targets, func(t proto.PortTarget) bool { return t.ID == devID })
}

// portStatus for Settings → Network scan: running, and when the newest
// result came in.
func (s *Server) portStatus() map[string]any {
	s.ports.mu.Lock()
	defer s.ports.mu.Unlock()
	var last int64
	for _, r := range s.ports.f.Hosts {
		last = max(last, r.At)
	}
	for _, r := range s.ports.f.Devs {
		last = max(last, r.At)
	}
	return map[string]any{"running": s.ports.runs > 0, "last": last}
}

func (s *Server) handlePortScanAll(w http.ResponseWriter, r *http.Request) {
	cfg := s.netSettings()
	if !cfg.On || cfg.DetailOff {
		http.Error(w, "the detailed scan is switched off", http.StatusConflict)
		return
	}
	if s.portStatus()["running"].(bool) {
		writeJSON(w, map[string]any{"started": false})
		return
	}
	s.audit.write(actor(r), clientIP(r), "network.port_scan_now", "", "detailed scan of all devices started by hand")
	s.ports.saving.Add(1)
	go func() { defer s.ports.saving.Done(); s.portRound(time.Now(), actor(r)) }()
	writeJSON(w, map[string]any{"started": true})
}

func (s *Server) handlePortScanNow(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.st.mu.Lock()
	cfg := s.st.st.NetScan
	if !cfg.On || cfg.DetailOff {
		s.st.mu.Unlock()
		http.Error(w, "the detailed scan is switched off (Settings → Network scan)", http.StatusConflict)
		return
	}
	a, d := s.st.st.Agents[id], s.st.st.Locals[id]
	var name string
	var ips []string
	switch {
	case a != nil:
		name, ips = a.Name, a.Facts.IPs
	case d != nil && d.Probe != "":
		pa := s.st.st.Agents[d.Probe]
		if pa == nil || !s.portAgentReady(pa, time.Now()) {
			s.st.mu.Unlock()
			http.Error(w, fmt.Sprintf("%s cannot scan now", s.probeName(d.Probe)), http.StatusConflict)
			return
		}
		s.enqueuePortScan(pa, []proto.PortTarget{{ID: d.ID, Address: d.Address}}, actor(r))
		s.st.mu.Unlock()
		s.audit.write(actor(r), clientIP(r), "device.port_scan", d.Name, "detailed scan started by hand, by "+pa.Name)
		writeJSON(w, map[string]any{"started": true})
		return
	case d != nil:
		name, ips = d.Name, []string{d.Address, d.Resolved}
	default:
		s.st.mu.Unlock()
		http.Error(w, "device not found", http.StatusNotFound)
		return
	}
	ips = devicePorts(ips, activeNets(cfg))
	s.st.mu.Unlock()
	if len(ips) == 0 {
		http.Error(w, "this device is not in a scanned subnet", http.StatusConflict)
		return
	}
	s.ports.mu.Lock()
	var todo []string
	for _, ip := range ips {
		if !s.ports.busy[ip] {
			s.ports.busy[ip] = true
			todo = append(todo, ip)
		}
	}
	s.ports.mu.Unlock()
	if len(todo) > 0 {
		s.audit.write(actor(r), clientIP(r), "device.port_scan", name, "detailed scan started by hand")
		s.ports.saving.Add(1)
		go func() { defer s.ports.saving.Done(); s.scanAddresses(todo) }()
	}
	writeJSON(w, map[string]any{"started": len(todo) > 0})
}
