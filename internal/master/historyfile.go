package master

// Check history beyond the last days: the ping and service history of every
// device, kept for 7-90 days (Settings → History & display).
//
// The recent slots live on the devices (and in checks.dat) as before, but
// for three days instead of one. Once a day is final (24 hours after it
// ended: remote probes and agents send results up to 24 hours late) it is
// written to history/<YYYY-MM-DD>/<device>.dat, one file per device, and
// taken out of memory. Such a file is written once and never changed; a
// ".done" file marks a day as complete. Days are UTC days. The files are not
// in backups. A damaged file only loses that device's day.
//
// The website asks for a time window (GET /api/ui/history/{id}); the master
// combines the slots into buckets of at least one pixel, so a graph never
// gets more points than it can show, and zooming in brings back every slot.

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"
)

const (
	daySec               = 86400
	histKeep             = 3 * daySec // slots kept in memory; older days are in the day files
	historyDirName       = "history"
	dayDoneName          = ".done"
	defaultCheckHistDays = 7
	minCheckHistDays     = 7
	maxCheckHistDays     = 90
	minHistWindow        = 3600 // the shortest zoomed-in window: one hour
)

var histIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// histSeries: the slots of one check (the ping or a service).
type histSeries struct {
	Hist []histSlot `json:"hist,omitempty"`
	RTT  []rttSlot  `json:"rtt,omitempty"`
	Vals []valSlot  `json:"vals,omitempty"`
}

func (h *histSeries) empty() bool { return len(h.Hist) == 0 && len(h.RTT) == 0 && len(h.Vals) == 0 }

// dayFile: one device's history of one day.
type dayFile struct {
	Day      string                 `json:"day"`
	Ping     histSeries             `json:"ping"`
	Services map[string]*histSeries `json:"services,omitempty"`
}

func dayOf(t int64) int64 { return t / daySec }

func dayName(d int64) string { return time.Unix(d*daySec, 0).UTC().Format("2006-01-02") }

func parseDayName(s string) (int64, bool) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return 0, false
	}
	return t.Unix() / daySec, true
}

func (s *Server) historyDir() string    { return filepath.Join(s.cfg.DataDir, historyDirName) }
func (s *Server) dayDir(d int64) string { return filepath.Join(s.historyDir(), dayName(d)) }

func (s *Server) dayDone(d int64) bool {
	_, err := os.Stat(filepath.Join(s.dayDir(d), dayDoneName))
	return err == nil
}

// splitDays: the slots whose day take returns true for, and the rest.
func splitDays[T any](xs []T, at func(T) int64, take func(int64) bool) (taken, rest []T) {
	for _, x := range xs {
		if take(dayOf(at(x))) {
			taken = append(taken, x)
		} else {
			rest = append(rest, x)
		}
	}
	return taken, rest
}

func histT(h histSlot) int64 { return h.T }
func rttT(r rttSlot) int64   { return r.T }
func valT(v valSlot) int64   { return v.T }

// archiveHistory writes every final day still in memory to its day files and
// then takes it out of memory. Safe to run often: a day already written is
// only taken out of memory.
func (s *Server) archiveHistory(now time.Time) {
	last := dayOf(now.Unix()) - 2 // the newest final day
	final := func(d int64) bool { return d <= last }
	s.histMu.Lock()
	defer s.histMu.Unlock()

	// Collect the final days, per day and device (copies: written without the lock).
	s.st.mu.Lock()
	if s.st.frozen {
		s.st.mu.Unlock()
		return
	}
	days := map[int64]map[string]*dayFile{}
	file := func(d int64, id string) *dayFile {
		if days[d] == nil {
			days[d] = map[string]*dayFile{}
		}
		f := days[d][id]
		if f == nil {
			f = &dayFile{Day: dayName(d), Services: map[string]*histSeries{}}
			days[d][id] = f
		}
		return f
	}
	for _, dev := range s.checkDevs() {
		h, _ := splitDays(dev.Hist, histT, final)
		for _, x := range h {
			f := file(dayOf(x.T), dev.ID)
			f.Ping.Hist = append(f.Ping.Hist, x)
		}
		r, _ := splitDays(dev.RTT, rttT, final)
		for _, x := range r {
			f := file(dayOf(x.T), dev.ID)
			f.Ping.RTT = append(f.Ping.RTT, x)
		}
		for _, sv := range dev.Services {
			sh, _ := splitDays(sv.Hist, histT, final)
			for _, x := range sh {
				f := file(dayOf(x.T), dev.ID)
				if f.Services[sv.ID] == nil {
					f.Services[sv.ID] = &histSeries{}
				}
				f.Services[sv.ID].Hist = append(f.Services[sv.ID].Hist, x)
			}
			sv2, _ := splitDays(sv.Vals, valT, final)
			for _, x := range sv2 {
				f := file(dayOf(x.T), dev.ID)
				if f.Services[sv.ID] == nil {
					f.Services[sv.ID] = &histSeries{}
				}
				f.Services[sv.ID].Vals = append(f.Services[sv.ID].Vals, x)
			}
		}
	}
	s.st.mu.Unlock()
	if len(days) == 0 {
		return
	}

	// Write, oldest day first; a day that fails stays in memory (tried again next minute).
	order := make([]int64, 0, len(days))
	for d := range days {
		order = append(order, d)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	written := map[int64]bool{}
	for _, d := range order {
		if s.dayDone(d) {
			written[d] = true // written before; only still in memory
			continue
		}
		if err := s.writeDay(d, days[d]); err != nil {
			log.Printf("check history: cannot write %s: %v (kept in memory, tried again)", dayName(d), err)
			break
		}
		written[d] = true
	}

	// Take the written days out of memory.
	gone := func(d int64) bool { return written[d] }
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	changed := false
	for _, dev := range s.checkDevs() {
		var t1, t2 []histSlot
		var t3 []rttSlot
		if t1, dev.Hist = splitDays(dev.Hist, histT, gone); len(t1) > 0 {
			changed = true
		}
		if t3, dev.RTT = splitDays(dev.RTT, rttT, gone); len(t3) > 0 {
			changed = true
		}
		for _, sv := range dev.Services {
			var t4 []valSlot
			if t2, sv.Hist = splitDays(sv.Hist, histT, gone); len(t2) > 0 {
				changed = true
			}
			if t4, sv.Vals = splitDays(sv.Vals, valT, gone); len(t4) > 0 {
				changed = true
			}
		}
	}
	if changed {
		s.markChecks()
	}
}

// writeDay writes the files of one day, then marks it complete.
func (s *Server) writeDay(d int64, devs map[string]*dayFile) error {
	dir := s.dayDir(d)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for id, f := range devs {
		if !histIDRe.MatchString(id) {
			continue
		}
		for k, sv := range f.Services {
			if sv.empty() {
				delete(f.Services, k)
			}
		}
		js, err := json.Marshal(f)
		if err != nil {
			return err
		}
		b, err := encodeState(js)
		if err != nil {
			return err
		}
		if err := writeAtomic(filepath.Join(dir, id+".dat"), b); err != nil {
			return err
		}
	}
	return writeAtomic(filepath.Join(dir, dayDoneName), []byte(dayName(d)+"\n"))
}

// readDay: one device's file of one day; nil when it has none or it is damaged.
func (s *Server) readDay(d int64, id string) *dayFile {
	b, err := os.ReadFile(filepath.Join(s.dayDir(d), id+".dat"))
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("check history %s/%s: %v", dayName(d), id, err)
		}
		return nil
	}
	js, err := decodeState(b)
	var f dayFile
	if err == nil {
		err = json.Unmarshal(js, &f)
	}
	if err != nil {
		log.Printf("check history %s/%s cannot be read (%v): that day is left out", dayName(d), id, err)
		return nil
	}
	return &f
}

// storedDays: the complete days on disk, oldest first.
func (s *Server) storedDays() []int64 {
	ents, err := os.ReadDir(s.historyDir())
	if err != nil {
		return nil
	}
	var out []int64
	for _, e := range ents {
		if d, ok := parseDayName(e.Name()); ok && e.IsDir() {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// histCutoffDay: the oldest day kept with this setting (today counts too).
func histCutoffDay(now time.Time, days int) int64 { return dayOf(now.Unix()) - int64(days) }

// purgeHistory removes the days older than the setting.
func (s *Server) purgeHistory(days int, now time.Time) (removed int) {
	cut := histCutoffDay(now, days)
	s.histMu.Lock()
	defer s.histMu.Unlock()
	for _, d := range s.storedDays() {
		if d >= cut {
			break
		}
		if err := os.RemoveAll(s.dayDir(d)); err != nil {
			log.Printf("check history: cannot remove %s: %v", dayName(d), err)
			continue
		}
		removed++
	}
	return removed
}

// dropHistory removes the day files of a deleted device (in the background).
func (s *Server) dropHistory(id string) {
	if !histIDRe.MatchString(id) {
		return
	}
	go func() {
		s.histMu.Lock()
		defer s.histMu.Unlock()
		for _, d := range s.storedDays() {
			os.Remove(filepath.Join(s.dayDir(d), id+".dat"))
		}
	}()
}

// histStats: what is stored now, and what a setting of days would remove.
func (s *Server) histStats(days int, at time.Time) map[string]any {
	stored := s.storedDays()
	var size int64
	remove := 0
	cut := histCutoffDay(at, days)
	for _, d := range stored {
		if d < cut {
			remove++
		}
		ents, _ := os.ReadDir(s.dayDir(d))
		for _, e := range ents {
			if fi, err := e.Info(); err == nil {
				size += fi.Size()
			}
		}
	}
	v := map[string]any{"days": days, "stored": len(stored), "bytes": size, "remove": remove, "cutoff": cut * daySec, "at": at.Unix()}
	if len(stored) > 0 {
		v["oldest"] = stored[0] * daySec
	}
	return v
}

func (s *Server) handleCheckHistoryPreview(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	days = clamp(days, minCheckHistDays, maxCheckHistDays)
	s.st.mu.Lock()
	cur := s.st.st.Settings.CheckHistDays
	s.st.mu.Unlock()
	at := s.nextPurgeAt()
	if days != cur {
		at = purgeAfterChange(time.Now())
	}
	writeJSON(w, s.histStats(days, at))
}

// ---- the window the website asks for ----

// ceilTo: v rounded up to a multiple of m (at least m).
func ceilTo(v, m int64) int64 {
	if v <= m {
		return m
	}
	return (v + m - 1) / m * m
}

type histWindow struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
	BW   int64 `json:"bw"` // bucket width in seconds
}

func newWindow(from, to, cells, slot int64) histWindow {
	bw := ceilTo((to-from+cells-1)/max(cells, 1), slot)
	return histWindow{From: from / bw * bw, To: ceilTo(to, bw), BW: bw}
}

// bucketHist adds up the quarter hours per bucket; F is the latest failure.
func bucketHist(xs []histSlot, w histWindow) ([]histSlot, float64) {
	out := []histSlot{}
	ok, n := 0, 0
	for _, x := range xs {
		if x.T < w.From || x.T >= w.To {
			continue
		}
		b := x.T / w.BW * w.BW
		if len(out) == 0 || out[len(out)-1].T != b {
			out = append(out, histSlot{T: b})
		}
		o := &out[len(out)-1]
		o.OK, o.N, o.U = o.OK+x.OK, o.N+x.N, o.U+x.U
		if x.F != "" {
			o.F = x.F
		}
		ok, n = ok+x.OK, n+x.N
	}
	if n == 0 {
		return out, -1
	}
	return out, float64(ok) / float64(n)
}

func bucketRTT(xs []rttSlot, w histWindow) []rttPoint {
	var acc []rttSlot
	for _, x := range xs {
		if x.T < w.From || x.T >= w.To {
			continue
		}
		b := x.T / w.BW * w.BW
		if len(acc) == 0 || acc[len(acc)-1].T != b {
			acc = append(acc, rttSlot{T: b})
		}
		o := &acc[len(acc)-1]
		if x.N > 0 {
			if o.N == 0 || x.Min < o.Min {
				o.Min = x.Min
			}
			o.Max = max(o.Max, x.Max)
		}
		o.N, o.Sum, o.F = o.N+x.N, o.Sum+x.Sum, o.F+x.F
	}
	out := make([]rttPoint, 0, len(acc))
	for _, r := range acc {
		p := rttPoint{T: r.T, Min: r.Min, Max: r.Max, N: r.N, Fail: r.F}
		if r.N > 0 {
			p.Avg = r.Sum / int64(r.N)
		}
		out = append(out, p)
	}
	return out
}

func bucketVals(xs []valSlot, w histWindow) []valPoint {
	var acc []valSlot
	for _, x := range xs {
		if x.T < w.From || x.T >= w.To || x.N == 0 {
			continue
		}
		b := x.T / w.BW * w.BW
		if len(acc) == 0 || acc[len(acc)-1].T != b {
			acc = append(acc, valSlot{T: b, Min: x.Min, Max: x.Max})
		}
		o := &acc[len(acc)-1]
		o.N, o.Sum = o.N+x.N, o.Sum+x.Sum
		o.Min, o.Max = min(o.Min, x.Min), max(o.Max, x.Max)
	}
	out := make([]valPoint, 0, len(acc))
	for _, x := range acc {
		out = append(out, valPoint{T: x.T, Avg: round2(x.Sum / float64(x.N)), Min: round2(x.Min), Max: round2(x.Max), N: x.N})
	}
	return out
}

// deviceHistory: a device's slots from from to to, from the day files and
// from memory. Without any lock held.
func (s *Server) deviceHistory(id string, from, to int64) (ping histSeries, svcs map[string]*histSeries, err error) {
	s.histMu.RLock()
	defer s.histMu.RUnlock()
	done := map[int64]bool{}
	for d := dayOf(from); d <= dayOf(to-1); d++ {
		if s.dayDone(d) {
			done[d] = true
		}
	}
	inMem := func(d int64) bool { return !done[d] }
	svcs = map[string]*histSeries{}
	s.st.mu.Lock()
	dev := s.checkDevByID(id)
	if dev == nil {
		s.st.mu.Unlock()
		return ping, nil, errors.New("device not found")
	}
	ping.Hist, _ = splitDays(dev.Hist, histT, inMem)
	ping.RTT, _ = splitDays(dev.RTT, rttT, inMem)
	for _, sv := range dev.Services {
		h := &histSeries{}
		h.Hist, _ = splitDays(sv.Hist, histT, inMem)
		h.Vals, _ = splitDays(sv.Vals, valT, inMem)
		svcs[sv.ID] = h
	}
	s.st.mu.Unlock()

	for d := range done {
		f := s.readDay(d, id)
		if f == nil {
			continue
		}
		ping.Hist = append(ping.Hist, f.Ping.Hist...)
		ping.RTT = append(ping.RTT, f.Ping.RTT...)
		for sid, x := range f.Services {
			if h := svcs[sid]; h != nil && x != nil { // services removed since are left out
				h.Hist = append(h.Hist, x.Hist...)
				h.Vals = append(h.Vals, x.Vals...)
			}
		}
	}
	sortSeries(&ping)
	for _, h := range svcs {
		sortSeries(h)
	}
	return ping, svcs, nil
}

func sortSeries(h *histSeries) {
	sort.SliceStable(h.Hist, func(i, j int) bool { return h.Hist[i].T < h.Hist[j].T })
	sort.SliceStable(h.RTT, func(i, j int) bool { return h.RTT[i].T < h.RTT[j].T })
	sort.SliceStable(h.Vals, func(i, j int) bool { return h.Vals[i].T < h.Vals[j].T })
}

type histOut struct {
	Hist   []histSlot `json:"hist"`
	RTT    []rttPoint `json:"rtt,omitempty"`
	Vals   []valPoint `json:"vals,omitempty"`
	Uptime float64    `json:"uptime"`
}

// handleHistory: GET /api/ui/history/{id}?from=&to=&px= — the device's
// ping and services in the window, in buckets: graphs at most one per
// pixel (px: the graph's width), bars at most one per 4 pixels.
func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
	to, _ := strconv.ParseInt(q.Get("to"), 10, 64)
	px, _ := strconv.ParseInt(q.Get("px"), 10, 64)
	px = min(max(px, 100), 4000)
	now := time.Now().Unix()
	s.st.mu.Lock()
	days := s.st.st.Settings.CheckHistDays
	s.st.mu.Unlock()
	oldest := (histCutoffDay(time.Unix(now, 0), days)) * daySec
	to = min(to, now)
	from = max(from, oldest)
	if to-from < minHistWindow {
		from = to - minHistWindow
	}
	id := r.PathValue("id")
	ping, svcs, err := s.deviceHistory(id, from, to)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	bar := newWindow(from, to, max(px/4, 1), histSlotSec)
	graph := newWindow(from, to, px, rttSlotSec)
	out := func(h *histSeries) histOut {
		o := histOut{RTT: bucketRTT(h.RTT, graph), Vals: bucketVals(h.Vals, graph)}
		o.Hist, o.Uptime = bucketHist(h.Hist, bar)
		return o
	}
	res := map[string]any{"from": from, "to": to, "oldest": oldest, "days": days, "bar": bar, "graph": graph, "ping": out(&ping)}
	sv := map[string]histOut{}
	for k, h := range svcs {
		sv[k] = out(h)
	}
	res["services"] = sv
	writeJSON(w, res)
}
