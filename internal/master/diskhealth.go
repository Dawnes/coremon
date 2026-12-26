package master

// Disk health, pools and guest backups: three services an admin can add to a
// device whose agent has something to check. The agent reads the values, and
// only those of services that were added; what they mean is decided here.
// Without an answer (a sleeping disk, a storage that is away) the state is
// unknown, not down.

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"time"

	"coremon/internal/proto"
	"slices"
)

const (
	methodDisks   = "disk_health"
	methodPools   = "pools"
	methodBackups = "guest_backup"

	maxHealthList  = 256
	wornOut        = 90 // percent of an SSD's life used
	backupDays     = 2
	maxBackupDays  = 365
	maxServiceBody = 64 << 10
)

var healthKinds = map[string]struct {
	kind  string
	every int
}{
	methodDisks:   {proto.HealthDisks, 3600},
	methodPools:   {proto.HealthPools, 300},
	methodBackups: {proto.HealthBackups, 3600},
}

type healthFound struct {
	Disks int  `json:"disks"`
	Smart bool `json:"smart"`
	Pools int  `json:"pools"`
}

type svcHealth struct {
	Disks   []proto.DiskHealth  `json:"disks,omitempty"`
	Pools   []proto.PoolHealth  `json:"pools,omitempty"`
	Backups []proto.GuestBackup `json:"backups,omitempty"`
	Stores  []proto.BackupStore `json:"stores,omitempty"`
	First   map[int]int64       `json:"first,omitempty"` // backups: when a guest was first seen, 0: from the start
	Guests  []lastBackup        `json:"guests,omitempty"`
	Items   []healthItem        `json:"items,omitempty"`
}

type healthItem struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Why  string `json:"why"`
	Warn bool   `json:"warn,omitempty"` // worth a look, but not down
}

type lastBackup struct {
	ID    int    `json:"id"`
	At    int64  `json:"at,omitempty"`
	Store string `json:"store,omitempty"`
	State string `json:"state"` // ok, old, none, new, skip or unknown
}

func (sv *Service) isHealth() bool { return healthKinds[sv.Method].kind != "" }

func (h *svcHealth) problems(warn bool) []healthItem {
	var out []healthItem
	if h != nil {
		for _, it := range h.Items {
			if it.Warn == warn {
				out = append(out, it)
			}
		}
	}
	return out
}

func itemText(items []healthItem) string {
	var parts []string
	for _, it := range items {
		parts = append(parts, it.Name+": "+it.Why)
	}
	return strings.Join(parts, "; ")
}

func (s *Server) healthWant(a *Agent) map[string]int64 {
	want := map[string]int64{}
	if agentHasChecks(a) && a.Maint == nil && !s.belowMin(a) {
		for _, sv := range a.Checks.Services {
			if sv.isHealth() && !sv.Paused {
				want[healthKinds[sv.Method].kind] = sv.Asked
			}
		}
	}
	return want
}

func (s *Server) askHealth(a *Agent, sv *Service) {
	sv.Asked = max(time.Now().Unix(), sv.Asked+1)
	s.wake(a.ID)
}

func (s *Server) healthIntake(a *Agent, p *proto.HealthPoll, now time.Time) {
	if p == nil {
		return
	}
	a.Found = &healthFound{Disks: clamp(p.Disks, 0, 9999), Smart: p.Smart, Pools: clamp(p.Pools, 0, 9999)}
	want := s.healthWant(a)
	for i := range p.Reports {
		r := &p.Reports[i]
		if _, ok := want[r.Kind]; !ok || i > len(healthKinds) {
			continue
		}
		at := now.Add(-time.Duration(clamp64(r.AgoMs, 0, 86400000)) * time.Millisecond)
		for _, sv := range a.Checks.Services {
			if sv.isHealth() && healthKinds[sv.Method].kind == r.Kind && !sv.Paused {
				s.healthReport(a, sv, r, at)
			}
		}
	}
}

func (a *Agent) smartHint() bool {
	if a.NoSmartHint || a.Found == nil || a.Found.Disks == 0 || a.Found.Smart {
		return false
	}
	// The check itself says it too.
	return a.Checks == nil || !slices.ContainsFunc(a.Checks.Services, func(sv *Service) bool { return sv.Method == methodDisks })
}

func (s *Server) handleSmartHintHide(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.agentOr404(w, r)
	if a == nil {
		return
	}
	a.NoSmartHint = true
	s.st.markDirty()
	writeJSON(w, map[string]bool{"ok": true})
}

func clamp64(v, lo, hi int64) int64 { return min(max(v, lo), hi) }

func (s *Server) healthReport(a *Agent, sv *Service, r *proto.HealthReport, at time.Time) {
	if r.Error != "" {
		s.healthUnknown(sv, clip(cleanText(r.Error, 300), 200), at)
		return
	}
	old := sv.Health
	h := &svcHealth{}
	switch sv.Method {
	case methodDisks:
		h.Disks = cleanDisks(r.Disks)
		if old != nil {
			for i, d := range h.Disks {
				for _, o := range old.Disks {
					if d.Asleep && o.Name == d.Name {
						o.Asleep = true // what it said when it was awake
						h.Disks[i] = o
					}
				}
			}
		}
	case methodPools:
		h.Pools = cleanPools(r.Pools)
	case methodBackups:
		for _, b := range r.Backups {
			if len(h.Backups) < maxGuests && b.ID > 0 && b.At > 0 {
				h.Backups = append(h.Backups, proto.GuestBackup{ID: b.ID, At: b.At, Store: cleanText(b.Store, 64)})
			}
		}
		for _, st := range r.Stores {
			if len(h.Stores) < maxHealthList {
				h.Stores = append(h.Stores, proto.BackupStore{Name: cleanText(st.Name, 64), Error: clip(cleanText(st.Error, 300), 200)})
			}
		}
		if old != nil {
			h.First, h.Guests = old.First, old.Guests
		}
	}
	sv.Health = h
	s.judgeHealth(a, sv, at)
}

func cleanDisks(list []proto.DiskHealth) []proto.DiskHealth {
	out := []proto.DiskHealth{}
	for _, d := range list {
		if len(out) == maxHealthList {
			break
		}
		d.Name, d.Model, d.Serial, d.Error = cleanText(d.Name, 64), cleanText(d.Model, 80), cleanText(d.Serial, 64), clip(cleanText(d.Error, 300), 200)
		d.Pending, d.Lost, d.Replaced, d.Hours = max(d.Pending, 0), max(d.Lost, 0), max(d.Replaced, 0), max(d.Hours, 0)
		d.Temp = clamp(d.Temp, 0, 200)
		if d.Worn != nil {
			w := clamp(*d.Worn, 0, 255)
			d.Worn = &w
		}
		out = append(out, d)
	}
	return out
}

func cleanPools(list []proto.PoolHealth) []proto.PoolHealth {
	out := []proto.PoolHealth{}
	for _, p := range list {
		if len(out) == maxHealthList {
			break
		}
		c := proto.PoolHealth{Name: cleanText(p.Name, 64), Kind: "zfs", State: cleanText(p.State, 32), Note: clip(cleanText(p.Note, 400), 300)}
		if p.Kind == "raid" {
			c.Kind = "raid"
		}
		for i, x := range p.Problems {
			if i < 20 {
				c.Problems = append(c.Problems, clip(cleanText(x, 300), 200))
			}
		}
		out = append(out, c)
	}
	return out
}

func (s *Server) healthUnknown(sv *Service, why string, at time.Time) {
	sv.Checked, sv.Up, sv.Fails, sv.LastError, sv.Banner, sv.LastCheck = false, false, 0, "", why, at.Unix()
	s.markChecks()
}

func (s *Server) judgeHealth(a *Agent, sv *Service, at time.Time) {
	h := sv.Health
	if h == nil {
		return
	}
	var text, unknown string
	switch sv.Method {
	case methodDisks:
		text, unknown = h.judgeDisks()
	case methodPools:
		text, unknown = h.judgePools()
	case methodBackups:
		text, unknown = h.judgeBackups(a.Guests, sv, at)
	}
	if unknown != "" && len(h.problems(false)) == 0 {
		s.healthUnknown(sv, unknown, at)
		return
	}
	sv.Banner = clip(text, 200)
	s.storeMetric(sv, 0, false, text, itemText(h.problems(false)), at)
}

func diskProblems(d *proto.DiskHealth) (bad, warn []string) {
	if d.Passed != nil && !*d.Passed && d.Critical == 0 {
		bad = append(bad, "the disk reports that it is failing")
	}
	for _, w := range []struct {
		bit  int
		text string
	}{{1, "almost no spare blocks left"}, {2, "the temperature is outside its limits"}, {4, "no longer reliable"},
		{8, "read-only"}, {16, "the backup of its memory failed"}, {32, "its persistent memory is read-only or unreliable"}} {
		if d.Critical&w.bit != 0 {
			bad = append(bad, w.text)
		}
	}
	if n := max(d.Pending, d.Lost); n > 0 {
		bad = append(bad, plural(int(n), "unreadable sector"))
	}
	if d.Replaced > 0 {
		warn = append(warn, plural(int(d.Replaced), "replaced sector"))
	}
	if d.Worn != nil && *d.Worn >= wornOut {
		warn = append(warn, fmt.Sprintf("%d%% of its life used", *d.Worn))
	}
	if d.Error != "" {
		warn = append(warn, "could not be read: "+d.Error)
	}
	return bad, warn
}

func (h *svcHealth) judgeDisks() (text, unknown string) {
	h.Items = nil
	judged, bad, asleep := 0, 0, 0
	for i := range h.Disks {
		d := &h.Disks[i]
		if d.Asleep {
			asleep++
		}
		if d.Passed != nil || d.Critical != 0 || d.Pending+d.Lost > 0 {
			judged++
		}
		key, name := d.Serial, "Disk "+strings.TrimPrefix(d.Name, "/dev/")
		if key == "" {
			key = d.Name
		}
		model := ""
		if d.Model != "" {
			model = ", " + d.Model
		}
		b, w := diskProblems(d)
		if len(b) > 0 {
			bad++
			h.Items = append(h.Items, healthItem{Key: key, Name: name, Why: strings.Join(append(b, w...), ", ") + model})
		} else if len(w) > 0 {
			h.Items = append(h.Items, healthItem{Key: key, Name: name, Why: strings.Join(w, ", ") + model, Warn: true})
		}
	}
	text = plural(judged-bad, "disk") + " healthy"
	if bad > 0 {
		text = fmt.Sprintf("%d of %s failing", bad, plural(judged, "disk"))
	}
	if asleep > 0 {
		text += fmt.Sprintf(", %d asleep", asleep)
	}
	switch {
	case len(h.Disks) == 0:
		unknown = "no disks found that can be checked"
	case judged == 0 && asleep > 0:
		unknown = "the disks are asleep: read once they are awake"
	case judged == 0:
		unknown = "no disk reports its health"
	}
	return text, unknown
}

func (h *svcHealth) judgePools() (text, unknown string) {
	h.Items = nil
	for _, p := range h.Pools {
		why := p.Problems
		if p.Kind == "zfs" && p.State != "ONLINE" {
			why = append([]string{strings.ToLower(p.State)}, why...)
		}
		if len(why) > 0 {
			name := "Pool " + p.Name
			if p.Kind == "raid" {
				name = "RAID " + p.Name
			}
			h.Items = append(h.Items, healthItem{Key: p.Kind + " " + p.Name, Name: name, Why: strings.Join(why, ", ")})
		}
	}
	if len(h.Pools) == 0 {
		return "", "no pools or arrays found"
	}
	if n := len(h.Items); n > 0 {
		return fmt.Sprintf("%d of %s with a problem", n, plural(len(h.Pools), "pool")), ""
	}
	return plural(len(h.Pools), "pool") + " healthy", ""
}

func (sv *Service) backupLimit(guest int) int {
	if n, ok := sv.OwnDays[guest]; ok {
		return n
	}
	return sv.Days
}

func (h *svcHealth) judgeBackups(guests *guestState, sv *Service, at time.Time) (text, unknown string) {
	if guests == nil || guests.Error != "" {
		h.Items = nil
		return "", "the list of guests could not be read"
	}
	last := map[int]proto.GuestBackup{}
	for _, b := range h.Backups {
		last[b.ID] = b
	}
	var away []string
	for _, st := range h.Stores {
		if st.Error != "" {
			away = append(away, st.Name)
		}
	}
	first, start := map[int]int64{}, h.First == nil
	h.Items, h.Guests = nil, []lastBackup{}
	good, open, skipped := 0, 0, 0
	for i := range guests.Guests {
		g := &guests.Guests[i]
		if g.Template {
			continue
		}
		seen, known := h.First[g.ID]
		if !known && !start {
			seen = at.Unix()
		}
		first[g.ID] = seen
		b, limit := last[g.ID], sv.backupLimit(g.ID)
		st := lastBackup{ID: g.ID, At: b.At, Store: b.Store, State: "ok"}
		span := int64(limit) * 86400
		switch {
		case limit == 0:
			st.State = "skip"
			skipped++
		case b.At > 0 && at.Unix()-b.At <= span:
			good++
		case len(away) > 0:
			st.State = "unknown"
			open++
		case b.At > 0:
			st.State = "old"
			h.Items = append(h.Items, healthItem{Key: fmt.Sprint(g.ID), Name: guestSvcName(g), Why: "last backup " + plural(int((at.Unix()-b.At)/86400), "day") + " ago"})
		case seen > 0 && at.Unix()-seen <= span:
			st.State = "new"
			good++
		default:
			st.State = "none"
			h.Items = append(h.Items, healthItem{Key: fmt.Sprint(g.ID), Name: guestSvcName(g), Why: "no backup"})
		}
		h.Guests = append(h.Guests, st)
	}
	h.First = first
	text = plural(good, "guest") + " with a recent backup"
	if n := len(h.Items); n > 0 {
		text = plural(n, "guest") + " without a recent backup"
	}
	if skipped > 0 {
		text += fmt.Sprintf(", %d excluded", skipped)
	}
	if open > 0 {
		return text, fmt.Sprintf("%s cannot be reached: not known for %s", strings.Join(away, ", "), plural(open, "guest"))
	}
	return text, ""
}

// ---- settings ----

func (req *serviceReq) applyHealth(sv *Service) error {
	if req.Preset != nil && *req.Preset != sv.Preset {
		p := presetByKey(*req.Preset)
		if sv.Method != "" || sv.Name != "" || p == nil || healthKinds[p.Method].kind == "" {
			return errors.New("this check cannot be changed into another one")
		}
		sv.Preset, sv.Method, sv.Name = p.Key, p.Method, p.Name
		sv.Readings = 1
		if sv.Method == methodBackups {
			sv.Days = backupDays
		}
	}
	if req.Method != nil && *req.Method != sv.Method {
		return errors.New("this check cannot be changed into another one")
	}
	if req.Name != nil {
		n, err := checkName("service name", *req.Name, maxServiceName)
		if err != nil {
			return err
		}
		if n == "" {
			return errors.New("a service name is required")
		}
		sv.Name = n
	}
	if sv.Method == methodBackups {
		if req.Days != nil {
			sv.Days = *req.Days
		}
		if sv.Days < 1 || sv.Days > maxBackupDays {
			return fmt.Errorf("the days must be 1-%d", maxBackupDays)
		}
		if req.OwnDays != nil {
			if len(*req.OwnDays) > maxGuests {
				return errors.New("too many guests")
			}
			for id, n := range *req.OwnDays {
				if id <= 0 || n < 0 || n > maxBackupDays {
					return fmt.Errorf("the days of a guest must be 0-%d", maxBackupDays)
				}
			}
			sv.OwnDays = maps.Clone(*req.OwnDays)
		}
	}
	sv.Interval, sv.Retries, sv.Timeout = healthKinds[sv.Method].every, 0, 0
	return nil
}

func (s *Server) healthPlace(d *checkDev, sv *Service) (int, error) {
	if d.Agent == nil {
		return http.StatusBadRequest, errors.New("read by an agent: only for devices with an agent")
	}
	for _, x := range d.Services {
		if x.ID != sv.ID && x.Method == sv.Method {
			return http.StatusConflict, errors.New(x.Name + " already watches this")
		}
	}
	f := d.Agent.Found
	if f == nil {
		f = &healthFound{}
	}
	switch {
	case sv.Method == methodDisks && f.Disks == 0:
		return http.StatusConflict, errors.New("the agent finds no disks of its own on this device")
	case sv.Method == methodPools && f.Pools == 0:
		return http.StatusConflict, errors.New("the agent finds no ZFS pools or software RAID on this device")
	case sv.Method == methodBackups && (d.Agent.Facts.Platform == nil || d.Agent.Facts.Platform.ID != "pve"):
		return http.StatusConflict, errors.New("this device is not a Proxmox VE host")
	}
	return 0, nil
}

func (sv *Service) describeHealth() string {
	if sv.Method != methodBackups {
		return sv.Name + map[string]string{methodDisks: " (health of the disks)", methodPools: " (ZFS pools and software RAID)"}[sv.Method]
	}
	d := fmt.Sprintf("%s, too old after %s", sv.Name, plural(sv.Days, "day"))
	own, skip := 0, 0
	for _, n := range sv.OwnDays {
		if n == 0 {
			skip++
		} else {
			own++
		}
	}
	if own > 0 {
		d += fmt.Sprintf(", %s with other days", plural(own, "guest"))
	}
	if skip > 0 {
		d += fmt.Sprintf(", %s excluded", plural(skip, "guest"))
	}
	return d
}

// ---- notifications ----

// addHealth adds the problems of a disk, pool or backup service. A service
// with an unknown state leaves an open incident as it is.
func (c *ntfCond) addHealth(sv *Service, v *serviceView) {
	if !v.Checked {
		c.Known = len(c.Items) > 0
		return
	}
	if v.Up {
		return
	}
	c.Known, c.Down = true, true
	for _, it := range sv.Health.problems(false) {
		c.Items = append(c.Items, ntfItem{ID: sv.ID + ":" + it.Key, Name: it.Name, Why: it.Why})
	}
	if c.Since == 0 || v.Since < c.Since {
		c.Since = v.Since
	}
}

func (c *ntfCond) healthTitle() string {
	switch {
	case c.Event == "storage" && c.Down:
		return c.Name + ": " + plural(len(c.Items), "disk or pool problem")
	case c.Event == "storage":
		return c.Name + ": no disk or pool problems"
	case c.Down:
		return c.Name + ": " + plural(len(c.Items), "guest") + " without a recent backup"
	}
	return c.Name + ": all guests have a recent backup"
}

func (c *ntfCond) healthText(kind string, inc *ntfIncident, remind, since, grp string, down []string) (title, body string, tags []string) {
	list := c.itemList() + "."
	var fresh []string
	for _, it := range c.Items {
		if _, ok := inc.Seen[it.ID]; !ok {
			fresh = append(fresh, it.Name)
		}
	}
	storage := c.Event == "storage"
	if !storage {
		down = []string{"warning"}
	}
	switch {
	case kind == "up" && storage:
		return c.Name + ": no disk or pool problems anymore", "It lasted " + since + "." + grp, []string{"green_circle"}
	case kind == "up":
		return c.Name + ": all guests have a recent backup again", "It lasted " + since + "." + grp, []string{"green_circle"}
	case kind == "remind":
		return c.Name + ": still " + strings.TrimPrefix(c.healthTitle(), c.Name+": "), remind + " " + list + grp, []string{"repeat"}
	case kind == "also" && storage:
		return c.Name + ": also a problem with " + strings.Join(fresh, ", "), list + grp, down
	case kind == "also":
		return c.Name + ": also no recent backup of " + strings.Join(fresh, ", "), list + grp, down
	case len(c.Items) == 1 && storage:
		return c.Name + ": problem with " + c.Items[0].Name, list + grp, down
	case len(c.Items) == 1:
		return c.Name + ": no recent backup of " + c.Items[0].Name, list + grp, down
	}
	return c.healthTitle(), list + grp, down
}
