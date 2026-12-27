package master

// Reporting → Health: how the devices did over time. Per device a colour per
// day with its reasons, for all devices together what was open, and when the
// watched disks are full. Built on the daily counters (reports.go).
// Lock order: st.mu, rep.mu.

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"coremon/internal/proto"
)

const (
	openAmberSec  = 7 * daySec // security updates or a reboot waiting
	openRedSec    = 30 * daySec
	diskAmberPct  = 80
	diskRedPct    = 90
	fullAmberDays = 30
	fullRedDays   = 7
	outsRed       = 5    // outages in a day
	downRedSec    = 3600 // downtime in a day
	trendDays     = 30
	trendMinDays  = 7
)

// dev returns a device's counters; r.mu is held.
func (r *reports) dev(id string) *repDev {
	d := r.f.Devices[id]
	if d == nil {
		d = &repDev{Days: map[string]*repDay{}}
		r.f.Devices[id] = d
	}
	return d
}

// ---- disk, memory and load: only the checks an admin added ----

func metricKey(sv *Service) string {
	if sv.Method == metricDisk {
		return metricDisk + ":" + sv.Mount
	}
	if sv.Method == metricLoad && !sv.perCore() {
		return loadCPU
	}
	return sv.Method
}

// noteMetric keeps a reading of an added check; st.mu is held.
func (s *Server) noteMetric(id string, sv *Service, m *proto.MetricSample, at time.Time) {
	x := *sv
	if x.LimitKind == diskFree {
		x.LimitKind = diskUsed // always percent in the reports
	}
	v, has, _, _ := x.reading(m)
	if !has {
		return
	}
	day, key := s.repDay(at), metricKey(sv)
	r := &s.rep
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.day(id, day)
	if c.Vals == nil {
		c.Vals = map[string]*repVal{}
	}
	rv := c.Vals[key]
	if rv == nil {
		rv = &repVal{}
		c.Vals[key] = rv
	}
	rv.N++
	rv.Sum = round2(rv.Sum + v)
	rv.Max = math.Max(rv.Max, v)
	rv.Last = v
	d := r.f.Devices[id]
	if d.Keys == nil {
		d.Keys = map[string]bool{}
	}
	d.Keys[key] = true
	r.dirty = true
}

// pruneReports drops deleted devices, and the readings of removed checks.
func (s *Server) pruneReports() {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	r := &s.rep
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, d := range r.f.Devices {
		a := s.st.st.Agents[id]
		if a == nil && s.st.st.Locals[id] == nil {
			delete(r.f.Devices, id)
			r.dirty = true
			continue
		}
		if len(d.Keys) == 0 {
			continue
		}
		keep := map[string]bool{}
		if a != nil && a.Checks != nil {
			for _, sv := range a.Checks.Services {
				if sv.byAgent() {
					keep[metricKey(sv)] = true
				}
			}
		}
		for key := range d.Keys {
			if keep[key] {
				continue
			}
			for _, c := range d.Days {
				delete(c.Vals, key)
				delete(c.Why, key)
			}
			delete(d.Keys, key)
			r.dirty = true
		}
	}
}

// ---- every minute ----

// tickUptime adds the time since the last tick to every device and its
// services, as up or down.
func (s *Server) tickUptime(now time.Time, secs int64) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	t, day := now.Unix(), s.repDay(now)
	r := &s.rep
	r.mu.Lock()
	defer r.mu.Unlock()
	mark := func(id string, maint, canBeOff, known, up bool, since int64, ch *Checks) {
		if maint {
			if d := r.f.Devices[id]; d != nil {
				d.DownSince, d.SvcDown = 0, nil
			}
			return
		}
		d := r.dev(id)
		if known {
			c := r.day(id, day)
			r.dirty = true
			if canBeOff && !up {
				c.Off += secs
				d.DownSince = 0
			} else if up {
				c.Up += secs
				d.DownSince = 0
			} else {
				c.Down += secs
				if d.DownSince == 0 {
					if since <= 0 || since > t {
						since = t
					}
					d.DownSince = since
					c.Outs++
				}
				c.Long = max(c.Long, t-d.DownSince)
			}
		}
		if canBeOff {
			d.SvcDown = nil
		}
		if ch == nil || canBeOff {
			return
		}
		was := d.SvcDown
		d.SvcDown = nil
		for _, sv := range ch.Services {
			if sv.Paused || !sv.Checked || sv.isMetric() || sv.isOSSupport() || sv.isHealth() || (sv.isGuest() && !up) {
				continue
			}
			c := r.day(id, day)
			r.dirty = true
			if sv.Up {
				c.SvcUp += secs
				continue
			}
			c.SvcDown += secs
			if !was[sv.ID] {
				c.SvcOuts++
			}
			if d.SvcDown == nil {
				d.SvcDown = map[string]bool{}
			}
			d.SvcDown[sv.ID] = true
		}
	}
	for _, a := range s.st.st.Agents {
		if a.Status != StatusPending && !a.Removing {
			mark(a.ID, a.Maint != nil, a.CanBeOff, true, s.online(a, t), a.LastSeen, a.Checks)
		}
	}
	for _, l := range s.st.st.Locals {
		mark(l.ID, l.Maint != nil, l.CanBeOff, l.pinging() && l.Checked, l.Up, l.Since, &l.Checks)
	}
}

func reportedJob(j *Job) bool { return j.Type == proto.CmdAction || j.Type == proto.CmdCoreUpdate }

func jobFailed(j *Job) bool { return j.Status == JobFailed || j.Status == JobTimeout }

// tickJobs counts the jobs that failed since the last tick.
func (s *Server) tickJobs(now time.Time) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	r := &s.rep
	r.mu.Lock()
	defer r.mu.Unlock()
	from, to := r.f.JobsAt, now.Unix()-1 // this second is not over yet
	r.f.JobsAt = to
	if from == 0 {
		return
	}
	for _, j := range s.st.st.Jobs {
		if reportedJob(j) && jobFailed(j) && j.Finished > from && j.Finished <= to && s.st.st.Agents[j.AgentID] != nil {
			r.day(j.AgentID, s.repDay(time.Unix(j.Finished, 0))).Jobs++
			r.dirty = true
		}
	}
}

// ---- what is open on a device ----

type openNow struct {
	updates bool // an update check is known
	sec     []string
	reboot  bool
	vulns   bool // vulnerabilities are known
	crit    int
	high    int
	units   int
	upgrade int64
}

// openOf: st.mu is held.
func (s *Server) openOf(a *Agent) openNow {
	var o openNow
	if s.belowMin(a) {
		return o
	}
	v := s.vulnsFor(a, true)
	if v != nil && v.Status == "checked" {
		o.vulns = true
		seen := map[string]bool{}
		for _, av := range v.Apps {
			for _, c := range av.CVEs {
				if c.Minor || c.Accepted != nil || seen[c.ID] {
					continue
				}
				seen[c.ID] = true
				switch c.Level {
				case 4:
					o.crit++
				case 3:
					o.high++
				}
			}
		}
	}
	var u struct {
		updatesSummary
		Packages []struct {
			Name     string `json:"name"`
			Security bool   `json:"security"`
		} `json:"packages"`
	}
	if raw, ok := a.State["updates"]; ok && json.Unmarshal(raw, &u) == nil && u.CheckedAt > 0 {
		o.updates, o.reboot = true, u.RebootRequired
		if u.SecurityFromCVE {
			if v != nil {
				for p, ids := range v.UpdateFixes {
					if slices.ContainsFunc(ids, func(id string) bool { return s.st.st.AcceptedCVEs[id] == nil }) {
						o.sec = append(o.sec, p)
					}
				}
			}
		} else {
			for _, p := range u.Packages {
				if p.Security {
					o.sec = append(o.sec, p.Name)
				}
			}
		}
	}
	if h := a.Facts.Health; h != nil {
		ignored := 0
		for _, x := range h.Failed {
			if slices.Contains(a.IgnoredUnits, x) {
				ignored++
			}
		}
		o.units = max(h.FailedCount-ignored, 0)
		if h.LastUpgrade != nil {
			o.upgrade = h.LastUpgrade.Time
		}
	}
	return o
}

// captureOpen writes what is open now into today's counters.
func (s *Server) captureOpen(now time.Time) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	t, day := now.Unix(), s.repDay(now)
	r := &s.rep
	for _, a := range s.st.st.Agents {
		if a.Status == StatusPending || a.Removing || !s.online(a, t) {
			continue
		}
		o := s.openOf(a)
		r.mu.Lock()
		c, d := r.day(a.ID, day), r.f.Devices[a.ID]
		if o.updates {
			c.Sec = len(o.sec)
			since := map[string]int64{}
			for _, p := range o.sec {
				if since[p] = d.SecSince[p]; since[p] == 0 {
					since[p] = t
				}
			}
			d.SecSince = since
			c.Rbt = o.reboot
			if !o.reboot {
				d.RbtSince = 0
			} else if d.RbtSince == 0 {
				d.RbtSince = t
			}
		}
		if o.vulns {
			c.Crit, c.High = o.crit, o.high
		}
		c.Units = max(c.Units, o.units)
		c.Upg = o.upgrade
		if a.Maint == nil && !s.belowMin(a) {
			c.Seen = true
			c.judge(o, d, metricKeys(a), t, day)
		}
		r.dirty = true
		r.mu.Unlock()
	}
}

// ---- the colour of a day ----

const (
	levelRed   = "red"
	levelAmber = "amber"
)

type healthReason struct {
	Level string `json:"level"` // levelRed or levelAmber
	Text  string `json:"text"`
}

// note keeps the worst of the day per subject, with its latest text.
func (c *repDay) note(subject, level, format string, args ...any) {
	if level == "" || (c.Why[subject].Level == levelRed && level != levelRed) {
		return
	}
	if c.Why == nil {
		c.Why = map[string]healthReason{}
	}
	c.Why[subject] = healthReason{level, fmt.Sprintf(format, args...)}
}

func ageLevel(age int64) string {
	switch {
	case age > openRedSec:
		return levelRed
	case age > openAmberSec:
		return levelAmber
	}
	return ""
}

func vulnText(n int, level string) string {
	if n == 1 {
		return "1 " + level + " vulnerability"
	}
	return fmt.Sprintf("%d %s vulnerabilities", n, level)
}

// judge notes what is open too long now; outages, failed services and failed
// jobs follow from the day's own counters (reasons).
func (c *repDay) judge(o openNow, d *repDev, keys []string, now int64, day string) {
	oldest := now
	for _, p := range o.sec {
		if x := d.SecSince[p]; x > 0 {
			oldest = min(oldest, x)
		}
	}
	c.note("security", ageLevel(now-oldest), "Security updates open for %s", plural(int((now-oldest)/daySec), "day"))
	if o.reboot && d.RbtSince > 0 {
		age := now - d.RbtSince
		c.note("reboot", ageLevel(age), "Waiting for a reboot for %s", plural(int(age/daySec), "day"))
	}
	if o.crit > 0 {
		c.note("vulns", levelRed, "%s", vulnText(o.crit, "critical"))
	} else if o.high > 0 {
		c.note("vulns", levelAmber, "%s", vulnText(o.high, "high"))
	}
	today, _ := time.Parse(dayLayout, day)
	for _, key := range keys {
		mount, isDisk := strings.CutPrefix(key, metricDisk+":")
		if !isDisk || c.Vals[key] == nil {
			continue
		}
		last, full, _ := d.disk(key, today)
		level := ""
		switch {
		case last > diskRedPct || (full > 0 && full <= fullRedDays):
			level = levelRed
		case last > diskAmberPct || (full > 0 && full <= fullAmberDays):
			level = levelAmber
		}
		txt := fmt.Sprintf("Disk %s %.0f%% full", mount, last)
		if full > 0 && full <= fullAmberDays {
			txt += ", completely in about " + plural(full, "day")
		}
		c.note(key, level, "%s", txt)
	}
}

// reasons of a day, the red ones first.
func (c *repDay) reasons() []healthReason {
	out := []healthReason{}
	add := func(red bool, text string) {
		out = append(out, healthReason{map[bool]string{true: levelRed, false: levelAmber}[red], text})
	}
	if c.Down > 0 {
		txt := "Down for " + spanText(c.Down)
		if c.Outs > 1 {
			txt += " in " + plural(c.Outs, "outage")
		}
		add(c.Down >= downRedSec || c.Outs >= outsRed, txt)
	}
	if c.Units > 0 {
		add(false, plural(c.Units, "system service")+" failed")
	}
	if c.Jobs > 0 {
		add(false, plural(c.Jobs, "job")+" failed")
	}
	subjects := []string{}
	for k := range c.Why {
		subjects = append(subjects, k)
	}
	sort.Strings(subjects)
	for _, k := range subjects {
		out = append(out, c.Why[k])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Level == levelRed && out[j].Level != levelRed })
	return out
}

func metricKeys(a *Agent) []string {
	var keys []string
	if a.Checks != nil {
		for _, sv := range a.Checks.Services {
			if sv.byAgent() {
				keys = append(keys, metricKey(sv))
			}
		}
	}
	sort.Strings(keys)
	return keys
}

// fullIn estimates in how many days a disk is full, from the use at the end
// of each day (x: day number); 0 when it is not growing or too little is known.
func fullIn(x, y []float64) int {
	n := float64(len(x))
	if len(x) < 2 || x[len(x)-1]-x[0] < trendMinDays-1 {
		return 0
	}
	var sx, sy, sxx, sxy float64
	for i := range x {
		sx, sy, sxx, sxy = sx+x[i], sy+y[i], sxx+x[i]*x[i], sxy+x[i]*y[i]
	}
	slope := (n*sxy - sx*sy) / (n*sxx - sx*sx)
	if slope*(x[len(x)-1]-x[0]) < 1 { // less than 1% in all: noise
		return 0
	}
	days := math.Ceil((100 - y[len(y)-1]) / slope)
	if days > 365 {
		return 0
	}
	return max(int(days), 1)
}

// disk: how full it was last, in how many days it is full (0: not expected),
// and its use at the end of each of the last trendDays days.
func (d *repDev) disk(key string, today time.Time) (last float64, full int, use []float64) {
	var x []float64
	for i := trendDays - 1; i >= 0; i-- {
		c := d.Days[today.AddDate(0, 0, -i).Format(dayLayout)]
		if c == nil || c.Vals[key] == nil {
			continue
		}
		last = c.Vals[key].Last
		use, x = append(use, last), append(x, float64(-i))
	}
	return last, fullIn(x, use), use
}

// ---- the page ----

type healthRow struct {
	ID    string                    `json:"id"`
	Name  string                    `json:"name"`
	Group string                    `json:"group"`
	Days  string                    `json:"days"` // per day "r", "a", "g", "o" (off) or "-" (no data)
	Why   map[string][]healthReason `json:"why"`
}

type healthTrend struct {
	Day    string `json:"day"`
	Sec    int    `json:"sec"`
	Crit   int    `json:"crit"`
	Reboot int    `json:"reboot"`
}

type healthDisk struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Mount  string    `json:"mount"`
	Last   float64   `json:"last"`
	FullIn int       `json:"full_in,omitempty"`
	Known  bool      `json:"known"` // enough days for a forecast
	Days   []float64 `json:"days"`
}

// healthUse is an added memory or load check over the period.
type healthUse struct {
	Unit  string        `json:"unit"`
	Limit float64       `json:"limit"`
	Avg   float64       `json:"avg"`
	Max   float64       `json:"max"`
	Days  []healthUseAt `json:"days"` // only days with readings
}

type healthUseAt struct {
	Day string  `json:"day"`
	Avg float64 `json:"avg"`
	Max float64 `json:"max"`
}

type healthLoad struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Memory *healthUse `json:"memory,omitempty"`
	Load   *healthUse `json:"load,omitempty"`
}

// near: how close the average is to the limit, of the check that is closest.
func (l healthLoad) near() float64 {
	n := 0.0
	for _, u := range []*healthUse{l.Memory, l.Load} {
		if u != nil && u.Limit > 0 {
			n = max(n, u.Avg/u.Limit)
		}
	}
	return n
}

func (d *repDev) use(sv *Service, days []string) *healthUse {
	u, sum, n := &healthUse{Unit: sv.metricUnit(), Limit: sv.Limit, Days: []healthUseAt{}}, 0.0, 0
	key := metricKey(sv)
	for _, k := range days {
		c := d.Days[k]
		if c == nil || c.Vals[key] == nil || c.Vals[key].N == 0 {
			continue
		}
		v := c.Vals[key]
		u.Days = append(u.Days, healthUseAt{Day: k, Avg: round2(v.Sum / float64(v.N)), Max: v.Max})
		u.Max = max(u.Max, v.Max)
		sum, n = sum+v.Sum, n+v.N
	}
	if n > 0 {
		u.Avg = round2(sum / float64(n))
	}
	return u
}

type healthReport struct {
	From   string        `json:"from"`
	To     string        `json:"to"`
	Rows   []*healthRow  `json:"rows"`
	Trends []healthTrend `json:"trends"` // from the first day with data
	Disks  []healthDisk  `json:"disks"`
	Loads  []healthLoad  `json:"loads"`
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	from, to, ok := s.reportRange(w, r)
	if !ok {
		return
	}
	s.st.mu.Lock()
	rep := s.healthOver(from, to, time.Now())
	s.st.mu.Unlock()
	writeJSON(w, rep)
}

func (c *repDay) open() bool {
	return c.Seen || c.Rbt || c.Sec+c.Crit+c.High+c.Units > 0 || c.Upg > 0
}

// healthOver: st.mu is held.
func (s *Server) healthOver(from, to, now time.Time) *healthReport {
	today, _ := time.Parse(dayLayout, s.repDay(now))
	if to.After(today) {
		to = today
	}
	rep := &healthReport{From: from.Format(dayLayout), To: to.Format(dayLayout), Rows: []*healthRow{}, Trends: []healthTrend{}, Disks: []healthDisk{}, Loads: []healthLoad{}}
	days := []string{}
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		days = append(days, d.Format(dayLayout))
	}
	gname := map[string]string{}
	for _, g := range s.st.st.Groups {
		gname[g.ID] = g.Name
	}
	sums, first := make([]healthTrend, len(days)), len(days)
	s.rep.mu.Lock()
	defer s.rep.mu.Unlock()
	row := func(id, name, gid string, agent, canBeOff bool) *repDev {
		d := s.rep.f.Devices[id]
		if d == nil {
			d = &repDev{}
		}
		h := &healthRow{ID: id, Name: name, Group: gname[gid], Why: map[string][]healthReason{}}
		rep.Rows = append(rep.Rows, h)
		b := make([]byte, len(days))
		// A device that was not seen on a day still has what it had before.
		var had *repDay
		if len(days) > 0 {
			last := ""
			for k, c := range d.Days {
				if k < days[0] && k > last && c.open() {
					last, had = k, c
				}
			}
		}
		for i, k := range days {
			c := d.Days[k]
			b[i] = '-'
			if c != nil {
				if canBeOff {
					if on, off := c.usage(); on > 0 {
						b[i] = 'g'
					} else if off > 0 {
						b[i] = 'o'
					}
					continue
				}
				if why := c.reasons(); len(why) > 0 {
					b[i], h.Why[k] = why[0].Level[0], why
				} else if c.Seen || (!agent && c.Up > 0) {
					b[i] = 'g'
				}
				if c.open() {
					had = c
				}
			}
			if had != nil && !canBeOff {
				first = min(first, i)
				sums[i].Sec += had.Sec
				sums[i].Crit += had.Crit
				if had.Rbt {
					sums[i].Reboot++
				}
			}
		}
		h.Days = string(b)
		return d
	}
	for _, a := range s.st.st.Agents {
		if a.Status == StatusPending || a.Removing {
			continue
		}
		d := row(a.ID, a.Name, a.GroupID, true, a.CanBeOff)
		use := healthLoad{ID: a.ID, Name: a.Name}
		if a.Checks != nil {
			for _, sv := range a.Checks.Services {
				switch sv.Method {
				case metricMem:
					use.Memory = d.use(sv, days)
				case metricLoad:
					use.Load = d.use(sv, days)
				}
			}
		}
		if use.Memory != nil || use.Load != nil {
			rep.Loads = append(rep.Loads, use)
		}
		for _, key := range metricKeys(a) {
			mount, isDisk := strings.CutPrefix(key, metricDisk+":")
			if !isDisk {
				continue
			}
			if last, full, use := d.disk(key, today); len(use) > 0 {
				rep.Disks = append(rep.Disks, healthDisk{ID: a.ID, Name: a.Name, Mount: mount, Last: last, FullIn: full, Known: len(use) >= trendMinDays, Days: use})
			}
		}
	}
	for _, l := range s.st.st.Locals {
		row(l.ID, l.Name, l.GroupID, false, l.CanBeOff)
	}
	for i := first; i < len(days); i++ {
		sums[i].Day = days[i]
		rep.Trends = append(rep.Trends, sums[i])
	}
	weight := func(h *healthRow) int { return strings.Count(h.Days, "r")*1000 + strings.Count(h.Days, "a") }
	sort.Slice(rep.Rows, func(i, j int) bool {
		if a, b := weight(rep.Rows[i]), weight(rep.Rows[j]); a != b {
			return a > b
		}
		return strings.ToLower(rep.Rows[i].Name) < strings.ToLower(rep.Rows[j].Name)
	})
	sort.Slice(rep.Loads, func(i, j int) bool {
		if a, b := rep.Loads[i].near(), rep.Loads[j].near(); a != b {
			return a > b
		}
		return strings.ToLower(rep.Loads[i].Name) < strings.ToLower(rep.Loads[j].Name)
	})
	sort.Slice(rep.Disks, func(i, j int) bool {
		a, b := rep.Disks[i], rep.Disks[j]
		if a.FullIn != b.FullIn {
			return b.FullIn == 0 || (a.FullIn != 0 && a.FullIn < b.FullIn)
		}
		if a.Last != b.Last {
			return a.Last > b.Last
		}
		return a.Name+a.Mount < b.Name+b.Mount
	})
	return rep
}
