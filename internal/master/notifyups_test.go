package master

import (
	"strings"
	"testing"
	"time"

	"coremon/internal/probe"
	"coremon/internal/proto"
)

func TestNotifyUPS(t *testing.T) {
	t0 := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }
	all := &NotifyRule{Name: "UPS", On: true, Events: []string{"ups"}, MinSev: sevInfo, Recover: true, Send: []RuleSend{{"ntfy", 3}}}
	urgent := &NotifyRule{Name: "Urgent", On: true, Events: []string{"ups"}, MinSev: sevEmergency, Recover: true, Send: []RuleSend{{"ntfy", 5}, {"pushover", 5}}}
	var cfg *NotifySettings
	var n *notifyState
	setup := func(rules ...*NotifyRule) {
		cfg = notifyCfg()
		for _, r := range rules {
			c := *r
			c.ID = ""
			cfg.Rules = append(cfg.Rules, &c)
		}
		cfg.normalize()
		cfg.ThrottleN = 50
		n = newNotifyState(t0)
	}
	// up: "" is up, else the status is down with these values.
	state := func(m int, status string, charge, runtime float64, up bool) {
		v := serviceView{Name: "UPS", Checked: true, Up: up, Since: at(1).Unix(), LastCheck: at(m).Unix()}
		if status == "" {
			v.LastError = "connection refused"
		} else {
			v.UPSNow = &proto.UPSInfo{Status: status, Charge: &charge, Runtime: &runtime}
		}
		c := &ntfCond{Event: "ups", Dev: "l_nas", Name: "nas", Group: "Home", Known: true, Sev: sevCritical}
		c.setUPS(&v, &serviceView{Checked: status != "", Up: charge >= 50, Since: at(m).Unix(), Limit: 50}, at(m).Unix())
		n.route(cfg, conds(c), at(m))
	}
	expect := func(want ...string) {
		t.Helper()
		var got []string
		for _, m := range n.f.Queue {
			got = append(got, m.Target+strings.Repeat("!", m.Prio)+" "+m.Title+" | "+m.Body)
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		n.f.Queue = nil
	}

	setup(all)
	state(0, "OL", 100, 2400, true)
	state(1, "OB", 97, 2400, false)
	expect("ntfy!!! UPS on nas: on battery | On battery · charge 97% · runtime 40 min. Group: Home.")
	state(2, "OB", 90, 2200, false)
	expect()
	state(20, "OB", 30, 800, false)
	expect("ntfy!!! UPS on nas: battery below 50% | On battery · charge 30% · runtime 13 min. For 19 minutes now. Group: Home.")
	state(21, "OB", 51, 1000, false)
	state(22, "OB", 30, 800, false)
	expect()
	state(28, "OB LB", 12, 240, false)
	if n.f.Queue[0].Sev != sevEmergency {
		t.Error("battery low is no emergency")
	}
	expect("ntfy!!! UPS on nas: battery low | On battery · battery low · charge 12% · runtime 4 min. For 27 minutes now. Group: Home.")
	state(34, "OL CHRG", 60, 1500, true)
	expect("ntfy!!! UPS on nas: back to normal | On mains power · charging · charge 60% · runtime 25 min. It lasted 33 minutes. Group: Home.")

	// A battery to replace stays a problem: each power cut is still reported.
	setup(all)
	state(0, "OL", 100, 2400, true)
	state(1, "OL RB", 100, 2400, false)
	state(2, "OB RB", 100, 2400, false)
	state(3, "", 0, 0, false)
	state(4, "OB RB", 90, 2400, false)
	state(5, "OL RB", 90, 2400, false)
	state(6, "OB RB", 90, 2400, false)
	var titles []string
	for _, m := range n.f.Queue {
		titles = append(titles, strings.TrimPrefix(m.Title, "UPS on nas: "))
	}
	if strings.Join(titles, ",") != "replace battery,on battery,no answer,on battery" {
		t.Errorf("titles %q", titles)
	}
	if !strings.HasPrefix(n.f.Queue[2].Body, "No answer from the UPS: connection refused. For 2 minutes now.") {
		t.Errorf("no answer: %s", n.f.Queue[2].Body)
	}

	// A rule for emergencies joins in when the battery gets low; an endpoint
	// gets one message, with the priority of that rule.
	for _, rules := range [][]*NotifyRule{{all, urgent}, {urgent}} {
		setup(rules...)
		state(0, "OL", 100, 2400, true)
		state(1, "OB", 97, 2400, false)
		n.f.Queue = nil
		state(9, "OB LB", 9, 1200, false)
		const low = "UPS on nas: battery low | On battery · battery low · charge 9% · runtime 20 min. Group: Home."
		expect("ntfy!!!!! "+low, "pushover!!!!! "+low)
	}

	// The master started while the UPS was already on battery.
	setup(all)
	n.prev = nil
	state(0, "OB", 97, 2400, false)
	expect()
	state(5, "OB LB", 9, 1200, false)
	if len(n.f.Queue) != 1 {
		t.Errorf("after a restart: %+v", n.f.Queue)
	}

	// Quiet hours: the emergency goes through, and so does its end.
	setup(all)
	cfg.Quiet, cfg.QuietSch = true, []QuietSched{{Days: []int{0, 1, 2, 3, 4, 5, 6}}}
	state(0, "OL", 100, 2400, true)
	state(1, "OB", 97, 2400, false)
	expect()
	state(9, "OB LB", 9, 1200, false)
	state(12, "OL", 70, 1200, true)
	if len(n.f.Queue) != 2 || !strings.HasSuffix(n.f.Queue[1].Title, "back to normal") {
		t.Errorf("quiet hours: %+v", n.f.Queue)
	}
}

func TestUPSCondition(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	run := 600.0
	sv := &Service{ID: "s_ups", Name: "UPS", Method: probe.MethodNUT, UPS: "apc", Port: 3493, Checked: true, Since: 1000, LastCheck: now.Unix(),
		LastError: "on battery", UPSNow: &proto.UPSInfo{Status: "OB", Runtime: &run}}
	web := &Service{ID: "s_web", Name: "Web", Method: "tcp", Port: 80, Checked: true, Up: true, LastCheck: now.Unix()}
	d := &LocalDevice{ID: "l_nas", Name: "nas", Checks: Checks{Address: "10.77.0.8", PingMode: "paused", Services: []*Service{web, sv}}}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	s.st.st.Locals["l_nas"] = d
	get := func() (*ntfCond, *ntfCond) {
		m := s.notifyConds(now, true)
		return m["ups:l_nas"], m["service:l_nas"]
	}
	u, svc := get()
	if u == nil || !u.Down || !u.Known || u.stateTitle() != "UPS on nas: on battery" || len(u.Items) != 1 || svc.Down {
		t.Errorf("down: %+v, services %+v", u, svc)
	}
	if l := u.reportLine(notifyCfg()); !strings.HasPrefix(l, "UPS on nas: on battery (since ") {
		t.Errorf("report line %q", l)
	}
	sv.LastCheck -= 600
	if u, _ := get(); u.Known {
		t.Error("an old state counts")
	}
	sv.Paused = true
	if u, _ := get(); u != nil {
		t.Error("a paused UPS check counts")
	}
}
