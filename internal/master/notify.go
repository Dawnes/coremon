package master

// Notifications: every 10 seconds the state of what can send a message (an
// agent's contact, an agentless device's ping) is compared with the previous
// one. A change to down opens an incident that goes down the router rules;
// each matching rule sends after its wait time, reminds while it stays down
// and sends the recovery. Only changes count: what is already down at start
// or after maintenance sends nothing, and a device in maintenance is never
// part of it. Quiet hours hold messages until they end, and drop what has
// recovered by then.

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	notifyFileName = "notify.json"
	notifyTick     = 10 * time.Second
	notifyFullTick = 5 * time.Minute // updates are counted this often
	notifyGrace    = 2 * time.Minute // after start: agents first report again
	notifyKeep     = 24 * time.Hour
	notifyRetry    = time.Minute
	notifyLogMax   = 1000
	notifyHeldMax  = 500
)

type notifyMsg struct {
	Seq    int64    `json:"seq"`
	Target string   `json:"target"`
	Event  string   `json:"event"`
	Rule   string   `json:"rule,omitempty"`
	Key    string   `json:"key,omitempty"`  // the incident: event:device
	Kind   string   `json:"kind,omitempty"` // down, remind or up
	Sev    int      `json:"sev,omitempty"`
	At     int64    `json:"at"`
	Title  string   `json:"title"`
	Body   string   `json:"body"`
	Prio   int      `json:"prio"`
	Tags   []string `json:"tags,omitempty"`
	Click  string   `json:"click,omitempty"`

	Dev     string `json:"dev,omitempty"` // for webhooks
	DevName string `json:"dev_name,omitempty"`
	Group   string `json:"group,omitempty"`
	Since   int64  `json:"since,omitempty"`
}

type notifyLogEntry struct {
	At     int64  `json:"at"`
	Target string `json:"target"`
	Event  string `json:"event"`
	Dev    string `json:"dev,omitempty"`
	Rule   string `json:"rule,omitempty"`
	Title  string `json:"title"`
	Body   string `json:"body,omitempty"`
	Status string `json:"status"` // sent, delayed, failed, quiet, dropped, held, logged
	Error  string `json:"error,omitempty"`
}

type ntfOutage struct {
	From    int64 `json:"from"`
	Late    int   `json:"late"`
	Dropped int   `json:"dropped"`
	OK      bool  `json:"ok"` // a message went through again
}

type notifyFile struct {
	Seq    int64                 `json:"seq"`
	Queue  []notifyMsg           `json:"queue"`
	Held   []notifyMsg           `json:"held,omitempty"` // waiting for the quiet hours to end
	Log    []notifyLogEntry      `json:"log"`
	Outage map[string]*ntfOutage `json:"outage,omitempty"`
	Report int64                 `json:"report,omitempty"` // the last daily report slot handled
}

type ntfCond struct {
	Event, Dev, Name, GroupID, Group, Why, Behind string
	Down, Known                                   bool
	Since                                         int64
	Sev                                           int
	Items                                         []ntfItem // services, disks and memory that are down
	Count                                         int       // updates waiting
	What, Detail                                  string    // ups: "UPS on nas", and what it reports

	// Where it stands in the network (notifygroup.go).
	CauseOff     bool   // that device can be switched off
	Cause        string // the topmost device above it that is down or in maintenance; Behind is its name
	CauseMaint   bool
	Above, Below bool  // a working device above it; it is down itself, with devices behind it
	AboveOK      int64 // when that device last proved that it works
	Held         bool
	By           string   // held: the key of the outage it belongs to
	Affected     []string // the devices held because of this one
	TopSev       int      // the highest severity of those
}

type ntfItem struct {
	ID, Name, Why string
}

type ntfTrack struct {
	Rule      string
	Due       int64
	Sent      bool
	Reminders int
	Next      int64
	Joined    bool       // from a device behind it
	To        []RuleSend // the endpoints it sent to
}

type ntfIncident struct {
	Since  int64
	Sev    int // the highest so far
	Tracks []*ntfTrack
	SentTo map[string]bool
	Old    map[string]bool   // items that were down before it, without a message
	Seen   map[string]string // items already in a message: ID → name

	Hit     map[string]string // devices affected by it: ID → name
	TopSev  int
	Told    bool  // a message named the affected devices
	Joined  bool  // it has tracks from devices behind it
	Back    int64 // it works again, waiting for the devices behind it
	Blocked int64 // when it was last behind a device that is down
	NewAt   int64 // when an item was added that is not in a message yet
}

type ntfHeld struct {
	n, prio int
	rule    string
}

type notifyState struct {
	mu       sync.Mutex
	f        notifyFile
	dirty    bool
	path     string
	prev     map[string]*ntfCond
	inc      map[string]*ntfIncident
	hold     map[string]*ntfHold
	sends    map[string][]int64
	held     map[string]*ntfHeld // endpoint|incident: messages over the limit
	started  time.Time
	lastFull time.Time
	nextTry  map[string]time.Time
	send     func(t *NotifyTarget, m notifyMsg) (permanent bool, err error)
}

func (s *Server) loadNotify() {
	n := &s.ntf
	n.path = filepath.Join(s.cfg.DataDir, notifyFileName)
	n.inc, n.sends, n.held, n.nextTry = map[string]*ntfIncident{}, map[string][]int64{}, map[string]*ntfHeld{}, map[string]time.Time{}
	n.started = time.Now()
	if n.send == nil {
		n.send = sendTarget
	}
	if b, err := os.ReadFile(n.path); err == nil {
		if err := json.Unmarshal(b, &n.f); err != nil {
			log.Printf("notify: %s: %v (starting empty)", n.path, err)
			n.f = notifyFile{}
		}
	}
	if n.f.Outage == nil {
		n.f.Outage = map[string]*ntfOutage{}
	}
}

func (n *notifyState) save() {
	if !n.dirty {
		return
	}
	b, err := json.Marshal(&n.f)
	if err != nil {
		return
	}
	tmp := n.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err == nil && os.Rename(tmp, n.path) == nil {
		n.dirty = false
	}
}

func (n *notifyState) logEntry(e notifyLogEntry) {
	n.f.Log = append(n.f.Log, e)
	if over := len(n.f.Log) - notifyLogMax; over > 0 {
		n.f.Log = append([]notifyLogEntry(nil), n.f.Log[over:]...)
	}
	n.dirty = true
}

func (s *Server) notifyLoop(stop <-chan struct{}) {
	t := time.NewTicker(notifyTick)
	defer t.Stop()
	for {
		select {
		case <-stop:
			s.ntf.mu.Lock()
			s.ntf.save()
			s.ntf.mu.Unlock()
			return
		case <-t.C:
			s.notifyTickOnce(time.Now())
		}
	}
}

func (s *Server) notifyCfg() NotifySettings {
	cfg := s.st.st.Notify
	cfg.TZ = s.st.st.Settings.TimeZone
	cfg.Targets, cfg.Rules = nil, nil
	for _, t := range s.st.st.Notify.Targets {
		c := *t
		cfg.Targets = append(cfg.Targets, &c)
	}
	for _, r := range s.st.st.Notify.Rules {
		c := *r
		cfg.Rules = append(cfg.Rules, &c)
	}
	return cfg
}

func (s *Server) notifyTickOnce(now time.Time) {
	n := &s.ntf
	s.st.mu.Lock()
	cfg := s.notifyCfg()
	full := n.lastFull.IsZero() || now.Sub(n.lastFull) >= notifyFullTick
	conds := s.notifyConds(now, full)
	s.st.mu.Unlock()
	if full {
		n.lastFull = now
	}

	n.mu.Lock()
	if cfg.anyOn() {
		n.route(&cfg, conds, now)
	} else {
		n.prev, n.inc, n.hold = conds, map[string]*ntfIncident{}, nil
		if len(n.f.Held) > 0 {
			n.f.Held, n.dirty = nil, true
		}
	}
	n.mu.Unlock()
	s.deliver(&cfg, now)
	n.mu.Lock()
	n.save()
	n.mu.Unlock()
}

// ---- what can send a message ----

func clockText(cfg *NotifySettings, at int64) string {
	t := time.Unix(at, 0).In(cfg.loc())
	if time.Since(t) > 20*time.Hour {
		return t.Format("Jan 2 15:04")
	}
	return t.Format("15:04")
}

func (s *Server) sevOf(event string, own map[string]int, groupID string) int {
	if v := own[event]; v != 0 {
		return v
	}
	if g := s.st.group(groupID); g != nil && g.Sev[event] != 0 {
		return g.Sev[event]
	}
	if v := s.st.st.Notify.Sev[event]; v != 0 {
		return v
	}
	if d := notifyEventDefOf(event); d != nil {
		return d.Sev
	}
	return sevCritical
}

// ---- routing ----

func (n *notifyState) route(cfg *NotifySettings, conds map[string]*ntfCond, at time.Time) {
	baseline := n.prev == nil || at.Sub(n.started) < notifyGrace
	n.gather(conds)
	for key, c := range conds {
		p := n.prev[key]
		if !c.Known && p != nil {
			c.Down, c.Since, c.Why, c.Items, c.Count = p.Down, p.Since, p.Why, p.Items, p.Count
			if c.Event == "ups" {
				c.What, c.Detail, c.Sev = p.What, p.Detail, p.Sev
			}
		}
		if baseline {
			continue
		}
		if p == nil {
			if c.Down && (c.Event == "ups" || c.Event == "storage" || c.Event == "backup") { // back from a pause or maintenance
				n.begin(cfg, key, c, nil, at)
			}
			continue
		}
		if h := n.hold[key]; h != nil {
			if !c.Down {
				delete(n.hold, key)
			} else if !c.noContact() { // the UPS answers again, with a problem
				delete(n.hold, key)
				n.open(cfg, key, c, nil, at, h.From)
			}
			continue
		}
		inc := n.inc[key]
		done := map[string]bool{}
		if c.Event == "ups" && c.Down && p.Down {
			inc, done = n.upsWorse(cfg, key, c, p, inc, at)
		}
		switch {
		case c.Down && !p.Down && inc != nil:
			inc.Back = 0 // down again before the recovery was sent
		case c.Down && !p.Down:
			n.begin(cfg, key, c, nil, at)
		case !c.Down && p.Down && inc != nil && inc.Told:
			inc.Back = at.Unix()
		case !c.Down && p.Down && inc != nil:
			n.recovered(cfg, key, c, inc, at)
			delete(n.inc, key)
		case c.Down && inc != nil:
			inc.Sev = max(inc.Sev, c.Sev)
			if c.mayAdd(inc, at.Unix()) {
				n.also(cfg, key, c, inc, at, done)
			}
			n.progress(cfg, key, c, inc, at)
		case c.Down && c.Event != "ups" && c.hasNew(p): // on top of what was down at the start
			n.begin(cfg, key, c, p.Items, at)
		}
	}
	for key := range n.inc {
		if conds[key] == nil {
			delete(n.inc, key) // gone, or in maintenance
		}
	}
	if !baseline {
		n.group(cfg, conds, at)
	}
	n.prev = conds
	n.releaseThrottled(cfg, conds, at)
	n.releaseQuiet(cfg, conds, at)
	if !baseline {
		n.dailyReport(cfg, conds, at)
	}
}

func newIncident(c *ntfCond, ts int64) *ntfIncident {
	inc := &ntfIncident{Since: c.Since, Sev: c.Sev, SentTo: map[string]bool{}, Seen: map[string]string{}, Hit: map[string]string{}}
	if inc.Since == 0 || inc.Since > ts {
		inc.Since = ts
	}
	return inc
}

func (n *notifyState) open(cfg *NotifySettings, key string, c *ntfCond, old []ntfItem, at time.Time, from int64) {
	inc := newIncident(c, at.Unix())
	if len(old) > 0 {
		inc.Since, inc.Old = from, map[string]bool{}
		for _, it := range old {
			inc.Old[it.ID] = true
		}
	}
	matched := false
	for _, r := range cfg.Rules {
		if ok, _ := r.matchWhy(c, time.Unix(from, 0), cfg.loc()); !ok {
			continue
		}
		matched = true
		if !r.Daily {
			inc.Tracks = append(inc.Tracks, &ntfTrack{Rule: r.ID, Due: from + int64(r.Wait)*60})
		}
		if r.Stop {
			break
		}
	}
	if !matched {
		return
	}
	if len(inc.Tracks) == 0 {
		return // only for the daily report
	}
	n.inc[key] = inc
	n.progress(cfg, key, c, inc, at)
}

func (n *notifyState) progress(cfg *NotifySettings, key string, c *ntfCond, inc *ntfIncident, at time.Time) {
	ts := at.Unix()
	for _, t := range inc.Tracks {
		r := cfg.rule(t.Rule)
		if r == nil || !r.On {
			continue
		}
		switch {
		case !t.Sent && ts >= t.Due:
			t.Sent, t.Next = true, ts+int64(r.Repeat)*60
			for _, it := range c.Items {
				inc.Seen[it.ID] = it.Name
			}
			var to []RuleSend
			for _, s := range r.Send {
				if !inc.SentTo[s.Target] {
					inc.SentTo[s.Target] = true
					to = append(to, s)
				}
			}
			t.To = to
			inc.Told = inc.Told || len(c.Affected) > 0
			n.sendTo(cfg, r, to, key, c, "down", inc, at, 0)
		case t.Sent && r.Repeat > 0 && t.Reminders < r.RepeatMax && ts >= t.Next:
			t.Reminders++
			t.Next = ts + int64(r.Repeat)*60
			n.sendTo(cfg, r, t.sends(r, inc), key, c, "remind", inc, at, t.Reminders)
		}
	}
}

func (n *notifyState) also(cfg *NotifySettings, key string, c *ntfCond, inc *ntfIncident, at time.Time, done map[string]bool) {
	var added []ntfItem
	for _, it := range c.Items {
		if _, ok := inc.Seen[it.ID]; !ok {
			added = append(added, it)
		}
	}
	if len(added) == 0 {
		return
	}
	for _, t := range inc.Tracks {
		r := cfg.rule(t.Rule)
		if r == nil || !r.On || !t.Sent {
			continue
		}
		var to []RuleSend
		for _, s := range r.Send {
			if !done[s.Target] {
				done[s.Target] = true
				to = append(to, s)
			}
		}
		n.sendTo(cfg, r, to, key, c, "also", inc, at, len(added))
	}
	if len(done) > 0 {
		for _, it := range added {
			inc.Seen[it.ID] = it.Name
		}
	}
}

func (n *notifyState) recovered(cfg *NotifySettings, key string, c *ntfCond, inc *ntfIncident, at time.Time) {
	if c.Event == "ups" { // what was an emergency also ends as one, in the quiet hours too
		x := *c
		x.Sev = max(c.Sev, inc.Sev)
		c = &x
	}
	done := map[string]bool{}
	for _, t := range inc.Tracks {
		r := cfg.rule(t.Rule)
		if r == nil || !r.On || !t.Sent || !r.Recover {
			continue
		}
		var to []RuleSend
		for _, s := range t.sends(r, inc) {
			if !done[s.Target] {
				done[s.Target] = true
				to = append(to, s)
			}
		}
		n.sendTo(cfg, r, to, key, c, "up", inc, at, 0)
	}
}

func (n *notifyState) sendTo(cfg *NotifySettings, r *NotifyRule, to []RuleSend, key string, c *ntfCond, kind string, inc *ntfIncident, at time.Time, nth int) {
	if c.TopSev > c.Sev {
		x := *c
		x.Sev = c.TopSev
		c = &x
	}
	title, body, tags := c.text(kind, inc, at, nth, r.RepeatMax)
	click := ""
	if !cfg.NoLink && cfg.PublicURL != "" {
		click = cfg.PublicURL + "/#/device/" + c.Dev
	}
	for _, s := range to {
		t := cfg.target(s.Target)
		if t == nil || !t.On {
			continue
		}
		m := notifyMsg{Target: t.ID, Event: c.Event, Rule: r.Name, Key: key, Kind: kind, Sev: c.Sev, At: at.Unix(), Title: title, Body: body, Prio: s.Prio, Tags: tags, Click: click,
			Dev: c.Dev, DevName: c.Name, Group: c.Group, Since: inc.Since}
		hk := t.ID + "|" + key
		if !n.allow(cfg, hk, at) {
			h := n.held[hk]
			if h == nil {
				h = &ntfHeld{}
				n.held[hk] = h
			}
			h.n, h.prio, h.rule = h.n+1, max(h.prio, s.Prio), r.Name
			n.logEntry(notifyLogEntry{At: at.Unix(), Target: t.ID, Event: c.Event, Dev: c.Dev, Rule: r.Name, Title: title, Status: "held", Error: fmt.Sprintf("more than %d messages in %d minutes for this device", cfg.ThrottleN, cfg.ThrottleM)})
			continue
		}
		n.put(cfg, m, at)
	}
}

func (n *notifyState) put(cfg *NotifySettings, m notifyMsg, at time.Time) {
	if cfg.holds(m.Sev, at) {
		if len(n.f.Held) < notifyHeldMax {
			n.f.Held = append(n.f.Held, m)
		}
		n.logEntry(notifyLogEntry{At: at.Unix(), Target: m.Target, Event: m.Event, Dev: m.Dev, Rule: m.Rule, Title: m.Title, Body: m.Body, Status: "quiet", Error: "held until the quiet hours end"})
		return
	}
	n.f.Seq++
	m.Seq = n.f.Seq
	n.f.Queue = append(n.f.Queue, m)
	n.dirty = true
}

func (n *notifyState) allow(cfg *NotifySettings, key string, at time.Time) bool {
	cut := at.Add(-time.Duration(cfg.ThrottleM) * time.Minute).Unix()
	keep := n.sends[key][:0]
	for _, t := range n.sends[key] {
		if t > cut {
			keep = append(keep, t)
		}
	}
	n.sends[key] = keep
	if len(keep) >= cfg.ThrottleN {
		return false
	}
	n.sends[key] = append(keep, at.Unix())
	return true
}

func (n *notifyState) releaseThrottled(cfg *NotifySettings, conds map[string]*ntfCond, at time.Time) {
	for hk, count := range n.held {
		target, key, _ := strings.Cut(hk, "|")
		c, t := conds[key], cfg.target(target)
		if c == nil || t == nil || !t.On {
			delete(n.held, hk)
			continue
		}
		if !n.allow(cfg, hk, at) {
			continue
		}
		delete(n.held, hk)
		state := map[bool]string{true: "down", false: "up"}[c.Down]
		title := c.stateTitle()
		body := fmt.Sprintf("%d change%s held back in the last %d minutes.", count.n, map[bool]string{true: "", false: "s"}[count.n == 1], cfg.ThrottleM)
		if c.Detail != "" {
			body = c.Detail + " " + body
		}
		click := ""
		if !cfg.NoLink && cfg.PublicURL != "" {
			click = cfg.PublicURL + "/#/device/" + c.Dev
		}
		n.put(cfg, notifyMsg{Target: target, Event: c.Event, Key: key, Kind: state, Sev: c.Sev, Rule: count.rule, At: at.Unix(), Title: title, Body: body, Prio: count.prio, Tags: []string{"repeat"}, Click: click,
			Dev: c.Dev, DevName: c.Name, Group: c.Group, Since: c.Since}, at)
	}
}

func (n *notifyState) releaseQuiet(cfg *NotifySettings, conds map[string]*ntfCond, at time.Time) {
	if len(n.f.Held) == 0 || cfg.inQuiet(at) {
		return
	}
	held := n.f.Held
	n.f.Held, n.dirty = nil, true
	dropped := map[string]bool{}
	last := map[string]int{}
	for i, m := range held {
		if m.Kind == "remind" {
			last[m.Target+"|"+m.Key] = i
		}
	}
	for i, m := range held {
		k := m.Target + "|" + m.Key
		c, t := conds[m.Key], cfg.target(m.Target)
		why := ""
		switch {
		case t == nil || !t.On:
			why = "the endpoint is off"
		case m.Kind == "report":
		case m.Kind != "up" && (c == nil || !c.Down):
			why = "recovered during the quiet hours"
			dropped[k] = true
			if inc := n.inc[m.Key]; inc != nil && inc.Back > 0 { // no recovery either
				inc.Joined = true
				for _, tr := range inc.Tracks {
					tr.To = slices.DeleteFunc(tr.To, func(s RuleSend) bool { return s.Target == m.Target })
				}
			}
		case m.Kind == "up" && dropped[k]:
			why = "recovered during the quiet hours"
		case m.Kind == "remind" && last[k] != i:
			why = "a later reminder replaces it"
		}
		if why != "" {
			n.logEntry(notifyLogEntry{At: at.Unix(), Target: m.Target, Event: m.Event, Dev: m.Dev, Rule: m.Rule, Title: m.Title, Body: m.Body, Status: "dropped", Error: why})
			continue
		}
		n.f.Seq++
		m.Seq = n.f.Seq
		n.f.Queue = append(n.f.Queue, m)
	}
}

func spanText(sec int64) string {
	switch {
	case sec < 90:
		return "1 minute"
	case sec < 3600:
		return fmt.Sprintf("%d minutes", (sec+30)/60)
	case sec < 2*3600:
		return fmt.Sprintf("1 hour %d minutes", (sec-3600+30)/60)
	case sec < 48*3600:
		return fmt.Sprintf("%d hours", (sec+1800)/3600)
	}
	return fmt.Sprintf("%d days", (sec+43200)/86400)
}

// ---- sending ----

func (s *Server) deliver(cfg *NotifySettings, at time.Time) {
	n := &s.ntf
	for _, t := range cfg.Targets {
		for {
			n.mu.Lock()
			if !t.On {
				n.dropTarget(t.ID)
				n.mu.Unlock()
				break
			}
			n.expire(t.ID, at)
			if next := n.nextTry[t.ID]; at.Before(next) {
				n.mu.Unlock()
				break
			}
			var m *notifyMsg
			for i := range n.f.Queue {
				if n.f.Queue[i].Target == t.ID {
					c := n.f.Queue[i]
					m = &c
					break
				}
			}
			if m == nil {
				n.outageNote(cfg, t, at)
				n.mu.Unlock()
				break
			}
			send := n.send
			n.mu.Unlock()

			var perm bool
			var err error
			if t.Type == notifyReceiver {
				apps := s.rcv.push(*m)
				n.mu.Lock()
				n.remove(m.Seq)
				e := notifyLogEntry{At: time.Now().Unix(), Target: t.ID, Event: m.Event, Dev: m.Dev, Rule: m.Rule, Title: m.Title, Body: m.Body, Status: "sent"}
				if apps == 0 {
					e.Status, e.Error = "failed", "no Coremon Receiver is paired"
				}
				n.logEntry(e)
				n.dirty = true
				n.mu.Unlock()
				continue
			}
			if t.Type == notifyLog {
				n.mu.Lock()
				n.remove(m.Seq)
				n.logEntry(notifyLogEntry{At: time.Now().Unix(), Target: t.ID, Event: m.Event, Dev: m.Dev, Rule: m.Rule, Title: m.Title, Body: m.Body, Status: "logged"})
				n.dirty = true
				n.mu.Unlock()
				continue
			}
			perm, err = send(t, *m)

			n.mu.Lock()
			o := n.f.Outage[t.ID]
			switch {
			case err == nil:
				n.remove(m.Seq)
				st := "sent"
				if o != nil {
					o.Late++
					o.OK = true
					st = "delayed"
				}
				n.logEntry(notifyLogEntry{At: time.Now().Unix(), Target: t.ID, Event: m.Event, Dev: m.Dev, Rule: m.Rule, Title: m.Title, Body: m.Body, Status: st})
			case perm:
				n.remove(m.Seq)
				n.logEntry(notifyLogEntry{At: time.Now().Unix(), Target: t.ID, Event: m.Event, Dev: m.Dev, Rule: m.Rule, Title: m.Title, Body: m.Body, Status: "failed", Error: err.Error()})
			default:
				if o == nil {
					n.f.Outage[t.ID] = &ntfOutage{From: at.Unix()}
					n.logEntry(notifyLogEntry{At: time.Now().Unix(), Target: t.ID, Event: m.Event, Dev: m.Dev, Rule: m.Rule, Title: m.Title, Body: m.Body, Status: "failed", Error: err.Error() + " (kept, retried every minute for up to 24 hours)"})
				}
				n.nextTry[t.ID] = at.Add(notifyRetry)
			}
			n.dirty = true
			done := err != nil && !perm
			n.mu.Unlock()
			if done {
				break
			}
		}
	}
}

func (n *notifyState) remove(seq int64) {
	for i := range n.f.Queue {
		if n.f.Queue[i].Seq == seq {
			n.f.Queue = append(n.f.Queue[:i], n.f.Queue[i+1:]...)
			return
		}
	}
}

func (n *notifyState) dropTarget(id string) {
	keep := n.f.Queue[:0]
	for _, m := range n.f.Queue {
		if m.Target != id {
			keep = append(keep, m)
		}
	}
	if len(keep) != len(n.f.Queue) || n.f.Outage[id] != nil {
		n.dirty = true
	}
	n.f.Queue = keep
	delete(n.f.Outage, id)
}

func (n *notifyState) expire(id string, at time.Time) {
	cut := at.Add(-notifyKeep).Unix()
	keep := n.f.Queue[:0]
	for _, m := range n.f.Queue {
		if m.Target == id && m.At < cut {
			n.logEntry(notifyLogEntry{At: at.Unix(), Target: id, Event: m.Event, Dev: m.Dev, Rule: m.Rule, Title: m.Title, Body: m.Body, Status: "dropped", Error: "could not be delivered for 24 hours"})
			if o := n.f.Outage[id]; o != nil {
				o.Dropped++
			}
			continue
		}
		keep = append(keep, m)
	}
	n.f.Queue = keep
}

func (n *notifyState) outageNote(cfg *NotifySettings, t *NotifyTarget, at time.Time) {
	o := n.f.Outage[t.ID]
	if o == nil || (!o.OK && o.Dropped == 0) {
		return
	}
	delete(n.f.Outage, t.ID)
	if o.Late == 0 && o.Dropped == 0 {
		return
	}
	body := fmt.Sprintf("The %s could not be reached from %s to %s.", map[bool]string{true: targetName(t), false: targetName(t) + " server"}[t.Type == notifyWebhook], clockText(cfg, o.From), clockText(cfg, at.Unix()))
	if o.Late > 0 {
		body += fmt.Sprintf(" %d message%s arrived late.", o.Late, map[bool]string{true: "", false: "s"}[o.Late == 1])
	}
	if o.Dropped > 0 {
		body += fmt.Sprintf(" %d message%s could not be delivered within 24 hours and %s lost.", o.Dropped, map[bool]string{true: "", false: "s"}[o.Dropped == 1], map[bool]string{true: "was", false: "were"}[o.Dropped == 1])
	}
	n.f.Seq++
	n.f.Queue = append(n.f.Queue, notifyMsg{Seq: n.f.Seq, Target: t.ID, Event: "outage", At: at.Unix(), Title: "Notifications were delayed", Body: body, Prio: 3, Tags: []string{"hourglass"}})
	n.dirty = true
}

func serviceName(typ string) string {
	switch typ {
	case notifyNtfy:
		return "ntfy"
	case notifyPushover:
		return "Pushover"
	case notifyLog:
		return "Notification log"
	case notifyReceiver:
		return "Receiver"
	}
	return typ
}

func sendTarget(t *NotifyTarget, m notifyMsg) (bool, error) {
	if t.NoLink {
		m.Click = ""
	}
	switch t.Type {
	case notifyNtfy:
		return ntfySend(t, m)
	case notifyPushover:
		return pushoverSend(t, m)
	case notifyWebhook:
		return webhookSend(t, m)
	}
	return true, fmt.Errorf("unknown notifier %q", t.Type)
}
