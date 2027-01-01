package master

// Notification settings (Settings → Notifications): the endpoints messages
// go to, the router rules that pick them per event, and the options shared
// by every endpoint (quiet hours, the message limit, the link).

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	notifyNtfy     = "ntfy"
	notifyPushover = "pushover"
	notifyLog      = "log"      // writes to Activity → Notifications only
	notifyReceiver = "receiver" // every paired Coremon Receiver (receiver.go)

	authNone  = "none"
	authToken = "token"
	authBasic = "basic"

	defaultNtfyServer = "https://ntfy.sh"
	defaultThrottleN  = 3
	defaultThrottleM  = 15
	maxThrottleN      = 20
	maxThrottleM      = 240

	maxRules       = 50
	maxRuleName    = 48
	defaultRepeatN = 5
	maxRepeatN     = 20
)

const (
	sevInfo = 1 + iota
	sevWarning
	sevCritical
	sevEmergency
)

var sevNames = []string{"", "Info", "Warning", "Critical", "Emergency"}

func sevName(v int) string {
	if v < sevInfo || v > sevEmergency {
		return ""
	}
	return sevNames[v]
}

var (
	ruleWaits   = []int{0, 1, 2, 5, 10, 15, 30, 60}
	ruleRepeats = []int{0, 15, 30, 60, 120, 240}
)

type NotifyTarget struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	On       bool   `json:"on"`
	Server   string `json:"server,omitempty"`
	Topic    string `json:"topic,omitempty"`
	Auth     string `json:"auth,omitempty"`
	Token    string `json:"token,omitempty"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	AppToken string `json:"app_token,omitempty"`
	UserKey  string `json:"user_key,omitempty"`
	Devices  string `json:"devices,omitempty"` // comma-separated; "" all devices
	NoLink   bool   `json:"no_link,omitempty"`

	Name     string      `json:"name,omitempty"` // webhooks
	URL      string      `json:"url,omitempty"`
	Insecure bool        `json:"insecure,omitempty"` // accept a self-signed certificate
	Headers  []WebHeader `json:"headers,omitempty"`
	Secret   string      `json:"secret,omitempty"`
}

var notifyTypes = []string{notifyNtfy, notifyPushover, notifyWebhook, notifyReceiver, notifyLog} // the order of the endpoint tabs

type RuleSend struct {
	Target string `json:"target"`
	Prio   int    `json:"prio"`
}

type NotifyRule struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	On        bool       `json:"on"`
	Events    []string   `json:"events"`
	MinSev    int        `json:"min_sev"`
	Groups    []string   `json:"groups,omitempty"`  // only these groups ("" ungrouped)
	Devices   []string   `json:"devices,omitempty"` // only these devices; neither: all devices
	From      string     `json:"from,omitempty"`    // with To: only in this window; "" all day
	To        string     `json:"to,omitempty"`
	Days      []int      `json:"days,omitempty"` // 0 Sunday … 6 Saturday; empty every day
	Recover   bool       `json:"recover"`
	Wait      int        `json:"wait,omitempty"`   // minutes it must stay down before a message
	Daily     bool       `json:"daily,omitempty"`  // only in the daily report, while still open
	Repeat    int        `json:"repeat,omitempty"` // minutes between reminders; 0 none
	RepeatMax int        `json:"repeat_max,omitempty"`
	Send      []RuleSend `json:"send"`
	Stop      bool       `json:"stop"`
}

type NotifySettings struct {
	Targets   []*NotifyTarget `json:"targets,omitempty"`
	Rules     []*NotifyRule   `json:"rules,omitempty"`
	NoLink    bool            `json:"no_link,omitempty"`
	PublicURL string          `json:"public_url,omitempty"`
	Quiet     bool            `json:"quiet,omitempty"`
	QuietSch  []QuietSched    `json:"quiet_sched,omitempty"`
	QuietAll  bool            `json:"quiet_all,omitempty"` // Emergency waits for the quiet hours too
	Report    bool            `json:"report,omitempty"`    // the daily report is on
	ReportAt  string          `json:"report_at,omitempty"`
	RepDays   []int           `json:"report_days,omitempty"`   // empty: every day
	RepSilent bool            `json:"report_silent,omitempty"` // no "Nothing to report" message
	TZ        string          `json:"-"`                       // the installation's time zone, filled in when used
	ThrottleN int             `json:"throttle_n,omitempty"`
	ThrottleM int             `json:"throttle_min,omitempty"`
	Sev       map[string]int  `json:"sev,omitempty"` // default severity per event, where it is not the standard one
}

type QuietSched struct {
	Days []int  `json:"days"`
	From string `json:"from,omitempty"` // "" all day; past midnight it ends on the next day
	To   string `json:"to,omitempty"`
}

const maxQuietSched = 7

type notifyEventDef struct {
	Key   string   `json:"key"`
	Title string   `json:"title"`
	Kinds []string `json:"kinds"` // the devices it is about: agent, local, virtual
	Sev   int      `json:"sev"`   // the default severity
}

type notifyEventView struct {
	notifyEventDef
	Std int `json:"std"` // the severity in a new installation
}

var notifyEventDefs = []notifyEventDef{
	{"agent", "Agent disconnected", []string{"agent"}, sevCritical},
	{"ping", "Ping timeout", []string{"local"}, sevCritical},
	{"service", "Service down", []string{"agent", "local", "virtual"}, sevCritical},
	{"ups", "UPS alert", []string{"agent", "local", "virtual"}, sevCritical},
	{"resource", "Disk or memory alert", []string{"agent", "local"}, sevWarning},
	{"storage", "Disk or pool failing", []string{"agent"}, sevCritical},
	{"backup", "Backup too old", []string{"agent"}, sevWarning},
	{"updates", "Updates available", []string{"agent"}, sevInfo},
	{"security", "Critical updates available", []string{"agent"}, sevWarning},
	{"reboot", "Reboot required", []string{"agent"}, sevWarning},
}

func (d *notifyEventDef) fits(kind string) bool { return slices.Contains(d.Kinds, kind) }

// eventDefs is the list of events with the default severities of the admin.
func (n *NotifySettings) eventDefs() []notifyEventView {
	var out []notifyEventView
	for _, d := range notifyEventDefs {
		v := notifyEventView{d, d.Sev}
		if own := n.Sev[d.Key]; own != 0 {
			v.Sev = own
		}
		out = append(out, v)
	}
	return out
}

func checkSevs(m map[string]int) (map[string]int, error) {
	var out map[string]int
	for k, v := range m {
		d := notifyEventDefOf(k)
		if d == nil || v < sevInfo || v > sevEmergency {
			return nil, errors.New("unknown event or severity")
		}
		if v != d.Sev {
			if out == nil {
				out = map[string]int{}
			}
			out[k] = v
		}
	}
	return out, nil
}

func notifyEventDefOf(key string) *notifyEventDef {
	for i := range notifyEventDefs {
		if notifyEventDefs[i].Key == key {
			return &notifyEventDefs[i]
		}
	}
	return nil
}

var (
	ntfyTopicRe = regexp.MustCompile(`^[-_A-Za-z0-9]{1,64}$`)
	pushKeyRe   = regexp.MustCompile(`^[A-Za-z0-9]{30}$`)
	pushDevRe   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,25}$`)
	hhmmRe      = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	tzNameRe    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+\-]{0,30}(/[A-Za-z0-9_+\-]{1,30}){0,2}$`)
	ruleIDRe    = regexp.MustCompile(`^r_[0-9a-f]{8}$`)
)

func (n *NotifySettings) normalize() {
	var targets []*NotifyTarget
	for _, typ := range notifyTypes {
		if typ == notifyWebhook {
			for _, x := range n.Targets {
				if x.Type == notifyWebhook && webhookIDRe.MatchString(x.ID) && !slices.ContainsFunc(targets, func(y *NotifyTarget) bool { return y.ID == x.ID }) && countType(targets, notifyWebhook) < maxWebhooks {
					if strings.TrimSpace(x.Name) == "" {
						x.Name = "Webhook"
					}
					targets = append(targets, x)
				}
			}
			continue
		}
		var t *NotifyTarget
		for _, x := range n.Targets {
			if x.Type == typ && t == nil {
				t = x
			}
		}
		if t == nil {
			t = &NotifyTarget{Type: typ}
		}
		t.ID = typ
		if typ == notifyNtfy {
			if t.Server == "" {
				t.Server = defaultNtfyServer
			}
			switch t.Auth {
			case authToken, authBasic:
			default:
				t.Auth = authNone
			}
		}
		targets = append(targets, t)
	}
	n.Targets = targets
	var sch []QuietSched
	for _, q := range n.QuietSch {
		if checkQuiet(&q) == nil && len(sch) < maxQuietSched {
			sch = append(sch, q)
		}
	}
	n.QuietSch = sch
	if !hhmmRe.MatchString(n.ReportAt) {
		n.ReportAt = "08:00"
	}
	n.RepDays = cleanDays(n.RepDays)
	if n.ThrottleN == 0 {
		n.ThrottleN = defaultThrottleN
	}
	if n.ThrottleM == 0 {
		n.ThrottleM = defaultThrottleM
	}
	n.ThrottleN = clamp(n.ThrottleN, 1, maxThrottleN)
	n.ThrottleM = clamp(n.ThrottleM, 1, maxThrottleM)
	var rules []*NotifyRule
	for _, r := range n.Rules {
		if r != nil && checkRule(r, n) == nil {
			rules = append(rules, r)
		}
	}
	n.Rules = rules
}

func checkRule(r *NotifyRule, n *NotifySettings) error {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" {
		return errors.New("every rule needs a name")
	}
	if len([]rune(r.Name)) > maxRuleName || strings.ContainsAny(r.Name, "\r\n\t") {
		return fmt.Errorf("a rule name has at most %d characters", maxRuleName)
	}
	if !ruleIDRe.MatchString(r.ID) {
		r.ID = "r_" + randHex(4)
	}
	var evs []string
	for _, e := range r.Events {
		if notifyEventDefOf(e) == nil {
			return fmt.Errorf("rule %s: unknown event %q", r.Name, e)
		}
		if !slices.Contains(evs, e) {
			evs = append(evs, e)
		}
	}
	if len(evs) == 0 {
		return fmt.Errorf("rule %s: choose at least one event", r.Name)
	}
	r.Events = evs
	if r.MinSev == 0 {
		r.MinSev = sevInfo
	}
	if r.MinSev < sevInfo || r.MinSev > sevEmergency {
		return fmt.Errorf("rule %s: unknown severity", r.Name)
	}
	r.Groups, r.Devices = uniqStrings(r.Groups), uniqStrings(r.Devices)
	if len(r.Groups) > 200 || len(r.Devices) > 2000 {
		return fmt.Errorf("rule %s: too many groups or devices", r.Name)
	}
	switch {
	case r.From == "" && r.To == "":
	case !hhmmRe.MatchString(r.From) || !hhmmRe.MatchString(r.To):
		return fmt.Errorf("rule %s: times are written like 07:30", r.Name)
	case r.From == r.To:
		return fmt.Errorf("rule %s: the time window must start and end at different times", r.Name)
	}
	var days []int
	for _, d := range r.Days {
		if d < 0 || d > 6 {
			return fmt.Errorf("rule %s: unknown day", r.Name)
		}
		if !slices.Contains(days, d) {
			days = append(days, d)
		}
	}
	slices.Sort(days)
	if len(days) == 7 {
		days = nil
	}
	r.Days = days
	if r.Daily {
		r.Wait, r.Repeat, r.RepeatMax, r.Recover = 0, 0, 0, false
	}
	if !slices.Contains(ruleWaits, r.Wait) {
		return fmt.Errorf("rule %s: unknown wait time", r.Name)
	}
	if !slices.Contains(ruleRepeats, r.Repeat) {
		return fmt.Errorf("rule %s: unknown reminder interval", r.Name)
	}
	if r.Repeat == 0 {
		r.RepeatMax = 0
	} else {
		if r.RepeatMax == 0 {
			r.RepeatMax = defaultRepeatN
		}
		if r.RepeatMax < 1 || r.RepeatMax > maxRepeatN {
			return fmt.Errorf("rule %s: at most 1 to %d reminders", r.Name, maxRepeatN)
		}
	}
	var sends []RuleSend
	for _, s := range r.Send {
		if n.target(s.Target) == nil {
			return fmt.Errorf("rule %s: unknown endpoint %q", r.Name, s.Target)
		}
		if s.Prio < 1 || s.Prio > 5 {
			return fmt.Errorf("rule %s: unknown priority", r.Name)
		}
		if !slices.ContainsFunc(sends, func(x RuleSend) bool { return x.Target == s.Target }) {
			sends = append(sends, s)
		}
	}
	if len(sends) == 0 {
		return fmt.Errorf("rule %s: add at least one endpoint to send to", r.Name)
	}
	r.Send = sends
	return nil
}

func uniqStrings(in []string) []string {
	var out []string
	for _, s := range in {
		if len(s) <= 64 && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func (n *NotifySettings) target(id string) *NotifyTarget {
	for _, t := range n.Targets {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (n *NotifySettings) rule(id string) *NotifyRule {
	for _, r := range n.Rules {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (n *NotifySettings) anyOn() bool {
	for _, t := range n.Targets {
		if t.On {
			return true
		}
	}
	return false
}

func (n *NotifySettings) loc() *time.Location { return zoneOf(n.TZ) }

func minuteOf(hhmm string) int {
	var h, m int
	fmt.Sscanf(hhmm, "%d:%d", &h, &m)
	return h*60 + m
}

func inWindow(m, from, to int) bool {
	switch {
	case from == to:
		return false
	case from < to:
		return m >= from && m < to
	}
	return m >= from || m < to
}

func checkQuiet(q *QuietSched) error {
	var days []int
	for _, d := range q.Days {
		if d < 0 || d > 6 {
			return errors.New("unknown day in the quiet hours")
		}
		if !slices.Contains(days, d) {
			days = append(days, d)
		}
	}
	if len(days) == 0 {
		return errors.New("every quiet-hours schedule needs at least one day")
	}
	slices.Sort(days)
	q.Days = days
	switch {
	case q.From == "" && q.To == "":
	case !hhmmRe.MatchString(q.From) || !hhmmRe.MatchString(q.To):
		return errors.New("quiet hours: times are written like 07:30")
	case q.From == q.To:
		return errors.New("quiet hours must start and end at different times")
	}
	return nil
}

func (q QuietSched) covers(t time.Time) bool {
	wd, m := int(t.Weekday()), t.Hour()*60+t.Minute()
	on := func(d int) bool { return slices.Contains(q.Days, (d+7)%7) }
	if q.From == "" {
		return on(wd)
	}
	from, to := minuteOf(q.From), minuteOf(q.To)
	if from < to {
		return on(wd) && m >= from && m < to
	}
	return (on(wd) && m >= from) || (on(wd-1) && m < to)
}

func (q QuietSched) String() string {
	when := "all day"
	if q.From != "" {
		when = q.From + "–" + q.To
	}
	return daysText(q.Days) + ", " + when
}

func daysText(days []int) string {
	names := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	order := []int{1, 2, 3, 4, 5, 6, 0}
	var parts []string
	for i := 0; i < len(order); {
		if !slices.Contains(days, order[i]) {
			i++
			continue
		}
		j := i
		for j+1 < len(order) && slices.Contains(days, order[j+1]) {
			j++
		}
		switch {
		case j == i:
			parts = append(parts, names[order[i]])
		case j == i+1:
			parts = append(parts, names[order[i]], names[order[j]])
		default:
			parts = append(parts, names[order[i]]+"–"+names[order[j]])
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

func (n *NotifySettings) quietBy(t time.Time) *QuietSched {
	if !n.Quiet {
		return nil
	}
	lt := t.In(n.loc())
	for i := range n.QuietSch {
		if n.QuietSch[i].covers(lt) {
			return &n.QuietSch[i]
		}
	}
	return nil
}

func (n *NotifySettings) inQuiet(t time.Time) bool { return n.quietBy(t) != nil }

func (n *NotifySettings) holds(sev int, t time.Time) bool {
	return n.inQuiet(t) && (sev < sevEmergency || n.QuietAll)
}

func (r *NotifyRule) matchWhy(c *ntfCond, t time.Time, loc *time.Location) (bool, string) {
	if !r.On {
		return false, "the rule is off"
	}
	if !slices.Contains(r.Events, c.Event) {
		return false, "not for this event"
	}
	if c.Sev < r.MinSev {
		return false, "severity " + sevName(c.Sev) + " is below " + sevName(r.MinSev)
	}
	if (len(r.Groups) > 0 || len(r.Devices) > 0) && !slices.Contains(r.Groups, c.GroupID) && !slices.Contains(r.Devices, c.Dev) {
		return false, "the device is not in its groups or devices"
	}
	lt := t.In(loc)
	if len(r.Days) > 0 && !slices.Contains(r.Days, int(lt.Weekday())) {
		return false, "not on " + lt.Weekday().String()
	}
	if r.From != "" && !inWindow(lt.Hour()*60+lt.Minute(), minuteOf(r.From), minuteOf(r.To)) {
		return false, "outside " + r.From + "–" + r.To
	}
	return true, ""
}

func checkNtfyServer(s string) (string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if s == "" {
		return defaultNtfyServer, nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", fmt.Errorf("the server must be an address like https://ntfy.sh")
	}
	return s, nil
}

func checkPublicURL(s string) (string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if s == "" {
		return "", nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", fmt.Errorf("the public address must be like https://coremon.example.org")
	}
	return s, nil
}

func cleanDays(in []int) []int {
	var days []int
	for _, d := range in {
		if d >= 0 && d <= 6 && !slices.Contains(days, d) {
			days = append(days, d)
		}
	}
	slices.Sort(days)
	if len(days) == 7 {
		return nil
	}
	return days
}

func (n *NotifySettings) reportSlot(t time.Time) time.Time {
	lt := t.In(n.loc())
	m := minuteOf(n.ReportAt)
	for i := 0; i < 8; i++ {
		d := lt.AddDate(0, 0, -i)
		slot := time.Date(d.Year(), d.Month(), d.Day(), m/60, m%60, 0, 0, lt.Location())
		if slot.After(lt) || (len(n.RepDays) > 0 && !slices.Contains(n.RepDays, int(slot.Weekday()))) {
			continue
		}
		return slot
	}
	return time.Time{}
}

func countType(ts []*NotifyTarget, typ string) int {
	n := 0
	for _, t := range ts {
		if t.Type == typ {
			n++
		}
	}
	return n
}
