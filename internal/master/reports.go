package master

// Reporting: daily counters per device, kept 13 months in reports.json (and
// in backups). Per day, in the master's time zone: updates received (package
// versions that newly appear in an update check), updates installed (pending
// package versions that are gone without a newer version of that package in
// their place), reboots (the boot time moved forward) and seconds the device
// was up or down (agent in contact; for agentless devices their ping), the
// outages, its services, failed jobs and what was open that day. Nothing is
// counted as up or down in maintenance. Disk, memory and load are kept only
// for the checks an admin added, and dropped when the check is removed.

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	reportsFileName = "reports.json"
	reportKeepDays  = 397 // 13 months
	reportTick      = time.Minute
	reportEvery     = 5 // ticks between two looks at what is open, and between two saves
	dayLayout       = "2006-01-02"
)

type repDay struct {
	Recv  int   `json:"recv,omitempty"`
	Inst  int   `json:"inst,omitempty"`
	Boots int   `json:"boots,omitempty"`
	Up    int64 `json:"up,omitempty"`   // seconds
	Down  int64 `json:"down,omitempty"` // seconds
	Off   int64 `json:"off,omitempty"`  // seconds, for a device that can be switched off

	Outs    int   `json:"outs,omitempty"`    // outages that began this day
	Long    int64 `json:"long,omitempty"`    // longest outage so far, seconds
	SvcUp   int64 `json:"svc_up,omitempty"`  // all services together, seconds
	SvcDown int64 `json:"svc_dn,omitempty"`  // seconds
	SvcOuts int   `json:"svc_out,omitempty"` // services that went down
	Jobs    int   `json:"jobs,omitempty"`    // failed jobs

	Sec   int   `json:"sec,omitempty"`   // open security updates, last seen this day
	Crit  int   `json:"crit,omitempty"`  // critical vulnerabilities, last seen
	High  int   `json:"high,omitempty"`  // high vulnerabilities, last seen
	Units int   `json:"units,omitempty"` // failed system services, the most this day
	Rbt   bool  `json:"rbt,omitempty"`   // waiting for a reboot, last seen
	Upg   int64 `json:"upg,omitempty"`   // time of the last upgrade

	Vals map[string]*repVal `json:"vals,omitempty"` // by metricKey

	Seen bool                    `json:"seen,omitempty"` // what is open was looked at
	Why  map[string]healthReason `json:"why,omitempty"`  // the worst of the day, by subject (a disk: its metricKey)
}

type repVal struct {
	N    int     `json:"n"`
	Sum  float64 `json:"sum"`
	Max  float64 `json:"max"`
	Last float64 `json:"last"`
}

type repDev struct {
	Days    map[string]*repDay `json:"days"`
	Based   bool               `json:"based,omitempty"`   // an update check has been seen
	Pending []string           `json:"pending,omitempty"` // name + "\x00" + version, from the last update check

	DownSince int64            `json:"down_since,omitempty"`
	RbtSince  int64            `json:"rbt_since,omitempty"` // waiting for a reboot since
	SecSince  map[string]int64 `json:"sec_since,omitempty"` // open security updates: package, first seen
	SvcDown   map[string]bool  `json:"svc_down,omitempty"`  // services down at the last tick
	Keys      map[string]bool  `json:"keys,omitempty"`      // metricKeys with values in Days
}

type repFile struct {
	Devices map[string]*repDev `json:"devices"`
	JobsAt  int64              `json:"jobs_at,omitempty"` // jobs finished up to then are counted
}

type reports struct {
	mu     sync.Mutex
	path   string
	f      repFile
	dirty  bool
	frozen bool // a restore is in progress: the restored file stays
}

func (s *Server) loadReports() {
	r := &s.rep
	r.path = filepath.Join(s.cfg.DataDir, reportsFileName)
	if b, err := os.ReadFile(r.path); err == nil {
		json.Unmarshal(b, &r.f)
	}
	if r.f.Devices == nil {
		r.f.Devices = map[string]*repDev{}
	}
}

// day returns the counters of a device for a day; r.mu is held.
func (r *reports) day(id, day string) *repDay {
	d := r.f.Devices[id]
	if d == nil {
		d = &repDev{Days: map[string]*repDay{}}
		r.f.Devices[id] = d
	}
	if d.Days == nil {
		d.Days = map[string]*repDay{}
	}
	c := d.Days[day]
	if c == nil {
		c = &repDay{}
		d.Days[day] = c
	}
	return c
}

func (s *Server) repDay(t time.Time) string { return t.In(s.zone()).Format(dayLayout) }

// noteUpdates compares an update check with the one before it; st.mu is held.
func (s *Server) noteUpdates(id string, state json.RawMessage, now time.Time) {
	var snap struct {
		Packages []struct {
			Name      string `json:"name"`
			Available string `json:"available"`
		} `json:"packages"`
	}
	if json.Unmarshal(state, &snap) != nil {
		return
	}
	cur := map[string]bool{}
	names := map[string]bool{}
	for _, p := range snap.Packages {
		if p.Name == "" {
			continue
		}
		cur[p.Name+"\x00"+p.Available] = true
		names[p.Name] = true
	}
	day := s.repDay(now)
	r := &s.rep
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.day(id, day)
	d := r.f.Devices[id]
	if d.Based {
		prev := map[string]bool{}
		for _, k := range d.Pending {
			prev[k] = true
			if !cur[k] {
				if name, _, _ := strings.Cut(k, "\x00"); !names[name] {
					c.Inst++
				}
			}
		}
		for k := range cur {
			if !prev[k] {
				c.Recv++
			}
		}
	}
	d.Based = true
	d.Pending = d.Pending[:0]
	for k := range cur {
		d.Pending = append(d.Pending, k)
	}
	sort.Strings(d.Pending)
	r.dirty = true
}

// noteReboot: st.mu is held.
func (s *Server) noteReboot(id string, now time.Time) {
	day := s.repDay(now)
	r := &s.rep
	r.mu.Lock()
	r.day(id, day).Boots++
	r.dirty = true
	r.mu.Unlock()
}

func (r *reports) save(now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.dirty || r.frozen {
		return
	}
	cut := now.AddDate(0, 0, -reportKeepDays).Format(dayLayout)
	for _, d := range r.f.Devices {
		for k := range d.Days {
			if k < cut {
				delete(d.Days, k)
			}
		}
	}
	b, err := json.Marshal(r.f)
	if err == nil && writeAtomic(r.path, b) == nil {
		r.dirty = false
	}
}

func (s *Server) reportsLoop(stop <-chan struct{}) {
	t := time.NewTicker(reportTick)
	defer t.Stop()
	start := time.Now()
	for n := 0; ; n++ {
		select {
		case <-stop:
			s.rep.save(time.Now())
			return
		case now := <-t.C:
			// Just after a start the agents still have to reconnect.
			if now.Sub(start) > notifyGrace {
				s.tickUptime(now, int64(reportTick/time.Second))
			}
			s.tickJobs(now)
			s.pruneReports()
			if n%reportEvery == 0 {
				s.captureOpen(now)
				s.rep.save(now)
			}
		}
	}
}

// ---- Reporting → Top lists ----

type topRow struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Group   string `json:"group"`
	Agent   bool   `json:"agent"`
	HasData bool   `json:"has_data"`
	CanOff  bool   `json:"can_be_off,omitempty"`
	topSums
	SecDays int `json:"sec_days"` // days with security updates open
}

type topSums struct {
	Day     string `json:"day,omitempty"`
	Recv    int    `json:"recv"`
	Inst    int    `json:"inst"`
	Boots   int    `json:"boots"`
	Up      int64  `json:"up"`
	Down    int64  `json:"down"`
	On      int64  `json:"on"`  // instead of up and down, for a
	Off     int64  `json:"off"` // device that can be switched off
	Outs    int    `json:"outs"`
	Long    int64  `json:"long"`
	SvcUp   int64  `json:"svc_up"`
	SvcDown int64  `json:"svc_down"`
	SvcOuts int    `json:"svc_outs"`
	Jobs    int    `json:"jobs"`
}

// usage: the day of a device that can be switched off. Time on is no uptime,
// and time off no outage, also from before it was marked.
func (c *repDay) usage() (on, off int64) { return c.Up, c.Off + c.Down }

func (t *topSums) add(c *repDay, canBeOff bool) {
	t.Recv += c.Recv
	t.Inst += c.Inst
	t.Boots += c.Boots
	t.Jobs += c.Jobs
	if canBeOff {
		on, off := c.usage()
		t.On, t.Off = t.On+on, t.Off+off
		return
	}
	t.Up += c.Up
	t.Down += c.Down
	t.Outs += c.Outs
	t.Long = max(t.Long, c.Long)
	t.SvcUp += c.SvcUp
	t.SvcDown += c.SvcDown
	t.SvcOuts += c.SvcOuts
}

// reportPeriod turns a named period into first and last day; today is in the
// master's time zone. Weeks start on Monday.
func reportPeriod(name string, today time.Time) (time.Time, time.Time, bool) {
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	switch name {
	case "last7":
		return today.AddDate(0, 0, -6), today, true
	case "last30":
		return today.AddDate(0, 0, -29), today, true
	case "week":
		return monday, today, true
	case "lastweek":
		return monday.AddDate(0, 0, -7), monday.AddDate(0, 0, -1), true
	case "month":
		return first, today, true
	case "lastmonth":
		return first.AddDate(0, -1, 0), first.AddDate(0, 0, -1), true
	}
	return time.Time{}, time.Time{}, false
}

// reportRange reads the period of a request; on an error it has answered.
func (s *Server) reportRange(w http.ResponseWriter, r *http.Request) (from, to time.Time, ok bool) {
	s.st.mu.Lock()
	today, _ := time.Parse(dayLayout, s.repDay(time.Now()))
	s.st.mu.Unlock()
	q := r.URL.Query()
	if from, to, ok = reportPeriod(q.Get("period"), today); ok {
		return from, to, true
	}
	from, err1 := time.Parse(dayLayout, q.Get("from"))
	to, err2 := time.Parse(dayLayout, q.Get("to"))
	if err1 != nil || err2 != nil || to.Before(from) || to.Sub(from) > reportKeepDays*24*time.Hour {
		http.Error(w, "choose a period of at most 13 months", http.StatusBadRequest)
		return from, to, false
	}
	return from, to, true
}

func (s *Server) handleTopLists(w http.ResponseWriter, r *http.Request) {
	from, to, ok := s.reportRange(w, r)
	if !ok {
		return
	}
	s.st.mu.Lock()
	gname := map[string]string{}
	for _, g := range s.st.st.Groups {
		gname[g.ID] = g.Name
	}
	rows := []topRow{}
	for _, a := range s.st.st.Agents {
		if a.Status != StatusPending {
			rows = append(rows, topRow{ID: a.ID, Name: a.Name, Group: gname[a.GroupID], Agent: true, CanOff: a.CanBeOff})
		}
	}
	for _, l := range s.st.st.Locals {
		rows = append(rows, topRow{ID: l.ID, Name: l.Name, Group: gname[l.GroupID], CanOff: l.CanBeOff})
	}
	s.st.mu.Unlock()
	days := []*topSums{}
	byDay := map[string]*topSums{}
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		x := &topSums{Day: d.Format(dayLayout)}
		days, byDay[x.Day] = append(days, x), x
	}
	s.rep.mu.Lock()
	for i := range rows {
		d := s.rep.f.Devices[rows[i].ID]
		if d == nil {
			continue
		}
		for k, c := range d.Days {
			x := byDay[k]
			if x == nil {
				continue
			}
			x.add(c, rows[i].CanOff)
			rows[i].HasData = true
			rows[i].add(c, rows[i].CanOff)
			if c.Sec > 0 {
				rows[i].SecDays++
			}
		}
	}
	s.rep.mu.Unlock()
	sort.Slice(rows, func(i, j int) bool { return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name) })
	writeJSON(w, map[string]any{"rows": rows, "days": days, "from": from.Format(dayLayout), "to": to.Format(dayLayout)})
}
