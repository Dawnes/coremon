package master

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestGuestsKnown(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	host := &Agent{ID: "a_pve", Name: "pve1", Status: StatusActive, LastSeen: now.Unix(),
		Facts: proto.Facts{Platform: &proto.Platform{ID: "pve", Name: "Proxmox VE", Version: "9.1"}}}
	web := &Agent{ID: "a_web", Name: "web-01", Status: StatusActive, Facts: proto.Facts{IPs: []string{"192.168.5.41"}, NIC: &proto.NIC{MAC: "BC:24:11:5E:0A:17"}}}
	s.st.st.Agents["a_pve"], s.st.st.Agents["a_web"] = host, web
	s.st.st.Locals["l_nas"] = &LocalDevice{ID: "l_nas", Name: "nas", Checks: Checks{Address: "192.168.5.60"}}

	rep := &proto.GuestReport{Node: "pve1", Guests: []proto.Guest{
		{ID: 101, Name: "nas", Type: "lxc", Status: "running", Uptime: 3600, MACs: []string{"bc:24:11:00:00:02"}, IPs: []string{"192.168.5.60"}},
		{ID: 100, Name: "web", Type: "lxc", Status: "running", Uptime: 7200, MACs: []string{"BC:24:11:5E:0A:17", "bad-mac"}, IPs: []string{"10.0.0.9"}},
		{ID: 200, Name: "win", Type: "qemu", Status: "stopped", MACs: []string{"bc:24:11:00:00:04"}},
		{ID: -1, Name: "junk"},
	}}
	s.guestIntake(host, rep, now)
	g := host.Guests
	if len(g.Guests) != 3 || g.Guests[0].ID != 100 || g.Guests[2].Type != "vm" || g.Guests[0].StartedAt != now.Unix()-7200 || g.Guests[2].StartedAt != 0 {
		t.Fatalf("intake: %+v", g)
	}
	if strings.Join(g.Guests[0].MACs, ",") != "bc:24:11:5e:0a:17" {
		t.Errorf("macs %v", g.Guests[0].MACs)
	}
	v := s.guestsViewOf(host)
	if k := v.Guests[0].Known; k == nil || k.ID != "a_web" || v.Guests[0].By != "mac" {
		t.Errorf("MAC match: %+v", v.Guests[0])
	}
	if k := v.Guests[1].Known; k == nil || k.ID != "l_nas" || v.Guests[1].By != "ip" {
		t.Errorf("IP match: %+v", v.Guests[1])
	}
	if v.Guests[2].Known != nil {
		t.Errorf("unknown guest matched: %+v", v.Guests[2])
	}
	// A later report a few seconds off keeps the start time; a restart moves it.
	s.guestIntake(host, &proto.GuestReport{Node: "pve1", Guests: []proto.Guest{
		{ID: 100, Type: "lxc", Status: "running", Uptime: 7200 + 75},
		{ID: 101, Type: "lxc", Status: "running", Uptime: 30},
	}}, now.Add(time.Minute))
	if host.Guests.Guests[0].StartedAt != now.Unix()-7200 || host.Guests.Guests[1].StartedAt != now.Add(time.Minute).Unix()-30 {
		t.Errorf("start times %+v", host.Guests.Guests)
	}
	// Kept in agents.dat.
	r := host.run(false)
	b, _ := json.Marshal(r)
	var back agentRun
	json.Unmarshal(b, &back)
	if back.Guests == nil || len(back.Guests.Guests) != 2 {
		t.Fatalf("agents.dat: %s", b)
	}
}

// A guest watched as a service on the host: up while running, the name
// follows the guest, down when stopped or gone; paused services are left alone.
func TestGuestService(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	host := &Agent{ID: "a_pve", Name: "pve1", Status: StatusActive, LastSeen: now.Unix(), CoreVersion: "0.3.22",
		Facts: proto.Facts{Platform: &proto.Platform{ID: "pve", Name: "Proxmox VE", Version: "9.1"}}}
	s.st.st.Agents["a_pve"] = host
	s.guestIntake(host, &proto.GuestReport{Node: "pve1", Guests: []proto.Guest{
		{ID: 100, Name: "ct", Type: "lxc", Status: "running", Uptime: 60},
		{ID: 101, Name: "old", Type: "qemu", Status: "stopped"},
		{ID: 9000, Name: "tpl", Type: "qemu", Status: "stopped", Template: true},
	}}, now)
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	c.do("POST", "/api/ui/users", `{"name":"ro","role":"viewer","password":"abcde"}`)
	ro := newUIClient(t, srv.URL)
	ro.do("POST", "/api/ui/login", `{"username":"ro","password":"abcde"}`)

	if code, body := c.do("POST", "/api/ui/agents/a_pve/guests/100/monitor", `{}`); code != 200 || !strings.Contains(body, `"name":"LXC 100 ct"`) {
		t.Fatalf("monitor: %d %s", code, body)
	}
	if code, _ := c.do("POST", "/api/ui/agents/a_pve/guests/101/monitor", `{}`); code != 200 {
		t.Fatalf("monitor 101: %d", code)
	}
	for path, want := range map[string]int{"100": 409, "9000": 409, "555": 404} {
		if code, _ := c.do("POST", "/api/ui/agents/a_pve/guests/"+path+"/monitor", `{}`); code != want {
			t.Errorf("monitor %s: %d, want %d", path, code, want)
		}
	}
	if code, _ := ro.do("POST", "/api/ui/agents/a_pve/guests/101/monitor", `{}`); code != 403 {
		t.Errorf("read-only user could monitor: %d", code)
	}
	ct, vm := host.Checks.guestSvc(100), host.Checks.guestSvc(101)
	if ct == nil || vm == nil || !ct.Checked || !ct.Up || !vm.Checked || vm.Up || vm.LastError != "stopped" {
		t.Fatalf("first readings: %+v %+v", ct, vm)
	}
	if len(host.Checks.outside()) != 0 {
		t.Error("guest services are not checked from outside")
	}
	if v := s.guestsViewOf(host); v.Guests[0].Svc != ct.ID || v.Guests[2].Svc != "" {
		t.Errorf("svc in the list: %+v", v.Guests)
	}

	// Renamed and stopped; 101 gone while its service is paused.
	vm.Paused = true
	at := vm.LastCheck
	s.guestIntake(host, &proto.GuestReport{Node: "pve1", Guests: []proto.Guest{
		{ID: 100, Name: "web", Type: "lxc", Status: "stopped"},
	}}, now.Add(time.Minute))
	if ct.Name != "LXC 100 web" || ct.Up || ct.LastError != "stopped" {
		t.Errorf("stop/rename: %+v", ct)
	}
	if vm.LastCheck != at {
		t.Error("a paused guest service got a reading")
	}
	// Resumed: decided at once from the current list.
	if code, _ := c.do("POST", "/api/ui/locals/a_pve/services/"+vm.ID+"/pause", `{"paused":false}`); code != 200 || vm.Up || vm.LastError != "not on this node" {
		t.Errorf("resume: %d %+v", code, vm)
	}
	if code, _ := c.do("POST", "/api/ui/locals/a_pve/services/"+vm.ID+"/check", ``); code != 409 {
		t.Errorf("check now: %d", code)
	}
	if code, _ := c.do("POST", "/api/ui/locals/a_pve/services/"+ct.ID, `{"readings":3}`); code != 200 || ct.Readings != 3 {
		t.Errorf("edit readings: %d %d", code, ct.Readings)
	}
	// The removed guest's service can still be deleted.
	if code, _ := c.do("POST", "/api/ui/locals/a_pve/services/"+vm.ID+"/delete", ``); code != 200 || host.Checks.guestSvc(101) != nil {
		t.Errorf("delete: %d", code)
	}
}

func TestGuestsRefresh(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	host := &Agent{ID: "a_pve", Name: "pve1", Status: StatusReportOnly, LastSeen: time.Now().Unix(), CoreVersion: "0.3.21",
		Facts: proto.Facts{Platform: &proto.Platform{ID: "pve", Name: "Proxmox VE", Version: "9.1"}}}
	s.st.st.Agents["a_pve"] = host
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	c.do("POST", "/api/ui/users", `{"name":"ro","role":"viewer","password":"abcde"}`)
	ro := newUIClient(t, srv.URL)
	ro.do("POST", "/api/ui/login", `{"username":"ro","password":"abcde"}`)

	// The agent answers the command (as it would on its next poll).
	go func() {
		for i := 0; i < 100; i++ {
			time.Sleep(20 * time.Millisecond)
			s.st.mu.Lock()
			j := s.openJobOf("a_pve", proto.CmdGuests)
			allowed := j != nil && jobAllowed(host, j)
			s.st.mu.Unlock()
			if allowed {
				d, _ := json.Marshal(proto.GuestReport{Node: "pve1", Guests: []proto.Guest{{ID: 100, Name: "ct", Type: "lxc", Status: "running", Uptime: 60}}})
				s.resultCore("a_pve", proto.Result{CommandID: j.ID, OK: true, Data: d}, "127.0.0.1")
				return
			}
		}
	}()
	// Read-only users may refresh (report-only devices answer too).
	code, body := ro.do("POST", "/api/ui/agents/a_pve/guests", `{}`)
	if code != 200 || !strings.Contains(body, `"name":"ct"`) || !strings.Contains(body, `"node":"pve1"`) {
		t.Fatalf("refresh: %d %s", code, body)
	}
	if _, body := c.do("GET", "/api/ui/agents/a_pve", ""); !strings.Contains(body, `"guests":{"at":`) {
		t.Fatalf("agent view: %s", body)
	}
	// Not a Proxmox host.
	s.st.st.Agents["a_x"] = &Agent{ID: "a_x", Name: "x", Status: StatusActive}
	if code, _ := c.do("POST", "/api/ui/agents/a_x/guests", `{}`); code != 409 {
		t.Errorf("non-Proxmox device: %d", code)
	}
}
