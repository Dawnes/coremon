package master

import (
	"encoding/json"
	"strings"
	"testing"

	"coremon/internal/proto"
)

func TestDevState(t *testing.T) {
	agent := func(f func(v *agentView)) *agentView {
		v := &agentView{Monitor: "agent", Status: StatusActive, Online: true, CoreVersion: "0.3.51", CoreLatest: "0.3.51", CoreIsLatest: true, Updates: &updatesSummary{}}
		f(v)
		return v
	}
	local := func(L localView) *agentView { return &agentView{Monitor: "local", Status: StatusActive, Local: &L} }
	for name, c := range map[string]struct {
		v    *agentView
		want string // state: reason, reason
	}{
		"ok":          {agent(func(v *agentView) {}), "ok: "},
		"report only": {agent(func(v *agentView) { v.Status = StatusReportOnly }), "ok: "},
		"offline":     {agent(func(v *agentView) { v.Online = false }), "down: agent not connected"},
		"maintenance": {agent(func(v *agentView) { v.Online, v.Maint = false, &Maintenance{} }), ""},
		"unreachable": {agent(func(v *agentView) { v.Online, v.Unreach = false, &devRef{ID: "x"} }), ""},
		"pending":     {agent(func(v *agentView) { v.Status = StatusPending }), ""},
		"too old":     {agent(func(v *agentView) { v.BelowMin = true }), ""},
		"updates":     {agent(func(v *agentView) { v.Updates = &updatesSummary{Total: 3, Security: 1, RebootRequired: true} }), "att: 3 updates (1 security), reboot required"},
		"old agent":   {agent(func(v *agentView) { v.CoreIsLatest = false }), "att: agent 0.3.51 available"},
		"cve":         {agent(func(v *agentView) { v.Vulns, v.Updates.Total = &vulnView{Badge: 1}, 1 }), "prob: 1 serious CVE, 1 update"},
		"units": {agent(func(v *agentView) {
			v.Facts.Health = &proto.Health{FailedCount: 3, Failed: []string{"a.service", "b.service", "c.service"}}
			v.IgnoredUnits = []string{"b.service"}
		}), "prob: 2 failed systemd services: a.service, c.service"},
		"ignored unit": {agent(func(v *agentView) {
			v.Facts.Health = &proto.Health{FailedCount: 1, Failed: []string{"b.service"}}
			v.IgnoredUnits = []string{"b.service"}
		}), "ok: "},
		"agent ping": {agent(func(v *agentView) { v.Checks = &localView{Ping: true, PingInfo: &pingView{Checked: true}} }), "prob: ping: no answer"},
		"agent service": {agent(func(v *agentView) {
			v.Checks = &localView{SvcTotal: 2, SvcDown: 2, SvcFail: &svcFailView{Name: "HTTPS", Error: "refused"}}
		}), "prob: HTTPS: refused (+1 more down)"},
		"local up":         {local(localView{Checked: true, Up: true, Ping: true}), "ok: "},
		"local down":       {local(localView{Checked: true, Ping: true}), "down: no answer to ping"},
		"local services":   {local(localView{Checked: true, SvcTotal: 1, SvcDown: 1, SvcFail: &svcFailView{Name: "SSH"}}), "down: no service answers, SSH down"},
		"local retry":      {local(localView{Checked: true, Up: true, Ping: true, PingInfo: &pingView{Up: true, Fails: 1}}), "att: 1 check failed, retrying"},
		"local two retry":  {local(localView{Checked: true, Up: true, Ping: true, SvcRetry: 1, PingInfo: &pingView{Up: true, Fails: 1}}), "att: 2 checks failed, retrying"},
		"local unchecked":  {local(localView{}), ""},
		"probe not online": {local(localView{Checked: true, Up: true, Probe: &localProbeView{State: "offline"}}), ""},
	} {
		got := ""
		if st := c.v.state(); st != nil {
			var why []string
			for _, r := range st.Reasons {
				why = append(why, r.T)
			}
			got = st.S + ": " + strings.Join(why, ", ")
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	push := func(L *localView) string {
		st := (&virtualView{Checks: L}).state()
		if st == nil {
			return ""
		}
		if len(st.Reasons) > 0 {
			return st.S + ": " + st.Reasons[0].T
		}
		return st.S
	}
	for want, L := range map[string]*localView{
		"":                            nil,
		"ok":                          {SvcTotal: 1, SvcOK: 1},
		"prob: backup: down":          {SvcTotal: 1, SvcDown: 1, SvcFail: &svcFailView{Name: "backup"}},
		"prob: 2 Passive Pushes down": {SvcTotal: 2, SvcDown: 2},
	} {
		if got := push(L); got != want {
			t.Errorf("virtual: %q, want %q", got, want)
		}
	}
}

func TestHealthTotals(t *testing.T) {
	ok, att, down := &devState{S: "ok"}, &devState{S: "att"}, &devState{S: "down"}
	sw := &devRef{ID: "s", Name: "switch"}
	h := totalsOf([]agentView{
		{DevState: ok}, {DevState: down}, {Status: StatusPending, Updates: &updatesSummary{Total: 9}},
		{DevState: att, Status: StatusReportOnly, Updates: &updatesSummary{Total: 5, Security: 2, RebootRequired: true}},
		{Unreach: sw}, {Unreach: sw}, {Maint: &Maintenance{}, Unreach: sw}, {},
	}, []virtualView{{DevState: ok, Checks: &localView{SvcTotal: 1}}, {Checks: &localView{}}, {Special: "upstream"}},
		upstreamView{Enabled: true, ShowTile: true, Name: "Internet", State: "ok"})
	b, _ := json.Marshal(h)
	want := `{"total":8,"ok":2,"att":1,"prob":0,"down":1,"unr":2,"maint":1,"unk":1,"updates":5,"security":2,"reboots":1,"net":"Internet","net_state":"ok","report_only":1,"off":0,"behind":[{"name":"switch","n":2}]}`
	if string(b) != want {
		t.Errorf("totals\n%s\nwant\n%s", b, want)
	}
	if h := totalsOf(nil, nil, upstreamView{Enabled: true, Name: "Internet", State: "ok"}); h.Net != "" || h.Total != 0 {
		t.Errorf("hidden internet: %+v", h)
	}
}

// The Receivers get the same numbers as the website, without device names.
func TestHealthNow(t *testing.T) {
	s, a, c, _ := healthHost(t)
	c.do("POST", "/api/ui/locals", `{"name":"nas","address":"192.0.2.30"}`)
	var ov struct {
		Agents []agentView  `json:"agents"`
		Health healthTotals `json:"health"`
	}
	_, body := c.do("GET", "/api/ui/overview", "")
	if err := json.Unmarshal([]byte(body), &ov); err != nil {
		t.Fatal(err)
	}
	h, tag := s.healthNow()
	if h != ov.Health.Health || h.Total != 2 || h.Unknown != 1 || tag == "" {
		t.Fatalf("receiver %+v, website %+v", h, ov.Health)
	}
	for _, v := range ov.Agents {
		if v.ID == a.ID && v.DevState == nil {
			t.Fatal("no state in the overview")
		}
	}
	if _, again := s.healthNow(); again != tag {
		t.Fatal("the tag changed without a change")
	}
}
