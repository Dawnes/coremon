package master

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func healthHost(t *testing.T) (*Server, *Agent, *uiClient, time.Time) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	a := &Agent{ID: "a_00000000000000e1", Name: "pve1", Status: StatusActive, LastSeen: now.Unix(), CoreVersion: "0.3.47",
		Facts: proto.Facts{OS: "linux", IPs: []string{"192.168.5.9"}, Platform: &proto.Platform{ID: "pve", Name: "Proxmox VE", Version: "9.1"}}}
	s.st.st.Agents[a.ID] = a
	s.guestIntake(a, &proto.GuestReport{Node: "pve1", Guests: []proto.Guest{
		{ID: 100, Name: "web", Type: "lxc", Status: "running"}, {ID: 101, Name: "db", Type: "lxc", Status: "stopped"},
		{ID: 200, Name: "win", Type: "vm", Status: "running"}, {ID: 900, Name: "tmpl", Type: "vm", Status: "stopped", Template: true}}}, now)
	srv := httptest.NewTLSServer(s.routes())
	t.Cleanup(srv.Close)
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	return s, a, c, now
}

func (a *Agent) svcOf(method string) *Service {
	for _, sv := range a.Checks.Services {
		if sv.Method == method {
			return sv
		}
	}
	return nil
}

func report(kind string, r proto.HealthReport) *proto.HealthPoll {
	r.Kind = kind
	return &proto.HealthPoll{Disks: 2, Smart: true, Pools: 1, Reports: []proto.HealthReport{r}}
}

func TestDiskHealth(t *testing.T) {
	s, a, c, now := healthHost(t)
	base := "/api/ui/locals/a_00000000000000e1/services"
	if code, b := c.do("POST", base, `{"preset":"disk_health"}`); code != 409 {
		t.Fatalf("offered without disks: %d %s", code, b)
	}
	yes, no, worn := true, false, 95
	disks := func(d ...proto.DiskHealth) *proto.HealthPoll {
		return report(proto.HealthDisks, proto.HealthReport{Disks: d})
	}
	s.healthIntake(a, disks(proto.DiskHealth{Name: "/dev/sda", Passed: &no}), now)
	if a.Found == nil || a.Found.Disks != 2 || len(s.healthWant(a)) != 0 || a.Checks != nil {
		t.Fatalf("kept something before it was added: %+v", a.Checks)
	}
	if code, b := c.do("POST", base, `{"preset":"disk_health"}`); code != 200 {
		t.Fatalf("add: %d %s", code, b)
	}
	if code, _ := c.do("POST", base, `{"preset":"disk_health"}`); code != 409 {
		t.Error("added twice")
	}
	sv := a.svcOf(methodDisks)
	if w := s.healthWant(a); len(w) != 1 || w["disks"] == 0 {
		t.Fatalf("want: %v", w)
	}
	hdd := proto.DiskHealth{Name: "/dev/sda", Model: "WDC", Serial: "W1", Passed: &yes}
	ssd := proto.DiskHealth{Name: "/dev/nvme0", Model: "Samsung", Serial: "S1", Passed: &yes, Worn: &worn}
	s.healthIntake(a, disks(hdd, ssd), now)
	v := s.serviceView(sv, now.Unix(), true)
	if !sv.Checked || !sv.Up || sv.Banner != "2 disks healthy" || !strings.Contains(v.Warn, "95% of its life used") || v.Health == nil {
		t.Errorf("healthy: %+v warn %q", sv, v.Warn)
	}
	if lv := s.checksView(a.Checks, false, false); lv.SvcRetry != 1 || lv.SvcDown != 0 {
		t.Errorf("attention: %+v", lv)
	}
	hdd.Pending = 8
	s.healthIntake(a, disks(hdd, ssd), now)
	if sv.Up || sv.LastError != "Disk sda: 8 unreadable sectors, WDC" {
		t.Errorf("failing: %q", sv.LastError)
	}
	s.healthIntake(a, disks(proto.DiskHealth{Name: "/dev/sda", Asleep: true}, ssd), now)
	if sv.Up || !strings.Contains(sv.Banner, "1 asleep") || sv.Health.Disks[0].Pending != 8 {
		t.Errorf("a failing disk that sleeps: %+v", sv)
	}
	s.healthIntake(a, report(proto.HealthDisks, proto.HealthReport{Error: "the package smartmontools is not installed on this device"}), now)
	if sv.Checked || !strings.Contains(sv.Banner, "smartmontools") {
		t.Errorf("no smartctl: %+v", sv)
	}
	s.healthIntake(a, disks(proto.DiskHealth{Name: "/dev/sdb", Asleep: true}), now)
	if sv.Checked || !strings.Contains(sv.Banner, "asleep") {
		t.Errorf("only sleeping disks: %+v", sv)
	}
	s.healthIntake(a, disks(proto.DiskHealth{Name: "/dev/nvme0", Critical: 4 | 8, Passed: &no}), now)
	if sv.Up || !strings.Contains(sv.LastError, "no longer reliable, read-only") {
		t.Errorf("nvme: %q", sv.LastError)
	}

	b, _ := json.Marshal(sv.run())
	var r runFields
	json.Unmarshal(b, &r)
	if r.Health == nil || len(r.Health.Disks) != 1 {
		t.Errorf("checks.dat: %s", b)
	}
	if code, b := c.do("POST", base+"/"+sv.ID, `{"preset":"ssh"}`); code != 400 {
		t.Errorf("changed into another check: %d %s", code, b)
	}
	old := sv.Asked
	if code, _ := c.do("POST", base+"/"+sv.ID+"/check", ""); code != 200 || sv.Asked <= old {
		t.Errorf("check now: %d", code)
	}
	if c.do("POST", base+"/"+sv.ID+"/pause", `{"paused":true}`); len(s.healthWant(a)) != 0 {
		t.Error("read while paused")
	}
	if c.do("POST", base+"/"+sv.ID+"/pause", `{"paused":false}`); len(s.healthWant(a)) != 1 {
		t.Error("not read after resuming")
	}
	a.Maint = &Maintenance{Since: now.Unix()}
	if len(s.healthWant(a)) != 0 {
		t.Error("read during maintenance")
	}
	a.Maint = nil
	if code, _ := c.do("POST", base+"/"+sv.ID+"/delete", ""); code != 200 || len(s.healthWant(a)) != 0 {
		t.Errorf("delete: %d", code)
	}
}

func TestPoolHealth(t *testing.T) {
	s, a, c, now := healthHost(t)
	a.Found = &healthFound{Pools: 2}
	if code, b := c.do("POST", "/api/ui/locals/a_00000000000000e1/services", `{"preset":"pools","name":"Storage"}`); code != 200 {
		t.Fatalf("add: %d %s", code, b)
	}
	sv := a.svcOf(methodPools)
	pools := func(p ...proto.PoolHealth) *proto.HealthPoll {
		return report(proto.HealthPools, proto.HealthReport{Pools: p})
	}
	s.healthIntake(a, pools(proto.PoolHealth{Name: "rpool", Kind: "zfs", State: "ONLINE"}, proto.PoolHealth{Name: "md0", Kind: "raid", State: "active"}), now)
	if sv.Name != "Storage" || !sv.Up || sv.Banner != "2 pools healthy" {
		t.Errorf("%+v", sv)
	}
	s.healthIntake(a, pools(proto.PoolHealth{Name: "rpool", Kind: "zfs", State: "DEGRADED", Problems: []string{"sdb3 is UNAVAIL"}}, proto.PoolHealth{Name: "md0", Kind: "raid", State: "active"}), now)
	if sv.Up || sv.LastError != "Pool rpool: degraded, sdb3 is UNAVAIL" {
		t.Errorf("%q", sv.LastError)
	}
	s.healthIntake(a, pools(proto.PoolHealth{Name: "md0", Kind: "raid", State: "degraded", Problems: []string{"1 of 2 disks active"}}), now)
	if sv.LastError != "RAID md0: 1 of 2 disks active" {
		t.Errorf("%q", sv.LastError)
	}
	s.healthIntake(a, pools(), now)
	if sv.Checked {
		t.Errorf("no pools: %+v", sv)
	}
}

func TestGuestBackups(t *testing.T) {
	s, a, c, now := healthHost(t)
	base := "/api/ui/locals/a_00000000000000e1/services"
	if code, b := c.do("POST", base, `{"preset":"guest_backup"}`); code != 200 {
		t.Fatalf("add: %d %s", code, b)
	}
	sv := a.svcOf(methodBackups)
	ago := func(id int, days float64) proto.GuestBackup {
		return proto.GuestBackup{ID: id, At: now.Unix() - int64(days*86400), Store: "pbs"}
	}
	send := func(away string, at time.Time, b ...proto.GuestBackup) {
		s.healthIntake(a, report(proto.HealthBackups, proto.HealthReport{Backups: b, Stores: []proto.BackupStore{{Name: "pbs", Error: away}, {Name: "local"}}}), at)
	}
	states := func() string {
		var out []string
		for _, g := range sv.Health.Guests {
			out = append(out, g.State)
		}
		return strings.Join(out, " ")
	}
	if sv.Days != 2 {
		t.Errorf("default %d", sv.Days)
	}
	send("", now, ago(100, 1), ago(101, 4), ago(555, 1))
	if sv.Up || states() != "ok old none" || sv.LastError != "LXC 101 db: last backup 4 days ago; VM 200 win: no backup" {
		t.Errorf("%s: %q", states(), sv.LastError)
	}
	// away: not known, unless every guest has a recent backup elsewhere
	send("not reachable", now, ago(100, 1), ago(101, 4))
	if sv.Checked || !strings.Contains(sv.Banner, "pbs cannot be reached: not known for 2 guests") {
		t.Errorf("away: %+v", sv)
	}
	send("not reachable", now, ago(100, 1), ago(101, 1), ago(200, 1))
	if !sv.Checked || !sv.Up {
		t.Errorf("away but fine: %+v", sv)
	}
	send("", now, ago(100, 1), ago(101, 4))
	if code, b := c.do("POST", base+"/"+sv.ID, `{"days":2,"own_days":{"101":7,"200":0}}`); code != 200 {
		t.Fatalf("own days: %d %s", code, b)
	}
	if !sv.Up || states() != "ok ok skip" || sv.Banner != "2 guests with a recent backup, 1 excluded" {
		t.Errorf("own days: %s %q", states(), sv.Banner)
	}
	if d := sv.describe(); d != "Guest backups, too old after 2 days, 1 guest with other days, 1 guest excluded" {
		t.Error(d)
	}
	for _, bad := range []string{`{"days":0}`, `{"days":366}`, `{"own_days":{"100":-1}}`, `{"own_days":{"0":1}}`} {
		if code, _ := c.do("POST", base+"/"+sv.ID, bad); code != 400 {
			t.Errorf("%s: %d", bad, code)
		}
	}
	// a new guest gets the time for its first backup
	a.Guests.Guests = append(a.Guests.Guests, guestRec{ID: 300, Name: "new", Type: "lxc", Status: "running"})
	send("", now, ago(100, 1), ago(101, 4))
	if !sv.Up || !strings.HasSuffix(states(), "new") {
		t.Errorf("new guest: %s", states())
	}
	send("", now.Add(49*time.Hour), ago(100, -2), ago(101, 0))
	if sv.Up || !strings.Contains(sv.LastError, "LXC 300 new: no backup") {
		t.Errorf("new guest after 2 days: %s %q", states(), sv.LastError)
	}
	a.Guests.Error = "pvesh: timeout"
	send("", now, ago(100, 1))
	if sv.Checked {
		t.Error("judged without a list of guests")
	}
	a.Facts.Platform = nil
	c.do("POST", base+"/"+sv.ID+"/delete", "")
	if code, _ := c.do("POST", base, `{"preset":"guest_backup"}`); code != 409 {
		t.Errorf("added on a device that is not a Proxmox host: %d", code)
	}
}

func TestHealthPoll(t *testing.T) {
	s, a, c, _ := healthHost(t)
	poll := func(asked map[string]int64, wait time.Duration) *proto.PollResponse {
		ctx, stop := context.WithTimeout(context.Background(), wait)
		defer stop()
		r, _ := s.pollCore(ctx, a.ID, proto.PollRequest{Protocol: 5, CoreVersion: "0.3.47", Facts: a.Facts, Health: &proto.HealthPoll{Pools: 1, Asked: asked}})
		return r
	}
	poll(nil, 200*time.Millisecond) // its keys
	if r := poll(nil, 200*time.Millisecond); r != nil {
		t.Fatalf("answered without a reason: %+v", r)
	}
	got := make(chan *proto.PollResponse, 1)
	go func() { got <- poll(nil, 5*time.Second) }()
	time.Sleep(100 * time.Millisecond)
	if code, b := c.do("POST", "/api/ui/locals/a_00000000000000e1/services", `{"preset":"pools"}`); code != 200 {
		t.Fatalf("add: %d %s", code, b)
	}
	r := <-got
	if r == nil || r.Health["pools"] == 0 {
		t.Fatalf("the agent was not asked: %+v", r)
	}
	if again := poll(r.Health, 200*time.Millisecond); again != nil {
		t.Errorf("asked twice: %+v", again)
	}
	c.do("POST", "/api/ui/locals/a_00000000000000e1/services/"+a.svcOf(methodPools).ID+"/delete", "")
	if r = poll(r.Health, time.Second); r == nil || len(r.Health) != 0 {
		t.Errorf("not told to stop: %+v", r)
	}
}

func TestHealthAlerts(t *testing.T) {
	s, a, _, _ := healthHost(t)
	no := false
	a.Checks = &Checks{PingMode: pingRemoved, Services: []*Service{
		{ID: "s_d", Name: "Disk health", Method: methodDisks, Readings: 1}, {ID: "s_b", Name: "Guest backups", Method: methodBackups, Readings: 1, Days: 2}}}
	cfg := notifyCfg()
	cfg.Rules = []*NotifyRule{{Name: "All", On: true, Events: []string{"storage", "backup", "service"}, MinSev: sevInfo, Recover: true, Send: []RuleSend{{"ntfy", 3}}}}
	cfg.normalize()
	at := time.Now()
	n := newNotifyState(at.Add(-time.Hour))
	tick := func(online bool) {
		at = at.Add(10 * time.Second)
		a.LastSeen = at.Unix()
		if !online {
			a.LastSeen -= 1000
		}
		n.route(cfg, s.notifyConds(at, false), at)
	}
	want := func(titles ...string) {
		t.Helper()
		var got []string
		for _, m := range n.f.Queue {
			got = append(got, m.Title)
		}
		if strings.Join(got, "\n") != strings.Join(titles, "\n") {
			t.Fatalf("got  %q\nwant %q", got, titles)
		}
		n.f.Queue = nil
	}
	disks := func(d ...proto.DiskHealth) {
		s.healthIntake(a, report(proto.HealthDisks, proto.HealthReport{Disks: d}), at)
	}
	backups := func(ids ...int) {
		var l []proto.GuestBackup
		for _, id := range ids {
			l = append(l, proto.GuestBackup{ID: id, At: at.Unix(), Store: "pbs"})
		}
		s.healthIntake(a, report(proto.HealthBackups, proto.HealthReport{Backups: l}), at)
	}
	sda, sdb := proto.DiskHealth{Name: "/dev/sda", Serial: "1", Passed: &no}, proto.DiskHealth{Name: "/dev/sdb", Serial: "2", Passed: &no}
	tick(true)
	want()
	disks(sda)
	tick(true)
	want("pve1: problem with Disk sda")
	disks(sda, sdb)
	tick(true)
	want("pve1: also a problem with Disk sdb")
	tick(false)
	s.healthIntake(a, report(proto.HealthDisks, proto.HealthReport{Error: "smartctl gave no answer"}), at)
	tick(true)
	want() // unknown is not a recovery
	yes := true
	disks(proto.DiskHealth{Name: "/dev/sda", Serial: "3", Passed: &yes})
	tick(true)
	want("pve1: no disk or pool problems anymore")
	backups(100)
	tick(true)
	want("pve1: 2 guests without a recent backup")
	backups(100, 101, 200)
	tick(true)
	want("pve1: all guests have a recent backup again")
	if d := notifyEventDefOf("storage"); d.Sev != sevCritical || notifyEventDefOf("backup").Sev != sevWarning {
		t.Error("severities")
	}
}

func TestSmartHint(t *testing.T) {
	s, a, c, _ := healthHost(t)
	url := "/api/ui/agents/" + a.ID
	shown := func() bool {
		_, b := c.do("GET", url, "")
		return strings.Contains(b, `"smart_hint":true`)
	}
	for _, x := range []struct {
		found *healthFound
		want  bool
	}{{nil, false}, {&healthFound{}, false}, {&healthFound{Disks: 4, Smart: true}, false}, {&healthFound{Disks: 4}, true}} {
		if a.Found = x.found; shown() != x.want {
			t.Errorf("%+v: shown %v", x.found, !x.want)
		}
	}
	if code, b := c.do("POST", "/api/ui/locals/"+a.ID+"/services", `{"preset":"disk_health"}`); code != 200 || shown() {
		t.Errorf("still shown with the check added: %d %s", code, b)
	}
	s.st.mu.Lock()
	a.Checks.Services = nil
	s.st.mu.Unlock()
	if !shown() {
		t.Error("not shown again without the check")
	}
	if code, _ := c.do("POST", url+"/smarthint/hide", ""); code != 200 || shown() {
		t.Errorf("not hidden: %d", code)
	}
}
