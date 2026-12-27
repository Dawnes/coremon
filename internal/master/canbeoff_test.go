package master

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestCanBeOffState(t *testing.T) {
	L := &localView{Checked: true, Ping: true}
	v := &agentView{Monitor: "local", Local: L, wiring: wiring{CanBeOff: true}}
	want := func(what, s string) {
		t.Helper()
		st := v.state()
		if got := map[bool]string{true: "none"}[st == nil]; st != nil && (st.S != s || len(st.Reasons) != 0) || got == "none" && s != "none" {
			t.Errorf("%s: %+v, want %s", what, st, s)
		}
	}
	want("no answer", stateOff)
	L.Up, L.SvcTotal, L.SvcDown = true, 2, 1
	want("on, with a service down", stateOK)
	L.Checked = false
	want("not checked yet", "none")
	v = &agentView{Updates: &updatesSummary{Total: 5, RebootRequired: true}, wiring: wiring{CanBeOff: true}}
	want("agent away", stateOff)
	v.BelowMin = true
	want("old agent away", stateOff)
	v.BelowMin, v.Online = false, true
	want("updates open", stateOK)
	v.Maint = &Maintenance{}
	want("maintenance", "none")

	h := totalsOf([]agentView{{DevState: &devState{S: stateOK}}, {DevState: &devState{S: stateOff}},
		{DevState: &devState{S: stateOK}, Updates: v.Updates, wiring: wiring{CanBeOff: true}}}, nil, upstreamView{})
	if h.Total != 2 || h.OK != 2 || h.Off != 1 || h.Down != 0 || h.Updates != 0 || h.Reboots != 0 {
		t.Errorf("totals: %+v", h)
	}
}

func TestCanBeOffMessages(t *testing.T) {
	x := newOutageSim(t)
	x.s.wire("l_tv").CanBeOff, x.s.wire("l_nas").CanBeOff = true, true
	x.run(20)
	x.set("tv", "")
	x.run(900)
	x.want("a tv that is off")
	x.set("tv nas web switch", "")
	x.run(80)
	x.want("not one of the affected", "ntfy: switch is down, 1 device affected")

	// What is behind it goes along with it.
	x = newOutageSim(t)
	x.s.wire("l_tv").CanBeOff = true
	x.s.st.st.Locals["l_printer"].Via = "l_tv"
	x.run(20)
	x.set("printer", "tv")
	x.run(60)
	x.set("tv printer", "")
	x.run(900)
	x.want("behind a tv that is off")
	if e := x.n.f.Log[len(x.n.f.Log)-1]; e.Error != "behind tv, which is switched off" {
		t.Errorf("the log says %q", e.Error)
	}
	x.set("printer", "")
	x.run(300)
	x.want("the tv is on, the printer is not", "ntfy: printer: ping timeout")
}

func TestCanBeOffSetting(t *testing.T) {
	s, pve, c, _ := healthHost(t)
	do := func(path, body string, want int) string {
		t.Helper()
		code, b := c.do("POST", "/api/ui/"+path, body)
		if code != want {
			t.Fatalf("%s %s: %d %s", path, body, code, b)
		}
		return b
	}
	id := func(b string) string {
		var v struct{ ID string }
		json.Unmarshal([]byte(b), &v)
		return v.ID
	}
	ps := id(do("locals", `{"name":"console","address":"192.0.2.60","can_be_off":true}`, 200))
	if !s.canBeOff(ps) {
		t.Error("not set on a new device")
	}
	do("locals/"+ps, `{"name":"console2"}`, 200)
	if !s.canBeOff(ps) {
		t.Error("another change cleared it")
	}
	do("locals/"+ps, `{"can_be_off":false}`, 200)
	do("agents/"+pve.ID, `{"can_be_off":true}`, 200)
	if s.canBeOff(ps) || !pve.CanBeOff {
		t.Error("not changed")
	}
	if v := id(do("virtuals", `{"name":"hub","can_be_off":true}`, 200)); s.canBeOff(v) {
		t.Error("a virtual device cannot be off")
	}
	if _, b := c.do("GET", "/api/ui/audit", ""); !strings.Contains(b, "should always be on") || !strings.Contains(b, "can be switched off") {
		t.Error("not in the audit log")
	}
	pve.CanBeOff = false
	for ip := range s.ownIPs() {
		pve.Facts.IPs = append(pve.Facts.IPs, ip)
	}
	if onMaster(pve, s.ownIPs()) {
		do("agents/"+pve.ID, `{"can_be_off":true}`, 409)
	}
}

func TestCanBeOffReports(t *testing.T) {
	s, pve, c, _ := healthHost(t)
	const id = "l_00000000000000f1"
	now := time.Now()
	d := &LocalDevice{ID: id, Name: "console", Checks: Checks{Checked: true, Up: true, Services: []*Service{{ID: "s_1", Checked: true}}}, wiring: wiring{CanBeOff: true}}
	s.st.st.Locals[id] = d
	s.st.st.Agents = map[string]*Agent{pve.ID: pve}
	s.tickUptime(now, 60)
	d.Up = false
	for range 3 {
		s.tickUptime(now, 60)
	}
	day := s.repDay(now)
	r := s.rep.f.Devices[id].Days[day]
	if r.Up != 60 || r.Off != 180 || r.Down+int64(r.Outs)+r.Long+r.SvcDown+int64(r.SvcOuts) != 0 {
		t.Fatalf("counters: %+v", r)
	}
	// From before it was marked.
	today, _ := time.Parse(dayLayout, day)
	old := today.AddDate(0, 0, -1).Format(dayLayout)
	s.rep.f.Devices[id].Days[old] = &repDay{Down: 7200, Outs: 9, Long: 7200, SvcDown: 60}

	rep := s.healthOver(today.AddDate(0, 0, -2), today, now)
	for _, h := range rep.Rows {
		if h.ID == id && (h.Days != "-og" || len(h.Why) != 0) {
			t.Errorf("health: %+v", h)
		}
	}
	_, b := c.do("GET", "/api/ui/reports/top?period=last7", "")
	var out struct {
		Rows []topRow
		Days []topSums
	}
	json.Unmarshal([]byte(b), &out)
	found := false
	for _, x := range out.Rows {
		if x.ID == id {
			found = x.CanOff && x.On == 60 && x.Off == 7380 && x.Up+x.Down+int64(x.Outs)+x.Long+x.SvcDown == 0
		}
	}
	for _, x := range out.Days {
		if x.Day == old && x.Down+int64(x.Outs) != 0 {
			t.Errorf("in the totals: %+v", x)
		}
	}
	if !found {
		t.Errorf("top lists: %s", b)
	}
}
