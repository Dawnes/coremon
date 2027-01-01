package master

// Settings → Notifications (admins) and Activity → Notifications, and the
// ntfy client.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
)

var ntfyClient = &http.Client{Timeout: 20 * time.Second}

func ntfySend(t *NotifyTarget, m notifyMsg) (bool, error) {
	body := map[string]any{"topic": t.Topic, "title": m.Title, "message": m.Body, "priority": m.Prio}
	if len(m.Tags) > 0 {
		body["tags"] = m.Tags
	}
	if m.Click != "" {
		body["click"] = m.Click
	}
	b, _ := json.Marshal(body)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.Server, bytes.NewReader(b))
	if err != nil {
		return true, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "coremon")
	switch t.Auth {
	case authToken:
		req.Header.Set("Authorization", "Bearer "+t.Token)
	case authBasic:
		req.SetBasicAuth(t.User, t.Password)
	}
	resp, err := ntfyClient.Do(req)
	if err != nil {
		return false, cleanNetErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 == 2 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return false, nil
	}
	msg := resp.Status
	var e struct {
		Error string `json:"error"`
	}
	if raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10)); json.Unmarshal(raw, &e) == nil && e.Error != "" {
		msg = fmt.Sprintf("%d %s", resp.StatusCode, e.Error)
	}
	perm := resp.StatusCode/100 == 4 && resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusRequestTimeout
	return perm, errors.New("the ntfy server answered " + msg)
}

func cleanNetErr(err error) error {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i >= 0 && strings.Contains(s, "Post ") {
		s = s[i+2:]
	}
	return errors.New("could not reach the server: " + s)
}

type notifyTargetView struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"`
	On          bool            `json:"on"`
	Server      string          `json:"server"`
	Topic       string          `json:"topic"`
	Auth        string          `json:"auth"`
	User        string          `json:"user,omitempty"`
	TokenSet    bool            `json:"token_set"`
	PasswordSet bool            `json:"password_set"`
	AppTokenSet bool            `json:"app_token_set"`
	UserKeySet  bool            `json:"user_key_set"`
	Devices     string          `json:"devices,omitempty"`
	NoLink      bool            `json:"no_link"`
	Name        string          `json:"name,omitempty"`
	URL         string          `json:"url,omitempty"`
	Insecure    bool            `json:"insecure,omitempty"`
	Headers     []webHeaderView `json:"headers,omitempty"`
	SecretSet   bool            `json:"secret_set,omitempty"`
	Waiting     int             `json:"waiting"`
	Outage      *ntfOutage      `json:"outage,omitempty"`
}

func (s *Server) handleNotifyGet(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	n := s.st.st.Notify
	tz := s.st.st.Settings.TimeZone
	var ts []notifyTargetView
	for _, t := range n.Targets {
		ts = append(ts, notifyTargetView{ID: t.ID, Type: t.Type, On: t.On, Server: t.Server, Topic: t.Topic, Auth: t.Auth, User: t.User,
			TokenSet: t.Token != "", PasswordSet: t.Password != "", AppTokenSet: t.AppToken != "", UserKeySet: t.UserKey != "",
			Devices: t.Devices, NoLink: t.NoLink, Name: t.Name, URL: t.URL, Insecure: t.Insecure, SecretSet: t.Secret != ""})
		for _, h := range t.Headers {
			ts[len(ts)-1].Headers = append(ts[len(ts)-1].Headers, webHeaderView{h.Name, h.Value != ""})
		}
	}
	rules := n.Rules
	if rules == nil {
		rules = []*NotifyRule{}
	}
	groups, devs := s.notifyPickers()
	own := s.ownSevs()
	s.st.mu.Unlock()
	s.ntf.mu.Lock()
	for i := range ts {
		for _, m := range s.ntf.f.Queue {
			if m.Target == ts[i].ID {
				ts[i].Waiting++
			}
		}
		if o := s.ntf.f.Outage[ts[i].ID]; o != nil {
			c := *o
			ts[i].Outage = &c
		}
	}
	s.ntf.mu.Unlock()
	writeJSON(w, map[string]any{"targets": ts, "rules": rules, "events": n.eventDefs(), "sev_own": own, "sevs": sevNames[1:], "groups": groups, "devices": devs,
		"waits": ruleWaits, "repeats": ruleRepeats, "no_link": n.NoLink, "public_url": n.PublicURL, "receivers": s.rcv.count(),
		"quiet": n.Quiet, "quiet_sched": quietList(n.QuietSch), "quiet_all": n.QuietAll, "report": n.Report, "report_at": n.ReportAt, "report_days": cleanDays(n.RepDays), "report_silent": n.RepSilent, "tz": tz,
		"throttle_n": n.ThrottleN, "throttle_min": n.ThrottleM,
		"limits": map[string]int{"throttle_n": maxThrottleN, "throttle_min": maxThrottleM, "rules": maxRules, "repeat_max": maxRepeatN}})
}

type notifyPick struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind,omitempty"`
	Group string `json:"group,omitempty"`
}

func (s *Server) notifyPickers() ([]notifyPick, []notifyPick) {
	groups := []notifyPick{}
	for _, g := range s.st.st.Groups {
		groups = append(groups, notifyPick{ID: g.ID, Name: g.Name})
	}
	devs := []notifyPick{}
	for _, a := range s.st.st.Agents {
		if a.Status != StatusPending && !a.Removing {
			devs = append(devs, notifyPick{ID: a.ID, Name: a.Name, Kind: "agent", Group: a.GroupID})
		}
	}
	for _, l := range s.st.st.Locals {
		devs = append(devs, notifyPick{ID: l.ID, Name: l.Name, Kind: "local", Group: l.GroupID})
	}
	for _, v := range s.st.st.Virtuals {
		if v.Special == "" {
			devs = append(devs, notifyPick{ID: v.ID, Name: v.Name, Kind: "virtual", Group: v.GroupID})
		}
	}
	sort.Slice(devs, func(i, j int) bool { return strings.ToLower(devs[i].Name) < strings.ToLower(devs[j].Name) })
	return groups, devs
}

type sevOwner struct {
	Name  string `json:"name"`
	Group bool   `json:"group"`
	Sev   int    `json:"sev"`
}

// ownSevs lists per event the groups and devices with a severity of their own.
func (s *Server) ownSevs() map[string][]sevOwner {
	out := map[string][]sevOwner{}
	add := func(name string, group bool, sev map[string]int) {
		for k, v := range sev {
			out[k] = append(out[k], sevOwner{name, group, v})
		}
	}
	for _, g := range s.st.st.Groups {
		add(g.Name, true, g.Sev)
	}
	for _, a := range s.st.st.Agents {
		if a.Status != StatusPending && !a.Removing {
			add(a.Name, false, a.Sev)
		}
	}
	for _, l := range s.st.st.Locals {
		add(l.Name, false, l.Sev)
	}
	for _, v := range s.st.st.Virtuals {
		add(v.Name, false, v.Sev)
	}
	for _, l := range out {
		sort.Slice(l, func(i, j int) bool {
			if l[i].Group != l[j].Group {
				return l[i].Group
			}
			return strings.ToLower(l[i].Name) < strings.ToLower(l[j].Name)
		})
	}
	return out
}

type notifyTargetReq struct {
	ID       string `json:"id"`
	On       bool   `json:"on"`
	Server   string `json:"server"`
	Topic    string `json:"topic"`
	Auth     string `json:"auth"`
	User     string `json:"user"`
	Token    string `json:"token"`     // "" keeps the stored one
	Password string `json:"password"`  // "" keeps the stored one
	AppToken string `json:"app_token"` // "" keeps the stored one
	UserKey  string `json:"user_key"`  // "" keeps the stored one
	Devices  string `json:"devices"`
	NoLink   bool   `json:"no_link"`

	Name        string      `json:"name"`
	URL         string      `json:"url"`
	Insecure    bool        `json:"insecure"`
	Headers     []WebHeader `json:"headers"`      // value "" keeps the stored one
	Secret      string      `json:"secret"`       // "" keeps the stored one
	SecretClear bool        `json:"secret_clear"` // remove the signing secret
}

func targetFrom(old *NotifyTarget, req notifyTargetReq, checkTopic bool) (*NotifyTarget, error) {
	if old.Type == notifyPushover {
		return pushoverFrom(old, req, checkTopic)
	}
	if old.Type == notifyWebhook {
		return webhookFrom(old, req, checkTopic)
	}
	if old.Type == notifyLog || old.Type == notifyReceiver {
		t := *old
		t.On, t.NoLink = req.On, false
		return &t, nil
	}
	t := *old
	t.On = req.On
	t.NoLink = req.NoLink
	srv, err := checkNtfyServer(req.Server)
	if err != nil {
		return nil, err
	}
	t.Server = srv
	t.Topic = strings.TrimSpace(req.Topic)
	if t.Topic != "" && !ntfyTopicRe.MatchString(t.Topic) {
		return nil, errors.New("the topic may only have letters, digits, - and _ (at most 64)")
	}
	if checkTopic && t.Topic == "" {
		return nil, errors.New("enter a topic")
	}
	switch req.Auth {
	case authNone:
		t.Token, t.User, t.Password = "", "", ""
	case authToken:
		if req.Token != "" {
			t.Token = strings.TrimSpace(req.Token)
		}
		t.User, t.Password = "", ""
		if checkTopic && t.Token == "" {
			return nil, errors.New("enter the access token")
		}
		if len(t.Token) > 256 || strings.ContainsAny(t.Token, " \r\n\t") {
			return nil, errors.New("the access token is not valid")
		}
	case authBasic:
		t.User = strings.TrimSpace(req.User)
		if req.Password != "" {
			t.Password = req.Password
		}
		t.Token = ""
		if checkTopic && (t.User == "" || t.Password == "") {
			return nil, errors.New("enter the username and password")
		}
		if len(t.User) > 128 || len(t.Password) > 256 || strings.ContainsAny(t.User, ":\r\n") {
			return nil, errors.New("the username or password is not valid")
		}
	default:
		return nil, errors.New("choose how to sign in to the server")
	}
	t.Auth = req.Auth
	return &t, nil
}

func (s *Server) handleNotifySave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Targets   []notifyTargetReq `json:"targets"`
		Rules     []*NotifyRule     `json:"rules"`
		NoLink    bool              `json:"no_link"`
		PublicURL string            `json:"public_url"`
		Quiet     bool              `json:"quiet"`
		QuietSch  []QuietSched      `json:"quiet_sched"`
		QuietAll  bool              `json:"quiet_all"`
		Report    bool              `json:"report"`
		ReportAt  string            `json:"report_at"`
		RepDays   []int             `json:"report_days"`
		RepSilent bool              `json:"report_silent"`

		ThrottleN int            `json:"throttle_n"`
		ThrottleM int            `json:"throttle_min"`
		Sev       map[string]int `json:"sev"`
	}
	if !readJSON(w, r, &req, 256<<10) {
		return
	}
	bad := func(msg string) { http.Error(w, msg, http.StatusBadRequest) }
	pub, err := checkPublicURL(req.PublicURL)
	if err != nil {
		bad(err.Error())
		return
	}
	if err := checkQuietList(req.QuietSch); err != nil {
		bad(err.Error())
		return
	}
	if req.ReportAt == "" {
		req.ReportAt = "08:00"
	}
	if !hhmmRe.MatchString(req.ReportAt) {
		bad("the report time is written like 08:00")
		return
	}

	if req.ThrottleN < 1 || req.ThrottleN > maxThrottleN || req.ThrottleM < 1 || req.ThrottleM > maxThrottleM {
		bad(fmt.Sprintf("at most 1 to %d messages in 1 to %d minutes", maxThrottleN, maxThrottleM))
		return
	}
	if len(req.Rules) > maxRules {
		bad(fmt.Sprintf("at most %d rules", maxRules))
		return
	}

	sevs, err := checkSevs(req.Sev)
	if err != nil {
		bad(err.Error())
		return
	}

	s.st.mu.Lock()
	old := s.st.st.Notify
	s.st.mu.Unlock()
	if req.Sev == nil {
		sevs = old.Sev
	}
	nu := NotifySettings{NoLink: req.NoLink, PublicURL: pub,
		Quiet: req.Quiet, QuietSch: req.QuietSch, QuietAll: req.QuietAll, Report: req.Report, ReportAt: req.ReportAt, RepDays: req.RepDays, RepSilent: req.RepSilent,
		ThrottleN: req.ThrottleN, ThrottleM: req.ThrottleM, Sev: sevs}
	seen := map[string]bool{}
	for _, rl := range req.Rules {
		if rl == nil {
			bad("empty rule")
			return
		}
		if err := checkRule(rl, &old); err != nil {
			bad(err.Error())
			return
		}
		if seen[rl.ID] {
			rl.ID = "r_" + randHex(4)
		}
		seen[rl.ID] = true
		nu.Rules = append(nu.Rules, rl)
	}
	var changes []string
	for _, ot := range old.Targets {
		nt := ot
		for _, tr := range req.Targets {
			if tr.ID != ot.ID {
				continue
			}
			t, err := targetFrom(ot, tr, tr.On)
			if err != nil {
				bad(err.Error())
				return
			}
			nt = t
		}
		name := targetName(ot)
		switch {
		case nt.On != ot.On:
			changes = append(changes, name+" switched "+map[bool]string{true: "on", false: "off"}[nt.On])
		case nt.Server != ot.Server || nt.Topic != ot.Topic || nt.Auth != ot.Auth || nt.User != ot.User || nt.Token != ot.Token || nt.Password != ot.Password ||
			nt.AppToken != ot.AppToken || nt.UserKey != ot.UserKey || nt.Devices != ot.Devices ||
			nt.Name != ot.Name || nt.URL != ot.URL || nt.Insecure != ot.Insecure || nt.Secret != ot.Secret || !slices.Equal(nt.Headers, ot.Headers):
			changes = append(changes, name+" connection changed")
		}
		if nt.NoLink != ot.NoLink {
			changes = append(changes, name+map[bool]string{true: " without links", false: " with links"}[nt.NoLink])
		}
		nu.Targets = append(nu.Targets, nt)
	}
	nu.normalize()
	ob, _ := json.Marshal(old.Rules)
	nb, _ := json.Marshal(nu.Rules)
	if !bytes.Equal(ob, nb) {
		var names []string
		for _, rl := range nu.Rules {
			names = append(names, rl.Name)
		}
		if len(names) == 0 {
			changes = append(changes, "router: no rules")
		} else {
			changes = append(changes, "router: "+strings.Join(names, ", "))
		}
	}
	if oq, nq := quietText(old), quietText(nu); oq != nq {
		changes = append(changes, "quiet hours "+nq)
	}
	if or, nr := reportText(old), reportText(nu); or != nr {
		changes = append(changes, "daily report "+nr)
	}
	if nu.QuietAll != old.QuietAll {
		changes = append(changes, map[bool]string{true: "Emergency waits for the quiet hours", false: "Emergency ignores the quiet hours"}[nu.QuietAll])
	}
	if nu.ThrottleN != old.ThrottleN || nu.ThrottleM != old.ThrottleM {
		changes = append(changes, fmt.Sprintf("at most %d messages in %d minutes per device", nu.ThrottleN, nu.ThrottleM))
	}
	od := old.eventDefs()
	for i, d := range nu.eventDefs() {
		if d.Sev != od[i].Sev {
			changes = append(changes, "severity of "+d.Title+": "+sevName(od[i].Sev)+" → "+sevName(d.Sev))
		}
	}
	if nu.PublicURL != old.PublicURL || nu.NoLink != old.NoLink {
		changes = append(changes, "options changed")
	}
	// Pushover: check the token and key with Pushover itself when they are
	// new or it is switched on (outside the lock: it goes over the network).
	warning := ""
	for _, nt := range nu.Targets {
		ot := old.target(nt.ID)
		if nt.Type != notifyPushover || !nt.On || (ot != nil && ot.On && ot.AppToken == nt.AppToken && ot.UserKey == nt.UserKey && ot.Devices == nt.Devices) {
			continue
		}
		reached, err := pushoverCheck(nt)
		switch {
		case reached && err != nil:
			bad(err.Error())
			return
		case !reached:
			warning = "Saved, but the keys could not be checked: " + err.Error()
		}
	}
	s.st.mu.Lock()
	s.st.st.Notify = nu
	s.st.markDirty()
	s.st.mu.Unlock()
	if len(changes) > 0 {
		s.audit.write(actor(r), clientIP(r), "notify.changed", "notifications", strings.Join(changes, "; "))
	}
	res := map[string]any{"ok": true}
	if warning != "" {
		res["warning"] = warning
	}
	writeJSON(w, res)
}

var pushoverCheck = pushoverValidate

func pushoverFrom(old *NotifyTarget, req notifyTargetReq, need bool) (*NotifyTarget, error) {
	t := *old
	t.On, t.NoLink = req.On, req.NoLink
	if v := strings.TrimSpace(req.AppToken); v != "" {
		if !pushKeyRe.MatchString(v) {
			return nil, errors.New("the application token has 30 letters and digits")
		}
		t.AppToken = v
	}
	if v := strings.TrimSpace(req.UserKey); v != "" {
		if !pushKeyRe.MatchString(v) {
			return nil, errors.New("the user key has 30 letters and digits")
		}
		t.UserKey = v
	}
	devs, err := checkDevices(req.Devices)
	if err != nil {
		return nil, err
	}
	t.Devices = devs
	if need && (t.AppToken == "" || t.UserKey == "") {
		return nil, errors.New("enter the application token and the user key")
	}
	return &t, nil
}

func (s *Server) handleNotifyTest(w http.ResponseWriter, r *http.Request) {
	var req notifyTargetReq
	if !readJSON(w, r, &req, 8<<10) {
		return
	}
	s.st.mu.Lock()
	old := s.st.st.Notify.target(req.ID)
	var t *NotifyTarget
	var err error
	if old == nil {
		err = errors.New("unknown notifier")
	} else {
		t, err = targetFrom(old, req, true)
	}
	name := s.st.st.Settings.MasterURL
	s.st.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if name == "" {
		name = r.Host
	}
	m := notifyMsg{Title: "Coremon test message", Body: "Notifications from the Coremon master at " + name + " work.", Prio: 3, Tags: []string{"white_check_mark"}}
	s.ntf.mu.Lock()
	send := s.ntf.send
	if t.Type == notifyLog {
		s.ntf.logEntry(notifyLogEntry{At: time.Now().Unix(), Target: t.ID, Event: "test", Title: m.Title, Body: m.Body, Status: "logged"})
		s.ntf.dirty = true
		send = func(*NotifyTarget, notifyMsg) (bool, error) { return false, nil }
	}
	if t.Type == notifyReceiver {
		send = func(t *NotifyTarget, m notifyMsg) (bool, error) {
			m.Event = "test"
			if s.rcv.push(m) == 0 {
				return true, errors.New("no Coremon Receiver is paired")
			}
			return false, nil
		}
	}
	s.ntf.mu.Unlock()
	_, err = send(t, m)
	res := map[string]any{"ok": err == nil, "at": time.Now().Unix()}
	detail := targetName(t) + " test message delivered"
	if err != nil {
		res["error"] = err.Error()
		detail = targetName(t) + " test message failed: " + err.Error()
	}
	s.audit.write(actor(r), clientIP(r), "notify.test", "notifications", detail)
	writeJSON(w, res)
}

func (s *Server) handleNotifyTry(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Rules    []*NotifyRule `json:"rules"`
		Dev      string        `json:"dev"`
		Event    string        `json:"event"`
		Day      int           `json:"day"`
		Time     string        `json:"time"`
		Quiet    bool          `json:"quiet"`
		QuietSch []QuietSched  `json:"quiet_sched"`
		QuietAll bool          `json:"quiet_all"`

		Sev map[string]int `json:"sev"`
	}
	if !readJSON(w, r, &req, 256<<10) {
		return
	}
	bad := func(msg string) { http.Error(w, msg, http.StatusBadRequest) }
	if !hhmmRe.MatchString(req.Time) || req.Day < 0 || req.Day > 6 {
		bad("choose a day and a time")
		return
	}
	s.st.mu.Lock()
	cfg := s.notifyCfg()
	var c *ntfCond
	if nd, ok := s.notifyDev(req.Dev); ok {
		d := notifyEventDefOf(req.Event)
		if d == nil || !d.fits(nd.kind) {
			s.st.mu.Unlock()
			bad("this event does not happen on this device")
			return
		}
		c = &ntfCond{Event: req.Event, Dev: req.Dev, Name: nd.name, GroupID: nd.group, Sev: s.sevOf(req.Event, nd.sev, nd.group)}
		g := s.st.group(nd.group)
		if v := req.Sev[req.Event]; v >= sevInfo && v <= sevEmergency && nd.sev[req.Event] == 0 && (g == nil || g.Sev[req.Event] == 0) {
			c.Sev = v // the default on the page, maybe not saved yet
		}
	}
	s.st.mu.Unlock()
	if c == nil {
		bad("choose a device")
		return
	}
	if err := checkQuietList(req.QuietSch); err != nil {
		bad(err.Error())
		return
	}
	for _, rl := range req.Rules {
		if rl == nil {
			bad("empty rule")
			return
		}
		if err := checkRule(rl, &cfg); err != nil {
			bad(err.Error())
			return
		}
	}
	cfg.Quiet, cfg.QuietSch, cfg.QuietAll = req.Quiet, req.QuietSch, req.QuietAll
	loc := cfg.loc()
	now := time.Now().In(loc)
	m := minuteOf(req.Time)
	at := time.Date(now.Year(), now.Month(), now.Day(), m/60, m%60, 0, 0, loc)
	for int(at.Weekday()) != req.Day {
		at = at.AddDate(0, 0, 1)
	}
	type step struct {
		Name  string `json:"name"`
		Match bool   `json:"match"`
		Why   string `json:"why,omitempty"`
	}
	type send struct {
		Target string `json:"target"`
		On     bool   `json:"on"`
		Prio   int    `json:"prio"`
		Rule   string `json:"rule"`
		Wait   int    `json:"wait"`
		Daily  bool   `json:"daily,omitempty"`
	}
	steps, sends := []step{}, []send{}
	stopped := ""
	for _, rl := range req.Rules {
		if stopped != "" {
			steps = append(steps, step{Name: rl.Name, Why: "not reached: " + stopped + " stops here"})
			continue
		}
		ok, why := rl.matchWhy(c, at, loc)
		steps = append(steps, step{Name: rl.Name, Match: ok, Why: why})
		if !ok {
			continue
		}
		for _, sd := range rl.Send {
			if slices.ContainsFunc(sends, func(x send) bool { return x.Target == sd.Target }) {
				continue
			}
			t := cfg.target(sd.Target)
			sends = append(sends, send{Target: sd.Target, On: t != nil && t.On, Prio: sd.Prio, Rule: rl.Name, Wait: rl.Wait, Daily: rl.Daily})
		}
		if rl.Stop {
			stopped = rl.Name
		}
	}
	res := map[string]any{"event": c.Event, "sev": c.Sev, "steps": steps, "sends": sends, "held": len(sends) > 0 && cfg.holds(c.Sev, at)}
	if q := cfg.quietBy(at); q != nil {
		res["quiet"] = q.String()
	}
	writeJSON(w, res)
}

func (s *Server) handleSeverityGet(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	type grp struct {
		ID   string         `json:"id"`
		Name string         `json:"name"`
		Sev  map[string]int `json:"sev"`
	}
	groups := []grp{}
	for _, g := range s.st.st.Groups {
		sv := g.Sev
		if sv == nil {
			sv = map[string]int{}
		}
		groups = append(groups, grp{g.ID, g.Name, sv})
	}
	out := map[string]any{"events": s.st.st.Notify.eventDefs(), "sevs": sevNames[1:], "groups": groups}
	if id := r.URL.Query().Get("id"); id != "" {
		nd, ok := s.notifyDev(id)
		if !ok {
			http.Error(w, "device not found", http.StatusNotFound)
			return
		}
		own := nd.sev
		if own == nil {
			own = map[string]int{}
		}
		out["sev"], out["kind"] = own, nd.kind
	}
	writeJSON(w, out)
}

func (s *Server) handleSeveritySave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID    string `json:"id"`
		Event string `json:"event"`
		Sev   int    `json:"sev"` // 0: inherit
	}
	if !readJSON(w, r, &req, 4096) {
		return
	}
	d := notifyEventDefOf(req.Event)
	if d == nil || req.Sev < 0 || req.Sev > sevEmergency {
		http.Error(w, "unknown event or severity", http.StatusBadRequest)
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	var m *map[string]int
	var name string
	if g := s.st.group(req.ID); g != nil {
		m, name = &g.Sev, "group "+g.Name
	} else if a := s.st.st.Agents[req.ID]; a != nil && d.fits("agent") {
		m, name = &a.Sev, a.Name
	} else if l := s.st.st.Locals[req.ID]; l != nil && d.fits("local") {
		m, name = &l.Sev, l.Name
	} else if v := s.st.st.Virtuals[req.ID]; v != nil && v.Special == "" && d.fits("virtual") {
		m, name = &v.Sev, v.Name
	} else {
		http.Error(w, "device or group not found", http.StatusNotFound)
		return
	}
	old := (*m)[req.Event]
	if old == req.Sev {
		writeJSON(w, map[string]any{"ok": true})
		return
	}
	if req.Sev == 0 {
		delete(*m, req.Event)
		if len(*m) == 0 {
			*m = nil
		}
	} else {
		if *m == nil {
			*m = map[string]int{}
		}
		(*m)[req.Event] = req.Sev
	}
	s.st.markDirty()
	word := func(v int) string {
		if v == 0 {
			return "inherited"
		}
		return sevName(v)
	}
	s.audit.write(actor(r), clientIP(r), "notify.severity", name, d.Title+": "+word(old)+" → "+word(req.Sev))
	writeJSON(w, map[string]any{"ok": true})
}

func checkQuietList(list []QuietSched) error {
	if len(list) > maxQuietSched {
		return fmt.Errorf("at most %d quiet-hours schedules", maxQuietSched)
	}
	for i := range list {
		if err := checkQuiet(&list[i]); err != nil {
			return err
		}
	}
	return nil
}

func quietList(l []QuietSched) []QuietSched {
	if l == nil {
		return []QuietSched{}
	}
	return l
}

func quietText(n NotifySettings) string {
	if !n.Quiet || len(n.QuietSch) == 0 {
		return "off"
	}
	var parts []string
	for _, q := range n.QuietSch {
		parts = append(parts, q.String())
	}
	return strings.Join(parts, "; ")
}

type notifyDevInfo struct {
	kind, name, group string
	sev               map[string]int
}

func (s *Server) notifyDev(id string) (notifyDevInfo, bool) {
	if a := s.st.st.Agents[id]; a != nil && a.Status != StatusPending {
		return notifyDevInfo{"agent", a.Name, a.GroupID, a.Sev}, true
	}
	if l := s.st.st.Locals[id]; l != nil {
		return notifyDevInfo{"local", l.Name, l.GroupID, l.Sev}, true
	}
	if v := s.st.st.Virtuals[id]; v != nil && v.Special == "" {
		return notifyDevInfo{"virtual", v.Name, v.GroupID, v.Sev}, true
	}
	return notifyDevInfo{}, false
}

func reportText(n NotifySettings) string {
	if !n.Report {
		return "off"
	}
	days := "every day"
	if len(n.RepDays) > 0 {
		days = daysText(n.RepDays)
	}
	s := "at " + n.ReportAt + ", " + days
	if n.RepSilent {
		s += ", silent when empty"
	}
	return s
}
