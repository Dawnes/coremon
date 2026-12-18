package master

// Settings → System: the master's own CPU, memory and disk, sampled every
// 30 seconds and kept for 24 hours in sysmon.json (not part of backups),
// the connection status, and a health verdict with its reasons.

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"
)

const (
	sysmonFile  = "sysmon.json"
	sysmonEvery = 30 * time.Second
	sysmonKeep  = 24 * time.Hour
	sysmonSave  = 5 * time.Minute
	sysmonSize  = 10 * time.Minute // how often the data directory is measured
)

type sysSample struct {
	T    int64   `json:"t"`
	PCPU float64 `json:"p"` // Coremon's share of all CPUs, %
	SCPU float64 `json:"s"` // the system's CPU use, %
	Mem  float64 `json:"m"` // the system's memory in use, %
	RSS  int64   `json:"r"` // Coremon's memory, bytes
}

type sysRead struct {
	proc, total, idle uint64
}

type sysmonState struct {
	mu       sync.Mutex
	path     string
	samples  []sysSample
	prev     sysRead
	havePrev bool
	dataSize int64
	sizeAt   time.Time
	savedAt  time.Time
}

func (s *Server) loadSysmon() {
	m := &s.sysm
	m.path = filepath.Join(s.cfg.DataDir, sysmonFile)
	if b, err := os.ReadFile(m.path); err == nil {
		if err := json.Unmarshal(b, &m.samples); err != nil {
			log.Printf("sysmon: %s: %v (starting empty)", m.path, err)
			m.samples = nil
		}
	}
}

func (s *Server) sysmonLoop(stop <-chan struct{}) {
	s.sysmonTick(time.Now())
	t := time.NewTicker(sysmonEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			s.sysm.mu.Lock()
			s.sysm.save()
			s.sysm.mu.Unlock()
			return
		case now := <-t.C:
			s.sysmonTick(now)
		}
	}
}

func (s *Server) sysmonTick(now time.Time) {
	m := &s.sysm
	cur, cpuOK := readCPU()
	rss, total, avail, memOK := readMem()
	var size int64
	measure := now.Sub(m.sizeAt) >= sysmonSize
	if measure {
		size = dirSize(s.cfg.DataDir)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if measure {
		m.dataSize, m.sizeAt = size, now
	}
	smp := sysSample{T: now.Unix(), PCPU: -1, SCPU: -1, Mem: -1, RSS: rss}
	if cpuOK && m.havePrev && cur.total > m.prev.total {
		dt := float64(cur.total - m.prev.total)
		smp.PCPU = round1(float64(cur.proc-m.prev.proc) / dt * 100)
		smp.SCPU = round1(float64(dt-float64(cur.idle-m.prev.idle)) / dt * 100)
	}
	m.prev, m.havePrev = cur, cpuOK
	if memOK && total > 0 {
		smp.Mem = round1(float64(total-avail) / float64(total) * 100)
	}
	if smp.PCPU >= 0 || smp.Mem >= 0 {
		m.samples = append(m.samples, smp)
	}
	cut := now.Add(-sysmonKeep).Unix()
	i := sort.Search(len(m.samples), func(i int) bool { return m.samples[i].T > cut })
	if i > 0 {
		m.samples = append([]sysSample(nil), m.samples[i:]...)
	}
	if now.Sub(m.savedAt) >= sysmonSave {
		m.save()
		m.savedAt = now
	}
}

func (m *sysmonState) save() {
	if m.path == "" {
		return
	}
	b, err := json.Marshal(m.samples)
	if err != nil {
		return
	}
	tmp := m.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, m.path)
	}
}

func round1(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

func dirSize(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

type sysHealth struct {
	State   string   `json:"state"` // good, attention, problem
	Reasons []string `json:"reasons,omitempty"`
}

func (h *sysHealth) add(problem bool, why string) {
	h.Reasons = append(h.Reasons, why)
	switch {
	case problem:
		h.State = "problem"
	case h.State == "good":
		h.State = "attention"
	}
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	rng := 3600
	if r.URL.Query().Get("range") == "24h" {
		rng = 86400
	}
	rss, memTotal, memAvail, memOK := readMem()
	free, dtotal, diskOK := fsFree(s.cfg.DataDir)

	m := &s.sysm
	m.mu.Lock()
	var graph []sysSample
	cut := now.Unix() - int64(rng)
	for _, x := range m.samples {
		if x.T > cut {
			graph = append(graph, x)
		}
	}
	var last sysSample
	if len(m.samples) > 0 {
		last = m.samples[len(m.samples)-1]
	}
	var cpu5 float64
	n5 := 0
	for _, x := range m.samples {
		if x.T > now.Unix()-300 && x.SCPU >= 0 {
			cpu5 += x.SCPU
			n5++
		}
	}
	if n5 > 0 {
		cpu5 = round1(cpu5 / float64(n5))
	}
	dataSize := m.dataSize
	m.mu.Unlock()
	if graph == nil {
		graph = []sysSample{}
	}

	h := sysHealth{State: "good"}
	loc := s.zoneNow()
	res := map[string]any{"cpus": runtime.NumCPU(), "proc_cpu": last.PCPU, "sys_cpu": last.SCPU, "cpu5": cpu5, "data_size": dataSize}
	if memOK {
		res["proc_mem"], res["mem_total"], res["mem_used"] = rss, memTotal, memTotal-memAvail
		pct := float64(memTotal-memAvail) / float64(memTotal) * 100
		res["mem_pct"] = round1(pct)
		switch {
		case pct > 95:
			h.add(true, fmt.Sprintf("Memory: %.0f%% in use", pct))
		case pct > 85:
			h.add(false, fmt.Sprintf("Memory: %.0f%% in use", pct))
		}
	}
	if diskOK && dtotal > 0 {
		pct := float64(free) / float64(dtotal) * 100
		res["disk_free"], res["disk_total"], res["disk_free_pct"] = free, dtotal, round1(pct)
		gb := float64(free) / (1 << 30)
		switch {
		case pct < 10 || gb < 2:
			h.add(true, fmt.Sprintf("Disk: %.1f GB free (%.0f%%)", gb, pct))
		case pct < 20 || gb < 5:
			h.add(false, fmt.Sprintf("Disk: %.1f GB free (%.0f%%)", gb, pct))
		}
	}
	if n5 > 0 {
		switch {
		case cpu5 > 95:
			h.add(true, fmt.Sprintf("CPU: %.0f%% over the last 5 minutes", cpu5))
		case cpu5 > 80:
			h.add(false, fmt.Sprintf("CPU: %.0f%% over the last 5 minutes", cpu5))
		}
	}
	res["available"] = memOK || diskOK || last.T > 0

	if e, at := s.bk.lastFailure(); e != "" {
		h.add(false, "The last backup failed ("+time.Unix(at, 0).In(loc).Format("02-01-2006 15:04")+"): "+e)
	}
	tnames := map[string]string{}
	for _, t := range s.notifyCfg().Targets {
		tnames[t.ID] = map[bool]string{true: targetName(t), false: targetName(t) + " server"}[t.Type == notifyWebhook]
	}
	s.ntf.mu.Lock()
	for id, o := range s.ntf.f.Outage {
		if now.Unix()-o.From > 600 {
			h.add(false, fmt.Sprintf("Notifications: the %s can't be reached since %s", tnames[id], time.Unix(o.From, 0).In(loc).Format("02-01-2006 15:04")))
		}
	}
	s.ntf.mu.Unlock()
	if vs := s.vulnStatus(s.vulnDays()); vs != nil {
		if e, _ := vs["error"].(string); e != "" {
			h.add(false, "CVE lookup keeps failing: "+e)
		}
		if e, _ := vs["deb_error"].(string); e != "" {
			h.add(false, e+" (its last data stays in use)")
		}
	}
	s.keyMu.Lock()
	_, certUntil := certDates(s.keys.cert)
	s.keyMu.Unlock()
	switch left := certUntil.Sub(now); {
	case certUntil.IsZero():
	case left <= 0:
		h.add(true, "The website certificate has expired")
	case left < 30*24*time.Hour:
		h.add(false, fmt.Sprintf("The website certificate expires in %d days", int(left.Hours()/24)+1))
	}

	s.st.mu.Lock()
	ts := now.Unix()
	reg, conn := s.deviceCounts(ts)
	ag := map[string]int{}
	vers := map[string]int{}
	for _, a := range s.st.st.Agents {
		switch {
		case a.Status == StatusPending:
			ag["pending"]++
			continue
		case a.Maint != nil:
			ag["maint"]++
		case !s.online(a, ts):
			ag["offline"]++
		}
		if a.Status == StatusReportOnly {
			ag["report_only"]++
		}
		if a.CoreVersion != "" {
			vers[a.CoreVersion]++
		}
	}
	latest := s.repo.coreLatest()
	masterURL := s.st.st.Settings.MasterURL
	s.st.mu.Unlock()
	type ver struct {
		V     string `json:"v"`
		N     int    `json:"n"`
		Older bool   `json:"older"`
	}
	vl := []ver{}
	for v, n := range vers {
		vl = append(vl, ver{v, n, latest != "" && versionLess(v, latest)})
	}
	sort.Slice(vl, func(i, j int) bool { return versionLess(vl[j].V, vl[i].V) })

	writeJSON(w, map[string]any{
		"health": h,
		"master": map[string]any{"version": s.cfg.Version, "build": s.cfg.BuildDate, "started": s.pushStart, "listen": s.cfg.Listen, "http": s.cfg.HTTPListen,
			"url": masterURL, "cert_until": certUntil.Unix(), "os": runtime.GOOS + "/" + runtime.GOARCH},
		"devices": map[string]any{"registered": reg, "connected": conn, "max": maxAgentDevices, "agents": ag, "versions": vl, "latest": latest},
		"res":     res,
		"graph":   graph, "range": rng,
	})
}
