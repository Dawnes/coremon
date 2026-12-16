package master

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestPortList(t *testing.T) {
	seen := map[int]bool{}
	for _, p := range scanPorts {
		if seen[p.Port] || p.Name == "" || p.Port < 1 || p.Port > 65535 {
			t.Errorf("port %d %q: twice, unnamed or out of range", p.Port, p.Name)
		}
		seen[p.Port] = true
	}
	if len(scanPorts) != 50 {
		t.Errorf("%d ports, want 50", len(scanPorts))
	}
	if portLabel(9090) != "9090 (cockpit / prometheus)" || seen[9100] {
		t.Errorf("labels: %s, 9100 listed %v", portLabel(9090), seen[9100])
	}
}

func TestPortScanMaster(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	open := l.Addr().(*net.TCPAddr).Port
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	shut := closed.Addr().(*net.TCPAddr).Port
	closed.Close()
	old := scanPorts
	scanPorts = []scanPort{{open, "test"}, {shut, "gone"}}
	defer func() { scanPorts = old }()

	s.ports.mu.Lock()
	s.ports.busy["127.0.0.1"] = true
	s.ports.mu.Unlock()
	s.scanAddresses([]string{"127.0.0.1"})
	r := s.ports.f.Hosts["127.0.0.1"]
	if r == nil || len(r.Open) != 1 || r.Open[0] != open || s.ports.busy["127.0.0.1"] {
		t.Fatalf("result: %+v", r)
	}
	if b, err := os.ReadFile(filepath.Join(s.cfg.DataDir, portsFileName)); err != nil || !strings.Contains(string(b), fmt.Sprint(open)) {
		t.Fatalf("ports.json: %v %s", err, b)
	}

	// Section on the device page: an address in a subnet that is on.
	s.st.mu.Lock()
	s.st.st.NetScan = NetScanSettings{On: true, DetailHours: 24, Subnets: []NetSubnet{{CIDR: "10.20.0.0/24", On: true}}}
	s.st.st.Agents["a_1"] = &Agent{ID: "a_1", Name: "web", Status: StatusActive, Facts: proto.Facts{IPs: []string{"10.20.0.5", "192.168.9.9", "fd00::1"}}}
	s.ports.f.Hosts["10.20.0.5"] = &portScan{At: 100, Open: []int{22, 80}}
	v := s.portsFor(s.st.st.Agents["a_1"], nil)
	s.st.st.Locals["l_1"] = &LocalDevice{ID: "l_1", Name: "far", Checks: Checks{Address: "172.16.5.5"}}
	far := s.portsFor(nil, s.st.st.Locals["l_1"])
	s.st.mu.Unlock()
	if len(v.Hosts) != 1 || v.Hosts[0].IP != "10.20.0.5" || len(v.Hosts[0].Open) != 2 || v.Hosts[0].Open[1].Name != "http" || v.Off || v.Outside {
		t.Errorf("agent device: %+v", v)
	}
	if !far.Outside {
		t.Errorf("device outside the subnets: %+v", far)
	}

	// The Matrix hover gets the open ports of non-Coremon addresses.
	if got := s.portLabels()["10.20.0.5"]; len(got) != 2 || got[1] != "80 (http)" {
		t.Errorf("labels: %v", got)
	}
}

func TestPortScanByProbe(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	t.Cleanup(s.ports.saving.Wait)
	now := time.Now()
	s.st.mu.Lock()
	s.st.st.NetScan = NetScanSettings{On: true, DetailHours: 24}
	s.st.st.Agents["a_p"] = &Agent{ID: "a_p", Name: "probe-1", Status: StatusActive, LastSeen: now.Unix(), ProbeCap: true, ProbeOn: true}
	s.st.st.Locals["l_cam"] = &LocalDevice{ID: "l_cam", Name: "cam", Checks: Checks{Address: "10.50.0.9", Probe: "a_p"}}
	s.st.st.Locals["l_nas"] = &LocalDevice{ID: "l_nas", Name: "nas", Checks: Checks{Address: "nas.lan", Probe: "a_p"}}
	s.probePortJobs(24*3600, now, "")
	cmds := s.takeCommands("a_p")
	s.probePortJobs(24*3600, now, "") // one job at a time per agent
	s.st.mu.Unlock()
	if len(cmds) != 1 || cmds[0].Type != proto.CmdPortScan {
		t.Fatalf("commands: %+v", cmds)
	}
	var p proto.PortScanParams
	json.Unmarshal(cmds[0].Params, &p)
	if len(p.Targets) != 2 || len(p.Ports) != len(scanPorts) || p.AtOnce != agentPortsAtOnce || p.TimeoutMs != 1000 {
		t.Fatalf("params: %+v", p)
	}
	if n := len(s.st.st.Jobs); n != 1 {
		t.Fatalf("%d jobs", n)
	}

	res, _ := json.Marshal(proto.PortScanResult{Hosts: []proto.PortHost{
		{ID: "l_cam", IP: "10.50.0.9", Open: []int{80, 22, 80, 4444}}, // 4444 was not asked for
		{ID: "l_nas", Error: "nas.lan is not found in DNS", Open: []int{}},
		{ID: "l_other", IP: "10.50.0.1", Open: []int{22}},
	}})
	s.resultCore("a_p", proto.Result{CommandID: cmds[0].ID, OK: true, Data: res}, "")
	cam, nas := s.ports.f.Devs["l_cam"], s.ports.f.Devs["l_nas"]
	if cam == nil || fmt.Sprint(cam.Open) != "[22 80]" || cam.By != "a_p" || nas == nil || nas.Err == "" || s.ports.f.Devs["l_other"] != nil {
		t.Fatalf("stored: %+v %+v %v", cam, nas, s.ports.f.Devs)
	}

	s.st.mu.Lock()
	v := s.portsFor(nil, s.st.st.Locals["l_cam"])
	s.st.st.Agents["a_p"].LastSeen = 0
	down := s.portsFor(nil, s.st.st.Locals["l_cam"])
	// Another agent now checks it: the old result is dropped.
	s.st.st.Locals["l_cam"].Probe = "a_q"
	s.probePortJobs(24*3600, now, "")
	s.st.mu.Unlock()
	if v.By == nil || v.By.ID != "a_p" || v.ByDown || len(v.Hosts) != 1 || len(v.Hosts[0].Open) != 2 || !down.ByDown {
		t.Errorf("views: %+v / %+v", v, down)
	}
	if s.ports.f.Devs["l_cam"] != nil {
		t.Error("result of the former agent kept")
	}

	// The master leaves addresses an agent scans alone.
	s.net.mu.Lock()
	s.net.f.Hosts["10.50.0.9"] = &netHost{IP: "10.50.0.9", Up: true}
	s.net.mu.Unlock()
	s.st.mu.Lock()
	s.st.st.NetScan.Subnets = []NetSubnet{{CIDR: "10.50.0.0/24", On: true}}
	s.st.st.Locals["l_cam"].Probe = "a_p"
	s.st.mu.Unlock()
	s.portRound(now, "")
	if s.ports.f.Hosts["10.50.0.9"] != nil {
		t.Error("the master scanned a device its agent scans")
	}
}

func TestOverviewCache(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	if code, _ := c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`); code != 200 {
		t.Fatal("login")
	}
	s.ov.off = false
	get := func(etag string) (*http.Response, string) {
		req, _ := http.NewRequest("GET", srv.URL+"/api/ui/overview", nil)
		req.Header.Set("X-Coremon", "1")
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		resp, err := c.hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var b strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := resp.Body.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				break
			}
		}
		return resp, b.String()
	}
	r1, b1 := get("")
	var ov map[string]json.RawMessage
	if r1.StatusCode != 200 || json.Unmarshal([]byte(b1), &ov) != nil || ov["agents"] == nil || ov["master_update"] == nil {
		t.Fatalf("overview: %d %s", r1.StatusCode, b1)
	}
	tag := r1.Header.Get("ETag")
	if r2, _ := get(tag); r2.StatusCode != http.StatusNotModified {
		t.Fatalf("same copy: %d", r2.StatusCode)
	}
	// A change in the website shows at once.
	if code, _ := c.do("POST", "/api/ui/groups", `{"name":"Fresh"}`); code != 200 {
		t.Fatal("group")
	}
	if r3, b3 := get(tag); r3.StatusCode != 200 || !strings.Contains(b3, "Fresh") {
		t.Fatalf("after a change: %d %s", r3.StatusCode, b3)
	}
}

func TestJobTrimKeepsOpen(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := &Agent{ID: "a_1", Name: "web", Status: StatusActive}
	s.st.st.Agents[a.ID] = a
	for i := 0; i < 10; i++ {
		j := s.enqueue(a, &Job{Type: proto.CmdAction, Feature: "updates", Action: "check"})
		j.Status = JobSuccess
	}
	for i := 0; i < maxJobs; i++ {
		s.enqueue(a, &Job{Type: proto.CmdAction, Feature: "updates", Action: "check"})
	}
	open := 0
	for _, j := range s.st.st.Jobs {
		if !j.done() {
			open++
		}
	}
	if open != maxJobs || len(s.st.st.Jobs) != maxJobs {
		t.Fatalf("%d jobs, %d open; want %d open and the finished ones gone", len(s.st.st.Jobs), open, maxJobs)
	}
	s.enqueue(a, &Job{Type: proto.CmdAction, Feature: "updates", Action: "check"})
	if len(s.st.st.Jobs) != maxJobs+1 {
		t.Errorf("a queued job was dropped: %d", len(s.st.st.Jobs))
	}
}

func TestNetForgetAndScanAll(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	t.Cleanup(s.ports.saving.Wait)
	now := time.Now()
	s.st.mu.Lock()
	s.st.st.NetScan = NetScanSettings{On: true, DetailHours: 24, IntervalMin: 60, Subnets: []NetSubnet{{CIDR: "10.20.0.0/24", On: true}, {CIDR: "10.30.0.0/24", On: false}}}
	s.st.st.Agents["a_p"] = &Agent{ID: "a_p", Name: "probe-1", Status: StatusActive, LastSeen: now.Unix(), ProbeCap: true, ProbeOn: true}
	s.st.st.Locals["l_cam"] = &LocalDevice{ID: "l_cam", Name: "cam", Checks: Checks{Address: "10.50.0.9", Probe: "a_p"}}
	s.st.mu.Unlock()
	s.net.mu.Lock()
	s.net.f.Hosts["10.20.0.5"] = &netHost{IP: "10.20.0.5", DNS: "old-name.lan", MAC: "aa:bb:cc:00:00:05", Up: true, LastSeen: now.Unix()}
	s.net.f.Hosts["10.20.0.6"] = &netHost{IP: "10.20.0.6", DNS: "stale.lan", Note: "printer", Up: true, LastSeen: now.Unix()}
	s.net.f.Hosts["10.30.0.7"] = &netHost{IP: "10.30.0.7", DNS: "other.lan", Up: true, LastSeen: now.Unix()}
	s.net.f.Log = map[string][]netEvent{"10.20.0.0/24": {{At: 1, Kind: "first", Count: 2}}, "10.30.0.0/24": {{At: 1, Kind: "first", Count: 1}}}
	s.net.mu.Unlock()
	s.ports.f.Hosts["10.20.0.5"] = &portScan{At: now.Unix(), Open: []int{22}}
	s.ports.f.Hosts["10.30.0.7"] = &portScan{At: now.Unix(), Open: []int{80}}
	s.ports.f.Devs["l_cam"] = &portScan{At: now.Unix(), By: "a_p", Open: []int{80}}

	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	if code, _ := c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`); code != 200 {
		t.Fatal("login")
	}
	if code, _ := c.do("POST", "/api/ui/network/forget", `{"cidr":"10.30.0.0/24"}`); code != 409 {
		t.Errorf("paused subnet: %d", code)
	}
	if code, b := c.do("POST", "/api/ui/network/forget", `{"cidr":"10.20.0.0/24"}`); code != 200 || !strings.Contains(b, `"forgot":2`) {
		t.Fatalf("forget: %d %s", code, b)
	}
	h5, h6, h7 := s.net.f.Hosts["10.20.0.5"], s.net.f.Hosts["10.20.0.6"], s.net.f.Hosts["10.30.0.7"]
	if h5 != nil || h6 == nil || h6.Note != "printer" || h6.DNS != "" || h6.Up || h7 == nil || h7.DNS != "other.lan" {
		t.Fatalf("hosts after forget: %+v %+v %+v", h5, h6, h7)
	}
	if _, ok := s.net.f.Log["10.20.0.0/24"]; ok || s.net.f.Log["10.30.0.0/24"] == nil {
		t.Errorf("log: %v", s.net.f.Log)
	}
	if s.ports.f.Hosts["10.20.0.5"] != nil || s.ports.f.Hosts["10.30.0.7"] == nil {
		t.Errorf("ports: %v", s.ports.f.Hosts)
	}
	if e := s.audit.list("", "", 1); len(e) == 0 || e[0].Action != "network.forget" {
		t.Errorf("audit: %+v", e)
	}

	// "Detailed scan now": also devices that are not due, by their agent.
	s.portRound(now, "admin")
	s.st.mu.Lock()
	j := s.openJobOf("a_p", proto.CmdPortScan)
	s.st.mu.Unlock()
	if j == nil || j.Actor != "admin" {
		t.Fatalf("agent job for a device that was not due: %+v", j)
	}
	if code, b := c.do("POST", "/api/ui/network/ports/now", ""); code != 200 || !strings.Contains(b, `"started":true`) {
		t.Errorf("scan all: %d %s", code, b)
	}
	if _, b := c.do("GET", "/api/ui/network", ""); !strings.Contains(b, `"detail":{`) {
		t.Errorf("status missing: %s", b)
	}
}

func TestNetSubnetRemove(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now().Unix()
	s.st.mu.Lock()
	s.st.st.NetScan = NetScanSettings{On: true, DetailHours: 24, IntervalMin: 60, Subnets: []NetSubnet{{CIDR: "10.20.0.0/24", On: true}, {CIDR: "10.30.0.0/24", On: false}}}
	s.st.st.Agents["a_1"] = &Agent{ID: "a_1", Name: "web", Status: StatusActive, Facts: proto.Facts{IPs: []string{"10.20.0.9"}}}
	s.st.mu.Unlock()
	s.net.mu.Lock()
	s.net.f.Hosts["10.20.0.5"] = &netHost{IP: "10.20.0.5", Note: "printer", MAC: "aa:bb:cc:00:00:05", Up: true, LastSeen: now}
	s.net.f.Hosts["10.30.0.7"] = &netHost{IP: "10.30.0.7", Up: true, LastSeen: now}
	s.net.f.MACs = map[string]*netMAC{
		"aa:bb:cc:00:00:05": {MAC: "aa:bb:cc:00:00:05", IP: "10.20.0.5", Known: true, Name: "printer"},
		"aa:bb:cc:00:00:09": {MAC: "aa:bb:cc:00:00:09", IP: "10.20.0.9"}, // a Coremon device's
		"aa:bb:cc:00:00:07": {MAC: "aa:bb:cc:00:00:07", IP: "10.30.0.7"},
	}
	s.net.f.Log = map[string][]netEvent{"10.20.0.0/24": {{At: 1, Kind: "first"}}}
	s.net.mu.Unlock()
	s.ports.f.Hosts["10.20.0.5"] = &portScan{At: now, Open: []int{631}}

	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	if code, _ := c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`); code != 200 {
		t.Fatal("login")
	}
	if code, _ := c.do("POST", "/api/ui/network/subnets/remove", `{"cidr":"10.99.0.0/24"}`); code != 404 {
		t.Errorf("unknown subnet: %d", code)
	}
	code, b := c.do("POST", "/api/ui/network/subnets/remove", `{"cidr":"10.20.0.0/24"}`)
	if code != 200 || !strings.Contains(b, `"scan_off":true`) || !strings.Contains(b, `"macs":1`) {
		t.Fatalf("remove: %d %s", code, b)
	}
	cfg := s.netSettings()
	if cfg.On || len(cfg.Subnets) != 1 || cfg.Subnets[0].CIDR != "10.30.0.0/24" {
		t.Errorf("settings: %+v", cfg)
	}
	if s.net.f.Hosts["10.20.0.5"] != nil || s.net.f.Hosts["10.30.0.7"] == nil || s.net.f.Log["10.20.0.0/24"] != nil {
		t.Errorf("hosts or log left: %v %v", s.net.f.Hosts, s.net.f.Log)
	}
	if s.net.f.MACs["aa:bb:cc:00:00:05"] != nil || s.net.f.MACs["aa:bb:cc:00:00:09"] == nil || s.net.f.MACs["aa:bb:cc:00:00:07"] == nil {
		t.Errorf("MACs: %v", s.net.f.MACs)
	}
	if s.ports.f.Hosts["10.20.0.5"] != nil {
		t.Error("open ports left")
	}
	if e := s.audit.list("", "", 1); len(e) == 0 || e[0].Action != "network.subnet_remove" || !strings.Contains(e[0].Detail, "switched off") {
		t.Errorf("audit: %+v", e)
	}
}
