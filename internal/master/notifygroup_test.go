package master

import (
	"strings"
	"testing"
	"time"
)

// A small network: router > switch > nas, web, printer; tv is on its own.
type outageSim struct {
	t   *testing.T
	s   *Server
	n   *notifyState
	cfg *NotifySettings
	at  time.Time
}

func newOutageSim(t *testing.T) *outageSim {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	x := &outageSim{t: t, s: s, cfg: notifyCfg(), at: time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)}
	x.n = newNotifyState(x.at)
	x.cfg.Rules = []*NotifyRule{{Name: "All", On: true, Events: []string{"agent", "ping", "service"}, MinSev: sevInfo, Recover: true, Send: []RuleSend{{"ntfy", 3}}}}
	x.cfg.normalize()
	for id, via := range map[string]string{"router": "", "switch": "l_router", "nas": "l_switch", "printer": "l_switch", "tv": ""} {
		s.st.st.Locals["l_"+id] = &LocalDevice{ID: "l_" + id, Name: id, Via: via, Checks: Checks{Checked: true, Up: true}}
	}
	s.st.st.Agents["a_web"] = &Agent{ID: "a_web", Name: "web", Via: "l_switch", Status: StatusActive}
	x.set("", "")
	x.run(20)
	return x
}

// set: the devices that are down, and those whose last ping failed (no verdict yet).
func (x *outageSim) set(down, failing string) {
	for id, d := range x.s.st.st.Locals {
		name := strings.TrimPrefix(id, "l_")
		d.Up, d.Fails = true, 0
		if strings.Contains(" "+down+" ", " "+name+" ") {
			d.Up, d.Fails = false, 3
		} else if strings.Contains(" "+failing+" ", " "+name+" ") {
			d.Fails = 1
		}
	}
	x.s.st.st.Agents["a_web"].LastSeen = x.at.Unix()
	if strings.Contains(" "+down+" ", " web ") {
		x.s.st.st.Agents["a_web"].LastSeen = x.at.Unix() - 1000
	}
}

func (x *outageSim) run(sec int) {
	for i := 0; i < sec; i += 10 {
		x.at = x.at.Add(10 * time.Second)
		for _, d := range x.s.st.st.Locals {
			if x.at.Unix()%60 == 0 || d.LastCheck == 0 {
				d.LastCheck = x.at.Unix()
			}
		}
		if a := x.s.st.st.Agents["a_web"]; x.at.Unix()-a.LastSeen < 60 {
			a.LastSeen = x.at.Unix()
		}
		x.n.route(x.cfg, x.s.notifyConds(x.at, false), x.at)
	}
}

func (x *outageSim) want(when string, titles ...string) {
	x.t.Helper()
	var got []string
	for _, m := range x.n.f.Queue {
		got = append(got, m.Target+": "+m.Title)
	}
	if strings.Join(got, "\n") != strings.Join(titles, "\n") {
		x.t.Fatalf("%s:\ngot  %q\nwant %q", when, got, titles)
	}
}

func (x *outageSim) heldLog() int {
	n := 0
	for _, e := range x.n.f.Log {
		if e.Status == "held" && strings.HasPrefix(e.Error, "behind ") {
			n++
		}
	}
	return n
}

func TestOutageDevicesFirst(t *testing.T) {
	x := newOutageSim(t)
	x.set("web", "switch")
	x.run(60)
	x.want("the switch has no verdict yet")
	x.set("web nas printer switch", "")
	x.run(50)
	x.want("collecting")
	x.run(20)
	x.want("one message", "ntfy: switch is down, 3 devices affected")
	if b := x.n.f.Queue[0].Body; !strings.Contains(b, "Affected: nas, printer, web.") || x.n.f.Queue[0].Dev != "l_switch" {
		t.Errorf("body: %+v", x.n.f.Queue[0])
	}
	if x.heldLog() != 3 {
		t.Errorf("held in the log: %d, want 3", x.heldLog())
	}
	x.run(600)
	x.want("nothing more", "ntfy: switch is down, 3 devices affected")

	x.set("web", "")
	x.run(60)
	x.want("waiting for web", "ntfy: switch is down, 3 devices affected")
	x.set("", "")
	x.run(20)
	x.want("recovery", "ntfy: switch is down, 3 devices affected", "ntfy: switch is back, all 3 devices answer again")
	x.run(600)
	if len(x.n.f.Queue) != 2 || len(x.n.hold) != 0 || len(x.n.inc) != 0 {
		t.Errorf("left over: %d %v %v", len(x.n.f.Queue), x.n.hold, x.n.inc)
	}
}

func TestOutageStillDown(t *testing.T) {
	x := newOutageSim(t)
	x.set("switch nas web", "")
	x.run(70)
	x.want("down", "ntfy: switch is down, 2 devices affected")
	x.n.f.Queue = nil
	x.set("nas", "")
	x.run(170)
	x.want("time to come back")
	x.run(30)
	x.want("nas on its own", "ntfy: switch is back, 1 of 2 devices answer again", "ntfy: nas: ping timeout")

	x = newOutageSim(t)
	x.set("switch nas", "")
	x.run(70)
	x.set("nas", "")
	x.run(200)
	x.want("none back", "ntfy: switch is down, 1 device affected", "ntfy: switch is back, but 1 device still down", "ntfy: nas: ping timeout")

	// down again before the recovery went out: the same outage
	x = newOutageSim(t)
	x.set("switch nas web", "")
	x.run(70)
	x.set("nas web", "")
	x.run(60)
	x.set("switch nas web", "")
	x.run(300)
	x.set("", "")
	x.run(20)
	x.want("a short return", "ntfy: switch is down, 2 devices affected", "ntfy: switch is back, all 2 devices answer again")
}

func TestOutageHealthyAbove(t *testing.T) {
	x := newOutageSim(t)
	x.set("tv", "")
	x.run(10)
	x.want("nothing above it: at once", "ntfy: tv: ping timeout")
	x.n.f.Queue = nil
	x.set("tv nas", "")
	x.run(70)
	x.want("the switch answered", "ntfy: nas: ping timeout")
	x.n.f.Queue = nil

	x = newOutageSim(t)
	x.set("nas", "switch")
	x.run(290)
	x.want("undecided")
	x.run(30)
	x.want("the limit", "ntfy: nas: ping timeout")

	x = newOutageSim(t)
	x.set("switch", "")
	x.run(80)
	x.want("nothing affected", "ntfy: switch: ping timeout")
	x.set("switch nas", "")
	x.run(80)
	x.want("affected later", "ntfy: switch: ping timeout", "ntfy: switch is still down, now 1 device affected")
	x.set("switch nas printer", "")
	x.run(300)
	x.set("", "")
	x.run(20)
	x.want("back", "ntfy: switch: ping timeout", "ntfy: switch is still down, now 1 device affected", "ntfy: switch is back, all 2 devices answer again")
}

func TestOutageLayers(t *testing.T) {
	x := newOutageSim(t)
	x.set("nas switch", "router")
	x.run(100)
	x.want("the router has no verdict yet")
	x.set("nas switch web router", "")
	x.run(70)
	x.want("the topmost", "ntfy: router is down, 3 devices affected")
	if b := x.n.f.Queue[0].Body; !strings.Contains(b, "nas, switch, web") {
		t.Errorf("body: %s", b)
	}
}

func TestOutageMaintenance(t *testing.T) {
	x := newOutageSim(t)
	sw := x.s.st.st.Locals["l_switch"]
	sw.Maint = &Maintenance{Since: x.at.Unix(), By: "admin"}
	x.run(20)
	x.set("switch nas web", "")
	x.run(900)
	x.want("planned")
	if x.heldLog() != 2 || !strings.Contains(x.n.f.Log[0].Error, "maintenance") {
		t.Errorf("log: %+v", x.n.f.Log)
	}
	sw.Maint = nil
	x.set("nas", "")
	x.run(170)
	x.want("time to come back")
	x.run(30)
	x.want("still down afterwards", "ntfy: nas: ping timeout")

	// the switch itself does not come back
	x = newOutageSim(t)
	sw = x.s.st.st.Locals["l_switch"]
	sw.Maint = &Maintenance{Since: x.at.Unix(), By: "admin"}
	x.set("switch nas web", "")
	x.run(300)
	sw.Maint = nil
	x.run(30)
	x.want("switch still down", "ntfy: switch is down, 2 devices affected")
}

func TestOutageRules(t *testing.T) {
	x := newOutageSim(t)
	x.cfg.Targets[1].On = true
	x.s.st.st.Locals["l_nas"].Sev = map[string]int{"ping": sevEmergency}
	x.cfg.Rules = []*NotifyRule{
		{Name: "Switch", On: true, Events: []string{"ping"}, MinSev: sevInfo, Devices: []string{"l_switch"}, Recover: true, Repeat: 15, RepeatMax: 2, Send: []RuleSend{{"ntfy", 3}}},
		{Name: "Rest", On: true, Events: []string{"ping", "agent"}, MinSev: sevInfo, Devices: []string{"l_nas", "a_web"}, Recover: true, Repeat: 15, RepeatMax: 2, Send: []RuleSend{{"ntfy", 3}, {"pushover", 4}}},
	}
	x.cfg.normalize()
	x.cfg.Quiet, x.cfg.QuietSch = true, []QuietSched{{Days: []int{0, 1, 2, 3, 4, 5, 6}, From: "09:00", To: "18:00"}}
	x.set("switch nas web", "")
	x.run(80)
	x.want("both endpoints once, as an Emergency", "ntfy: switch is down, 2 devices affected", "pushover: switch is down, 2 devices affected")
	x.n.f.Queue = nil
	x.run(900)
	x.want("reminders once each", "ntfy: switch is still down, 2 devices affected", "pushover: switch is still down, 2 devices affected")
	x.n.f.Queue = nil
	x.set("", "")
	x.run(20)
	x.want("recovery once each", "ntfy: switch is back, all 2 devices answer again", "pushover: switch is back, all 2 devices answer again")

	// no rule for the switch, and one that waits 10 minutes
	x = newOutageSim(t)
	x.cfg.Rules = []*NotifyRule{{Name: "Web", On: true, Events: []string{"agent"}, MinSev: sevInfo, Wait: 10, Recover: true, Send: []RuleSend{{"ntfy", 3}}}}
	x.cfg.normalize()
	x.set("switch nas web", "")
	x.run(590)
	x.want("the rule waits")
	x.run(30)
	x.want("after 10 minutes", "ntfy: switch is down, 2 devices affected")

	// back before that
	x = newOutageSim(t)
	x.cfg.Rules[0].Wait = 10
	x.set("switch nas web", "")
	x.run(300)
	x.set("", "")
	x.run(1200)
	x.want("a short outage")
}

func TestOutageQuietEnd(t *testing.T) {
	x := newOutageSim(t)
	x.cfg.Quiet, x.cfg.QuietSch = true, []QuietSched{{Days: []int{0, 1, 2, 3, 4, 5, 6}, From: "09:00", To: "10:05"}}
	x.set("switch nas", "")
	x.run(200)
	if len(x.n.f.Held) != 1 {
		t.Fatalf("held: %+v", x.n.f.Held)
	}
	x.set("nas", "")
	x.run(120)
	x.set("", "")
	x.run(600)
	x.want("nothing about an outage in the quiet hours")
}

func TestOutageServicesAndReport(t *testing.T) {
	x := newOutageSim(t)
	x.s.st.st.Virtuals["v_1"] = &VirtualDevice{ID: "v_1", Name: "scripts", Via: "l_switch", Checks: &Checks{PingMode: pingRemoved,
		Services: []*Service{{ID: "s1", Name: "backup", Preset: "push", Method: methodPush, Checked: true, Up: true}}}}
	x.run(20)
	x.s.st.st.Virtuals["v_1"].Checks.Services[0].Up = false
	x.set("switch nas", "")
	x.run(80)
	x.want("the push is part of it", "ntfy: switch is down, 2 devices affected")
	x.cfg.Rules[0].Daily = true
	items, _ := reportItems(x.cfg, func() map[string]*ntfCond {
		c := x.s.notifyConds(x.at, false)
		x.n.gather(c)
		return c
	}())
	if l := items["ntfy"]; len(l) != 1 || !strings.HasPrefix(l[0], "switch: ping timeout, 2 devices affected") {
		t.Errorf("report: %q", l)
	}
}

func TestOutageRestart(t *testing.T) {
	x := newOutageSim(t)
	x.set("switch nas web", "")
	x.n = newNotifyState(x.at)
	x.n.started = x.at
	x.run(600)
	x.want("down since before the start: no messages")
	x.set("switch nas web printer", "")
	x.run(80)
	x.want("one more behind it", "ntfy: switch is down, 1 device affected")
	x.n.f.Queue = nil
	x.set("", "")
	x.run(30)
	x.want("back", "ntfy: switch is back, the affected device answers again")
}

func TestNameList(t *testing.T) {
	if s := nameList([]string{"a", "b", "c", "d", "e"}); s != "a, b, c, d, e" {
		t.Error(s)
	}
	if s := nameList([]string{"a", "b", "c", "d", "e", "f"}); s != "a, b, c, d and 2 more" {
		t.Error(s)
	}
}
