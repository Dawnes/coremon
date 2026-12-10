package master

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNetSubnetRules(t *testing.T) {
	for in, ok := range map[string]bool{
		"192.168.1.0/24":  true,
		"192.168.1.77/24": true, // taken as its network
		"10.20.0.0/20":    true,
		"172.16.4.0/30":   true,
		"10.0.0.0/19":     false, // larger than /20
		"192.168.1.0/31":  false,
		"8.8.8.0/24":      false, // not private
		"172.32.0.0/24":   false,
		"fd00::/64":       false,
		"nas.lan":         false,
	} {
		n, err := parseNetSubnet(in)
		if (err == nil) != ok {
			t.Errorf("%s: %v", in, err)
		}
		if in == "192.168.1.77/24" && n.String() != "192.168.1.0/24" {
			t.Errorf("network form: %s", n)
		}
	}
	n, _ := parseNetSubnet("192.168.7.0/29")
	if ips := netHostIPs(n); len(ips) != 6 || ips[0].String() != "192.168.7.1" || ips[5].String() != "192.168.7.6" {
		t.Errorf("hosts of /29: %v", ips)
	}
	if netMinKeep(5) != 30 || netMinKeep(15) != 30 || netMinKeep(30) != 30 || netMinKeep(120) != 120 || netMinKeep(540) != 540 || netMinKeep(1440) != 1440 {
		t.Error("keep minimum")
	}
	s := NetScanSettings{IntervalMin: 720, KeepMin: 480}
	s.normalize()
	if s.KeepMin != 720 {
		t.Errorf("keep raised to the interval: %d", s.KeepMin)
	}
	for _, iv := range []int{5, 180, 540} {
		s := NetScanSettings{IntervalMin: iv, KeepMin: 1}
		s.normalize()
		if s.IntervalMin != iv || s.KeepMin != netMinKeep(iv) {
			t.Errorf("interval %d: got %d, keep %d", iv, s.IntervalMin, s.KeepMin)
		}
	}
	// Half hours up to a day, whole hours above it.
	for keep, ok := range map[int]bool{30: true, 90: true, 1440: true, 1470: false, 1500: true, 7 * 1440: true, 7*1440 + 60: false, 45: false, 15: false} {
		if netKeepOK(keep, 5) != ok {
			t.Errorf("keep %d: %v", keep, !ok)
		}
	}
}

func TestAgentNetName(t *testing.T) {
	a := &Agent{Name: "web-01"}
	for host, want := range map[string]string{"": "web-01", "WEB-01": "web-01", "srv-web01": "web-01 (srv-web01)"} {
		a.Facts.Hostname = host
		if got := agentNetName(a); got != want {
			t.Errorf("%q: %q, want %q", host, got, want)
		}
	}
}

func TestNetScan(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	c.do("POST", "/api/ui/users", `{"name":"ro","role":"viewer","password":"abcde"}`)
	ro := newUIClient(t, srv.URL)
	ro.do("POST", "/api/ui/login", `{"username":"ro","password":"abcde"}`)

	for b, want := range map[string]int{
		`{"on":true,"interval_min":60,"keep_min":480,"forget_days":14,"subnets":[{"cidr":"8.8.8.0/24","on":true}]}`:                                                                                      400,
		`{"on":true,"interval_min":60,"keep_min":480,"forget_days":14,"subnets":[]}`:                                                                                                                     400,
		`{"on":true,"interval_min":45,"keep_min":480,"forget_days":14,"subnets":[{"cidr":"10.77.0.0/24","on":true}]}`:                                                                                    400,
		`{"on":true,"interval_min":720,"keep_min":480,"forget_days":14,"subnets":[{"cidr":"10.77.0.0/24","on":true}]}`:                                                                                   400, // keep below the interval
		`{"on":true,"interval_min":60,"keep_min":480,"forget_days":14,"subnets":[{"cidr":"10.77.0.0/24","on":true},{"cidr":"10.77.0.128/25","on":true}]}`:                                                400, // overlap
		`{"on":true,"interval_min":60,"keep_min":480,"forget_days":14,"subnets":[{"cidr":"10.77.0.0/29","on":true,"dhcp_from":"10.77.0.5"}]}`:                                                            400, // one end only
		`{"on":true,"interval_min":60,"keep_min":480,"forget_days":14,"subnets":[{"cidr":"10.77.0.0/29","on":true,"dhcp_from":"10.77.0.5","dhcp_to":"10.77.0.7"}]}`:                                      400, // broadcast
		`{"on":true,"interval_min":60,"keep_min":480,"forget_days":14,"subnets":[{"cidr":"10.77.0.0/29","on":true,"dhcp_from":"10.77.0.6","dhcp_to":"10.77.0.5"}]}`:                                      400, // backwards
		`{"on":true,"interval_min":60,"keep_min":480,"forget_days":14,"subnets":[{"cidr":"10.77.0.0/29","on":true,"dhcp_from":"10.77.0.5","dhcp_to":"10.77.0.6"},{"cidr":"192.168.9.0/24","on":false}]}`: 200,
	} {
		if code, out := c.do("POST", "/api/ui/network/scan", b); code != want {
			t.Errorf("%s: %d %s, want %d", b, code, out, want)
		}
	}
	tasks := map[string]string{}
	for _, x := range s.masterTasks(time.Now()) {
		tasks[x.Key] = x.Detail
	}
	if tasks["netscan"] != "1 subnet · 6 addresses · every 1 hour" || tasks["vendors"] == "" {
		t.Errorf("upcoming tasks: %v", tasks)
	}
	if code, _ := ro.do("POST", "/api/ui/network/scan", `{"on":false,"interval_min":60,"keep_min":480,"forget_days":14,"subnets":[]}`); code != 403 {
		t.Errorf("read-only user changed the scan: %d", code)
	}

	// 10.77.0.0/29: .2 and .5 answer; .2 is an agentless device.
	c.do("POST", "/api/ui/locals", `{"name":"nas","address":"10.77.0.2"}`)
	answer := map[string]bool{"10.77.0.2": true, "10.77.0.5": true}
	s.pinger = func(ctx context.Context, ip net.IP, _ time.Duration) (time.Duration, error) {
		if answer[ip.String()] {
			return time.Millisecond, nil
		}
		return 0, errors.New("timeout")
	}
	oldRev, oldLocal := reverseName, localName
	defer func() { neighbours, reverseName, localName = readARP, oldRev, oldLocal }()
	asked := map[string]int{}
	localName = func(_ context.Context, ip string) string {
		asked[ip]++
		if ip == "10.77.0.3" {
			return "laser.local"
		}
		return ""
	}
	neighbours = func() map[string]string { return map[string]string{"10.77.0.5": "b8:27:eb:00:00:01"} }
	reverseName = func(_ context.Context, ip string) string {
		if ip == "10.77.0.5" {
			return "pi.fritz.box"
		}
		return ""
	}
	s.net.mu.Lock()
	s.net.oui = map[string]string{"B827EB": "Raspberry Pi Foundation"}
	s.net.mu.Unlock()

	// The master itself is 10.77.0.1, so the subnet is directly attached.
	s.ipMu.Lock()
	s.ipCache, s.ipAt = map[string]bool{"10.77.0.1": true}, time.Now()
	s.ipMu.Unlock()
	cfg := s.netSettings()
	s.netScanRound(cfg, time.Now())
	type view struct {
		Hosts []struct {
			IP       string  `json:"ip"`
			Name     string  `json:"name"`
			NameFrom string  `json:"name_from"`
			Vendor   string  `json:"vendor"`
			MAC      string  `json:"mac"`
			Up       bool    `json:"up"`
			DHCP     bool    `json:"dhcp"`
			Device   *devRef `json:"device"`
		} `json:"hosts"`
	}
	get := func(cl *uiClient) view {
		_, b := cl.do("GET", "/api/ui/network", "")
		var v view
		json.Unmarshal([]byte(b), &v)
		return v
	}
	v := get(ro) // read-only users see the list
	if len(v.Hosts) != 2 {
		t.Fatalf("hosts: %+v", v.Hosts)
	}
	if h := v.Hosts[0]; h.IP != "10.77.0.2" || h.Device == nil || h.Name != "nas" || h.NameFrom != "device" {
		t.Errorf("device match: %+v", h)
	}
	if h := v.Hosts[1]; h.IP != "10.77.0.5" || h.Name != "pi.fritz.box" || h.NameFrom != "dns" || h.Vendor != "Raspberry Pi Foundation" || h.MAC == "" {
		t.Errorf("unknown host: %+v", h)
	}
	if !v.Hosts[1].Up {
		t.Error("not up")
	}

	// A name given by hand wins over DNS.
	if code, _ := c.do("POST", "/api/ui/network/hosts/10.77.0.5/name", `{"note":"kitchen pi"}`); code != 200 {
		t.Fatal("name")
	}
	if h := get(c).Hosts[1]; h.Name != "kitchen pi" || h.NameFrom != "note" {
		t.Errorf("named: %+v", h)
	}

	// .5 goes dark: red, then forgotten after the keep time.
	delete(answer, "10.77.0.5")
	s.netScanRound(cfg, time.Now())
	if h := get(c).Hosts[1]; h.Up {
		t.Error("dark host still up")
	}
	s.net.mu.Lock()
	s.net.f.Hosts["10.77.0.5"].LastSeen -= 9 * 3600
	s.net.mu.Unlock()
	s.netScanRound(cfg, time.Now())
	if len(get(c).Hosts) != 1 {
		t.Error("dark host not forgotten after the keep time")
	}

	// The pi comes back on .5, then moves to .6 with the same MAC: .5 is
	// forgotten at once and its name moves along.
	answer["10.77.0.5"] = true
	s.netScanRound(cfg, time.Now())
	c.do("POST", "/api/ui/network/hosts/10.77.0.5/name", `{"note":"kitchen pi"}`)
	delete(answer, "10.77.0.5")
	answer["10.77.0.6"] = true
	neighbours = func() map[string]string { return map[string]string{"10.77.0.6": "b8:27:eb:00:00:01"} }
	s.netScanRound(cfg, time.Now())
	if hs := get(c).Hosts; len(hs) != 2 || hs[1].IP != "10.77.0.6" || hs[1].Name != "kitchen pi" || !hs[1].DHCP || hs[0].DHCP {
		t.Errorf("MAC moved: %+v", hs)
	}
	// One MAC answering on two addresses at once: both stay.
	answer["10.77.0.5"] = true
	neighbours = func() map[string]string {
		return map[string]string{"10.77.0.5": "b8:27:eb:00:00:01", "10.77.0.6": "b8:27:eb:00:00:01"}
	}
	s.netScanRound(cfg, time.Now())
	if hs := get(c).Hosts; len(hs) != 3 {
		t.Errorf("same MAC on two answering addresses: %+v", hs)
	}

	// The change log of the subnet: one line for the first scan, then each change.
	var lv struct {
		Log map[string][]netEvent `json:"log"`
	}
	_, lb := ro.do("GET", "/api/ui/network", "")
	json.Unmarshal([]byte(lb), &lv)
	var kinds []string
	for _, e := range lv.Log["10.77.0.0/29"] {
		kinds = append(kinds, e.Kind+" "+e.IP+" "+e.Name+" "+e.To)
	}
	// Every line of the pi shows its current name (found by its MAC); it now
	// answers at .5 and .6 alike, so the lower address's name counts.
	want := []string{"first   ", "lost 10.77.0.5 pi.fritz.box ", "gone 10.77.0.5 pi.fritz.box ", "found 10.77.0.5 pi.fritz.box ",
		"moved 10.77.0.5 pi.fritz.box 10.77.0.6", "found 10.77.0.5 pi.fritz.box "}
	if strings.Join(kinds, "|") != strings.Join(want, "|") || lv.Log["10.77.0.0/29"][0].Count != 2 {
		t.Errorf("change log:\n got %q\nwant %q", kinds, want)
	}

	// Kept across a restart.
	if err := s.st.flush(time.Now(), true); err != nil {
		t.Fatal(err)
	}
	s2, err := New(Config{DataDir: s.cfg.DataDir, SigningKeyPath: s.cfg.SigningKeyPath, Version: "0.3.0", IndexURL: "http://127.0.0.1:1/none"})
	if err != nil {
		t.Fatal(err)
	}
	if s2.net.f.Hosts["10.77.0.2"] == nil || !s2.st.st.NetScan.On || len(s2.net.f.Log["10.77.0.0/29"]) != 6 {
		t.Error("not kept across a restart")
	}

	// In a backup.
	files, _, err := s.snapshot()
	if err != nil || !strings.Contains(string(files[netScanFileName]), `"kind":"moved"`) {
		t.Errorf("network scan not in the backup: %v", err)
	}

	// Devices with a name are never asked for their own; one without any is
	// asked once and named by it.
	if len(asked) != 0 {
		t.Errorf("named devices asked for their name: %v", asked)
	}
	answer["10.77.0.3"] = true
	s.netScanRound(cfg, time.Now())
	s.netScanRound(cfg, time.Now())
	if asked["10.77.0.3"] != 1 || len(asked) != 1 {
		t.Errorf("asked: %v", asked)
	}
	// A device that does not answer is asked again once a day; one that
	// answered is not.
	answer["10.77.0.4"] = true
	s.netScanRound(cfg, time.Now())
	s.netScanRound(cfg, time.Now())
	if asked["10.77.0.4"] != 1 {
		t.Errorf("silent device asked %d times in one day", asked["10.77.0.4"])
	}
	s.net.mu.Lock()
	s.net.f.Hosts["10.77.0.4"].LocalAt -= 25 * 3600
	s.net.f.Hosts["10.77.0.3"].LocalAt -= 25 * 3600
	s.net.mu.Unlock()
	if !slices.ContainsFunc(s.masterTasks(time.Now()), func(u upcomingTask) bool { return u.Key == "netnames" }) {
		t.Error("name lookup retry not in the upcoming tasks")
	}
	s.netScanRound(cfg, time.Now())
	if asked["10.77.0.4"] != 2 || asked["10.77.0.3"] != 1 {
		t.Errorf("after a day: %v", asked)
	}
	delete(answer, "10.77.0.4")
	if h := get(c).Hosts[1]; h.IP != "10.77.0.3" || h.Name != "laser.local" || h.NameFrom != "local" {
		t.Errorf("own name: %+v", h)
	}
	// DHCP range use: answering addresses in the range / its size.
	var dv struct {
		Use map[string]map[string]int `json:"dhcp_use"`
	}
	_, db := c.do("GET", "/api/ui/network", "")
	json.Unmarshal([]byte(db), &dv)
	t.Logf("dhcp use: %v", dv.Use)
	if u := dv.Use["10.77.0.0/29"]; u == nil || u["size"] == 0 || u["up"] > u["size"] {
		t.Errorf("dhcp use: %v", dv.Use)
	}

	// MAC addresses: unknown at first, a private one flagged; an admin marks
	// one as known with a name, which then names it everywhere.
	answer["10.77.0.4"] = true
	neighbours = func() map[string]string {
		return map[string]string{"10.77.0.5": "b8:27:eb:00:00:01", "10.77.0.6": "b8:27:eb:00:00:01", "10.77.0.4": "da:a1:19:00:00:02"}
	}
	s.netScanRound(cfg, time.Now())
	type macView struct {
		MACs []netMACView `json:"macs"`
	}
	macs := func() map[string]netMACView {
		_, b := c.do("GET", "/api/ui/network", "")
		var v macView
		json.Unmarshal([]byte(b), &v)
		out := map[string]netMACView{}
		for _, m := range v.MACs {
			out[m.MAC] = m
		}
		return out
	}
	ms := macs()
	if m := ms["b8:27:eb:00:00:01"]; m.Status != "unknown" || m.Private || !m.Online {
		t.Errorf("pi MAC: %+v", m)
	}
	if m := ms["da:a1:19:00:00:02"]; m.Status != "unknown" || !m.Private || m.IP != "10.77.0.4" {
		t.Errorf("private MAC: %+v", m)
	}
	if code, _ := ro.do("POST", "/api/ui/network/macs", `{"macs":["b8:27:eb:00:00:01"],"known":true}`); code != 403 {
		t.Errorf("read-only marking: %d", code)
	}
	if code, b := c.do("POST", "/api/ui/network/macs", `{"macs":["b8:27:eb:00:00:01"],"known":true,"name":"garden pi"}`); code != 200 {
		t.Fatalf("mark known: %d %s", code, b)
	}
	if m := macs()["b8:27:eb:00:00:01"]; m.Status != "known" || m.Name != "garden pi" || m.KnownBy != "admin" {
		t.Errorf("known: %+v", m)
	}
	if h := get(c).Hosts[3]; h.IP != "10.77.0.5" || h.Name != "garden pi" || h.NameFrom != "known" {
		t.Errorf("known name on the list: %+v", h)
	}
	c.do("POST", "/api/ui/network/macs", `{"macs":["b8:27:eb:00:00:01"],"known":false}`)
	if m := macs()["b8:27:eb:00:00:01"]; m.Status != "unknown" || m.NameFrom == "known" {
		t.Errorf("unknown again: %+v", m)
	}
	// Not seen for longer than the forget time: gone.
	delete(answer, "10.77.0.4")
	s.net.mu.Lock()
	s.net.f.MACs["da:a1:19:00:00:02"].Last -= 15 * 86400
	s.net.mu.Unlock()
	s.netScanRound(cfg, time.Now())
	if _, ok := macs()["da:a1:19:00:00:02"]; ok {
		t.Error("old MAC not forgotten")
	}
	if !strings.Contains(s.audit.list("", "", 20)[0].Action, "network.mac_") {
		t.Errorf("marking not in the audit log")
	}

	// A paused subnet keeps its addresses and log; a removed one forgets them at once.
	c.do("POST", "/api/ui/network/scan", `{"on":true,"interval_min":60,"keep_min":480,"forget_days":14,"subnets":[{"cidr":"10.77.0.0/29","on":false},{"cidr":"192.168.9.0/24","on":true}]}`)
	if s.net.f.Hosts["10.77.0.2"] == nil || s.net.f.Log["10.77.0.0/29"] == nil {
		t.Error("paused subnet forgotten")
	}
	c.do("POST", "/api/ui/network/scan", `{"on":true,"interval_min":60,"keep_min":480,"forget_days":14,"subnets":[{"cidr":"192.168.9.0/24","on":true}]}`)
	if len(s.net.f.Hosts) != 0 || s.net.f.Log["10.77.0.0/29"] != nil || len(s.net.f.MACs) != 0 {
		t.Error("removed subnet not forgotten")
	}

	// Vendor list by hand: refused while switched off, read-only users cannot.
	if code, _ := ro.do("POST", "/api/ui/network/vendors/refresh", ""); code != 403 {
		t.Errorf("read-only vendor refresh: %d", code)
	}
	s.st.mu.Lock()
	s.st.st.Settings.OUIOff = true
	s.st.mu.Unlock()
	if code, _ := c.do("POST", "/api/ui/network/vendors/refresh", ""); code != 409 {
		t.Errorf("vendor refresh while off: %d", code)
	}
}

func TestOUI(t *testing.T) {
	var b strings.Builder
	b.WriteString("Registry,Assignment,Organization Name,Organization Address\n")
	b.WriteString(`MA-L,B827EB,Raspberry Pi Foundation,"Mitchell Wood House Caldecote, GB"` + "\n")
	for i := 0; i < 1200; i++ {
		b.WriteString("MA-L,00" + hex4(i) + ",Maker,Somewhere\n")
	}
	m, err := parseOUI([]byte(b.String()))
	if err != nil || m["B827EB"] != "Raspberry Pi Foundation" {
		t.Fatalf("%v %q", err, m["B827EB"])
	}
	if _, err := parseOUI([]byte("<html>blocked</html>")); err == nil {
		t.Error("a page that is not the list was accepted")
	}
	s := &Server{}
	s.net.oui = m
	if s.ouiVendor("b8:27:eb:12:34:56") != "Raspberry Pi Foundation" || s.ouiVendor("da:a1:19:00:00:01") != "private address" || s.ouiVendor("") != "" {
		t.Error("vendor lookup")
	}
}

func hex4(i int) string {
	const d = "0123456789ABCDEF"
	return string([]byte{d[(i>>12)&15], d[(i>>8)&15], d[(i>>4)&15], d[i&15]})
}
