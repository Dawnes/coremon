package master

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func notifyCfg() *NotifySettings {
	n := &NotifySettings{}
	n.normalize()
	n.Targets[0].On, n.Targets[0].Topic = true, "coremon-test"
	n.Targets[1].On = true
	n.PublicURL = "https://cm.example.org"
	return n
}

func newNotifyState(start time.Time) *notifyState {
	return &notifyState{f: notifyFile{Outage: map[string]*ntfOutage{}}, inc: map[string]*ntfIncident{}, sends: map[string][]int64{},
		held: map[string]*ntfHeld{}, nextTry: map[string]time.Time{}, started: start.Add(-time.Hour)}
}

func cond(ev, dev string, down bool, sev int) *ntfCond {
	return &ntfCond{Event: ev, Dev: dev, Name: dev, GroupID: "g1", Group: "Servers", Down: down, Known: true, Since: 1000, Sev: sev, Why: "No contact from its agent since 14:05."}
}

func conds(cs ...*ntfCond) map[string]*ntfCond {
	out := map[string]*ntfCond{}
	for _, c := range cs {
		out[c.Event+":"+c.Dev] = c
	}
	return out
}

func routerRules(cfg *NotifySettings) {
	cfg.Rules = []*NotifyRule{
		{Name: "Night", On: true, Events: []string{"agent", "ping"}, MinSev: sevCritical, From: "22:00", To: "07:00", Recover: true, Stop: true, Send: []RuleSend{{"pushover", 5}}},
		{Name: "Day", On: true, Events: []string{"agent", "ping"}, MinSev: sevWarning, Recover: true, Wait: 5, Repeat: 15, RepeatMax: 2, Send: []RuleSend{{"ntfy", 3}}},
	}
	cfg.normalize()
}

func TestNotifyRouter(t *testing.T) {
	cfg := notifyCfg()
	routerRules(cfg)
	t0 := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	min := func(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }
	n := newNotifyState(t0)

	n.route(cfg, conds(cond("agent", "web", false, sevCritical)), min(0))
	n.route(cfg, conds(cond("agent", "web", true, sevCritical)), min(0))
	if len(n.f.Queue) != 0 || n.inc["agent:web"] == nil {
		t.Fatalf("sent before the wait: %+v", n.f.Queue)
	}
	n.route(cfg, conds(cond("agent", "web", false, sevCritical)), min(2))
	if len(n.f.Queue) != 0 || n.inc["agent:web"] != nil {
		t.Fatalf("a short drop sent: %+v", n.f.Queue)
	}
	n.route(cfg, conds(cond("agent", "web", true, sevCritical)), min(3))
	n.route(cfg, conds(cond("agent", "web", true, sevCritical)), min(8))
	if len(n.f.Queue) != 1 || n.f.Queue[0].Title != "web: agent disconnected" || n.f.Queue[0].Target != "ntfy" || n.f.Queue[0].Rule != "Day" ||
		n.f.Queue[0].Prio != 3 || n.f.Queue[0].Click != "https://cm.example.org/#/device/web" || !strings.Contains(n.f.Queue[0].Body, "Group: Servers") {
		t.Fatalf("down: %+v", n.f.Queue)
	}
	for _, m := range []int{23, 38, 53} {
		n.route(cfg, conds(cond("agent", "web", true, sevCritical)), min(m))
	}
	if len(n.f.Queue) != 3 || n.f.Queue[2].Title != "web: agent still disconnected" || !strings.Contains(n.f.Queue[2].Body, "reminder 2 of 2") {
		t.Fatalf("reminders: %+v", n.f.Queue)
	}
	n.route(cfg, conds(cond("agent", "web", false, sevCritical)), min(60))
	if len(n.f.Queue) != 4 || n.f.Queue[3].Title != "web: agent reconnected" {
		t.Fatalf("recovery: %+v", n.f.Queue)
	}

	n.f.Queue = nil
	n.route(cfg, conds(cond("ping", "nas", false, sevInfo)), min(70))
	n.route(cfg, conds(cond("ping", "nas", true, sevInfo)), min(71))
	if len(n.f.Queue) != 0 || len(n.f.Log) > 0 && n.f.Log[len(n.f.Log)-1].Title == "nas: ping timeout" {
		t.Fatalf("info below every rule: %+v", n.f.Log)
	}

	night := time.Date(2026, 11, 27, 23, 0, 0, 0, time.UTC)
	n.route(cfg, conds(cond("ping", "nas", false, sevEmergency)), night)
	n.route(cfg, conds(cond("ping", "nas", true, sevEmergency)), night)
	if len(n.f.Queue) != 1 || n.f.Queue[0].Target != "pushover" || n.f.Queue[0].Title != "nas: ping timeout" || n.f.Queue[0].Prio != 5 {
		t.Fatalf("night, stop here: %+v", n.f.Queue)
	}
}

func TestNotifyQuietHours(t *testing.T) {
	cfg := notifyCfg()
	routerRules(cfg)
	cfg.Quiet, cfg.QuietSch = true, []QuietSched{{Days: []int{0, 1, 2, 3, 4, 5, 6}, From: "22:00", To: "07:00"}}
	night := time.Date(2026, 11, 27, 23, 0, 0, 0, time.UTC)
	n := newNotifyState(night)
	up := conds(cond("agent", "web", false, sevCritical), cond("agent", "db", false, sevCritical), cond("ping", "fw", false, sevEmergency))
	n.route(cfg, up, night)
	n.route(cfg, conds(cond("agent", "web", true, sevCritical), cond("agent", "db", true, sevCritical), cond("ping", "fw", true, sevEmergency)), night.Add(time.Minute))
	if len(n.f.Queue) != 1 || n.f.Queue[0].Title != "fw: ping timeout" || len(n.f.Held) != 2 {
		t.Fatalf("held: queue %+v held %+v", n.f.Queue, n.f.Held)
	}
	n.route(cfg, conds(cond("agent", "web", false, sevCritical), cond("agent", "db", true, sevCritical), cond("ping", "fw", true, sevEmergency)), night.Add(3*time.Hour))
	if len(n.f.Held) != 3 || n.f.Held[2].Kind != "up" {
		t.Fatalf("recovery held: %+v", n.f.Held)
	}
	morning := time.Date(2026, 11, 28, 7, 0, 0, 0, time.UTC)
	n.route(cfg, conds(cond("agent", "web", false, sevCritical), cond("agent", "db", true, sevCritical), cond("ping", "fw", true, sevEmergency)), morning)
	if len(n.f.Held) != 0 || len(n.f.Queue) != 2 || n.f.Queue[1].Title != "db: agent disconnected" {
		t.Fatalf("after the quiet hours: %+v", n.f.Queue)
	}

	cfg.QuietAll = true
	n2 := newNotifyState(night)
	n2.route(cfg, conds(cond("ping", "fw", false, sevEmergency)), night)
	n2.route(cfg, conds(cond("ping", "fw", true, sevEmergency)), night)
	if len(n2.f.Queue) != 0 || len(n2.f.Held) != 1 {
		t.Fatal("Emergency went through while it should wait")
	}
}

func TestNotifyGraceMaintThrottle(t *testing.T) {
	cfg := notifyCfg()
	routerRules(cfg)
	cfg.Rules[1].Wait, cfg.Rules[1].Repeat, cfg.Rules[1].RepeatMax = 0, 0, 0
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	n := newNotifyState(now)
	n.started = now
	n.route(cfg, conds(cond("agent", "web", false, sevCritical)), now)
	n.route(cfg, conds(cond("agent", "web", true, sevCritical)), now.Add(time.Minute))
	if len(n.f.Queue) != 0 {
		t.Fatal("sent during the grace period")
	}
	at := now.Add(3 * time.Minute)
	n.route(cfg, conds(cond("agent", "web", false, sevCritical)), at)
	n.route(cfg, conds(cond("agent", "web", true, sevCritical)), at)
	if len(n.f.Queue) != 1 {
		t.Fatal("not sent after the grace period")
	}
	n.route(cfg, conds(), at.Add(time.Minute))
	if n.inc["agent:web"] != nil {
		t.Fatal("incident kept for a device in maintenance")
	}

	cfg.ThrottleN, cfg.ThrottleM = 2, 10
	n = newNotifyState(now)
	n.route(cfg, conds(cond("agent", "web", false, sevCritical)), now)
	for i := 1; i <= 6; i++ {
		n.route(cfg, conds(cond("agent", "web", i%2 == 1, sevCritical)), now.Add(time.Duration(i)*time.Minute))
	}
	if len(n.f.Queue) != 2 || n.held["ntfy|agent:web"] == nil || n.held["ntfy|agent:web"].n != 4 {
		t.Fatalf("throttle: queue %d held %+v", len(n.f.Queue), n.held)
	}
	n.route(cfg, conds(cond("agent", "web", false, sevCritical)), now.Add(20*time.Minute))
	if len(n.f.Queue) != 3 || n.f.Queue[2].Title != "web: agent connected" || !strings.Contains(n.f.Queue[2].Body, "4 changes held back") {
		t.Fatalf("release: %+v", n.f.Queue)
	}
}

func TestCheckRule(t *testing.T) {
	cfg := notifyCfg()
	ok := func() *NotifyRule {
		return &NotifyRule{Name: "R", On: true, Events: []string{"agent"}, MinSev: sevWarning, Send: []RuleSend{{"ntfy", 3}}}
	}
	r := ok()
	r.Days, r.Repeat = []int{0, 1, 2, 3, 4, 5, 6}, 30
	if err := checkRule(r, cfg); err != nil || r.Days != nil || r.RepeatMax != defaultRepeatN || !ruleIDRe.MatchString(r.ID) {
		t.Fatalf("%v %+v", err, r)
	}
	for name, f := range map[string]func(*NotifyRule){
		"no events":    func(r *NotifyRule) { r.Events = nil },
		"bad event":    func(r *NotifyRule) { r.Events = []string{"x"} },
		"no endpoint":  func(r *NotifyRule) { r.Send = nil },
		"bad endpoint": func(r *NotifyRule) { r.Send = []RuleSend{{"mail", 3}} },
		"bad prio":     func(r *NotifyRule) { r.Send[0].Prio = 9 },
		"bad wait":     func(r *NotifyRule) { r.Wait = 3 },
		"bad repeat":   func(r *NotifyRule) { r.Repeat = 45 },
		"half window":  func(r *NotifyRule) { r.From = "08:00" },
		"same times":   func(r *NotifyRule) { r.From, r.To = "08:00", "08:00" },
		"bad day":      func(r *NotifyRule) { r.Days = []int{7} },
		"no name":      func(r *NotifyRule) { r.Name = " " },
		"bad sev":      func(r *NotifyRule) { r.MinSev = 5 },
	} {
		r := ok()
		f(r)
		if checkRule(r, cfg) == nil {
			t.Errorf("%s accepted", name)
		}
	}
	r = ok()
	r.From, r.To, r.Days = "22:00", "07:00", []int{5}
	fri := time.Date(2026, 11, 27, 23, 0, 0, 0, time.UTC)
	if m, _ := r.matchWhy(cond("agent", "web", true, sevCritical), fri, time.UTC); !m {
		t.Error("Friday night")
	}
	if m, why := r.matchWhy(cond("agent", "web", true, sevCritical), fri.Add(-2*time.Hour), time.UTC); m || !strings.Contains(why, "outside") {
		t.Errorf("Friday evening: %s", why)
	}
	if m, why := r.matchWhy(cond("agent", "web", true, sevInfo), fri, time.UTC); m || !strings.Contains(why, "below") {
		t.Errorf("Info: %s", why)
	}
	r.Groups = []string{"g2"}
	if m, _ := r.matchWhy(cond("agent", "web", true, sevCritical), fri, time.UTC); m {
		t.Error("other group")
	}
}

func TestNotifyDeliverOutage(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	cfg := notifyCfg()
	cfg.Targets[1].On = false
	now := time.Now()
	fail := true
	var got []notifyMsg
	s.ntf.send = func(_ *NotifyTarget, m notifyMsg) (bool, error) {
		if fail {
			return false, errors.New("could not reach the server: connection refused")
		}
		got = append(got, m)
		return false, nil
	}
	msg := func(title string, at time.Time) notifyMsg {
		return notifyMsg{Target: "ntfy", Event: "agent", Title: title, Prio: 4, At: at.Unix()}
	}
	s.ntf.mu.Lock()
	s.ntf.put(cfg, msg("web is down", now), now)
	s.ntf.put(cfg, msg("db is down", now), now)
	s.ntf.mu.Unlock()
	s.deliver(cfg, now)
	if len(s.ntf.f.Queue) != 2 || s.ntf.f.Outage["ntfy"] == nil {
		t.Fatalf("kept: %+v", s.ntf.f)
	}
	s.deliver(cfg, now.Add(10*time.Second))
	fail = false
	s.deliver(cfg, now.Add(2*time.Minute))
	s.deliver(cfg, now.Add(3*time.Minute))
	if len(got) != 3 || got[0].Title != "web is down" || got[1].Title != "db is down" || got[2].Title != "Notifications were delayed" || !strings.Contains(got[2].Body, "2 messages arrived late") {
		t.Fatalf("delivered: %+v", got)
	}
	if s.ntf.f.Outage["ntfy"] != nil || len(s.ntf.f.Queue) != 0 {
		t.Fatalf("after outage: %+v", s.ntf.f)
	}
	fail = true
	old := now.Add(-25 * time.Hour)
	s.ntf.mu.Lock()
	s.ntf.put(cfg, msg("old", old), old)
	s.ntf.mu.Unlock()
	s.deliver(cfg, now.Add(4*time.Minute))
	if len(s.ntf.f.Queue) != 0 || s.ntf.f.Log[len(s.ntf.f.Log)-1].Status != "dropped" {
		t.Fatalf("expire: %+v", s.ntf.f.Queue)
	}
	s.ntf.mu.Lock()
	s.ntf.put(cfg, msg("x", now), now)
	s.ntf.mu.Unlock()
	cfg.Targets[0].On = false
	s.deliver(cfg, now.Add(5*time.Minute))
	if len(s.ntf.f.Queue) != 0 {
		t.Fatal("kept while off")
	}
	s.ntf.mu.Lock()
	s.ntf.dirty = true
	s.ntf.save()
	s.ntf.mu.Unlock()
	if _, err := os.Stat(filepath.Join(s.cfg.DataDir, notifyFileName)); err != nil {
		t.Fatal(err)
	}
}

func TestNtfySend(t *testing.T) {
	var gotAuth string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		json.NewDecoder(r.Body).Decode(&body)
		if body["topic"] == "denied" {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"code":40301,"http":403,"error":"forbidden"}`))
			return
		}
		if body["topic"] == "busy" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"id":"x"}`))
	}))
	defer srv.Close()
	tg := &NotifyTarget{Server: srv.URL, Topic: "coremon-abc", Auth: authToken, Token: "tk_123"}
	if perm, err := ntfySend(tg, notifyMsg{Title: "t", Body: "b", Prio: 4, Tags: []string{"warning"}, Click: "https://x/#/device/a"}); err != nil || perm {
		t.Fatal(err)
	}
	if gotAuth != "Bearer tk_123" || body["title"] != "t" || body["priority"] != float64(4) || body["click"] != "https://x/#/device/a" {
		t.Errorf("sent %v %v", gotAuth, body)
	}
	tg.Topic = "denied"
	if perm, err := ntfySend(tg, notifyMsg{}); err == nil || !perm || !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("403: %v %v", perm, err)
	}
	tg.Topic = "busy"
	if perm, err := ntfySend(tg, notifyMsg{}); err == nil || perm {
		t.Errorf("429: %v %v", perm, err)
	}
	tg.Server = "http://127.0.0.1:1"
	if perm, err := ntfySend(tg, notifyMsg{}); err == nil || perm {
		t.Errorf("unreachable: %v %v", perm, err)
	}
}

func TestPushover(t *testing.T) {
	var form map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		form = map[string]string{"path": r.URL.Path}
		for k := range r.PostForm {
			form[k] = r.PostForm.Get(k)
		}
		switch {
		case r.PostForm.Get("user") == strings.Repeat("b", 30):
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"user":"invalid","errors":["user identifier is not a valid user, group, or subscribed user key"],"status":0}`))
		case r.PostForm.Get("token") == strings.Repeat("z", 30):
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.Write([]byte(`{"status":1,"request":"x"}`))
		}
	}))
	defer srv.Close()
	old := pushoverURL
	pushoverURL = srv.URL + "/1"
	defer func() { pushoverURL = old }()

	tg := &NotifyTarget{Type: notifyPushover, AppToken: strings.Repeat("a", 30), UserKey: strings.Repeat("u", 30), Devices: "phone,tablet"}
	m := notifyMsg{Title: "web is down", Body: "No contact.", Prio: 5, Click: "https://cm/#/device/a1", At: 1795800000}
	if perm, err := sendTarget(tg, m); err != nil || perm {
		t.Fatal(err)
	}
	if form["path"] != "/1/messages.json" || form["priority"] != "1" || form["device"] != "phone,tablet" || form["url"] != "https://cm/#/device/a1" ||
		form["url_title"] != "Open in Coremon" || form["message"] != "No contact." || form["timestamp"] != "1795800000" {
		t.Errorf("sent: %v", form)
	}
	tg.NoLink = true
	sendTarget(tg, m)
	if _, ok := form["url"]; ok {
		t.Error("link sent while switched off")
	}
	for p, want := range map[int]string{1: "-2", 2: "-1", 3: "0", 4: "1", 5: "1"} {
		if pushoverPrio(p) != want {
			t.Errorf("prio %d", p)
		}
	}
	bad := *tg
	bad.UserKey = strings.Repeat("b", 30)
	if perm, err := sendTarget(&bad, m); !perm || err == nil || !strings.Contains(err.Error(), "not a valid user") {
		t.Errorf("bad key: %v %v", perm, err)
	}
	if reached, err := pushoverValidate(&bad); !reached || err == nil {
		t.Errorf("validate bad key: %v %v", reached, err)
	}
	if reached, err := pushoverValidate(tg); !reached || err != nil || form["path"] != "/1/users/validate.json" {
		t.Errorf("validate: %v %v %v", reached, err, form)
	}
	down := *tg
	down.AppToken = strings.Repeat("z", 30)
	if reached, err := pushoverValidate(&down); reached || err == nil {
		t.Errorf("validate while Pushover fails: %v %v", reached, err)
	}
	if d, err := checkDevices(" phone , my-tablet,"); err != nil || d != "phone,my-tablet" {
		t.Errorf("devices: %q %v", d, err)
	}
	if _, err := checkDevices("bad device"); err == nil {
		t.Error("bad device name accepted")
	}
}

func TestNotifyAPI(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	s.st.mu.Lock()
	s.st.st.Groups = append(s.st.st.Groups, &Group{ID: "g_1", Name: "Servers"})
	if s.st.st.Locals == nil {
		s.st.st.Locals = map[string]*LocalDevice{}
	}
	s.st.st.Locals["l_1"] = &LocalDevice{ID: "l_1", Name: "nas", GroupID: "g_1", Checks: Checks{Address: "192.0.2.10"}}
	s.st.mu.Unlock()
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)

	code, body := c.do("GET", "/api/ui/notify", "")
	if code != 200 || !strings.Contains(body, `"server":"https://ntfy.sh"`) || !strings.Contains(body, `"key":"agent"`) || !strings.Contains(body, `"rules":[]`) || !strings.Contains(body, `"name":"nas"`) {
		t.Fatalf("get: %d %s", code, body)
	}
	save := func(js string) (int, string) { return c.do("POST", "/api/ui/notify", js) }
	base := `"public_url":"https://cm.example.org/","quiet":true,"quiet_sched":[{"days":[1,2,3,4,5],"from":"22:00","to":"07:00"}],"throttle_n":3,"throttle_min":15`
	if code, _ := save(`{"targets":[{"id":"ntfy","on":true,"server":"https://ntfy.sh","topic":"","auth":"none"}],` + base + `}`); code != 400 {
		t.Error("on without a topic was accepted")
	}
	if code, _ := save(`{"targets":[{"id":"ntfy","on":true,"server":"https://ntfy.sh","topic":"bad topic","auth":"none"}],` + base + `}`); code != 400 {
		t.Error("bad topic accepted")
	}
	if code, b := save(`{"targets":[{"id":"ntfy","on":true,"server":"https://ntfy.example.org/","topic":"coremon-x1","auth":"token","token":"tk_secret"}],` + base + `}`); code != 200 {
		t.Fatalf("save: %d %s", code, b)
	}
	_, body = c.do("GET", "/api/ui/notify", "")
	if strings.Contains(body, "tk_secret") || !strings.Contains(body, `"token_set":true`) || !strings.Contains(body, `"public_url":"https://cm.example.org"`) || !strings.Contains(body, `"server":"https://ntfy.example.org"`) {
		t.Fatalf("after save: %s", body)
	}
	s.st.mu.Lock()
	n := s.st.st.Notify
	s.st.mu.Unlock()
	if n.Targets[0].Token != "tk_secret" || !n.Quiet {
		t.Fatalf("stored: %+v %+v", n, n.Targets[0])
	}
	ntfy := `{"id":"ntfy","on":true,"server":"https://ntfy.example.org","topic":"coremon-x1","auth":"token","token":""}`
	save(`{"targets":[` + ntfy + `],` + base + `}`)
	s.st.mu.Lock()
	if s.st.st.Notify.Targets[0].Token != "tk_secret" {
		t.Error("token lost")
	}
	s.st.mu.Unlock()

	rules := `"rules":[{"name":"Servers","on":true,"events":["ping"],"min_sev":3,"groups":["g_1"],"recover":true,"wait":5,"send":[{"target":"ntfy","prio":4}],"stop":true},` +
		`{"name":"All","on":true,"events":["agent","ping"],"min_sev":1,"send":[{"target":"pushover","prio":2}]}]`
	if code, b := save(`{"targets":[` + ntfy + `],"rules":[{"name":"x","on":true,"events":["ping"],"send":[]}],` + base + `}`); code != 400 || !strings.Contains(b, "endpoint") {
		t.Errorf("rule without endpoint: %d %s", code, b)
	}
	if code, b := save(`{"targets":[` + ntfy + `],` + rules + `,` + base + `}`); code != 200 {
		t.Fatalf("rules: %d %s", code, b)
	}
	s.st.mu.Lock()
	rs := s.st.st.Notify.Rules
	s.st.mu.Unlock()
	if len(rs) != 2 || rs[0].Name != "Servers" || !ruleIDRe.MatchString(rs[0].ID) || rs[0].Wait != 5 {
		t.Fatalf("stored rules: %+v", rs)
	}
	code, body = c.do("POST", "/api/ui/notify/try", `{`+rules+`,"dev":"l_1","event":"ping","day":3,"time":"12:00"}`)
	if code != 200 || !strings.Contains(body, `"sev":3`) || !strings.Contains(body, `"not reached: Servers stops here"`) || !strings.Contains(body, `"target":"ntfy","on":true,"prio":4`) {
		t.Fatalf("try: %d %s", code, body)
	}
	if code, b := c.do("POST", "/api/ui/severity", `{"id":"g_1","event":"ping","sev":2}`); code != 200 {
		t.Fatalf("group severity: %d %s", code, b)
	}
	_, body = c.do("POST", "/api/ui/notify/try", `{`+rules+`,"dev":"l_1","event":"ping","day":3,"time":"12:00"}`)
	if !strings.Contains(body, `"sev":2`) || !strings.Contains(body, `"target":"pushover"`) || !strings.Contains(body, "below Critical") {
		t.Fatalf("try with Warning: %s", body)
	}
	// The group goes before the default, also a default that is not saved yet.
	s.st.mu.Lock()
	s.st.st.Locals["l_2"] = &LocalDevice{ID: "l_2", Name: "printer", Checks: Checks{Address: "192.0.2.11"}}
	s.st.mu.Unlock()
	for _, x := range []struct{ dev, event, want string }{{"l_1", "ping", `"sev":2`}, {"l_2", "ping", `"sev":1`}} {
		if code, b := c.do("POST", "/api/ui/notify/try", `{`+rules+`,"sev":{"ping":1},"dev":"`+x.dev+`","event":"`+x.event+`","day":3,"time":"12:00"}`); code != 200 || !strings.Contains(b, x.want) {
			t.Errorf("try %s: %s", x.event, b)
		}
	}
	for _, bad := range []string{`{"nothing":1}`, `{"ping":0}`, `{"ping":5}`} {
		if code, _ := save(`{"targets":[` + ntfy + `],` + rules + `,"sev":` + bad + `,` + base + `}`); code != 400 {
			t.Errorf("severity %s accepted", bad)
		}
	}
	save(`{"targets":[` + ntfy + `],` + rules + `,"sev":{"agent":2,"reboot":2},` + base + `}`)
	if e := s.audit.list("", "", 1); len(e) == 0 || !strings.Contains(e[0].Detail, "severity of Agent disconnected: Critical → Warning") {
		t.Errorf("audit: %+v", e)
	}
	save(`{"targets":[` + ntfy + `],` + rules + `,` + base + `}`) // without severities: kept
	s.st.mu.Lock()
	if m := s.st.st.Notify.Sev; len(m) != 1 || m["agent"] != sevWarning || s.sevOf("agent", nil, "g_1") != sevWarning || s.sevOf("agent", map[string]int{"agent": 4}, "g_1") != sevEmergency {
		t.Errorf("default severities: %v", m)
	}
	s.st.mu.Unlock()
	if _, b := c.do("GET", "/api/ui/notify", ""); !strings.Contains(b, `"sev":2,"std":3`) || !strings.Contains(b, `"sev_own":{"ping":[{"name":`) {
		t.Errorf("list of severities: %s", b)
	}
	save(`{"targets":[` + ntfy + `],` + rules + `,"sev":{"agent":3},` + base + `}`)
	c.do("POST", "/api/ui/severity", `{"id":"l_1","event":"ping","sev":4}`)
	if code, _ := c.do("POST", "/api/ui/severity", `{"id":"l_1","event":"agent","sev":4}`); code != 404 {
		t.Error("agent event on an agentless device")
	}
	_, body = c.do("GET", "/api/ui/severity?id=l_1", "")
	if !strings.Contains(body, `"sev":{"ping":4}`) || !strings.Contains(body, `"sev":{"ping":2}`) {
		t.Fatalf("severity: %s", body)
	}
	c.do("POST", "/api/ui/severity", `{"id":"l_1","event":"ping","sev":0}`)
	s.st.mu.Lock()
	if s.st.st.Locals["l_1"].Sev != nil || s.sevOf("ping", nil, "g_1") != sevWarning || s.sevOf("agent", nil, "g_1") != sevCritical {
		t.Error("inherit")
	}
	s.st.mu.Unlock()

	var sent *NotifyTarget
	s.ntf.send = func(tg *NotifyTarget, m notifyMsg) (bool, error) { sent = tg; return false, nil }
	code, body = c.do("POST", "/api/ui/notify/test", `{"id":"ntfy","on":false,"server":"https://ntfy.sh","topic":"coremon-test2","auth":"token","token":""}`)
	if code != 200 || !strings.Contains(body, `"ok":true`) || sent == nil || sent.Topic != "coremon-test2" || sent.Token != "tk_secret" {
		t.Fatalf("test: %d %s %+v", code, body, sent)
	}
	if e := s.audit.list("", "", 10); len(e) < 2 || e[0].Action != "notify.test" {
		t.Errorf("audit: %+v", e)
	}
	if code, _ := c.do("GET", "/api/ui/notify/log", ""); code != 200 {
		t.Error("log")
	}

	old := pushoverCheck
	defer func() { pushoverCheck = old }()
	tok, key := strings.Repeat("a", 30), strings.Repeat("k", 30)
	ntfyOff := `{"id":"ntfy","on":false,"server":"https://ntfy.sh","topic":"coremon-x1","auth":"none"}`
	po := func(extra string) string {
		return `{"targets":[` + ntfyOff + `,{"id":"pushover","on":true,"app_token":"` + tok + `","user_key":"` + key + `"` + extra + `}],` + base + `}`
	}
	pushoverCheck = func(*NotifyTarget) (bool, error) { return true, errors.New("Pushover answered: user key is invalid") }
	if code, b := save(po("")); code != 400 || !strings.Contains(b, "user key is invalid") {
		t.Errorf("rejected key: %d %s", code, b)
	}
	pushoverCheck = func(*NotifyTarget) (bool, error) { return false, errors.New("could not reach the server: timeout") }
	if code, b := save(po(`,"devices":"phone, tablet","no_link":true`)); code != 200 || !strings.Contains(b, "could not be checked") {
		t.Errorf("unreachable: %d %s", code, b)
	}
	_, body = c.do("GET", "/api/ui/notify", "")
	if strings.Contains(body, tok) || strings.Contains(body, key) || !strings.Contains(body, `"app_token_set":true`) || !strings.Contains(body, `"devices":"phone,tablet"`) {
		t.Errorf("pushover view: %s", body)
	}
	checked := 0
	pushoverCheck = func(*NotifyTarget) (bool, error) { checked++; return true, nil }
	save(`{"targets":[` + ntfyOff + `,{"id":"pushover","on":true,"devices":"phone,tablet","no_link":true}],` + base + `}`)
	if checked != 0 {
		t.Error("unchanged keys checked again")
	}
	if code, _ := save(`{"targets":[` + ntfyOff + `,{"id":"pushover","on":true,"user_key":"short"}],` + base + `}`); code != 400 {
		t.Error("bad user key accepted")
	}
	s.st.mu.Lock()
	p := s.st.st.Notify.target("pushover")
	s.st.mu.Unlock()
	if p.AppToken != tok || p.UserKey != key || !p.NoLink || !p.On {
		t.Errorf("stored: %+v", p)
	}
}

func TestQuietSched(t *testing.T) {
	cfg := notifyCfg()
	cfg.Quiet = true
	cfg.QuietSch = []QuietSched{{Days: []int{1, 2, 3, 4, 5}, From: "22:30", To: "07:00"}, {Days: []int{6, 0}}}
	at := func(day, h, m int) time.Time { return time.Date(2026, 11, 22+day, h, m, 0, 0, time.UTC) } // Nov 22 2026 is a Sunday
	for _, c := range []struct {
		t    time.Time
		want bool
	}{
		{at(1, 22, 29), false}, {at(1, 22, 30), true}, {at(2, 6, 59), true}, {at(2, 7, 0), false},
		{at(5, 23, 0), true}, {at(6, 6, 0), true}, {at(6, 12, 0), true}, {at(7, 23, 59), true},
		{at(8, 3, 0), false}, // Sunday evening starts no window: Monday night is not quiet
		{at(1, 3, 0), false},
	} {
		if got := cfg.inQuiet(c.t); got != c.want {
			t.Errorf("%s: quiet %v, want %v", c.t.Format("Mon 15:04"), got, c.want)
		}
	}
	if q := cfg.quietBy(at(6, 12, 0)); q == nil || q.String() != "Sat, Sun, all day" {
		t.Errorf("by: %v", q)
	}
	if s := (QuietSched{Days: []int{1, 2, 3, 4, 5}, From: "22:30", To: "07:00"}).String(); s != "Mon–Fri, 22:30–07:00" {
		t.Error(s)
	}
	if err := checkQuiet(&QuietSched{}); err == nil {
		t.Error("schedule without days accepted")
	}
	if err := checkQuietList(make([]QuietSched, 8)); err == nil {
		t.Error("8 schedules accepted")
	}
}

func TestNotifyServices(t *testing.T) {
	cfg := notifyCfg()
	cfg.Rules = []*NotifyRule{{Name: "Svc", On: true, Events: []string{"service", "updates"}, MinSev: sevInfo, Recover: true, Wait: 1, Send: []RuleSend{{"ntfy", 3}}}}
	cfg.normalize()
	t0 := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	n := newNotifyState(t0)
	svc := func(items ...string) *ntfCond {
		c := &ntfCond{Event: "service", Dev: "web", Name: "web-01", Known: true, Sev: sevCritical}
		for _, it := range items {
			c.Items = append(c.Items, ntfItem{ID: it, Name: it, Why: "no answer"})
		}
		c.Down = len(c.Items) > 0
		return c
	}
	min := func(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }
	n.route(cfg, conds(svc()), min(0))
	n.route(cfg, conds(svc("nginx")), min(1))
	n.route(cfg, conds(svc("nginx", "php", "redis", "smtp")), min(1).Add(30*time.Second))
	n.route(cfg, conds(svc("nginx", "php", "redis", "smtp")), min(2))
	if len(n.f.Queue) != 1 || n.f.Queue[0].Title != "nginx on web-01 is down, and 3 other services" || !strings.Contains(n.f.Queue[0].Body, "redis (no answer)") {
		t.Fatalf("down: %+v", n.f.Queue)
	}
	n.route(cfg, conds(svc("nginx", "php", "postgres", "redis", "smtp")), min(3))
	if len(n.f.Queue) != 2 || n.f.Queue[1].Title != "web-01: also postgres is down (5 services down)" {
		t.Fatalf("also: %+v", n.f.Queue)
	}
	n.route(cfg, conds(svc("nginx")), min(4))
	if len(n.f.Queue) != 2 {
		t.Fatal("partly recovered sent")
	}
	n.route(cfg, conds(svc()), min(5))
	if len(n.f.Queue) != 3 || n.f.Queue[2].Title != "All services on web-01 work again" {
		t.Fatalf("up: %+v", n.f.Queue)
	}

	n.f.Queue = nil
	upd := func(count int, known bool) *ntfCond {
		return &ntfCond{Event: "updates", Dev: "web", Name: "web-01", Known: known, Count: count, Down: count > 0, Sev: sevInfo}
	}
	n.route(cfg, conds(upd(0, true)), min(10))
	n.route(cfg, conds(upd(3, true)), min(15))
	n.route(cfg, conds(upd(0, false)), min(16))
	n.route(cfg, conds(upd(0, false)), min(17))
	if len(n.f.Queue) != 1 || n.f.Queue[0].Title != "web-01: 3 updates available" {
		t.Fatalf("updates: %+v", n.f.Queue)
	}
	n.route(cfg, conds(upd(5, true)), min(20))
	n.route(cfg, conds(upd(0, true)), min(25))
	if len(n.f.Queue) != 2 || n.f.Queue[1].Title != "web-01: all updates installed" {
		t.Fatalf("updates installed: %+v", n.f.Queue)
	}
}

func TestSystemPage(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	s.loadSysmon()
	s.sysmonTick(time.Now())
	s.sysmonTick(time.Now().Add(sysmonEvery))
	s.bk.noteResult(errors.New("disk full"))
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	code, body := c.do("GET", "/api/ui/system?range=24h", "")
	if code != 200 || strings.Contains(body, `"state":"good"`) || !strings.Contains(body, "The last backup failed") || !strings.Contains(body, `"range":86400`) || !strings.Contains(body, `"registered":`) {
		t.Fatalf("system: %d %s", code, body)
	}
	s.sysm.mu.Lock()
	s.sysm.save()
	s.sysm.mu.Unlock()
	if _, err := os.Stat(filepath.Join(s.cfg.DataDir, sysmonFile)); err != nil && runtime.GOOS == "linux" {
		t.Fatal(err)
	}
	for _, f := range backupFiles {
		if f.name == sysmonFile {
			t.Error("samples are in the backup")
		}
	}
}

// What was down when the master started stays quiet, but not what comes on
// top of it.
func TestNotifyServiceAfterRestart(t *testing.T) {
	cfg := notifyCfg()
	cfg.Rules = []*NotifyRule{{Name: "Svc", On: true, Events: []string{"service", "resource"}, MinSev: sevInfo, Recover: true, Send: []RuleSend{{"ntfy", 3}}}}
	cfg.normalize()
	t0 := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	min := func(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }
	for _, ev := range []string{"service", "resource"} {
		n := newNotifyState(t0)
		step := func(m int, items ...string) {
			c := &ntfCond{Event: ev, Dev: "web", Name: "web-01", Known: true, Sev: sevCritical, Since: t0.Add(-48 * time.Hour).Unix(), Down: len(items) > 0}
			for _, it := range items {
				c.Items = append(c.Items, ntfItem{ID: it, Name: it, Why: "no answer"})
			}
			n.route(cfg, conds(c), min(m))
		}
		step(0, "nginx")
		step(1, "nginx")
		if len(n.f.Queue) != 0 {
			t.Fatalf("%s: old news sent: %+v", ev, n.f.Queue)
		}
		step(2, "nginx", "smtp")
		step(3, "nginx", "smtp")
		if len(n.f.Queue) != 1 || !strings.HasPrefix(n.f.Queue[0].Title, "smtp on web-01 is ") || !strings.Contains(n.f.Queue[0].Body, "nginx (no answer); smtp (no answer)") {
			t.Fatalf("%s: a second one down: %+v", ev, n.f.Queue)
		}
		step(4, "nginx", "php", "smtp")
		if len(n.f.Queue) != 2 || !strings.Contains(n.f.Queue[1].Title, "also php") {
			t.Fatalf("%s: a third one down: %+v", ev, n.f.Queue)
		}
		step(12)
		if len(n.f.Queue) != 3 || !strings.Contains(n.f.Queue[2].Body, "for 10 minutes") {
			t.Fatalf("%s: all up: %+v", ev, n.f.Queue)
		}
	}
}

func TestDailyReport(t *testing.T) {
	cfg := notifyCfg()
	cfg.Report, cfg.ReportAt, cfg.RepDays = true, "08:00", []int{1, 2, 3, 4, 5}
	cfg.Rules = []*NotifyRule{{Name: "Report", On: true, Events: []string{"ping", "updates"}, MinSev: sevInfo, Daily: true, Send: []RuleSend{{"ntfy", 3}}}}
	cfg.normalize()
	day := func(d, h, m int) time.Time { return time.Date(2026, 11, 22+d, h, m, 0, 0, time.UTC) } // Sunday Nov 22
	n := newNotifyState(day(5, 7, 0))
	ping := func(down bool, since time.Time) *ntfCond {
		return &ntfCond{Event: "ping", Dev: "nas", Name: "nas", Known: true, Down: down, Since: since.Unix(), Sev: sevCritical, Why: "no answer"}
	}
	upd := &ntfCond{Event: "updates", Dev: "web", Name: "web-01", Known: true, Count: 3, Down: true, Since: day(6, 9, 0).Unix(), Sev: sevInfo}
	n.route(cfg, conds(ping(false, time.Time{})), day(5, 7, 0)) // baseline
	n.route(cfg, conds(ping(false, time.Time{})), day(5, 8, 1)) // first report slot after a start: only remembered
	n.route(cfg, conds(ping(true, day(6, 10, 0)), upd), day(6, 10, 0))
	n.route(cfg, conds(ping(true, day(6, 10, 0)), upd), day(7, 8, 0)) // Sunday: no report
	if len(n.f.Queue) != 0 {
		t.Fatalf("sent at once or on Sunday: %+v", n.f.Queue)
	}
	n.route(cfg, conds(ping(true, day(6, 10, 0)), upd), day(8, 8, 0))
	if len(n.f.Queue) != 1 || n.f.Queue[0].Title != "Coremon daily report: 2 items" || n.f.Queue[0].Prio != 2 ||
		!strings.Contains(n.f.Queue[0].Body, "nas: ping timeout") || !strings.Contains(n.f.Queue[0].Body, "web-01") {
		t.Fatalf("report: %+v", n.f.Queue)
	}
	n.route(cfg, conds(ping(true, day(6, 10, 0)), upd), day(8, 9, 0))
	if len(n.f.Queue) != 1 {
		t.Fatal("second report the same day")
	}
	n.route(cfg, conds(ping(false, time.Time{})), day(9, 8, 0))
	if len(n.f.Queue) != 2 || n.f.Queue[1].Title != "Coremon daily report: nothing to report" {
		t.Fatalf("empty: %+v", n.f.Queue)
	}
	cfg.RepSilent = true
	n.route(cfg, conds(ping(false, time.Time{})), day(10, 8, 0))
	cfg.Report = false
	n.route(cfg, conds(ping(true, day(10, 9, 0))), day(11, 8, 0))
	if len(n.f.Queue) != 2 {
		t.Fatalf("silent or off still sent: %+v", n.f.Queue)
	}
}

func TestNotifyReboot(t *testing.T) {
	cfg := notifyCfg()
	cfg.Rules = []*NotifyRule{{Name: "Reboot", On: true, Events: []string{"reboot"}, MinSev: sevInfo, Recover: true, Send: []RuleSend{{"ntfy", 3}}}}
	cfg.normalize()
	t0 := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	n := newNotifyState(t0)
	rb := func(down bool, why string) *ntfCond {
		return &ntfCond{Event: "reboot", Dev: "web", Name: "web-01", Known: true, Down: down, Why: why, Sev: sevWarning}
	}
	n.route(cfg, conds(rb(false, "")), t0)
	n.route(cfg, conds(rb(true, "For: linux-image-6.8.0-52.")), t0.Add(5*time.Minute))
	n.route(cfg, conds(rb(true, "For: linux-image-6.8.0-52, libc6.")), t0.Add(10*time.Minute))
	if len(n.f.Queue) != 1 || n.f.Queue[0].Title != "web-01 needs a reboot" || !strings.Contains(n.f.Queue[0].Body, "linux-image-6.8.0-52") {
		t.Fatalf("down: %+v", n.f.Queue)
	}
	n.route(cfg, conds(rb(false, "")), t0.Add(15*time.Minute))
	if len(n.f.Queue) != 2 || n.f.Queue[1].Title != "web-01 has rebooted" {
		t.Fatalf("up: %+v", n.f.Queue)
	}
	if d := notifyEventDefOf("reboot"); d == nil || d.Sev != sevWarning || !d.fits("agent") || d.fits("local") {
		t.Fatalf("def: %+v", d)
	}
}

func TestNotifyLogOnly(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	cfg := notifyCfg()
	cfg.Targets = []*NotifyTarget{{Type: notifyLog, On: true}}
	cfg.Rules = []*NotifyRule{{Name: "Log", On: true, Events: []string{"ping"}, MinSev: sevInfo, Recover: true, Send: []RuleSend{{"log", 3}}}}
	cfg.normalize()
	if lt := cfg.target("log"); lt == nil || !lt.On || len(cfg.Targets) != 4 || cfg.Targets[3] != lt || cfg.Targets[2].Type != notifyReceiver {
		t.Fatalf("targets: %+v", cfg.Targets)
	}
	sent := 0
	s.ntf.send = func(*NotifyTarget, notifyMsg) (bool, error) { sent++; return false, nil }
	now := time.Now()
	n := &s.ntf
	n.mu.Lock()
	n.put(cfg, notifyMsg{Target: "log", Event: "ping", Title: "nas: ping timeout", Body: "No answer.", Prio: 3, At: now.Unix()}, now)
	n.mu.Unlock()
	s.deliver(cfg, now)
	n.mu.Lock()
	defer n.mu.Unlock()
	if sent != 0 || len(n.f.Queue) != 0 || len(n.f.Log) == 0 {
		t.Fatalf("sent %d, queue %+v, log %+v", sent, n.f.Queue, n.f.Log)
	}
	e := n.f.Log[len(n.f.Log)-1]
	if e.Status != "logged" || e.Target != "log" || e.Title != "nas: ping timeout" || e.Body != "No answer." {
		t.Fatalf("entry: %+v", e)
	}
}

func TestWebhookSend(t *testing.T) {
	var got map[string]any
	var hdr http.Header
	var raw []byte
	code := 200
	h := func(w http.ResponseWriter, r *http.Request) {
		raw, _ = io.ReadAll(r.Body)
		hdr = r.Header.Clone()
		json.Unmarshal(raw, &got)
		w.WriteHeader(code)
		w.Write([]byte("nope"))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	tg := &NotifyTarget{ID: "w_00000001", Type: notifyWebhook, Name: "HA", URL: srv.URL + "/api/webhook/x", Secret: "s3cret-key", Headers: []WebHeader{{"Authorization", "Bearer abc"}}}
	m := notifyMsg{Event: "ping", Kind: "down", Sev: sevCritical, Prio: 4, Title: "nas: ping timeout", Body: "No answer.", Dev: "l_1", DevName: "nas", Group: "Storage", Since: 100, At: 160, Rule: "R"}
	if perm, err := webhookSend(tg, m); err != nil || perm {
		t.Fatal(perm, err)
	}
	dev, _ := got["device"].(map[string]any)
	if got["kind"] != "down" || got["event_name"] != "Ping timeout" || got["severity"] != "critical" || got["priority_name"] != "high" || dev["name"] != "nas" || dev["group"] != "Storage" || got["since"] != float64(100) {
		t.Fatalf("body: %v", got)
	}
	if hdr.Get("Authorization") != "Bearer abc" || hdr.Get("Content-Type") != "application/json" || hdr.Get("X-Coremon-Signature") != webhookSign("s3cret-key", raw) {
		t.Fatalf("headers: %v", hdr)
	}
	code = 404
	if perm, err := webhookSend(tg, m); err == nil || !perm || !strings.Contains(err.Error(), "404") {
		t.Fatal("404:", perm, err)
	}
	code = 503
	if perm, err := webhookSend(tg, m); err == nil || perm {
		t.Fatal("503:", perm, err)
	}

	ts := httptest.NewTLSServer(http.HandlerFunc(h))
	defer ts.Close()
	code = 200
	tg.URL = ts.URL
	if _, err := webhookSend(tg, m); err == nil {
		t.Fatal("self-signed accepted while off")
	}
	tg.Insecure = true
	if _, err := webhookSend(tg, m); err != nil {
		t.Fatal(err)
	}

	old := &NotifyTarget{ID: "w_00000001", Type: notifyWebhook, Name: "HA", Headers: []WebHeader{{"Authorization", "Bearer abc"}}}
	nt, err := webhookFrom(old, notifyTargetReq{Name: " HA2 ", URL: "https://x/y", Headers: []WebHeader{{"Authorization", ""}}}, true)
	if err != nil || nt.Name != "HA2" || nt.Headers[0].Value != "Bearer abc" {
		t.Fatal(nt, err)
	}
	for _, bad := range []notifyTargetReq{{Name: "", URL: "https://x"}, {Name: "a", URL: "ftp://x"}, {Name: "a", URL: "https://x", Headers: []WebHeader{{"Host", "x"}}},
		{Name: "a", URL: "https://x", Headers: []WebHeader{{"X-A", "a\nb"}}}, {Name: "a", URL: "https://x", Secret: "short"}, {Name: "a"}} {
		if _, err := webhookFrom(old, bad, true); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestWebhookAddDelete(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	var ids []string
	for i := 0; i < 6; i++ {
		code, body := c.do("POST", "/api/ui/notify/webhook", "{}")
		if i == 5 {
			if code != 400 {
				t.Fatalf("sixth webhook: %d %s", code, body)
			}
			break
		}
		var res struct{ ID string }
		json.Unmarshal([]byte(body), &res)
		ids = append(ids, res.ID)
	}
	s.st.mu.Lock()
	n := &s.st.st.Notify
	last := n.Targets[len(n.Targets)-1]
	n.Rules = []*NotifyRule{{ID: "r_00000001", Name: "Only", On: true, Events: []string{"ping"}, Send: []RuleSend{{ids[0], 3}}},
		{ID: "r_00000002", Name: "Both", On: true, Events: []string{"ping"}, Send: []RuleSend{{ids[1], 3}, {"ntfy", 3}}}}
	s.st.mu.Unlock()
	if last.Type != notifyLog || len(n.Targets) != 9 || n.Targets[7].Type != notifyReceiver {
		t.Fatalf("order: last %s, %d targets", last.Type, len(n.Targets))
	}
	if code, body := c.do("POST", "/api/ui/notify/webhook/delete", `{"id":"`+ids[0]+`"}`); code != 409 || !strings.Contains(body, "Only") {
		t.Fatalf("delete last endpoint of a rule: %d %s", code, body)
	}
	if code, body := c.do("POST", "/api/ui/notify/webhook/delete", `{"id":"`+ids[1]+`"}`); code != 200 {
		t.Fatalf("delete: %d %s", code, body)
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	if s.st.st.Notify.target(ids[1]) != nil || len(s.st.st.Notify.rule("r_00000002").Send) != 1 {
		t.Fatal("not removed")
	}
}
