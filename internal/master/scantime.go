package master

// How long the scans of the switches take, and Scan now on Settings > General.

import (
	"net/http"
	"slices"
	"time"
)

type scanTime struct {
	at     time.Time // when it ended
	took   time.Duration
	failed bool
}

func newScanTime(from time.Time, err error) scanTime {
	now := time.Now()
	return scanTime{at: now, took: now.Sub(from), failed: err != nil}
}

// scanView adds up the latest scan of every switch: each has its own schedule.
type scanView struct {
	At       int64    `json:"at"` // the last one that ended
	Switches int      `json:"switches"`
	MS       int64    `json:"ms"`
	Slowest  string   `json:"slowest,omitempty"`
	SlowMS   int64    `json:"slow_ms,omitempty"`
	Failed   []string `json:"failed"`
}

func (v *scanView) add(name string, t scanTime) {
	if t.at.IsZero() {
		return
	}
	v.At = max(v.At, t.at.Unix())
	if t.failed {
		v.Failed = append(v.Failed, name)
		return
	}
	ms := t.took.Milliseconds()
	v.Switches++
	v.MS += ms
	if v.Slowest == "" || ms > v.SlowMS {
		v.Slowest, v.SlowMS = name, ms
	}
}

func (s *Server) handleScans(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	full, quick, n := scanView{Failed: []string{}}, scanView{Failed: []string{}}, 0
	for id := range s.st.st.SNMP {
		d, err := s.snmpDev(id)
		if err != nil || d.Maint != nil {
			continue
		}
		n++
		x := s.snmpData(id)
		full.add(d.Name, x.full)
		quick.add(d.Name, x.quick)
	}
	slices.Sort(full.Failed)
	slices.Sort(quick.Failed)
	s.snmp.mu.Lock()
	busy := s.snmp.scanning
	s.snmp.mu.Unlock()
	writeJSON(w, map[string]any{"full": full, "quick": quick, "switches": n, "off": s.st.st.Settings.SNMPOff, "scanning": busy})
}

func (s *Server) handleScanNow(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	off := s.st.st.Settings.SNMPOff
	s.st.mu.Unlock()
	if off {
		http.Error(w, "SNMP is turned off in the settings", http.StatusConflict)
		return
	}
	s.snmp.mu.Lock()
	busy := s.snmp.scanning
	s.snmp.scanning = true
	s.snmp.mu.Unlock()
	if !busy {
		go s.fullScan(time.Now())
	}
	writeJSON(w, map[string]any{"scanning": true})
}

// fullScan reads every switch once, a few at the same time.
func (s *Server) fullScan(from time.Time) {
	defer func() {
		s.snmp.mu.Lock()
		s.snmp.scanning = false
		s.snmp.mu.Unlock()
	}()
	for time.Since(from) < 15*time.Minute && s.fullScanStep(from) {
		time.Sleep(200 * time.Millisecond)
	}
}

func (s *Server) fullScanStep(from time.Time) (more bool) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	if s.st.st.Settings.SNMPOff {
		return false
	}
	var todo []*LocalDevice
	busy := 0
	for id := range s.st.st.SNMP {
		d, err := s.snmpDev(id)
		if err != nil || d.Maint != nil {
			continue
		}
		x := s.snmpData(id)
		switch {
		case x.reading:
			busy++
		case x.full.at.Before(from):
			todo = append(todo, d)
		}
	}
	more = busy+len(todo) > 0
	for _, d := range todo {
		if busy >= snmpAtOnce {
			break
		}
		if s.snmpStart(d, time.Now(), true) {
			busy++
		}
	}
	return more
}
